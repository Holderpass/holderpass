// Package chain reads a Holderpass issuer contract, the holders' identity
// contracts and a token through Stellar RPC, and sends cancellations.
package chain

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/holderpass/holderpass/claim"
	"github.com/stellar/go-stellar-sdk/clients/rpcclient"
	"github.com/stellar/go-stellar-sdk/keypair"
	protocol "github.com/stellar/go-stellar-sdk/protocols/rpc"
	"github.com/stellar/go-stellar-sdk/strkey"
	"github.com/stellar/go-stellar-sdk/txnbuild"
	"github.com/stellar/go-stellar-sdk/xdr"
)

var (
	ErrAlreadyCancelled = errors.New("this holder is already cancelled")
	ErrNotCanceller     = errors.New("this key is not allowed to cancel on the issuer contract")
	ErrRefusedToSign    = errors.New("refused to sign")
	// ErrUnconfirmed comes with the transaction's hash: it left here and may or may not have gone through.
	ErrUnconfirmed = errors.New("sent but not confirmed")
)

const (
	ed25519Scheme = 101

	// The most we will pay in resource fees for one cancellation. The fee is
	// quoted by the RPC server, and a dishonest one must not be able to empty
	// the key with it. This is a testnet figure: testnet's storage fees rose
	// about two hundred times in December 2026 (a first cancellation was quoted
	// 117 XLM) and its XLM is free. Mainnet needs its own, much lower limit
	// before serve may accept it (ROADMAP 7.6).
	maxResourceFee = 200 * 10_000_000 // 200 XLM, in stroops

	requestTimeout = 20 * time.Second
	confirmTimeout = 90 * time.Second
	busyWait       = 3 * time.Second
	sendAttempts   = 5

	// Reads are simulated and never submitted, so their source account does
	// not have to exist.
	readSource = "GAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAWHF"
)

// Client talks to one issuer contract on one network.
type Client struct {
	rpc        *rpcclient.Client
	passphrase string
	issuer     string
	retryWait  time.Duration // between sends to a network that is busy
}

// Claim is a claim as stored on a holder's identity contract.
type Claim struct {
	Scheme    uint32
	Signature []byte
	Data      []byte
}

func New(rpcURL, passphrase, issuer string) (*Client, error) {
	if !strkey.IsValidContractAddress(issuer) {
		return nil, errors.New("issuer must be a contract address (C...)")
	}
	return &Client{
		rpc:        rpcclient.NewClient(rpcURL, &http.Client{Timeout: requestTimeout}),
		passphrase: passphrase,
		issuer:     issuer,
		retryWait:  busyWait,
	}, nil
}

// Nonce is the nonce the holder's next claim for topic must be signed with.
func (c *Client) Nonce(ctx context.Context, identity string, topic uint32) (uint32, error) {
	v, err := c.readHolder(ctx, "nonce", identity, topic)
	if err != nil {
		return 0, err
	}
	n, ok := v.GetU32()
	if !ok {
		return 0, fmt.Errorf("nonce: contract returned %s, want a u32", v.Type)
	}
	return uint32(n), nil
}

// IsCancelled reports whether the holder is cancelled for topic.
func (c *Client) IsCancelled(ctx context.Context, identity string, topic uint32) (bool, error) {
	v, err := c.readHolder(ctx, "is_cancelled", identity, topic)
	if err != nil {
		return false, err
	}
	b, ok := v.GetB()
	if !ok {
		return false, fmt.Errorf("is_cancelled: contract returned %s, want a bool", v.Type)
	}
	return b, nil
}

// IsClaimValid asks the issuer contract whether it accepts a claim. It returns
// false with no error only when the contract looked at the claim and refused
// it. If the question could not be asked, that is an error.
func (c *Client) IsClaimValid(ctx context.Context, identity string, topic uint32, signature, data []byte) (bool, error) {
	return c.claimAccepted(ctx, c.issuer, identity, topic, ed25519Scheme, signature, data)
}

// claimAccepted is IsClaimValid for any issuer contract and scheme.
func (c *Client) claimAccepted(ctx context.Context, issuer, identity string, topic, scheme uint32, signature, data []byte) (bool, error) {
	id, err := addressVal(identity)
	if err != nil {
		return false, err
	}
	resp, _, err := c.simulate(ctx, readSource, 0, issuer, "is_claim_valid",
		id, u32Val(topic), u32Val(scheme), bytesVal(signature), bytesVal(data))
	if err != nil {
		return false, err
	}
	switch {
	case resp.Error == "":
		return true, nil
	// A contract error is a refusal (expired, cancelled, key not allowed).
	// A crypto error is what a signature that does not verify looks like.
	case strings.Contains(resp.Error, "Error(Contract,"), strings.Contains(resp.Error, "Error(Crypto,"):
		return false, nil
	default:
		return false, failure("is_claim_valid", resp.Error)
	}
}

