// Package web is the issuer's screen: a few server-rendered pages over a desk.
package web

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"embed"
	"errors"
	"fmt"
	"html/template"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/holderpass/holderpass/internal/desk"
)

// Desk is what the pages need. [desk.Desk] implements it.
type Desk interface {
	List(ctx context.Context) []desk.View
	Get(ctx context.Context, identity string, topic uint32) (desk.View, bool)
	Issue(ctx context.Context, identity string, topic uint32, reference, wallet string, days int) error
	SetWallet(identity string, topic uint32, wallet string) error
	Cancel(ctx context.Context, identity string, topic uint32) error
}

type Config struct {
	Desk      Desk
	Token     string // the password for the screen
	Issuer    string // the issuer contract
	Network   string // testnet or mainnet, as stellar-cli names them
	CanCancel bool
	Now       func() time.Time
	// InvestorPage is the address of the page where holders add their claim
	// with a browser wallet. Empty means only the command is shown.
	InvestorPage string
	// Registry is the token's identity registry. It is empty if no token is
	// set, and then the screen asks for no wallets and says nothing about
	// one.
	Registry string
	// BehindTLSProxy says the screen is reached through a proxy that does
	// TLS, so the session cookie is marked Secure even though requests
	// arrive here as plain HTTP. It is a setting, not read from request
	// headers, because anyone can send those.
	BehindTLSProxy bool
}

const (
	minTokenLen   = 16
	sessionCookie = "holderpass_session"
	sessionLength = 12 * time.Hour

	// At most loginTries wrong passwords in any loginWindow. The limit is for
	// the whole screen, not per address: behind a proxy every request comes
	// from the same address, and the screen has one password.
	loginTries  = 5
	loginWindow = time.Minute
	// RequestLimit is how long one request may spend asking the network. A
	// holder not checked by then is shown as not checked, and nothing is
	// signed. A cancellation runs on past it: see cancel.
	RequestLimit = 2 * time.Minute
)

//go:embed pages
var pages embed.FS

type server struct {
	cfg       Config
	templates map[string]*template.Template

	mu       sync.Mutex
	sessions map[string]time.Time // session id -> when it ends
	tries    []time.Time          // login attempts not known to be right, oldest first
}

func New(cfg Config) (http.Handler, error) {
	if len(cfg.Token) < minTokenLen {
		return nil, fmt.Errorf("the admin password must be at least %d characters", minTokenLen)
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	s := &server{cfg: cfg, templates: map[string]*template.Template{}, sessions: map[string]time.Time{}}
	for _, name := range []string{"login", "home", "holder", "cancel", "problem"} {
		t, err := template.ParseFS(pages, "pages/layout.html", "pages/"+name+".html")
		if err != nil {
			return nil, err
		}
		s.templates[name] = t
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /style.css", func(w http.ResponseWriter, r *http.Request) {
		http.ServeFileFS(w, r, pages, "pages/style.css")
	})
	mux.HandleFunc("GET /login", func(w http.ResponseWriter, r *http.Request) {
		s.render(w, http.StatusOK, "login", page{})
	})
	mux.HandleFunc("POST /login", s.login)
	mux.HandleFunc("POST /logout", s.logout)
	mux.Handle("GET /{$}", s.private(s.home))
	mux.Handle("POST /holders", s.private(s.approve))
	mux.Handle("GET /holders/{identity}/{topic}", s.private(s.holder))
	mux.Handle("POST /holders/{identity}/{topic}/wallet", s.private(s.setWallet))
	mux.Handle("GET /holders/{identity}/{topic}/cancel", s.private(s.confirmCancel))
	mux.Handle("POST /holders/{identity}/{topic}/cancel", s.private(s.cancel))

	guarded := http.NewCrossOriginProtection().Handler(mux)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", "default-src 'none'; style-src 'self'; form-action 'self'; frame-ancestors 'none'; base-uri 'none'")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "same-origin")
		h.Set("Cache-Control", "no-store")
		r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
		ctx, done := context.WithTimeout(r.Context(), RequestLimit)
		defer done()
		guarded.ServeHTTP(w, r.WithContext(ctx))
	}), nil
}

// ---- sessions ----

