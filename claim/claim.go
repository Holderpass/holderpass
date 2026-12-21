// Package claim builds and signs identity claims for tokens that use
// OpenZeppelin's Stellar RWA contracts (SEP-57).
//
// The byte formats here must match what OpenZeppelin's claim issuer helpers
// compute on chain. The tests check them against output from
// stellar-tokens 0.8.0 itself; see testdata/oz-vectors.
package claim

import (
	"encoding/binary"
	"errors"
	"fmt"

	"github.com/stellar/go-stellar-sdk/keypair"
	"github.com/stellar/go-stellar-sdk/network"
	"github.com/stellar/go-stellar-sdk/strkey"
	"github.com/stellar/go-stellar-sdk/xdr"
	"golang.org/x/crypto/sha3"
)

// Domain tags OpenZeppelin prepends, so a claim message and a claim
// identifier can never be the same bytes.
const (
	messageDomain    = 0x01
	identifierDomain = 0x02
)

// Data is the content of a claim: when it was made, when it stops being valid
// (both Unix seconds), and any extra bytes the issuer signs along with it.
//
// Claims are stored on a public ledger. Never put personal data in Payload.
type Data struct {
	CreatedAt  uint64
	ValidUntil uint64
	Payload    []byte
}

// Subject is who a claim is about and where it is valid.
type Subject struct {
	NetworkPassphrase string
	Issuer            string // the claim issuer contract, a C address
	Identity          string // the holder's identity, a C or G address
	Topic             uint32
}

// EncodeData lays out d the way OpenZeppelin's encode_claim_data_expiration does:
// created (8 bytes), valid until (8 bytes), then the payload.
func EncodeData(d Data) ([]byte, error) {
	if d.ValidUntil <= d.CreatedAt {
		return nil, fmt.Errorf("claim: valid until (%d) must be after created at (%d)", d.ValidUntil, d.CreatedAt)
	}
	out := make([]byte, 0, 16+len(d.Payload))
	out = binary.BigEndian.AppendUint64(out, d.CreatedAt)
	out = binary.BigEndian.AppendUint64(out, d.ValidUntil)
	return append(out, d.Payload...), nil
}

// DecodeData is the inverse of EncodeData.
func DecodeData(b []byte) (Data, error) {
	if len(b) < 16 {
		return Data{}, fmt.Errorf("claim: data is %d bytes, need at least 16", len(b))
	}
	return Data{
		CreatedAt:  binary.BigEndian.Uint64(b[:8]),
		ValidUntil: binary.BigEndian.Uint64(b[8:16]),
		Payload:    append([]byte{}, b[16:]...),
	}, nil
}

// Message returns the bytes a claim signature covers. nonce is the issuer's
// current nonce for this identity and topic; it is 0 until the issuer
// invalidates that holder's claims for the first time.
func Message(s Subject, nonce uint32, data []byte) ([]byte, error) {
	out, err := s.prefix(messageDomain)
	if err != nil {
		return nil, err
	}
	out = binary.BigEndian.AppendUint32(out, nonce)
	return append(out, data...), nil
}

// Identifier returns the bytes an issuer contract hashes to record that one
// claim is revoked. Unlike Message it does not include the nonce.
func Identifier(s Subject, data []byte) ([]byte, error) {
	out, err := s.prefix(identifierDomain)
	if err != nil {
		return nil, err
	}
	return append(out, data...), nil
}

// ID returns the key an identity contract stores an issuer's claim for a topic
// under, as OpenZeppelin's generate_claim_id makes it: keccak256 of the
// issuer's address as XDR, then the topic (4 bytes). An identity holds at most
// one claim per issuer and topic, so this finds it without reading the others.
func ID(issuer string, topic uint32) ([32]byte, error) {
	if !strkey.IsValidContractAddress(issuer) {
		return [32]byte{}, fmt.Errorf("claim: issuer %q is not a contract address", issuer)
	}
	addr, err := addressXDR(issuer)
	if err != nil {
		return [32]byte{}, err
	}
	h := sha3.NewLegacyKeccak256()
	h.Write(addr)
	h.Write(binary.BigEndian.AppendUint32(nil, topic))
	var id [32]byte
	h.Sum(id[:0])
	return id, nil
}

// Sign signs a claim and returns the signature data in the layout
// OpenZeppelin's Ed25519 verifier expects: public key (32 bytes), then
// signature (64 bytes).
func Sign(kp *keypair.Full, s Subject, nonce uint32, data []byte) ([]byte, error) {
	msg, err := Message(s, nonce, data)
	if err != nil {
		return nil, err
	}
	sig, err := kp.Sign(msg)
	if err != nil {
		return nil, fmt.Errorf("claim: signing: %w", err)
	}
	pub, err := strkey.Decode(strkey.VersionByteAccountID, kp.Address())
	if err != nil {
		return nil, fmt.Errorf("claim: reading public key: %w", err)
	}
	return append(pub, sig...), nil
}

// prefix is the part Message and Identifier share: domain tag, network id,
// issuer, identity, topic.
func (s Subject) prefix(domain byte) ([]byte, error) {
	if s.NetworkPassphrase == "" {
		return nil, errors.New("claim: network passphrase is required")
	}
	if !strkey.IsValidContractAddress(s.Issuer) {
		return nil, errors.New("claim: issuer must be a contract address (C...)")
	}
	issuer, err := addressXDR(s.Issuer)
	if err != nil {
		return nil, fmt.Errorf("claim: issuer: %w", err)
	}
	identity, err := addressXDR(s.Identity)
	if err != nil {
		return nil, fmt.Errorf("claim: identity: %w", err)
	}
	networkID := network.ID(s.NetworkPassphrase)

	out := append([]byte{domain}, networkID[:]...)
	out = append(out, issuer...)
	out = append(out, identity...)
	return binary.BigEndian.AppendUint32(out, s.Topic), nil
}

// addressXDR encodes a C or G address as Soroban's Address::to_xdr does:
// an ScVal holding the address.
//
// The error never includes the input, which might be a secret key pasted
// into the wrong field.
func addressXDR(address string) ([]byte, error) {
	var sc xdr.ScAddress
	switch {
	case strkey.IsValidContractAddress(address):
		raw, err := strkey.Decode(strkey.VersionByteContract, address)
		if err != nil {
			return nil, errors.New("invalid contract address")
		}
		var id xdr.ContractId
		copy(id[:], raw)
		sc = xdr.ScAddress{Type: xdr.ScAddressTypeScAddressTypeContract, ContractId: &id}
	case strkey.IsValidEd25519PublicKey(address):
		id, err := xdr.AddressToAccountId(address)
		if err != nil {
			return nil, errors.New("invalid account address")
		}
		sc = xdr.ScAddress{Type: xdr.ScAddressTypeScAddressTypeAccount, AccountId: &id}
	default:
		return nil, errors.New("must be a contract (C...) or account (G...) address")
	}
	return xdr.ScVal{Type: xdr.ScValTypeScvAddress, Address: &sc}.MarshalBinary()
}
