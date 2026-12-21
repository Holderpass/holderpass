package desk

import (
	"context"
	"encoding/binary"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/holderpass/holderpass/claim"
	"github.com/holderpass/holderpass/internal/chain"
	"github.com/stellar/go-stellar-sdk/keypair"
	"github.com/stellar/go-stellar-sdk/network"
	"github.com/stellar/go-stellar-sdk/strkey"
)

func contractID(b byte) string {
	raw := make([]byte, 32)
	raw[31] = b
	return strkey.MustEncode(strkey.VersionByteContract, raw)
}

var (
	issuerID = contractID(1)
	alice    = contractID(3)
	now      = time.Date(2026, 12, 17, 9, 0, 0, 0, time.UTC)
	day      = 24 * time.Hour
)

// fakeChain stands in for the issuer and identity contracts. It accepts the
// signatures in valid and nothing else.
type fakeChain struct {
	cancelled bool
	nonce     uint32
	installed *chain.Claim
	valid     map[string]bool
	acceptAll bool
	err       error
	cancelErr error
	cancels   int
}

func (f *fakeChain) Nonce(context.Context, string, uint32) (uint32, error) { return f.nonce, f.err }
func (f *fakeChain) IsCancelled(context.Context, string, uint32) (bool, error) {
	return f.cancelled, f.err
}
func (f *fakeChain) InstalledClaim(context.Context, string, uint32) (*chain.Claim, error) {
	return f.installed, f.err
}
func (f *fakeChain) IsClaimValid(_ context.Context, _ string, _ uint32, sig, _ []byte) (bool, error) {
	return f.acceptAll || f.valid[string(sig)], f.err
}
func (f *fakeChain) Cancel(context.Context, *keypair.Full, string, uint32) (string, error) {
	if f.cancelErr != nil {
		return "", f.cancelErr
	}
	f.cancels++
	f.cancelled = true
	return "deadbeef", nil
}

func newDesk(t *testing.T, f *fakeChain, canceller *keypair.Full) *Desk {
	t.Helper()
	d, err := Open(Config{
		Path:       filepath.Join(t.TempDir(), "holders.json"),
		Passphrase: network.TestNetworkPassphrase,
		Issuer:     issuerID,
		Signer:     keypair.MustRandom(),
		Canceller:  canceller,
		Chain:      f,
		Now:        func() time.Time { return now },
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	return d
}

func claimUntil(t *testing.T, sig string, until time.Time) *chain.Claim {
	t.Helper()
	data, err := claim.EncodeData(claim.Data{CreatedAt: 1, ValidUntil: uint64(until.Unix())})
	if err != nil {
		t.Fatal(err)
	}
	return &chain.Claim{Scheme: 101, Signature: []byte(sig), Data: data}
}

func TestStatus(t *testing.T) {
	type c = *chain.Claim
	far, soon, past := now.Add(200*day), now.Add(10*day), now.Add(-day)
	onFar, onSoon, onPast := claimUntil(t, "on", far), claimUntil(t, "on", soon), claimUntil(t, "on", past)
	newFar, newPast := claimUntil(t, "new", now.Add(365*day)), claimUntil(t, "new", past)

	cases := []struct {
		name      string
		cancelled bool
		installed c
		signed    c
		valid     []string
		want      Status
	}{
		{"signed, holder has not added it", false, nil, newFar, []string{"new"}, WaitingForHolder},
		{"holder added it", false, newFar, newFar, []string{"new"}, Active},
		{"stamp on, plenty of time", false, onFar, nil, []string{"on"}, Active},
		{"stamp on, runs out in 10 days", false, onSoon, nil, []string{"on"}, RenewSoon},
		{"runs out in 10 days, renewal signed", false, onSoon, newFar, []string{"on", "new"}, RenewalWaiting},
		{"runs out in 10 days, renewal no longer valid", false, onSoon, newFar, []string{"on"}, RenewSoon},
		{"expired, nothing signed", false, onPast, nil, nil, LockedOut},
		{"expired, renewal signed", false, onPast, newFar, []string{"new"}, WaitingForHolder},
		{"expired, and the renewal expired too", false, onPast, newPast, nil, LockedOut},
		{"never stamped, nothing signed", false, nil, nil, nil, LockedOut},
		{"signed before a restore, so dead", false, nil, newFar, nil, LockedOut},
		{"cancelled", true, onFar, newFar, nil, Cancelled},
		{"cancelled with nothing on", true, nil, nil, nil, Cancelled},
		{"an older claim re-added while a longer one waits", false, onSoon, newFar, []string{"on", "new"}, RenewalWaiting},
		{"a longer claim is on than the last one signed here", false, onFar, claimUntil(t, "new", soon), []string{"on", "new"}, Active},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := &fakeChain{cancelled: tc.cancelled, installed: tc.installed, valid: map[string]bool{}}
			for _, s := range tc.valid {
				f.valid[s] = true
			}
			d := newDesk(t, f, nil)
			h := Holder{Identity: alice, Topic: 1}
			if tc.signed != nil {
				h.Stamp = &Stamp{Signature: tc.signed.Signature, Data: tc.signed.Data}
			}
			v := d.check(context.Background(), h)
			if v.Status != tc.want {
				t.Fatalf("got %v (%s), want %v", v.Status, v.Problem, tc.want)
			}
		})
	}
}

