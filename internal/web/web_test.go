package web

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"html"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/holderpass/holderpass/internal/desk"
)

const (
	token  = "correct horse battery staple"
	alice  = "CAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAD2KM"
	issuer = "CAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAPR2"
)

var now = time.Date(2026, 12, 17, 9, 0, 0, 0, time.UTC)

type fakeDesk struct {
	views     []desk.View
	issued    []string
	issueErr  error
	cancelled []string
	wallets   []string
	walletErr error
	// how long each request's context had left: none if it had no deadline
	listLeft, cancelLeft []time.Duration
}

func left(ctx context.Context) time.Duration {
	if end, ok := ctx.Deadline(); ok {
		return time.Until(end)
	}
	return 0
}

func (f *fakeDesk) SetWallet(identity string, topic uint32, wallet string) error {
	if f.walletErr != nil {
		return f.walletErr
	}
	f.wallets = append(f.wallets, wallet)
	return nil
}

func (f *fakeDesk) List(ctx context.Context) []desk.View {
	f.listLeft = append(f.listLeft, left(ctx))
	return f.views
}
func (f *fakeDesk) Get(_ context.Context, identity string, topic uint32) (desk.View, bool) {
	for _, v := range f.views {
		if v.Identity == identity && v.Topic == topic {
			return v, true
		}
	}
	return desk.View{}, false
}
func (f *fakeDesk) Issue(_ context.Context, identity string, topic uint32, reference, wallet string, days int) error {
	if f.issueErr != nil {
		return f.issueErr
	}
	f.issued = append(f.issued, strings.Join([]string{identity, reference}, "|"))
	if wallet != "" {
		f.wallets = append(f.wallets, wallet)
	}
	return nil
}
func (f *fakeDesk) Cancel(ctx context.Context, identity string, topic uint32) error {
	f.cancelLeft = append(f.cancelLeft, left(ctx))
	f.cancelled = append(f.cancelled, identity)
	return nil
}

func view(status desk.Status, reference string) desk.View {
	return desk.View{Status: status, Holder: desk.Holder{Identity: alice, Topic: 1, Reference: reference}}
}

// browser is a minimal client that keeps the session cookie.
type browser struct {
	t       *testing.T
	handler http.Handler
	cookies []*http.Cookie
}

func newBrowser(t *testing.T, f *fakeDesk, canCancel bool) *browser {
	h, err := New(Config{
		Desk: f, Token: token, Issuer: issuer, Network: "testnet", CanCancel: canCancel,
		Now: func() time.Time { return now },
	})
	if err != nil {
		t.Fatal(err)
	}
	return &browser{t: t, handler: h}
}

func (b *browser) do(method, path string, form url.Values, headers ...string) *httptest.ResponseRecorder {
	b.t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(form.Encode()))
	if method == "POST" {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	for i := 0; i < len(headers); i += 2 {
		req.Header.Set(headers[i], headers[i+1])
	}
	for _, c := range b.cookies {
		req.AddCookie(c)
	}
	rec := httptest.NewRecorder()
	b.handler.ServeHTTP(rec, req)
	if set := rec.Result().Cookies(); len(set) > 0 {
		b.cookies = set
	}
	return rec
}

func signedIn(t *testing.T, f *fakeDesk, canCancel bool) *browser {
	b := newBrowser(t, f, canCancel)
	if rec := b.do("POST", "/login", url.Values{"token": {token}}); rec.Code != http.StatusSeeOther {
		t.Fatalf("signing in: status %d", rec.Code)
	}
	return b
}

var holderPath = "/holders/" + alice + "/1"

func TestNothingWorksWithoutSigningIn(t *testing.T) {
	f := &fakeDesk{views: []desk.View{view(desk.Active, "customer 118")}}
	b := newBrowser(t, f, true)
	for _, req := range []struct{ method, path string }{
		{"GET", "/"}, {"GET", holderPath}, {"GET", holderPath + "/cancel"},
		{"POST", "/holders"}, {"POST", holderPath + "/cancel"},
	} {
		rec := b.do(req.method, req.path, url.Values{"identity": {alice}, "topic": {"1"}, "days": {"365"}})
		if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/login" {
			t.Errorf("%s %s: status %d, want a redirect to /login", req.method, req.path, rec.Code)
		}
		if strings.Contains(rec.Body.String(), "customer 118") {
			t.Errorf("%s %s leaked holder data", req.method, req.path)
		}
	}
	if len(f.issued)+len(f.cancelled) != 0 {
		t.Fatal("something was done without signing in")
	}
}