func (s *server) login(w http.ResponseWriter, r *http.Request) {
	now := s.cfg.Now()
	try, ok := s.startTry(now)
	if !ok {
		// Refused without looking at the password, so a guess made now
		// teaches nothing.
		s.render(w, http.StatusTooManyRequests, "login", page{Error: "Too many wrong passwords. Wait a minute and try again."})
		return
	}
	given, want := sha256.Sum256([]byte(r.PostFormValue("token"))), sha256.Sum256([]byte(s.cfg.Token))
	if subtle.ConstantTimeCompare(given[:], want[:]) != 1 {
		time.Sleep(300 * time.Millisecond)
		s.render(w, http.StatusUnauthorized, "login", page{Error: "That password is not right."})
		return
	}
	id := rand.Text()
	s.mu.Lock()
	s.forgetTry(try)
	for old, ends := range s.sessions {
		if !now.Before(ends) {
			delete(s.sessions, old)
		}
	}
	s.sessions[id] = now.Add(sessionLength)
	s.mu.Unlock()
	http.SetCookie(w, &http.Cookie{
		Name: sessionCookie, Value: id, Path: "/", MaxAge: int(sessionLength.Seconds()),
		HttpOnly: true, SameSite: http.SameSiteStrictMode, Secure: r.TLS != nil || s.cfg.BehindTLSProxy,
	})
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

// startTry counts a login attempt before its password is checked, so attempts
// sent all at once cannot get past the limit together. ok is false if the
// limit is reached. The attempt is forgotten again if the password is right.
func (s *server) startTry(now time.Time) (try time.Time, ok bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	kept := s.tries[:0]
	for _, t := range s.tries {
		if now.Sub(t) < loginWindow {
			kept = append(kept, t)
		}
	}
	s.tries = kept
	if len(s.tries) >= loginTries {
		return time.Time{}, false
	}
	s.tries = append(s.tries, now)
	return now, true
}

// forgetTry removes one attempt that turned out to be right. s.mu is held.
func (s *server) forgetTry(try time.Time) {
	for i, t := range s.tries {
		if t.Equal(try) {
			s.tries = append(s.tries[:i], s.tries[i+1:]...)
			return
		}
	}
}

func (s *server) logout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(sessionCookie); err == nil {
		s.mu.Lock()
		delete(s.sessions, c.Value)
		s.mu.Unlock()
	}
	http.SetCookie(w, &http.Cookie{Name: sessionCookie, Path: "/", MaxAge: -1})
	http.Redirect(w, r, "/login", http.StatusSeeOther)
}

func (s *server) private(next http.HandlerFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if c, err := r.Cookie(sessionCookie); err == nil {
			s.mu.Lock()
			ends, ok := s.sessions[c.Value]
			s.mu.Unlock()
			if ok && s.cfg.Now().Before(ends) {
				next(w, r)
				return
			}
		}
		http.Redirect(w, r, "/login", http.StatusSeeOther)
	})
}

// ---- pages ----

func (s *server) home(w http.ResponseWriter, r *http.Request) {
	s.renderHome(w, r, http.StatusOK, "", blankApproval)
}

func (s *server) renderHome(w http.ResponseWriter, r *http.Request, code int, problem string, form approval) {
	p := page{SignedIn: true, Error: problem, Network: s.cfg.Network, CheckToken: s.cfg.Registry != "", Form: form}
	for _, v := range s.cfg.Desk.List(r.Context()) {
		row := s.row(v)
		if v.TokenNeedsLook() { // whatever their claim says
			p.Attention = append(p.Attention, row)
			continue
		}
		switch v.Status {
		case desk.Active:
			p.Fine = append(p.Fine, row)
		case desk.Cancelled:
			p.Cancelled = append(p.Cancelled, row)
		case desk.NotChecked:
			p.Unchecked = append(p.Unchecked, row)
		default:
			p.Attention = append(p.Attention, row)
		}
	}
	s.render(w, code, "home", p)
}

// approval is what the form to approve a holder holds, kept as typed so that a
// failure can give it back to be corrected or sent again.
type approval struct{ Identity, Reference, Wallet, Topic, Days string }

var blankApproval = approval{Topic: "1", Days: "365"}