// The renewal window is 30 days, or a third of the claim's length if that is
// shorter, so a short claim is not "Renew soon" from the moment it is added.
func TestRenewalWindowForShortClaims(t *testing.T) {
	claimed := func(sig string, created, until time.Time) *chain.Claim {
		t.Helper()
		data, err := claim.EncodeData(claim.Data{CreatedAt: uint64(created.Unix()), ValidUntil: uint64(until.Unix())})
		if err != nil {
			t.Fatal(err)
		}
		return &chain.Claim{Scheme: 101, Signature: []byte(sig), Data: data}
	}
	// oddClaim builds the 16 bytes by hand, because EncodeData refuses a claim
	// that ends before it starts, and the chain may still hold one.
	oddClaim := func(sig string, created uint64, until time.Time) *chain.Claim {
		data := binary.BigEndian.AppendUint64(nil, created)
		data = binary.BigEndian.AppendUint64(data, uint64(until.Unix()))
		return &chain.Claim{Scheme: 101, Signature: []byte(sig), Data: data}
	}
	cases := []struct {
		name      string
		installed *chain.Claim
		want      Status
	}{
		{"a 30-day claim just added", claimed("on", now, now.Add(30*day)), Active},
		{"a 30-day claim with 11 days left", claimed("on", now.Add(-19*day), now.Add(11*day)), Active},
		{"a 30-day claim with 9 days left", claimed("on", now.Add(-21*day), now.Add(9*day)), RenewSoon},
		{"a 1-day claim just added", claimed("on", now, now.Add(day)), Active},
		{"a 1-day claim with 7 hours left", claimed("on", now.Add(-17*time.Hour), now.Add(7*time.Hour)), RenewSoon},
		{"a 90-day claim just added", claimed("on", now, now.Add(90*day)), Active},
		{"a 90-day claim with 31 days left", claimed("on", now.Add(-59*day), now.Add(31*day)), Active},
		{"a 90-day claim with 29 days left", claimed("on", now.Add(-61*day), now.Add(29*day)), RenewSoon},
		{"a year's claim with 31 days left", claimed("on", now.Add(-334*day), now.Add(31*day)), Active},
		{"a year's claim with 29 days left", claimed("on", now.Add(-336*day), now.Add(29*day)), RenewSoon},
		// Odd lengths from the chain fall back to 30 days rather than wrap round.
		{"a claim created long ago with a minute left", oddClaim("on", 1, now.Add(time.Minute)), RenewSoon},
		{"a claim created after it expires, a minute left", oddClaim("on", uint64(now.Add(day).Unix()), now.Add(time.Minute)), RenewSoon},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := &fakeChain{installed: tc.installed, valid: map[string]bool{"on": true}}
			v := newDesk(t, f, nil).check(context.Background(), Holder{Identity: alice, Topic: 1})
			if v.Status != tc.want {
				t.Fatalf("got %v (%s), want %v", v.Status, v.Problem, tc.want)
			}
		})
	}
}

