// Package desk is the issuer's side of the work: who has been approved, whose
// claim is live on chain, and who needs chasing.
package desk

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/holderpass/holderpass/claim"
	"github.com/holderpass/holderpass/internal/chain"
	"github.com/stellar/go-stellar-sdk/keypair"
	"github.com/stellar/go-stellar-sdk/strkey"
)

var (
	ErrNoCancellerKey = errors.New("no canceller key is configured")
	ErrCancelled      = errors.New("this holder is cancelled; the issuer contract's owner has to restore them first")
)

const (
	ed25519Scheme = 101

	// RenewWithin is how long before a claim expires we start asking for a
	// renewal. It is long because the holder has to add the new claim
	// themselves, and they need time to get round to it. A claim shorter
	// than three times this uses a third of its length instead; see
	// renewWindow.
	RenewWithin = 30 * 24 * time.Hour

	// CheckedFor is how long the list reuses a holder's status before asking
	// the network again. A holder's own page always asks. The list page
	// tells the issuer "up to a minute old"; change it with this.
	CheckedFor = time.Minute
	// ChecksPerList is the most holders one load of the list checks. Each
	// check is up to five calls to the RPC server, about twice that with a
	// token set and more for a holder the token refuses, and public servers
	// limit how many they answer. A load takes the holders that have waited longest
	// for a check, so loading again reaches the others.
	ChecksPerList = 50

	maxDays         = 36500
	maxReferenceLen = 120
)

// Chain is what the desk needs from the network. [chain.Client] implements it.
type Chain interface {
	Nonce(ctx context.Context, identity string, topic uint32) (uint32, error)
	IsCancelled(ctx context.Context, identity string, topic uint32) (bool, error)
	IsClaimValid(ctx context.Context, identity string, topic uint32, signature, data []byte) (bool, error)
	InstalledClaim(ctx context.Context, identity string, topic uint32) (*chain.Claim, error)
	Cancel(ctx context.Context, kp *keypair.Full, identity string, topic uint32) (string, error)
}

type Config struct {
	Path       string // file the list of holders is kept in
	Passphrase string
	Issuer     string        // the issuer contract
	Signer     *keypair.Full // signs claims
	Canceller  *keypair.Full // sends cancellations; nil disables them
	Chain      Chain
	Token      TokenReader // the token holders should be able to receive; nil if none is set
	Now        func() time.Time
}

// Stamp is a signed claim: what the holder passes to add_claim.
type Stamp struct {
	Signature []byte
	Data      []byte
}

// Event is one thing that was done to a holder from this desk.
type Event struct {
	At   time.Time
	What string // "signed", "cancelled" or "cancellation sent, not confirmed"
	Tx   string `json:",omitempty"`
}

// Holder is what we keep about one holder for one claim topic.
type Holder struct {
	Identity  string // their identity contract
	Topic     uint32
	Reference string // the issuer's own note for finding them; never goes on chain
	Wallet    string `json:",omitempty"` // the wallet they use with the token, if given
	Stamp     *Stamp `json:",omitempty"` // the last claim signed for them here
	History   []Event
}

// Status is where a holder stands. The order is the order of urgency.
type Status int

const (
	// Unknown: the chain could not be read, so we make no claim either way.
	Unknown Status = iota
	// LockedOut: no valid claim on chain and none waiting for them.
	LockedOut
	// WaitingForHolder: a valid claim is signed, but they have not added it
	// and have no other valid one, so they cannot use the token yet.
	WaitingForHolder
	// RenewalWaiting: their claim runs out soon and they have not added the
	// renewal that is signed for them.
	RenewalWaiting
	// RenewSoon: their claim runs out soon and no renewal is signed.
	RenewSoon
	// Active: a valid claim is on chain, with time to spare.
	Active
	// Cancelled on the issuer contract.
	Cancelled
	// NotChecked: this load of the list did not get to them, so we make no
	// claim either way.
	NotChecked
)

// View is a holder together with what the chain says about them now.
type View struct {
	Holder
	Status Status
	// ValidUntil is when the valid claim on chain expires. Zero if none is.
	ValidUntil time.Time
	// Token is what the token says about their wallet. Nil if no token is
	// set, or their claim could not be checked.
	Token *TokenView
	// Problem says why the status is Unknown.
	Problem string
}

// file is the layout on disk. Network and issuer are recorded so that the
// service cannot be pointed at another contract with this list by mistake.
type file struct {
	Passphrase string
	Issuer     string
	Holders    []Holder
}