// InstalledClaim returns the claim from this issuer that the holder's identity
// contract currently holds for topic, or nil if it holds none. It says nothing
// about whether that claim is still valid.
//
// It looks the claim up the way OpenZeppelin's verify_identity does when the
// token checks a holder: list the claim ids for the topic, and read only the
// one made from this issuer and topic. Two calls, however many claims from
// other issuers the identity holds.
func (c *Client) InstalledClaim(ctx context.Context, identity string, topic uint32) (*Claim, error) {
	want, err := claim.ID(c.issuer, topic)
	if err != nil {
		return nil, err
	}
	ids, err := c.read(ctx, identity, "get_claim_ids_by_topic", u32Val(topic))
	if err != nil {
		return nil, err
	}
	list, ok := ids.GetVec()
	if !ok || list == nil {
		return nil, fmt.Errorf("get_claim_ids_by_topic: contract returned %s, want a list", ids.Type)
	}
	if !hasID(*list, want[:]) {
		return nil, nil
	}
	v, err := c.read(ctx, identity, "get_claim", bytesVal(want[:]))
	if err != nil {
		return nil, err
	}
	installed, issuer, err := decodeClaim(v)
	if err != nil {
		return nil, err
	}
	if issuer != c.issuer {
		return nil, fmt.Errorf("get_claim: the claim stored under this issuer's id was made by %s", issuer)
	}
	return installed, nil
}

// Cancel cancels the holder for topic, signing with kp, which must be the
// issuer contract's canceller or owner. It returns the transaction hash once
// the transaction has succeeded on chain. If it was sent and nothing says how
// it ended, it returns the hash together with ErrUnconfirmed.
func (c *Client) Cancel(ctx context.Context, kp *keypair.Full, identity string, topic uint32) (string, error) {
	id, err := addressVal(identity)
	if err != nil {
		return "", err
	}
	operator, err := addressVal(kp.Address())
	if err != nil {
		return "", err
	}
	account, err := c.rpc.LoadAccount(ctx, kp.Address())
	if err != nil {
		return "", fmt.Errorf("loading the cancelling account (is it funded?): %w", err)
	}
	sequence, err := account.GetSequenceNumber()
	if err != nil {
		return "", err
	}

	resp, op, err := c.simulate(ctx, kp.Address(), sequence, c.issuer, "cancel", id, u32Val(topic), operator)
	if err != nil {
		return "", err
	}
	switch {
	case strings.Contains(resp.Error, "Error(Contract, #7005)"):
		return "", ErrAlreadyCancelled
	case strings.Contains(resp.Error, "Error(Contract, #7007)"):
		return "", ErrNotCanceller
	case resp.Error != "":
		return "", failure("cancel", resp.Error)
	}

	if resp.MinResourceFee > maxResourceFee {
		return "", fmt.Errorf("%w: the RPC server quoted a fee of %d stroops, more than the limit of %d",
			ErrRefusedToSign, resp.MinResourceFee, maxResourceFee)
	}
	if op.Auth, err = c.checkAuth(resp, op.HostFunction); err != nil {
		return "", err
	}
	var data xdr.SorobanTransactionData
	if err := xdr.SafeUnmarshalBase64(resp.TransactionDataXDR, &data); err != nil {
		return "", fmt.Errorf("reading simulation result: %w", err)
	}
	data.ResourceFee = xdr.Int64(min(resp.MinResourceFee*6/5, maxResourceFee))
	op.Ext = xdr.TransactionExt{V: 1, SorobanData: &data}

	tx, err := txnbuild.NewTransaction(txnbuild.TransactionParams{
		SourceAccount:        &txnbuild.SimpleAccount{AccountID: kp.Address(), Sequence: sequence},
		IncrementSequenceNum: true,
		Operations:           []txnbuild.Operation{op},
		BaseFee:              txnbuild.MinBaseFee * 100,
		Preconditions:        txnbuild.Preconditions{TimeBounds: txnbuild.NewTimeout(int64(confirmTimeout.Seconds()))},
	})
	if err != nil {
		return "", err
	}
	if tx, err = tx.Sign(c.passphrase, kp); err != nil {
		return "", err
	}
	hash, err := tx.HashHex(c.passphrase)
	if err != nil {
		return "", err
	}
	envelope, err := tx.Base64()
	if err != nil {
		return "", err
	}

	if err := c.send(ctx, envelope); errors.Is(err, ErrUnconfirmed) {
		return hash, fmt.Errorf("transaction %s: %w; check the status before trying again", hash, err)
	} else if err != nil {
		return "", err
	}

	ctx, cancel := context.WithTimeout(ctx, confirmTimeout)
	defer cancel()
	result, err := c.rpc.PollTransaction(ctx, hash)
	if err != nil {
		return hash, fmt.Errorf("transaction %s: %w; check the status before trying again: %w", hash, ErrUnconfirmed, err)
	}
	if result.Status != protocol.TransactionStatusSuccess {
		return "", fmt.Errorf("transaction %s failed on chain", hash)
	}
	return hash, nil
}

