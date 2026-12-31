package web

import (
	"html"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/holderpass/holderpass/internal/chain"
	"github.com/holderpass/holderpass/internal/desk"
)

const (
	registry = "CAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAREGIST"
	topics   = "CAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAATOPICS"
	wallet   = "GARCEIRCEIRCEIRCEIRCEIRCEIRCEIRCEIRCEIRCEIRCEIRCEIRCFRVX"
)

func withToken(t *testing.T, f *fakeDesk) *browser {
	t.Helper()
	h, err := New(Config{Desk: f, Token: token, Issuer: issuer, Network: "testnet", Registry: registry,
		Now: func() time.Time { return now }})
	if err != nil {
		t.Fatal(err)
	}
	b := &browser{t: t, handler: h}
	b.do("POST", "/login", url.Values{"token": {token}})
	return b
}

func answered(status desk.Status, standing chain.Standing) desk.View {
	v := view(status, "customer 118")
	v.Wallet = wallet
	v.Token = &desk.TokenView{Standing: standing}
	return v
}

func page200(t *testing.T, b *browser, path string) string {
	t.Helper()
	rec := b.do("GET", path, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("%s: status %d", path, rec.Code)
	}
	return html.UnescapeString(rec.Body.String())
}

func has(t *testing.T, body string, wants ...string) {
	t.Helper()
	for _, want := range wants {
		if !strings.Contains(body, want) {
			t.Errorf("the page does not say %q", want)
		}
	}
}

func hasNot(t *testing.T, body string, unwanted ...string) {
	t.Helper()
	for _, s := range unwanted {
		if strings.Contains(body, s) {
			t.Errorf("the page says %q", s)
		}
	}
}

func TestAHolderTheTokenRefusesNeedsYouThoughTheirClaimIsValid(t *testing.T) {
	f := &fakeDesk{views: []desk.View{answered(desk.Active, chain.Standing{Verdict: chain.Frozen})}}
	has(t, page200(t, withToken(t, f), "/"), "1 needs you", "Token: will refuse (wallet frozen)")
}

func TestAHolderTheTokenAcceptsDoesNot(t *testing.T) {
	f := &fakeDesk{views: []desk.View{answered(desk.Active, chain.Standing{Verdict: chain.Passes})}}
	b := withToken(t, f)
	body := page200(t, b, "/")
	has(t, body, "Nobody needs you today", "Token: checks pass", "limit rules")
	hasNot(t, body, "Holderpass does not check those")
	body = page200(t, b, holderPath)
	has(t, body, "Token: checks pass", "limit rules", wallet)
	hasNot(t, body, "What is missing", "Holderpass does not check those")
}

func TestACancelledHolderTheTokenStillAcceptsIsFlagged(t *testing.T) {
	f := &fakeDesk{views: []desk.View{answered(desk.Cancelled, chain.Standing{Verdict: chain.Passes})}}
	b := withToken(t, f)
	has(t, page200(t, b, "/"), "1 needs you", "Token: still accepts them")
	has(t, page200(t, b, holderPath), "You cancelled this holder, but the token still accepts their wallet")
}

func TestNotRegisteredShowsTheCommandThatRegisters(t *testing.T) {
	f := &fakeDesk{views: []desk.View{answered(desk.Active, chain.Standing{Verdict: chain.NotRegistered})}}
	has(t, page200(t, withToken(t, f), holderPath), "What is missing", "--id "+registry, "-- add_identity",
		"--account "+wallet, "--identity "+alice, "COUNTRY_CODE", "--operator ADMIN_ADDRESS", "--network testnet")
}

func TestMissingClaims(t *testing.T) {
	missing := func(ours []uint32, list ...chain.Missing) string {
		f := &fakeDesk{views: []desk.View{answered(desk.Active,
			chain.Standing{Verdict: chain.MissingClaim, Missing: list, Topics: topics, Ours: ours})}}
		return page200(t, withToken(t, f), holderPath)
	}

	t.Run("they have not added ours", func(t *testing.T) {
		body := missing([]uint32{1}, chain.Missing{Topic: 1, Trusted: true})
		has(t, body, "no valid claim for topic 1", "they need to add a claim signed here")
		hasNot(t, body, "<pre class=\"fix\">")
	})
	t.Run("the token does not know our issuer", func(t *testing.T) {
		has(t, missing(nil, chain.Missing{Topic: 1}), "-- add_trusted_issuer", "--id "+topics,
			"--trusted_issuer "+issuer, "--claim_topics '[1]'")
	})
	t.Run("the token trusts us for another topic", func(t *testing.T) {
		body := missing([]uint32{2}, chain.Missing{Topic: 1})
		has(t, body, "-- update_issuer_claim_topics", "--claim_topics '[2,1]'")
		hasNot(t, body, "add_trusted_issuer")
	})
	t.Run("another topic", func(t *testing.T) {
		body := missing([]uint32{1, 3}, chain.Missing{Topic: 2}, chain.Missing{Topic: 3, Trusted: true})
		has(t, body, "no valid claim for topic 2 and 3", "Topic 2: the claim must come from an issuer the token trusts",
			"Approve them again with claim topic 3")
		hasNot(t, body, "stellar contract invoke")
	})
}

func TestACancelledHolderIsNotToldHowToGetIn(t *testing.T) {
	f := &fakeDesk{views: []desk.View{answered(desk.Cancelled, chain.Standing{Verdict: chain.NotRegistered})}}
	hasNot(t, page200(t, withToken(t, f), holderPath), "What is missing", "add_identity")
}

func TestWalletIsAskedForOnlyWhenATokenIsSet(t *testing.T) {
	f := &fakeDesk{views: []desk.View{view(desk.Active, "customer 118")}}
	without := signedIn(t, f, true)
	for _, path := range []string{"/", holderPath} {
		hasNot(t, page200(t, without, path), `name="wallet"`, "Token:")
	}
	with := withToken(t, f)
	for _, path := range []string{"/", holderPath} {
		has(t, page200(t, with, path), `name="wallet"`)
	}
}

func TestSavingAWallet(t *testing.T) {
	f := &fakeDesk{views: []desk.View{view(desk.Active, "customer 118")}}
	b := withToken(t, f)
	rec := b.do("POST", holderPath+"/wallet", url.Values{"wallet": {" " + wallet + " "}})
	if rec.Code != http.StatusSeeOther || len(f.wallets) != 1 || f.wallets[0] != wallet {
		t.Fatalf("status %d, saved %q", rec.Code, f.wallets)
	}
	f.walletErr = desk.ErrBadWallet
	rec = b.do("POST", holderPath+"/wallet", url.Values{"wallet": {"nonsense"}})
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "The wallet was not saved") {
		t.Fatalf("status %d\n%s", rec.Code, rec.Body)
	}
}

func TestApprovingPassesTheWalletOn(t *testing.T) {
	f := &fakeDesk{}
	withToken(t, f).do("POST", "/holders", url.Values{"identity": {alice}, "topic": {"1"}, "days": {"365"}, "wallet": {wallet}})
	if len(f.wallets) != 1 || f.wallets[0] != wallet {
		t.Fatalf("got %q", f.wallets)
	}
}