func (s *server) approve(w http.ResponseWriter, r *http.Request) {
	field := func(name string) string { return strings.TrimSpace(r.PostFormValue(name)) }
	form := approval{field("identity"), field("reference"), field("wallet"), field("topic"), field("days")}
	// The renewal form on a holder's own page says so, and a failure goes back there.
	refuse := func(problem string) {
		if field("from") == "holder" {
			if topic, err := strconv.ParseUint(form.Topic, 10, 32); err == nil {
				if v, ok := s.cfg.Desk.Get(r.Context(), form.Identity, uint32(topic)); ok {
					s.renderHolder(w, http.StatusUnprocessableEntity, v, problem)
					return
				}
			}
		}
		s.renderHome(w, r, http.StatusUnprocessableEntity, problem, form)
	}
	topic, err := strconv.ParseUint(form.Topic, 10, 32)
	if err != nil {
		refuse("Topic must be a whole number. KYC is usually 1.")
		return
	}
	days, err := strconv.Atoi(form.Days)
	if err != nil {
		refuse("Valid for must be a whole number of days.")
		return
	}
	identity := form.Identity
	if err := s.cfg.Desk.Issue(r.Context(), identity, uint32(topic), form.Reference, form.Wallet, days); err != nil {
		refuse("Nothing was signed: " + err.Error())
		return
	}
	// Issue only succeeds for a valid contract address, so this path is safe.
	http.Redirect(w, r, holderURL(identity, uint32(topic)), http.StatusSeeOther)
}

func (s *server) holder(w http.ResponseWriter, r *http.Request) {
	v, ok := s.find(w, r)
	if !ok {
		return
	}
	s.renderHolder(w, http.StatusOK, v, "")
}

func (s *server) setWallet(w http.ResponseWriter, r *http.Request) {
	v, ok := s.find(w, r)
	if !ok {
		return
	}
	wallet := strings.TrimSpace(r.PostFormValue("wallet"))
	if err := s.cfg.Desk.SetWallet(v.Identity, v.Topic, wallet); err != nil {
		s.renderHolder(w, http.StatusUnprocessableEntity, v, "The wallet was not saved: "+err.Error())
		return
	}
	http.Redirect(w, r, holderURL(v.Identity, v.Topic), http.StatusSeeOther)
}

func (s *server) renderHolder(w http.ResponseWriter, code int, v desk.View, problem string) {
	row := s.row(v)
	p := page{SignedIn: true, Network: s.cfg.Network, Holder: &row, Error: problem,
		CheckToken: s.cfg.Registry != "", Fixes: s.fixes(v),
		CanCancel: s.cfg.CanCancel && v.Status != desk.Cancelled}
	if v.Stamp != nil && (v.Status == desk.WaitingForHolder || v.Status == desk.RenewalWaiting) {
		p.Link = s.investorLink(v)
		p.Command = fmt.Sprintf(`stellar contract invoke \
  --network %s \
  --source YOUR_KEY \
  --id %s \
  -- add_claim \
  --topic %d \
  --scheme 101 \
  --issuer %s \
  --signature %x \
  --data %x \
  --uri https://github.com/Holderpass/holderpass`,
			s.cfg.Network, v.Identity, v.Topic, s.cfg.Issuer, v.Stamp.Signature, v.Stamp.Data)
	}
	s.render(w, code, "holder", p)
}

// investorLink carries the signed claim to the investor page. It goes in the
// fragment, which browsers do not send to the server hosting the page.
func (s *server) investorLink(v desk.View) string {
	if s.cfg.InvestorPage == "" {
		return ""
	}
	q := url.Values{
		"v":         {"1"},
		"network":   {s.cfg.Network},
		"identity":  {v.Identity},
		"topic":     {strconv.FormatUint(uint64(v.Topic), 10)},
		"issuer":    {s.cfg.Issuer},
		"signature": {fmt.Sprintf("%x", v.Stamp.Signature)},
		"data":      {fmt.Sprintf("%x", v.Stamp.Data)},
	}
	return s.cfg.InvestorPage + "#" + q.Encode()
}

func (s *server) confirmCancel(w http.ResponseWriter, r *http.Request) {
	v, ok := s.find(w, r)
	if !ok {
		return
	}
	row := s.row(v)
	s.render(w, http.StatusOK, "cancel", page{SignedIn: true, Network: s.cfg.Network, Holder: &row})
}