type Desk struct {
	cfg  Config
	lock *fileLock // keeps the file to this process until Close

	// write is held for the whole of Issue and Cancel, so they cannot
	// interleave. mu only guards data.
	write sync.Mutex
	mu    sync.Mutex
	data  file

	// checked keeps each holder's last good status for the list. gen counts
	// the changes made to a holder here, so that a check that was running
	// while the holder was approved or cancelled is not kept. Both are
	// guarded by mu.
	checked map[holderKey]checkedView
	gen     map[holderKey]uint64
	// tried is when each holder was last checked, whether or not the check
	// worked, so the list can take the ones that have waited longest. Also
	// guarded by mu.
	tried map[holderKey]time.Time
}

type holderKey struct {
	identity string
	topic    uint32
}

type checkedView struct {
	view View
	at   time.Time
	gen  uint64
}

// Open reads the holders file and keeps it to this process until Close. A
// second Open of the same file, from this process or another, is refused.
func Open(cfg Config) (*Desk, error) {
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	l, err := lockFile(cfg.Path)
	if err != nil {
		return nil, err
	}
	d, err := read(cfg)
	if err != nil {
		l.release()
		return nil, err
	}
	d.lock = l
	return d, nil
}

func read(cfg Config) (*Desk, error) {
	d := &Desk{
		cfg: cfg, data: file{Passphrase: cfg.Passphrase, Issuer: cfg.Issuer},
		checked: map[holderKey]checkedView{}, gen: map[holderKey]uint64{}, tried: map[holderKey]time.Time{},
	}
	raw, err := os.ReadFile(cfg.Path)
	if errors.Is(err, os.ErrNotExist) {
		return d, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(raw, &d.data); err != nil {
		return nil, fmt.Errorf("reading %s: %w", cfg.Path, err)
	}
	if d.data.Passphrase != cfg.Passphrase || d.data.Issuer != cfg.Issuer {
		return nil, fmt.Errorf("%s belongs to issuer %s on %q; use another -data file for this one", cfg.Path, d.data.Issuer, d.data.Passphrase)
	}
	return d, nil
}

// Close lets another process open the file. The desk must not be used after.
func (d *Desk) Close() error {
	return d.lock.release()
}

func (d *Desk) holders() []Holder {
	d.mu.Lock()
	defer d.mu.Unlock()
	return append([]Holder(nil), d.data.Holders...)
}

// List shows every holder, most urgent first. A status checked in the last
// CheckedFor is reused; otherwise the holder is checked against the chain, up
// to ChecksPerList holders a load, those waiting longest first. The others are
// shown as not checked yet.
func (d *Desk) List(ctx context.Context) []View {
	holders := d.holders()
	views := make([]View, len(holders))
	var due []int // holders with no recent status
	for i, h := range holders {
		if v, ok := d.recent(h); ok {
			views[i] = v
			continue
		}
		due = append(due, i)
	}
	d.longestWaitingFirst(holders, due)
	if len(due) > ChecksPerList {
		for _, i := range due[ChecksPerList:] {
			views[i] = View{Holder: holders[i], Status: NotChecked, Problem: fmt.Sprintf(
				"Not checked yet: one load of this page checks at most %d holders, so the RPC server is not asked too much at once. Reload to check more, or open this holder.", ChecksPerList)}
		}
		due = due[:ChecksPerList]
	}
	var wg sync.WaitGroup
	slots := make(chan struct{}, 4) // public RPC servers rate limit
	for _, i := range due {
		wg.Add(1)
		go func() {
			defer wg.Done()
			slots <- struct{}{}
			defer func() { <-slots }()
			views[i] = d.checkAndKeep(ctx, holders[i])
		}()
	}
	wg.Wait()
	sort.SliceStable(views, func(i, j int) bool { return views[i].Status < views[j].Status })
	return views
}

// Get checks one holder against the chain. ok is false if they are not listed.
func (d *Desk) Get(ctx context.Context, identity string, topic uint32) (view View, ok bool) {
	for _, h := range d.holders() {
		if h.Identity == identity && h.Topic == topic {
			return d.checkAndKeep(ctx, h), true
		}
	}
	return View{}, false
}

// longestWaitingFirst orders due, which indexes holders, by when each was
// last checked. Holders never checked come first, in the order of the file.
func (d *Desk) longestWaitingFirst(holders []Holder, due []int) {
	d.mu.Lock()
	defer d.mu.Unlock()
	slices.SortStableFunc(due, func(a, b int) int {
		return d.tried[holderKey{holders[a].Identity, holders[a].Topic}].Compare(
			d.tried[holderKey{holders[b].Identity, holders[b].Topic}])
	})
}

// recent returns the status the list may reuse for h, if there is one.
func (d *Desk) recent(h Holder) (View, bool) {
	k := holderKey{h.Identity, h.Topic}
	d.mu.Lock()
	defer d.mu.Unlock()
	c, ok := d.checked[k]
	if !ok || c.gen != d.gen[k] || d.cfg.Now().Sub(c.at) >= CheckedFor {
		return View{}, false
	}
	return c.view, true
}

// checkAndKeep checks h against the chain and keeps the result for the list,
// unless any part of the check failed. It is kept with the holder's gen from before the
// check, so recent ignores it if h was changed here while it ran.
func (d *Desk) checkAndKeep(ctx context.Context, h Holder) View {
	k := holderKey{h.Identity, h.Topic}
	d.mu.Lock()
	gen := d.gen[k]
	d.tried[k] = d.cfg.Now()
	d.mu.Unlock()

	v := d.check(ctx, h)

	if v.Status != Unknown && (v.Token == nil || v.Token.Problem == "") {
		d.mu.Lock()
		d.checked[k] = checkedView{view: v, at: d.cfg.Now(), gen: gen}
		d.mu.Unlock()
	}
	return v
}

// forget drops what the list knows about a holder, and stops any check that
// is running for them from being kept.
func (d *Desk) forget(identity string, topic uint32) {
	k := holderKey{identity, topic}
	d.mu.Lock()
	defer d.mu.Unlock()
	d.gen[k]++
	delete(d.checked, k)
	delete(d.tried, k) // check them first: something just changed
}

// check is where a holder's claim stands and, if a token is set, what the
// token says about their wallet.
func (d *Desk) check(ctx context.Context, h Holder) View {
	v := d.claimStatus(ctx, h)
	if d.cfg.Token != nil && v.Status != Unknown {
		v.Token = d.askToken(ctx, h)
	}
	return v
}

func (d *Desk) claimStatus(ctx context.Context, h Holder) View {
	unknown := func(err error) View { return View{Holder: h, Status: Unknown, Problem: err.Error()} }

	cancelled, err := d.cfg.Chain.IsCancelled(ctx, h.Identity, h.Topic)
	if err != nil {
		return unknown(err)
	}
	if cancelled {
		return View{Holder: h, Status: Cancelled}
	}

	installed, err := d.cfg.Chain.InstalledClaim(ctx, h.Identity, h.Topic)
	if err != nil {
		return unknown(err)
	}
	var on time.Time         // expiry of the valid claim on chain, if there is one
	var window time.Duration // how long before on we ask for a renewal
	if installed != nil && installed.Scheme == ed25519Scheme {
		valid, err := d.cfg.Chain.IsClaimValid(ctx, h.Identity, h.Topic, installed.Signature, installed.Data)
		if err != nil {
			return unknown(err)
		}
		if valid {
			data, err := claim.DecodeData(installed.Data)
			if err != nil {
				return unknown(err)
			}
			on = time.Unix(int64(data.ValidUntil), 0).UTC()
			window = renewWindow(data)
		}
	}

	waiting := false // is a valid claim signed here that would give them longer?
	if h.Stamp != nil && (installed == nil || !bytes.Equal(installed.Signature, h.Stamp.Signature)) {
		data, err := claim.DecodeData(h.Stamp.Data)
		if err != nil {
			return unknown(err)
		}
		if time.Unix(int64(data.ValidUntil), 0).After(on) {
			waiting, err = d.cfg.Chain.IsClaimValid(ctx, h.Identity, h.Topic, h.Stamp.Signature, h.Stamp.Data)
			if err != nil {
				return unknown(err)
			}
		}
	}

	v := View{Holder: h, ValidUntil: on}
	switch {
	case on.IsZero() && waiting:
		v.Status = WaitingForHolder
	case on.IsZero():
		v.Status = LockedOut
	case on.Sub(d.cfg.Now()) > window:
		v.Status = Active
	case waiting:
		v.Status = RenewalWaiting
	default:
		v.Status = RenewSoon
	}
	return v
}

// renewWindow is RenewWithin, or a third of the claim's length if that is
// shorter. Without the third, a claim of 30 days or less would ask for a
// renewal from the moment it was added.
//
// The sums are done in whole seconds, before converting, so that a claim from
// the chain with an odd length (created after it expires, or centuries long)
// falls back to RenewWithin instead of wrapping round to a negative window,
// which would show a claim with a minute left as Active.
func renewWindow(data claim.Data) time.Duration {
	if data.ValidUntil <= data.CreatedAt {
		return RenewWithin
	}
	third := (data.ValidUntil - data.CreatedAt) / 3
	if third >= uint64(RenewWithin/time.Second) {
		return RenewWithin
	}
	return time.Duration(third) * time.Second
}

// Issue signs a claim for the holder, valid for days from now, and records it.
// It is also how a holder is renewed. reference and wallet replace what is
// recorded only if they are not empty. Nothing is recorded unless the issuer
// contract confirms it would accept the claim.
func (d *Desk) Issue(ctx context.Context, identity string, topic uint32, reference, wallet string, days int) error {
	if !strkey.IsValidContractAddress(identity) {
		return errors.New("that is not an identity contract address: it should start with C and be 56 characters (a G address is a wallet)")
	}
	if days < 1 || days > maxDays {
		return fmt.Errorf("valid for must be between 1 and %d days", maxDays)
	}
	if utf8.RuneCountInString(reference) > maxReferenceLen {
		return fmt.Errorf("reference must be %d characters or fewer", maxReferenceLen)
	}
	if !validWallet(wallet) {
		return ErrBadWallet
	}

	d.write.Lock()
	defer d.write.Unlock()
	defer d.forget(identity, topic) // a new claim signed here changes their status

	c := d.cfg.Chain
	cancelled, err := c.IsCancelled(ctx, identity, topic)
	if err != nil {
		return fmt.Errorf("could not check whether this holder is cancelled: %w", err)
	}
	if cancelled {
		return ErrCancelled
	}
	if _, err := c.InstalledClaim(ctx, identity, topic); err != nil {
		return fmt.Errorf("could not read the holder's identity contract; check the address: %w", err)
	}
	nonce, err := c.Nonce(ctx, identity, topic)
	if err != nil {
		return err
	}

	now := d.cfg.Now().UTC()
	data, err := claim.EncodeData(claim.Data{
		CreatedAt:  uint64(now.Unix()),
		ValidUntil: uint64(now.Add(time.Duration(days) * 24 * time.Hour).Unix()),
	})
	if err != nil {
		return err
	}
	signature, err := claim.Sign(d.cfg.Signer, claim.Subject{
		NetworkPassphrase: d.cfg.Passphrase, Issuer: d.cfg.Issuer, Identity: identity, Topic: topic,
	}, nonce, data)
	if err != nil {
		return err
	}
	valid, err := c.IsClaimValid(ctx, identity, topic, signature, data)
	if err != nil {
		return err
	}
	if !valid {
		return errors.New("the issuer contract would not accept this claim: check that your signing key is allowed for this topic (allow_key)")
	}

	return d.update(identity, topic, func(h *Holder) {
		if reference != "" {
			h.Reference = reference
		}
		if wallet != "" {
			h.Wallet = wallet
		}
		h.Stamp = &Stamp{Signature: signature, Data: data}
		h.History = append(h.History, Event{At: now, What: "signed"})
	})
}

// Cancel cancels the holder on the issuer contract.
func (d *Desk) Cancel(ctx context.Context, identity string, topic uint32) error {
	if d.cfg.Canceller == nil {
		return ErrNoCancellerKey
	}
	d.write.Lock()
	defer d.write.Unlock()
	defer d.forget(identity, topic) // the chain may have changed even if this fails

	record := func(what, tx string) error {
		return d.update(identity, topic, func(h *Holder) {
			h.History = append(h.History, Event{At: d.cfg.Now().UTC(), What: what, Tx: tx})
		})
	}
	tx, err := d.cfg.Chain.Cancel(ctx, d.cfg.Canceller, identity, topic)
	if errors.Is(err, chain.ErrUnconfirmed) {
		// The error is shown once. Keep the hash, which is what it can be looked up by.
		if saving := record("cancellation sent, not confirmed", tx); saving != nil {
			return fmt.Errorf("%w (and recording it here failed: %w)", err, saving)
		}
	}
	if err != nil {
		return err
	}
	if err := record("cancelled", tx); err != nil {
		return fmt.Errorf("the holder is cancelled (transaction %s), but recording it here failed: %w", tx, err)
	}
	return nil
}

// update changes one holder, adding them if needed, and saves the file. If
// saving fails, the change is not kept in memory either.
func (d *Desk) update(identity string, topic uint32, change func(*Holder)) error {
	d.mu.Lock()
	defer d.mu.Unlock()

	next := d.data
	next.Holders = append([]Holder(nil), d.data.Holders...)
	i := 0
	for i < len(next.Holders) && (next.Holders[i].Identity != identity || next.Holders[i].Topic != topic) {
		i++
	}
	if i == len(next.Holders) {
		next.Holders = append(next.Holders, Holder{Identity: identity, Topic: topic})
	}
	h := &next.Holders[i]
	h.History = append([]Event(nil), h.History...)
	change(h)

	raw, err := json.MarshalIndent(next, "", "  ")
	if err != nil {
		return err
	}
	if err := writeFile(d.cfg.Path, raw); err != nil {
		return err
	}
	d.data = next
	return nil
}

// writeFile replaces path in one step, so a crash leaves the old file or the
// new one and never half of either.
func writeFile(path string, raw []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+".*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(raw); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}
