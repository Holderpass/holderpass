package main

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/holderpass/holderpass/internal/chain"
	"github.com/stellar/go-stellar-sdk/keypair"
	"github.com/stellar/go-stellar-sdk/network"
)

type fakeSetup struct {
	passphrase                         string
	owner, canceller                   string
	networkErr, ownerErr, cancellerErr error
	accountErr                         error
}

func (f fakeSetup) NetworkPassphrase(context.Context) (string, error) {
	return f.passphrase, f.networkErr
}
func (f fakeSetup) Owner(context.Context) (string, error)      { return f.owner, f.ownerErr }
func (f fakeSetup) Canceller(context.Context) (string, error)  { return f.canceller, f.cancellerErr }
func (f fakeSetup) CheckAccount(context.Context, string) error { return f.accountErr }

func TestCheckSetup(t *testing.T) {
	key, owner := keypair.MustRandom(), keypair.MustRandom().Address()
	good := fakeSetup{passphrase: network.TestNetworkPassphrase, owner: owner, canceller: key.Address()}
	with := func(change func(*fakeSetup)) fakeSetup { f := good; change(&f); return f }

	cases := []struct {
		name  string
		chain fakeSetup
		key   *keypair.Full
		want  string // part of the one warning expected, or empty for none
	}{
		{"all is well", good, key, ""},
		{"cancelling is off", good, nil, ""},
		{"the cancel key is the owner's", with(func(f *fakeSetup) { f.canceller, f.owner = "", key.Address() }), key, ""},
		{"nobody can be reached", with(func(f *fakeSetup) { f.networkErr = errors.New("timed out") }), key, "could not check"},
		{"the contract is gone", with(func(f *fakeSetup) { f.ownerErr = chain.ErrNoContract }), key, "no contract"},
		{"the contract cannot be read", with(func(f *fakeSetup) { f.ownerErr = errors.New("timed out") }), key, "could not check"},
		{"the canceller cannot be read", with(func(f *fakeSetup) { f.cancellerErr = errors.New("timed out") }), key, "could not check"},
		{"another key is the canceller", with(func(f *fakeSetup) { f.canceller = keypair.MustRandom().Address() }), key, "set_canceller"},
		{"no canceller is named", with(func(f *fakeSetup) { f.canceller = "" }), key, "set_canceller"},
		{"the cancel key has no account", with(func(f *fakeSetup) { f.accountErr = errors.New("account not found") }), key, "funded"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := checkSetup(context.Background(), tc.chain, network.TestNetworkPassphrase, "CISSUER", tc.key)
			if err != nil {
				t.Fatal(err)
			}
			if tc.want == "" && len(got) != 0 || tc.want != "" && (len(got) != 1 || !strings.Contains(got[0], tc.want)) {
				t.Fatalf("warnings %q, want one saying %q", got, tc.want)
			}
			if tc.key != nil && strings.Contains(strings.Join(got, " "), tc.key.Seed()) {
				t.Fatal("a warning shows the secret key")
			}
		})
	}
}

func TestCheckSetupRefusesAnotherNetwork(t *testing.T) {
	f := fakeSetup{passphrase: network.PublicNetworkPassphrase}
	if _, err := checkSetup(context.Background(), f, network.TestNetworkPassphrase, "CISSUER", nil); err == nil {
		t.Fatal("started against a server on another network")
	}
}