func (s *server) cancel(w http.ResponseWriter, r *http.Request) {
	v, ok := s.find(w, r)
	if !ok {
		return
	}
	// Once started, a cancellation should finish even if the browser goes away.
	err := s.cfg.Desk.Cancel(context.WithoutCancel(r.Context()), v.Identity, v.Topic)
	if err != nil {
		row := s.row(v)
		s.render(w, http.StatusBadGateway, "problem", page{SignedIn: true, Network: s.cfg.Network, Holder: &row, Error: err.Error()})
		return
	}
	http.Redirect(w, r, holderURL(v.Identity, v.Topic), http.StatusSeeOther)
}

func (s *server) find(w http.ResponseWriter, r *http.Request) (desk.View, bool) {
	topic, err := strconv.ParseUint(r.PathValue("topic"), 10, 32)
	if err == nil {
		if v, ok := s.cfg.Desk.Get(r.Context(), r.PathValue("identity"), uint32(topic)); ok {
			return v, true
		}
	}
	http.Error(w, "No such holder.", http.StatusNotFound)
	return desk.View{}, false
}

// ---- rendering ----

type page struct {
	SignedIn             bool
	Network              string
	Error                string
	Attention, Unchecked []row
	Fine, Cancelled      []row
	Holder               *row
	Form                 approval
	Command, Link        string
	CanCancel            bool
	CheckToken           bool // a token is set
	Fixes                []fix
}

type row struct {
	URL, Name, Identity string
	Topic               uint32
	Label, Kind, Detail string
	Wallet              string
	Token               tokenAnswer // empty if no token is set or it was not asked
	History             []string
}

func holderURL(identity string, topic uint32) string {
	return fmt.Sprintf("/holders/%s/%d", identity, topic)
}

func (s *server) row(v desk.View) row {
	r := row{URL: holderURL(v.Identity, v.Topic), Name: v.Reference, Identity: v.Identity, Topic: v.Topic,
		Wallet: v.Wallet, Token: describeToken(v)}
	if r.Name == "" {
		r.Name = short(v.Identity)
	}
	until := ""
	if !v.ValidUntil.IsZero() {
		days := int(v.ValidUntil.Sub(s.cfg.Now()).Hours() / 24)
		until = fmt.Sprintf("%s (%d days)", v.ValidUntil.Format("2 Jan 2006"), days)
		if days == 1 {
			until = fmt.Sprintf("%s (1 day)", v.ValidUntil.Format("2 Jan 2006"))
		} else if days < 1 {
			until = fmt.Sprintf("%s (less than a day)", v.ValidUntil.Format("2 Jan 2006"))
		}
	}
	switch v.Status {
	case desk.LockedOut:
		r.Label, r.Kind, r.Detail = "Locked out", "bad", "They have no valid claim and cannot use the token. Sign a new one."
	case desk.WaitingForHolder:
		r.Label, r.Kind, r.Detail = "Waiting for them", "wait", "The claim is signed but they have not added it. They cannot use the token until they do."
	case desk.RenewalWaiting:
		r.Label, r.Kind, r.Detail = "Chase renewal", "wait", "Their claim runs out on "+until+". The renewal is signed, but they have not added it."
	case desk.RenewSoon:
		r.Label, r.Kind, r.Detail = "Renew", "wait", "Their claim runs out on "+until+". Sign a renewal and send it to them."
	case desk.Active:
		r.Label, r.Kind, r.Detail = "Claim valid", "ok", "Valid until "+until+"."
	case desk.Cancelled:
		r.Label, r.Kind, r.Detail = "Cancelled", "off", "None of their claims from you are accepted. Only the issuer contract's owner can restore them."
	case desk.NotChecked:
		r.Label, r.Kind, r.Detail = "Not checked yet", "wait", v.Problem
	default:
		r.Label, r.Kind, r.Detail = "Could not check", "bad", v.Problem
	}
	for i := len(v.History) - 1; i >= 0; i-- {
		e := v.History[i]
		line := e.At.Format("2 Jan 2006, 15:04 UTC") + ": " + e.What
		if e.Tx != "" {
			line += " (transaction " + e.Tx + ")"
		}
		r.History = append(r.History, line)
	}
	return r
}

func short(address string) string {
	if len(address) < 12 {
		return address
	}
	return address[:6] + "…" + address[len(address)-4:]
}

func (s *server) render(w http.ResponseWriter, code int, name string, p page) {
	var buf bytes.Buffer
	if err := s.templates[name].ExecuteTemplate(&buf, "layout.html", p); err != nil {
		http.Error(w, errors.Join(errors.New("rendering the page failed"), err).Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(code)
	buf.WriteTo(w)
}