func TestWrongPassword(t *testing.T) {
	b := newBrowser(t, &fakeDesk{}, true)
	rec := b.do("POST", "/login", url.Values{"token": {"guess"}})
	if rec.Code != http.StatusUnauthorized || len(b.cookies) != 0 {
		t.Fatalf("status %d, cookies %v", rec.Code, b.cookies)
	}
}

// After five wrong passwords in a minute, every login is refused until the
// minute has passed, even with the right password: answering it would tell a
// guesser which guess was right.
func TestTooManyWrongPasswordsWaitAMinute(t *testing.T) {
	clock := now
	h, err := New(Config{Desk: &fakeDesk{}, Token: token, Issuer: issuer, Network: "testnet",
		Now: func() time.Time { return clock }})
	if err != nil {
		t.Fatal(err)
	}
	b := &browser{t: t, handler: h}
	for i := range 5 {
		if rec := b.do("POST", "/login", url.Values{"token": {"guess"}}); rec.Code != http.StatusUnauthorized {
			t.Fatalf("wrong password %d: status %d, want 401", i+1, rec.Code)
		}
		clock = clock.Add(10 * time.Second)
	}
	rec := b.do("POST", "/login", url.Values{"token": {token}})
	if rec.Code != http.StatusTooManyRequests || len(b.cookies) != 0 {
		t.Fatalf("the right password after five wrong ones: status %d, cookies %v; want 429 and no session", rec.Code, b.cookies)
	}
	if !strings.Contains(rec.Body.String(), "Wait a minute") {
		t.Fatal("the refusal does not say what to do")
	}

	// The first wrong password was 50 seconds ago; 11 seconds later it is
	// out of the window, so one more try is allowed.
	clock = clock.Add(11 * time.Second)
	if rec := b.do("POST", "/login", url.Values{"token": {token}}); rec.Code != http.StatusSeeOther {
		t.Fatalf("after the minute: status %d, want to be signed in", rec.Code)
	}
}

// Wrong passwords sent all at once are counted before they are checked, so a
// burst gets no more guesses than the limit.
func TestABurstOfGuessesIsLimitedToo(t *testing.T) {
	h := newBrowser(t, &fakeDesk{}, true).handler
	codes := make(chan int, 20)
	var wg sync.WaitGroup
	for range 20 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			req := httptest.NewRequest("POST", "/login", strings.NewReader("token=guess"))
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			codes <- rec.Code
		}()
	}
	wg.Wait()
	close(codes)
	checked := 0
	for c := range codes {
		if c == http.StatusUnauthorized {
			checked++
		} else if c != http.StatusTooManyRequests {
			t.Fatalf("unexpected status %d", c)
		}
	}
	if checked != 5 {
		t.Fatalf("%d of 20 guesses were checked, want 5", checked)
	}
}

// Signing in successfully does not use up the allowance.
func TestRightPasswordsDoNotCount(t *testing.T) {
	b := newBrowser(t, &fakeDesk{}, true)
	for i := range 10 {
		if rec := b.do("POST", "/login", url.Values{"token": {token}}); rec.Code != http.StatusSeeOther {
			t.Fatalf("sign-in %d: status %d", i+1, rec.Code)
		}
	}
}

func TestSessionCookieIsLockedDown(t *testing.T) {
	b := signedIn(t, &fakeDesk{}, true)
	c := b.cookies[0]
	if !c.HttpOnly || c.SameSite != http.SameSiteStrictMode || strings.Contains(c.Value, token) {
		t.Fatalf("cookie %+v", c)
	}
}

// Behind a proxy that does TLS the service itself sees plain HTTP, so it is
// told, and marks the cookie Secure so a browser never sends it unencrypted.
func TestCookieIsSecureBehindATLSProxy(t *testing.T) {
	for _, behind := range []bool{false, true} {
		h, err := New(Config{Desk: &fakeDesk{}, Token: token, Issuer: issuer, Network: "testnet",
			Now: func() time.Time { return now }, BehindTLSProxy: behind})
		if err != nil {
			t.Fatal(err)
		}
		b := &browser{t: t, handler: h}
		if rec := b.do("POST", "/login", url.Values{"token": {token}}); rec.Code != http.StatusSeeOther {
			t.Fatalf("signing in: status %d", rec.Code)
		}
		if got := b.cookies[0].Secure; got != behind {
			t.Fatalf("behind a TLS proxy %v: Secure is %v", behind, got)
		}
	}
}