func TestWhenTheChainCannotBeReadNobodyLooksFine(t *testing.T) {
	f := &fakeChain{err: errors.New("connection refused"), installed: claimUntil(t, "on", now.Add(200*day))}
	v := newDesk(t, f, nil).check(context.Background(), Holder{Identity: alice, Topic: 1})
	if v.Status != Unknown || v.Problem == "" {
		t.Fatalf("got %v, problem %q; want Unknown with a reason", v.Status, v.Problem)
	}
}

func TestIssueSignsWithTheCurrentNonce(t *testing.T) {
	f := &fakeChain{nonce: 2, acceptAll: true}
	d := newDesk(t, f, nil)
	if err := d.Issue(context.Background(), alice, 1, "customer 118", 365); err != nil {
		t.Fatal(err)
	}
	holders := d.holders()
	if len(holders) != 1 || holders[0].Reference != "customer 118" || holders[0].Stamp == nil {
		t.Fatalf("stored %+v", holders)
	}
	stamp := holders[0].Stamp
	data, err := claim.DecodeData(stamp.Data)
	if err != nil {
		t.Fatal(err)
	}
	if data.ValidUntil != uint64(now.Add(365*day).Unix()) || len(data.Payload) != 0 {
		t.Fatalf("claim data %+v", data)
	}
	want, err := claim.Sign(d.cfg.Signer, claim.Subject{
		NetworkPassphrase: network.TestNetworkPassphrase, Issuer: issuerID, Identity: alice, Topic: 1,
	}, 2, stamp.Data)
	if err != nil {
		t.Fatal(err)
	}
	if string(want) != string(stamp.Signature) {
		t.Fatal("stamp is not signed for nonce 2")
	}
}

func TestIssueAgainIsARenewalOfTheSameHolder(t *testing.T) {
	d := newDesk(t, &fakeChain{acceptAll: true}, nil)
	for _, days := range []int{30, 365} {
		if err := d.Issue(context.Background(), alice, 1, "customer 118", days); err != nil {
			t.Fatal(err)
		}
	}
	if h := d.holders(); len(h) != 1 || len(h[0].History) != 2 {
		t.Fatalf("stored %+v", h)
	}
}

func TestIssueRefuses(t *testing.T) {
	cases := []struct {
		name     string
		chain    *fakeChain
		identity string
		days     int
	}{
		{"a cancelled holder", &fakeChain{cancelled: true, acceptAll: true}, alice, 365},
		{"a key the issuer contract does not accept", &fakeChain{}, alice, 365},
		{"when the chain cannot be read", &fakeChain{err: errors.New("timeout")}, alice, 365},
		{"a wallet address instead of an identity contract", &fakeChain{acceptAll: true}, keypair.MustRandom().Address(), 365},
		{"zero days", &fakeChain{acceptAll: true}, alice, 0},
		{"a hundred years", &fakeChain{acceptAll: true}, alice, 36501},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			d := newDesk(t, tc.chain, nil)
			if err := d.Issue(context.Background(), tc.identity, 1, "", tc.days); err == nil {
				t.Fatal("issued")
			}
			if len(d.holders()) != 0 {
				t.Fatal("something was stored")
			}
		})
	}
}