// send hands a signed transaction to the network. "Try again later" means it
// was not taken, so the same one can go again. No answer at all means it may
// have been.
func (c *Client) send(ctx context.Context, envelope string) error {
	for attempt := 1; ; attempt++ {
		sent, err := c.rpc.SendTransaction(ctx, protocol.SendTransactionRequest{Transaction: envelope})
		if err != nil {
			return fmt.Errorf("%w: %w", ErrUnconfirmed, err)
		}
		switch sent.Status {
		case "PENDING", "DUPLICATE":
			return nil
		case "TRY_AGAIN_LATER":
			if attempt == sendAttempts {
				return errors.New("the network is busy and did not take the transaction, so nothing changed; wait a minute and try again")
			}
		default:
			return fmt.Errorf("the network did not take the transaction (%s)", sent.Status)
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("the network was busy and did not take the transaction, so nothing changed: %w", ctx.Err())
		case <-time.After(c.retryWait):
		}
	}
}

// checkAuth returns the authorisations from a simulation, provided they permit
// exactly the call we built and nothing else. They come from the RPC server,
// and signing the transaction signs them.
func (c *Client) checkAuth(resp protocol.SimulateTransactionResponse, call xdr.HostFunction) ([]xdr.SorobanAuthorizationEntry, error) {
	if len(resp.Results) != 1 || resp.Results[0].AuthXDR == nil || len(*resp.Results[0].AuthXDR) != 1 {
		return nil, fmt.Errorf("%w: expected the RPC server to ask for exactly one permission", ErrRefusedToSign)
	}
	var entry xdr.SorobanAuthorizationEntry
	if err := xdr.SafeUnmarshalBase64((*resp.Results[0].AuthXDR)[0], &entry); err != nil {
		return nil, fmt.Errorf("reading simulation result: %w", err)
	}
	root := entry.RootInvocation
	if entry.Credentials.Type != xdr.SorobanCredentialsTypeSorobanCredentialsSourceAccount ||
		len(root.SubInvocations) != 0 || root.Function.ContractFn == nil {
		return nil, fmt.Errorf("%w: the RPC server asked for more than permission to cancel", ErrRefusedToSign)
	}
	want, err := call.MustInvokeContract().MarshalBinary()
	if err != nil {
		return nil, err
	}
	got, err := root.Function.ContractFn.MarshalBinary()
	if err != nil {
		return nil, err
	}
	if string(got) != string(want) {
		return nil, fmt.Errorf("%w: the RPC server asked for permission to make a different call", ErrRefusedToSign)
	}
	return []xdr.SorobanAuthorizationEntry{entry}, nil
}

func (c *Client) readHolder(ctx context.Context, function, identity string, topic uint32) (xdr.ScVal, error) {
	id, err := addressVal(identity)
	if err != nil {
		return xdr.ScVal{}, err
	}
	return c.read(ctx, c.issuer, function, id, u32Val(topic))
}

// read calls a view function and returns what it returned.
func (c *Client) read(ctx context.Context, contract, function string, args ...xdr.ScVal) (xdr.ScVal, error) {
	resp, _, err := c.simulate(ctx, readSource, 0, contract, function, args...)
	if err != nil {
		return xdr.ScVal{}, err
	}
	return result(function, resp)
}

// result is the value a simulated call returned.
func result(function string, resp protocol.SimulateTransactionResponse) (xdr.ScVal, error) {
	if resp.Error != "" {
		return xdr.ScVal{}, failure(function, resp.Error)
	}
	if len(resp.Results) != 1 || resp.Results[0].ReturnValueXDR == nil {
		return xdr.ScVal{}, fmt.Errorf("%s: the RPC server returned no result", function)
	}
	var v xdr.ScVal
	if err := xdr.SafeUnmarshalBase64(*resp.Results[0].ReturnValueXDR, &v); err != nil {
		return xdr.ScVal{}, fmt.Errorf("%s: reading result: %w", function, err)
	}
	return v, nil
}

