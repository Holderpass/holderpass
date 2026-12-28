package desk

import (
	"context"
	"errors"

	"github.com/holderpass/holderpass/internal/chain"
	"github.com/stellar/go-stellar-sdk/strkey"
)

var (
	ErrBadWallet = errors.New("that is not a wallet address: it should start with G (or C for a smart wallet) and be 56 characters")
	ErrNotListed = errors.New("no such holder")
)

// TokenReader says what a token thinks of a wallet. [chain.Token] implements
// it.
type TokenReader interface {
	Standing(ctx context.Context, wallet, identity string) (chain.Standing, error)
}

// TokenView is what the token says about a holder's wallet. Verdict is
// chain.NoVerdict when there is no answer: either no wallet is recorded, or
// Problem says why the token could not be asked.
type TokenView struct {
	chain.Standing
	Problem string
}

// TokenNeedsLook reports whether the token's answer is something the issuer
// should look at, whatever the holder's claim says. A wallet with no answer
// because none is recorded is not.
func (v View) TokenNeedsLook() bool {
	switch {
	case v.Token == nil:
		return false
	case v.Token.Problem != "":
		return true
	case v.Token.Verdict == chain.NoVerdict:
		return false
	case v.Status == Cancelled:
		// A refusal is what cancelling is for. Being let through is not.
		return v.Token.Verdict == chain.Passes || v.Token.Verdict == chain.OtherIdentity
	default:
		return v.Token.Verdict != chain.Passes
	}
}

func (d *Desk) askToken(ctx context.Context, h Holder) *TokenView {
	if h.Wallet == "" {
		return &TokenView{}
	}
	standing, err := d.cfg.Token.Standing(ctx, h.Wallet, h.Identity)
	if err != nil {
		return &TokenView{Problem: err.Error()}
	}
	return &TokenView{Standing: standing}
}

// SetWallet records the wallet a listed holder uses with the token, or forgets
// it if wallet is empty. Nothing is signed or sent.
func (d *Desk) SetWallet(identity string, topic uint32, wallet string) error {
	if !validWallet(wallet) {
		return ErrBadWallet
	}
	d.write.Lock()
	defer d.write.Unlock()
	if !d.listed(identity, topic) {
		return ErrNotListed
	}
	defer d.forget(identity, topic) // the token is asked about another wallet now
	return d.update(identity, topic, func(h *Holder) { h.Wallet = wallet })
}

func (d *Desk) listed(identity string, topic uint32) bool {
	for _, h := range d.holders() {
		if h.Identity == identity && h.Topic == topic {
			return true
		}
	}
	return false
}

// validWallet reports whether wallet is empty, an account or a contract.
func validWallet(wallet string) bool {
	return wallet == "" || strkey.IsValidEd25519PublicKey(wallet) || strkey.IsValidContractAddress(wallet)
}