func TestSigningOutEndsTheSession(t *testing.T) {
	b := signedIn(t, &fakeDesk{}, true)
	old := b.cookies
	b.do("POST", "/logout", nil)
	b.cookies = old
	if rec := b.do("GET", "/", nil); rec.Code != http.StatusSeeOther {
		t.Fatalf("the old cookie still works: status %d", rec.Code)
	}
}

func TestShortPasswordIsRefused(t *testing.T) {
	if _, err := New(Config{Desk: &fakeDesk{}, Token: "hunter2"}); err == nil {
		t.Fatal("started with a 7 character password")
	}
}

func TestAnotherSiteCannotCancel(t *testing.T) {
	f := &fakeDesk{views: []desk.View{view(desk.Active, "")}}
	b := signedIn(t, f, true)
	rec := b.do("POST", holderPath+"/cancel", nil, "Sec-Fetch-Site", "cross-site", "Origin", "https://evil.example")
	if rec.Code != http.StatusForbidden || len(f.cancelled) != 0 {
		t.Fatalf("status %d, cancelled %v", rec.Code, f.cancelled)
	}
}

func TestLookingAtTheCancelPageDoesNotCancel(t *testing.T) {
	f := &fakeDesk{views: []desk.View{view(desk.Active, "")}}
	b := signedIn(t, f, true)
	if rec := b.do("GET", holderPath+"/cancel", nil); rec.Code != http.StatusOK || len(f.cancelled) != 0 {
		t.Fatalf("status %d, cancelled %v", rec.Code, f.cancelled)
	}
	if rec := b.do("POST", holderPath+"/cancel", nil); rec.Code != http.StatusSeeOther || len(f.cancelled) != 1 {
		t.Fatalf("status %d, cancelled %v", rec.Code, f.cancelled)
	}
}

func TestNoCancelButtonWithoutACancellerKey(t *testing.T) {
	f := &fakeDesk{views: []desk.View{view(desk.Active, "")}}
	with := signedIn(t, f, true).do("GET", holderPath, nil).Body.String()
	without := signedIn(t, f, false).do("GET", holderPath, nil).Body.String()
	link := `href="` + holderPath + `/cancel"`
	if !strings.Contains(with, link) || strings.Contains(without, link) {
		t.Fatal("the cancel link should show only when a canceller key is configured")
	}
}

func TestApprove(t *testing.T) {
	f := &fakeDesk{}
	b := signedIn(t, f, true)
	rec := b.do("POST", "/holders", url.Values{"identity": {" " + alice + " "}, "topic": {"1"}, "days": {"365"}, "reference": {"customer 118"}})
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != holderPath {
		t.Fatalf("status %d, location %q", rec.Code, rec.Header().Get("Location"))
	}
	if len(f.issued) != 1 || f.issued[0] != alice+"|customer 118" {
		t.Fatalf("issued %v", f.issued)
	}
}

func TestApproveShowsWhatWentWrong(t *testing.T) {
	f := &fakeDesk{issueErr: errors.New("this holder is cancelled")}
	b := signedIn(t, f, true)
	rec := b.do("POST", "/holders", url.Values{"identity": {alice}, "topic": {"1"}, "days": {"365"}})
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "this holder is cancelled") {
		t.Fatalf("status %d\n%s", rec.Code, rec.Body)
	}
}

func TestAFailedApprovalKeepsWhatWasTyped(t *testing.T) {
	f := &fakeDesk{issueErr: errors.New("could not check whether this holder is cancelled")}
	b := signedIn(t, f, true)
	rec := b.do("POST", "/holders", url.Values{"identity": {alice}, "topic": {"2"}, "days": {"90"}, "reference": {`customer "118"`}})
	has(t, rec.Body.String(), `value="`+alice+`"`, `value="customer &#34;118&#34;"`, `value="2"`, `value="90"`)

	// A number that would not parse is given back too, to be corrected.
	rec = b.do("POST", "/holders", url.Values{"identity": {alice}, "topic": {"1"}, "days": {"a year"}})
	has(t, rec.Body.String(), `value="`+alice+`"`, `value="a year"`)

	// A fresh page starts with the usual topic and length, and nothing else filled in.
	body := page200(t, b, "/")
	has(t, body, `name="topic" type="number" min="0" value="1"`, `name="days" type="number" min="1" max="36500" value="365"`)
	hasNot(t, body, alice)
}

