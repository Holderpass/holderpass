package chain

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/stellar/go-stellar-sdk/xdr"
)

// ErrNoContract is what reading an issuer contract that is not there gives.
// Testnet is wiped from time to time, and takes every contract with it.
var ErrNoContract = errors.New("there is no contract at this address")

// NetworkPassphrase names the network the RPC server is on.
func (c *Client) NetworkPassphrase(ctx context.Context) (string, error) {
	n, err := c.rpc.GetNetwork(ctx)
	if err != nil {
		return "", fmt.Errorf("asking the RPC server which network it is on: %w", err)
	}
	return n.Passphrase, nil
}

// Owner is the issuer contract's owner, or empty if it has none.
func (c *Client) Owner(ctx context.Context) (string, error) { return c.named(ctx, "get_owner") }

// Canceller is the address that may cancel besides the owner, or empty if none
// is named.
func (c *Client) Canceller(ctx context.Context) (string, error) { return c.named(ctx, "canceller") }

// CheckAccount reports why address cannot pay for a transaction: it has no
// account on this network, or the network could not be asked.
func (c *Client) CheckAccount(ctx context.Context, address string) error {
	_, err := c.rpc.LoadAccount(ctx, address)
	return err
}

// named reads an optional address from the issuer contract.
func (c *Client) named(ctx context.Context, function string) (string, error) {
	v, err := c.read(ctx, c.issuer, function)
	if err != nil {
		if strings.Contains(err.Error(), "Error(Storage, MissingValue)") {
			return "", ErrNoContract
		}
		return "", err
	}
	if v.Type == xdr.ScValTypeScvVoid {
		return "", nil
	}
	address, ok := v.GetAddress()
	if !ok {
		return "", fmt.Errorf("%s: contract returned %s, want an address", function, v.Type)
	}
	return address.String()
}