func (c *Client) simulate(ctx context.Context, source string, sequence int64, contract, function string, args ...xdr.ScVal) (protocol.SimulateTransactionResponse, *txnbuild.InvokeHostFunction, error) {
	target, err := addressVal(contract)
	if err != nil {
		return protocol.SimulateTransactionResponse{}, nil, err
	}
	op := &txnbuild.InvokeHostFunction{HostFunction: xdr.HostFunction{
		Type: xdr.HostFunctionTypeHostFunctionTypeInvokeContract,
		InvokeContract: &xdr.InvokeContractArgs{
			ContractAddress: *target.Address,
			FunctionName:    xdr.ScSymbol(function),
			Args:            args,
		},
	}}
	tx, err := txnbuild.NewTransaction(txnbuild.TransactionParams{
		SourceAccount:        &txnbuild.SimpleAccount{AccountID: source, Sequence: sequence},
		IncrementSequenceNum: true,
		Operations:           []txnbuild.Operation{op},
		BaseFee:              txnbuild.MinBaseFee,
		Preconditions:        txnbuild.Preconditions{TimeBounds: txnbuild.NewInfiniteTimeout()},
	})
	if err != nil {
		return protocol.SimulateTransactionResponse{}, nil, err
	}
	envelope, err := tx.Base64()
	if err != nil {
		return protocol.SimulateTransactionResponse{}, nil, err
	}
	resp, err := c.rpc.SimulateTransaction(ctx, protocol.SimulateTransactionRequest{Transaction: envelope})
	if err != nil {
		return protocol.SimulateTransactionResponse{}, nil, fmt.Errorf("asking the RPC server: %w", err)
	}
	return resp, op, nil
}

func hasID(list xdr.ScVec, want []byte) bool {
	return slices.ContainsFunc(list, func(id xdr.ScVal) bool {
		b, ok := id.GetBytes()
		return ok && bytes.Equal(b, want)
	})
}

func decodeClaim(v xdr.ScVal) (*Claim, string, error) {
	m, ok := v.GetMap()
	if !ok || m == nil {
		return nil, "", fmt.Errorf("get_claim: contract returned %s, want a claim", v.Type)
	}
	fields := map[string]xdr.ScVal{}
	for _, e := range *m {
		if key, ok := e.Key.GetSym(); ok {
			fields[string(key)] = e.Val
		}
	}
	issuerAddress, ok1 := fields["issuer"].GetAddress()
	scheme, ok2 := fields["scheme"].GetU32()
	signature, ok3 := fields["signature"].GetBytes()
	data, ok4 := fields["data"].GetBytes()
	if !ok1 || !ok2 || !ok3 || !ok4 {
		return nil, "", errors.New("get_claim: the identity contract returned a claim in an unexpected shape")
	}
	issuer, err := issuerAddress.String()
	if err != nil {
		return nil, "", err
	}
	return &Claim{Scheme: uint32(scheme), Signature: signature, Data: data}, issuer, nil
}

func addressVal(address string) (xdr.ScVal, error) {
	var sc xdr.ScAddress
	switch {
	case strkey.IsValidContractAddress(address):
		raw, err := strkey.Decode(strkey.VersionByteContract, address)
		if err != nil {
			return xdr.ScVal{}, errors.New("invalid contract address")
		}
		var id xdr.ContractId
		copy(id[:], raw)
		sc = xdr.ScAddress{Type: xdr.ScAddressTypeScAddressTypeContract, ContractId: &id}
	case strkey.IsValidEd25519PublicKey(address):
		id, err := xdr.AddressToAccountId(address)
		if err != nil {
			return xdr.ScVal{}, errors.New("invalid account address")
		}
		sc = xdr.ScAddress{Type: xdr.ScAddressTypeScAddressTypeAccount, AccountId: &id}
	default:
		return xdr.ScVal{}, errors.New("must be a contract (C...) or account (G...) address")
	}
	return xdr.ScVal{Type: xdr.ScValTypeScvAddress, Address: &sc}, nil
}

func u32Val(n uint32) xdr.ScVal {
	v := xdr.Uint32(n)
	return xdr.ScVal{Type: xdr.ScValTypeScvU32, U32: &v}
}

func bytesVal(b []byte) xdr.ScVal {
	v := xdr.ScBytes(b)
	return xdr.ScVal{Type: xdr.ScValTypeScvBytes, Bytes: &v}
}

// failure is a call the network could not make. The two that a wrong address
// causes are said in words; anything else is given as the network put it.
func failure(function, message string) error {
	switch {
	case strings.Contains(message, "Error(Storage, MissingValue)"):
		return fmt.Errorf("%s: %w", function, ErrNoContract)
	case strings.Contains(message, "Error(WasmVm, MissingValue)"):
		return fmt.Errorf("%s: the contract at this address has no such function, so it is not the kind of contract that was expected", function)
	}
	return fmt.Errorf("%s: %s", function, firstLine(message))
}

func firstLine(s string) string {
	line, _, _ := strings.Cut(s, "\n")
	return line
}