func TestAFailedRenewalStaysOnTheHolder(t *testing.T) {
	f := &fakeDesk{views: []desk.View{view(desk.Active, "customer 118")}, issueErr: errors.New("the network did not answer")}
	b := signedIn(t, f, true)
	body := page200(t, b, holderPath)
	has(t, body, `name="from" value="holder"`)

	rec := b.do("POST", "/holders", url.Values{"identity": {alice}, "topic": {"1"}, "days": {"90"}, "from": {"holder"}})
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status %d", rec.Code)
	}
	has(t, rec.Body.String(), "Nothing was signed: the network did not answer", "customer 118", "Renew early")
	hasNot(t, rec.Body.String(), "Approve a holder")
}

func TestListSaysWhoNeedsWhat(t *testing.T) {
	soon := view(desk.RenewSoon, "customer 7")
	soon.ValidUntil = now.Add(10 * 24 * time.Hour)
	unknown := view(desk.Unknown, "customer 9")
	unknown.Problem = "asking the RPC server: connection refused"
	f := &fakeDesk{views: []desk.View{unknown, view(desk.LockedOut, "customer 3"), soon, view(desk.Cancelled, "customer 5")}}
	body := signedIn(t, f, true).do("GET", "/", nil).Body.String()
	for _, want := range []string{"3 need you", "customer 3", "Locked out", "customer 7", "27 Dec 2026", "10 days", "customer 9", "connection refused", "customer 5", "Cancelled"} {
		if !strings.Contains(body, want) {
			t.Errorf("home page does not say %q", want)
		}
	}
}

// The list may show a status checked up to a minute ago, and says so.
func TestTheListSaysHowOldItIs(t *testing.T) {
	b := signedIn(t, &fakeDesk{views: []desk.View{view(desk.Active, "customer 118")}}, true)
	if body := b.do("GET", "/", nil).Body.String(); !strings.Contains(body, "up to a minute old") {
		t.Fatal("the list does not say its statuses can be a minute old")
	}
}

func TestReferenceIsEscaped(t *testing.T) {
	f := &fakeDesk{views: []desk.View{view(desk.Active, `<script>alert(1)</script>`)}}
	body := signedIn(t, f, true).do("GET", "/", nil).Body.String()
	if strings.Contains(body, "<script>alert") {
		t.Fatal("reference was rendered as HTML")
	}
}

func TestWaitingHolderPageHasTheCommandToSendThem(t *testing.T) {
	v := view(desk.WaitingForHolder, "")
	v.Stamp = &desk.Stamp{Signature: []byte{0xaa, 0xbb}, Data: []byte{0xcc, 0xdd}}
	body := signedIn(t, &fakeDesk{views: []desk.View{v}}, true).do("GET", holderPath, nil).Body.String()
	for _, want := range []string{"add_claim", "--id " + alice, "--issuer " + issuer, "--signature aabb", "--data ccdd", "--network testnet", "--topic 1"} {
		if !strings.Contains(body, want) {
			t.Errorf("holder page does not contain %q", want)
		}
	}
}

