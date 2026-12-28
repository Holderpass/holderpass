package desk

import (
	"context"
	"errors"
	"testing"

	"github.com/holderpass/holderpass/internal/chain"
	"github.com/stellar/go-stellar-sdk/keypair"
)

type fakeToken struct {
	standing chain.Standing
	err      error
	asked    [][2]string // wallet, identity
}

func (f *fakeToken) Standing(_ context.Context, wallet, identity string) (chain.Standing, error) {
	f.asked = append(f.asked, [2]string{wallet, identity})
	return f.standing, f.err
}

// approved is a desk with a token set and alice approved with wallet.
func approved(t *testing.T, token *fakeToken, wallet string) (*Desk, *fakeChain) {
	t.Helper()
	f := &fakeChain{acceptAll: true}
	d := newDesk(t, f, keypair.MustRandom())
	d.cfg.Token = token
	if err := d.Issue(context.Background(), alice, 1, "customer 118", wallet, 365); err != nil {
		t.Fatal(err)
	}
	return d, f
}

func TestTheTokenIsAskedAboutTheHoldersWallet(t *testing.T) {
	wallet := keypair.MustRandom().Address()
	token := &fakeToken{standing: chain.Standing{Verdict: chain.Frozen}}
	d, _ := approved(t, token, wallet)

	v := d.List(context.Background())[0]
	if v.Token == nil || v.Token.Verdict != chain.Frozen || v.Token.Problem != "" {
		t.Fatalf("token: %+v", v.Token)
	}
	if len(token.asked) != 1 || token.asked[0] != [2]string{wallet, alice} {
		t.Fatalf("asked %v", token.asked)
	}
}

func TestAHolderWithNoWalletIsNotAsked(t *testing.T) {
	token := &fakeToken{standing: chain.Standing{Verdict: chain.Passes}}
	d, _ := approved(t, token, "")

	v := d.List(context.Background())[0]
	if v.Token == nil || v.Token.Verdict != chain.NoVerdict || len(token.asked) != 0 || v.TokenNeedsLook() {
		t.Fatalf("token: %+v, asked %v", v.Token, token.asked)
	}
}

func TestWithNoTokenSetNothingIsSaidAboutOne(t *testing.T) {
	d := newDesk(t, &fakeChain{acceptAll: true}, nil)
	if err := d.Issue(context.Background(), alice, 1, "", keypair.MustRandom().Address(), 365); err != nil {
		t.Fatal(err)
	}
	if v := d.List(context.Background())[0]; v.Token != nil {
		t.Fatalf("token: %+v", v.Token)
	}
}

func TestATokenThatCannotBeAskedIsSaidAndAskedAgain(t *testing.T) {
	token := &fakeToken{err: errors.New("the network did not answer")}
	d, _ := approved(t, token, keypair.MustRandom().Address())

	for range 2 {
		v := d.List(context.Background())[0]
		if v.Token == nil || v.Token.Verdict != chain.NoVerdict || v.Token.Problem == "" || !v.TokenNeedsLook() {
			t.Fatalf("token: %+v", v.Token)
		}
	}
	if len(token.asked) != 2 {
		t.Fatalf("a failed answer was kept: asked %d times", len(token.asked))
	}
}

func TestTheTokenIsNotAskedWhenTheClaimCannotBeChecked(t *testing.T) {
	token := &fakeToken{}
	d, f := approved(t, token, keypair.MustRandom().Address())
	f.err = errors.New("down")
	if v := d.List(context.Background())[0]; v.Status != Unknown || v.Token != nil || len(token.asked) != 0 {
		t.Fatalf("%v %+v, asked %v", v.Status, v.Token, token.asked)
	}
}

func TestSetWallet(t *testing.T) {
	first, second := keypair.MustRandom().Address(), keypair.MustRandom().Address()
	token := &fakeToken{standing: chain.Standing{Verdict: chain.Passes}}
	d, _ := approved(t, token, first)
	ask := func() View { return d.List(context.Background())[0] }
	ask()

	if err := d.SetWallet(alice, 1, second); err != nil {
		t.Fatal(err)
	}
	if v := ask(); v.Wallet != second || token.asked[len(token.asked)-1][0] != second {
		t.Fatalf("the list kept what it knew about the old wallet: %q, asked %v", v.Wallet, token.asked)
	}
	if err := d.SetWallet(alice, 1, "nonsense"); !errors.Is(err, ErrBadWallet) {
		t.Fatalf("a bad address: %v", err)
	}
	if err := d.SetWallet(alice, 2, second); !errors.Is(err, ErrNotListed) {
		t.Fatalf("a holder who is not listed: %v", err)
	}
	if n := len(d.holders()); n != 1 {
		t.Fatalf("%d holders", n)
	}
	saved, err := read(d.cfg)
	if err != nil || saved.data.Holders[0].Wallet != second {
		t.Fatalf("not saved: %v %+v", err, saved.data.Holders)
	}
	if err := d.SetWallet(alice, 1, ""); err != nil || ask().Wallet != "" {
		t.Fatalf("forgetting the wallet: %v", err)
	}
}

func TestIssueKeepsAndChecksTheWallet(t *testing.T) {
	wallet := keypair.MustRandom().Address()
	d, _ := approved(t, &fakeToken{}, wallet)

	// A renewal does not give the wallet again.
	if err := d.Issue(context.Background(), alice, 1, "", "", 30); err != nil {
		t.Fatal(err)
	}
	if h := d.holders()[0]; h.Wallet != wallet || len(h.History) != 2 {
		t.Fatalf("%+v", h)
	}
	if err := d.Issue(context.Background(), alice, 1, "", "GNOTAWALLET", 30); !errors.Is(err, ErrBadWallet) {
		t.Fatalf("a bad wallet: %v", err)
	}
	if h := d.holders()[0]; len(h.History) != 2 {
		t.Fatal("something was signed with a bad wallet")
	}
}

func TestTokenNeedsLook(t *testing.T) {
	cases := []struct {
		status  Status
		verdict chain.Verdict
		want    bool
	}{
		{Active, chain.Passes, false},
		{Active, chain.NoVerdict, false},
		{Active, chain.Paused, true},
		{Active, chain.Frozen, true},
		{Active, chain.NotRegistered, true},
		{Active, chain.OtherIdentity, true},
		{Active, chain.MissingClaim, true},
		{Active, chain.Refused, true},
		{Cancelled, chain.MissingClaim, false},
		{Cancelled, chain.Frozen, false},
		{Cancelled, chain.Passes, true},
		{Cancelled, chain.OtherIdentity, true},
	}
	for _, c := range cases {
		v := View{Status: c.status, Token: &TokenView{Standing: chain.Standing{Verdict: c.verdict}}}
		if got := v.TokenNeedsLook(); got != c.want {
			t.Errorf("status %d, verdict %d: %v", c.status, c.verdict, got)
		}
	}
	if (View{Status: Active}).TokenNeedsLook() {
		t.Error("with no token set")
	}
}
