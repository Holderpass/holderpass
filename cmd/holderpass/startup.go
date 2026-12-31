package main

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/holderpass/holderpass/internal/chain"
	"github.com/stellar/go-stellar-sdk/keypair"
)

// How long the checks at startup may take before the screen starts without them.
const setupTimeout = 30 * time.Second

// setupChain is what the checks at startup ask.
type setupChain interface {
	NetworkPassphrase(context.Context) (string, error)
	Owner(context.Context) (string, error)
	Canceller(context.Context) (string, error)
	CheckAccount(context.Context, string) error
}

// checkSetup looks for settings that would only show up when they are needed,
// above all a Cancel button that cannot work. Only a server on another network
// stops the screen from starting; everything else is a warning, because the
// network may be at fault and the screen is still worth having.
func checkSetup(ctx context.Context, c setupChain, passphrase, issuer string, canceller *keypair.Full) ([]string, error) {
	unchecked := func(err error) ([]string, error) {
		return []string{fmt.Sprintf("could not check your settings against the network: %v", err)}, nil
	}
	got, err := c.NetworkPassphrase(ctx)
	if err != nil {
		return unchecked(err)
	}
	if got != passphrase {
		return nil, fmt.Errorf("the RPC server is on another network (%q), not testnet: check -rpc", got)
	}
	owner, err := c.Owner(ctx)
	if errors.Is(err, chain.ErrNoContract) {
		return []string{fmt.Sprintf("there is no contract at %s on testnet, so nobody can be approved or cancelled. Check -issuer; testnet is wiped from time to time, and then it has to be deployed again", issuer)}, nil
	}
	if err != nil {
		return unchecked(err)
	}
	if canceller == nil {
		return nil, nil
	}
	named, err := c.Canceller(ctx)
	if err != nil {
		return unchecked(err)
	}
	if key := canceller.Address(); key != named && key != owner {
		return []string{fmt.Sprintf("Cancel will be refused: HOLDERPASS_CANCELLER_KEY (%s) is not this issuer contract's canceller. The owner names it with set_canceller", key)}, nil
	}
	if err := c.CheckAccount(ctx, canceller.Address()); err != nil {
		return []string{fmt.Sprintf("Cancel may fail: the account of HOLDERPASS_CANCELLER_KEY (%s) could not be read, and it must be funded to pay the fee: %v", canceller.Address(), err)}, nil
	}
	return nil, nil
}