// The investor page reads links in JavaScript. Both sides are tested against
// the same file, so neither can change the format alone.
func TestWaitingHolderPageHasTheLinkToSendThem(t *testing.T) {
	raw, err := os.ReadFile("../../investor/testdata/link.json")
	if err != nil {
		t.Fatal(err)
	}
	var want struct{ Page, Network, Identity, Issuer, Signature, Data, Link string }
	if err := json.Unmarshal(raw, &want); err != nil {
		t.Fatal(err)
	}
	v := view(desk.WaitingForHolder, "customer 118")
	v.Identity = want.Identity
	path := "/holders/" + want.Identity + "/1"
	v.Stamp = &desk.Stamp{}
	if v.Stamp.Signature, err = hex.DecodeString(want.Signature); err != nil {
		t.Fatal(err)
	}
	if v.Stamp.Data, err = hex.DecodeString(want.Data); err != nil {
		t.Fatal(err)
	}
	f := &fakeDesk{views: []desk.View{v}}

	h, err := New(Config{Desk: f, Token: token, Issuer: want.Issuer, Network: want.Network, InvestorPage: want.Page})
	if err != nil {
		t.Fatal(err)
	}
	b := &browser{t: t, handler: h}
	b.do("POST", "/login", url.Values{"token": {token}})
	body := html.UnescapeString(b.do("GET", path, nil).Body.String())
	if !strings.Contains(body, want.Link) {
		t.Fatalf("holder page does not contain the link\n%s\n\n%s", want.Link, body)
	}
	if strings.Contains(want.Link, "customer") {
		t.Fatal("the issuer's reference must not travel in the link")
	}

	without := signedIn(t, f, true).do("GET", path, nil).Body.String()
	if strings.Contains(without, "github.io") {
		t.Fatal("a link was shown with no investor page configured")
	}
}

// A valid claim is all that is checked, so the screen must not call the holder
// active: the token also has its own checks.
func TestAValidClaimIsNotCalledActive(t *testing.T) {
	b := signedIn(t, &fakeDesk{views: []desk.View{view(desk.Active, "customer 118")}}, true)
	for _, path := range []string{"/", holderPath} {
		body := b.do("GET", path, nil).Body.String()
		if !strings.Contains(body, "Claim valid") || strings.Contains(body, ">Active<") {
			t.Errorf("%s does not say the claim is valid, or still says Active", path)
		}
		if !strings.Contains(body, "Holderpass does not check those") {
			t.Errorf("%s does not say what is not checked", path)
		}
	}
}

// Holders a load did not get to are listed apart. They are not problems to act
// on, and the page must not say nobody needs the issuer while they are unknown.
func TestUncheckedHoldersAreListedApart(t *testing.T) {
	unchecked := view(desk.Unknown, "customer 7")
	unchecked.Problem = "Not checked yet"
	unchecked.Status = desk.NotChecked
	body := signedIn(t, &fakeDesk{views: []desk.View{view(desk.Active, "customer 118"), unchecked}}, true).do("GET", "/", nil).Body.String()
	for _, want := range []string{"1 not checked yet", "Nobody checked so far needs you"} {
		if !strings.Contains(body, want) {
			t.Errorf("the list does not say %q", want)
		}
	}
	for _, unwanted := range []string{"need you</h1>", "Nobody needs you today", "Could not check"} {
		if strings.Contains(body, unwanted) {
			t.Errorf("the list says %q", unwanted)
		}
	}
}

func TestActiveHolderPageHasNoCommand(t *testing.T) {
	v := view(desk.Active, "")
	v.Stamp = &desk.Stamp{Signature: []byte{0xaa}, Data: []byte{0xcc}}
	body := signedIn(t, &fakeDesk{views: []desk.View{v}}, true).do("GET", holderPath, nil).Body.String()
	if strings.Contains(body, "add_claim") {
		t.Fatal("an active holder has nothing to add")
	}
}

func TestUnknownHolder(t *testing.T) {
	if rec := signedIn(t, &fakeDesk{}, true).do("GET", holderPath, nil); rec.Code != http.StatusNotFound {
		t.Fatalf("status %d", rec.Code)
	}
}

// A page that asks the network stops asking after RequestLimit. A cancellation, once started, is not stopped.
func TestHowLongARequestMayAskTheNetwork(t *testing.T) {
	f := &fakeDesk{views: []desk.View{view(desk.Active, "Alice")}}
	b := newBrowser(t, f, true)
	b.do("POST", "/login", url.Values{"token": {token}})
	b.do("GET", "/", nil)
	b.do("POST", "/holders/"+alice+"/1/cancel", nil)

	if len(f.listLeft) != 1 || f.listLeft[0] <= 0 || f.listLeft[0] > RequestLimit {
		t.Fatalf("the list of holders had %v left, want at most %v", f.listLeft, RequestLimit)
	}
	if len(f.cancelLeft) != 1 || f.cancelLeft[0] != 0 {
		t.Fatalf("the cancellation had a deadline: %v", f.cancelLeft)
	}
}