func TestHoldersSurviveARestart(t *testing.T) {
	d := newDesk(t, &fakeChain{acceptAll: true}, nil)
	if err := d.Issue(context.Background(), alice, 1, "customer 118", 365); err != nil {
		t.Fatal(err)
	}
	if err := d.Close(); err != nil {
		t.Fatal(err)
	}
	again, err := Open(d.cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer again.Close()
	if h := again.holders(); len(h) != 1 || h[0].Reference != "customer 118" {
		t.Fatalf("after restart: %+v", h)
	}
}

func TestWillNotOpenAnotherIssuersFile(t *testing.T) {
	d := newDesk(t, &fakeChain{acceptAll: true}, nil)
	if err := d.Issue(context.Background(), alice, 1, "", 365); err != nil {
		t.Fatal(err)
	}
	// Closed first, so a refusal below comes from the issuer check and not
	// from the lock.
	if err := d.Close(); err != nil {
		t.Fatal(err)
	}
	for name, change := range map[string]func(*Config){
		"other contract": func(c *Config) { c.Issuer = contractID(9) },
		"other network":  func(c *Config) { c.Passphrase = network.PublicNetworkPassphrase },
	} {
		cfg := d.cfg
		change(&cfg)
		_, err := Open(cfg)
		if err == nil || !strings.Contains(err.Error(), "belongs to issuer") {
			t.Fatalf("%s: want a refusal naming the other issuer, got %v", name, err)
		}
	}
	// A refused Open must not keep the lock.
	again, err := Open(d.cfg)
	if err != nil {
		t.Fatalf("the right issuer could not open the file after the refusals: %v", err)
	}
	again.Close()
}

// Two desks on one file each replace the other's writes, so the second one is
// refused, and it says why in words an issuer can act on.
func TestASecondDeskOnTheSameFileIsRefused(t *testing.T) {
	d := newDesk(t, &fakeChain{acceptAll: true}, nil)
	second, err := Open(d.cfg)
	if err == nil {
		second.Close()
		t.Fatal("a second desk opened the same holders file")
	}
	if !strings.Contains(err.Error(), "already in use by another Holderpass") {
		t.Fatalf("the refusal does not say what to do: %v", err)
	}

	// The first desk still works after the refusal.
	if err := d.Issue(context.Background(), alice, 1, "", 365); err != nil {
		t.Fatal(err)
	}
}

func TestTheFileOpensAgainOnceTheFirstDeskIsClosed(t *testing.T) {
	d := newDesk(t, &fakeChain{acceptAll: true}, nil)
	if err := d.Close(); err != nil {
		t.Fatal(err)
	}
	again, err := Open(d.cfg)
	if err != nil {
		t.Fatalf("still refused after Close: %v", err)
	}
	again.Close()
}

// The lock is per file: two issuers' desks in one folder run side by side.
func TestDesksOnDifferentFilesDoNotBlockEachOther(t *testing.T) {
	d := newDesk(t, &fakeChain{acceptAll: true}, nil)
	cfg := d.cfg
	cfg.Path = filepath.Join(filepath.Dir(d.cfg.Path), "other.json")
	other, err := Open(cfg)
	if err != nil {
		t.Fatalf("a desk on another file was refused: %v", err)
	}
	other.Close()
}

func TestCancel(t *testing.T) {
	f := &fakeChain{acceptAll: true}
	d := newDesk(t, f, keypair.MustRandom())
	if err := d.Issue(context.Background(), alice, 1, "", 365); err != nil {
		t.Fatal(err)
	}
	if err := d.Cancel(context.Background(), alice, 1); err != nil {
		t.Fatal(err)
	}
	h := d.holders()[0]
	last := h.History[len(h.History)-1]
	if f.cancels != 1 || last.What != "cancelled" || last.Tx != "deadbeef" {
		t.Fatalf("cancels=%d history=%+v", f.cancels, h.History)
	}
}

func TestCancelWithoutAKey(t *testing.T) {
	f := &fakeChain{acceptAll: true}
	d := newDesk(t, f, nil)
	if err := d.Cancel(context.Background(), alice, 1); !errors.Is(err, ErrNoCancellerKey) {
		t.Fatalf("got %v", err)
	}
}

func TestACancelThatFailedIsNotRecorded(t *testing.T) {
	f := &fakeChain{acceptAll: true, cancelErr: errors.New("failed on chain")}
	d := newDesk(t, f, keypair.MustRandom())
	if err := d.Issue(context.Background(), alice, 1, "", 365); err != nil {
		t.Fatal(err)
	}
	if err := d.Cancel(context.Background(), alice, 1); err == nil {
		t.Fatal("reported success")
	}
	for _, e := range d.holders()[0].History {
		if e.What == "cancelled" {
			t.Fatal("recorded a cancellation that did not happen")
		}
	}
}
