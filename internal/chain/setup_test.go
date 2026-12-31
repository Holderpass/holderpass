package chain

import (
	"context"
	"errors"
	"testing"

	"github.com/stellar/go-stellar-sdk/network"
	"github.com/stellar/go-stellar-sdk/xdr"
)

func TestOwnerAndCanceller(t *testing.T) {
	const named = "GAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAWHF"
	none := xdr.ScVal{Type: xdr.ScValTypeScvVoid}
	f := &fakeRPC{t: t}
	f.simulate = func(contract, function string, args []xdr.ScVal) map[string]any {
		if contract != issuerID || len(args) != 0 {
			t.Errorf("unexpected call: %s %s %v", contract, function, args)
		}
		if function == "get_owner" {
			return returns(t, addr(t, named))
		}
		return returns(t, none)
	}
	c := f.client()
	if owner, err := c.Owner(context.Background()); err != nil || owner != named {
		t.Fatalf("Owner = %q, %v", owner, err)
	}
	if canceller, err := c.Canceller(context.Background()); err != nil || canceller != "" {
		t.Fatalf("Canceller = %q, %v; want none", canceller, err)
	}
}

func TestOwnerOfAContractThatIsNotThere(t *testing.T) {
	f := &fakeRPC{t: t}
	f.simulate = func(string, string, []xdr.ScVal) map[string]any {
		return fails("HostError: Error(Storage, MissingValue)\n\nEvent log")
	}
	if _, err := f.client().Owner(context.Background()); !errors.Is(err, ErrNoContract) {
		t.Fatalf("got %v, want ErrNoContract", err)
	}
}

func TestNetworkPassphrase(t *testing.T) {
	f := &fakeRPC{t: t}
	got, err := f.client().NetworkPassphrase(context.Background())
	if err != nil || got != network.TestNetworkPassphrase {
		t.Fatalf("NetworkPassphrase = %q, %v", got, err)
	}
}
