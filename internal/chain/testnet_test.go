//go:build testnet

// Reads a real holder on testnet through the same calls the issuer's screen
// makes. scripts/check-cancel-on-a-real-token.sh runs it at each step; it is
// skipped by `go test ./...` because of the build tag.
package chain

import (
	"context"
	"os"
	"testing"

	"github.com/stellar/go-stellar-sdk/network"
)

// TestReadARealHolder reads HOLDERPASS_IDENTITY for topic 1 from
// HOLDERPASS_ISSUER and expects HOLDERPASS_WANT:
//
//	valid      not cancelled, this issuer's claim is installed and accepted
//	cancelled  cancelled on the issuer contract
//	stale      not cancelled, this issuer's claim is installed but refused
func TestReadARealHolder(t *testing.T) {
	issuer, identity, want := os.Getenv("HOLDERPASS_ISSUER"), os.Getenv("HOLDERPASS_IDENTITY"), os.Getenv("HOLDERPASS_WANT")
	if issuer == "" || identity == "" || want == "" {
		t.Skip("set HOLDERPASS_ISSUER, HOLDERPASS_IDENTITY and HOLDERPASS_WANT")
	}
	rpc := os.Getenv("HOLDERPASS_RPC")
	if rpc == "" {
		rpc = "https://soroban-testnet.stellar.org"
	}
	c, err := New(rpc, network.TestNetworkPassphrase, issuer)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()

	cancelled, err := c.IsCancelled(ctx, identity, 1)
	if err != nil {
		t.Fatalf("is_cancelled: %v", err)
	}
	installed, err := c.InstalledClaim(ctx, identity, 1)
	if err != nil {
		t.Fatalf("finding the installed claim: %v", err)
	}
	if installed == nil {
		t.Fatal("found no claim from this issuer on the identity; every case here has one")
	}
	accepted, err := c.IsClaimValid(ctx, identity, 1, installed.Signature, installed.Data)
	if err != nil {
		t.Fatalf("is_claim_valid: %v", err)
	}

	got := "stale"
	switch {
	case cancelled:
		got = "cancelled"
	case accepted:
		got = "valid"
	}
	if got != want {
		t.Fatalf("read %s (cancelled=%v, claim accepted=%v), want %s", got, cancelled, accepted, want)
	}
}
