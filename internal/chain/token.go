package chain

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/holderpass/holderpass/claim"
	"github.com/stellar/go-stellar-sdk/strkey"
	"github.com/stellar/go-stellar-sdk/xdr"
)

// Verdict is what a token would do if this wallet were sent some of it.
type Verdict int

const (
	// NoVerdict is the zero value: the token was not asked, so nothing is
	// claimed either way.
	NoVerdict Verdict = iota
	// Passes: not paused, not frozen, and the token's verifier accepts the
	// wallet. Rules the token's compliance contract applies to a transfer,
	// such as limits on amounts or holders, are not checked.
	Passes
	// Paused: the token refuses every transfer.
	Paused
	// Frozen: the token has frozen this wallet.
	Frozen
	// NotRegistered: the token's registry has no identity for this wallet.
	NotRegistered
	// OtherIdentity: the registry ties this wallet to another identity
	// contract, so the token does not read the claims on the one asked about.
	OtherIdentity
	// MissingClaim: a claim the token requires is not there, or not valid.
	MissingClaim
	// Refused: the token's verifier refuses the wallet and the reason could
	// not be found.
	Refused
)

// Standing is a Verdict and what is known about why.
type Standing struct {
	Verdict Verdict
	// Identity is the identity contract the token reads for this wallet, set
	// for OtherIdentity.
	Identity string
	// Missing lists the required claims the identity does not have, set for
	// MissingClaim.
	Missing []Missing
	// Topics is the token's claim topics and issuers contract, and Ours the
	// topics it accepts from our issuer contract. Both are set for
	// MissingClaim.
	Topics string
	Ours   []uint32
}

// Missing is one claim topic the token requires and the identity cannot show.
type Missing struct {
	Topic uint32
	// Trusted says the token accepts claims for this topic from our issuer
	// contract. If it does not, no claim signed here can fill the gap.
	Trusted bool
}

// Token reads a SEP-57 token built on OpenZeppelin's RWA contracts, and the
// identity registry it uses. It only reads.
type Token struct {
	client          *Client
	token, registry string
}

// Token returns a reader for the token at token, whose verifier uses the
// identity registry at registry.
func (c *Client) Token(token, registry string) (*Token, error) {
	if !strkey.IsValidContractAddress(token) {
		return nil, errors.New("token must be a contract address (C...)")
	}
	if !strkey.IsValidContractAddress(registry) {
		return nil, errors.New("registry must be a contract address (C...)")
	}
	return &Token{client: c, token: token, registry: registry}, nil
}

// Standing asks what the token would say if wallet were sent some of it, where
// identity is the identity contract we expect the token to read for them.
//
// The yes or no is the token's own: its verifier is asked verify_identity, the
// same call the token makes during a transfer. The other calls find out why.
func (t *Token) Standing(ctx context.Context, wallet, identity string) (Standing, error) {
	account, err := addressVal(wallet)
	if err != nil {
		return Standing{}, fmt.Errorf("wallet: %w", err)
	}

	// The order the token itself checks in.
	paused, err := t.readBool(ctx, "paused")
	if err != nil {
		return Standing{}, err
	}
	if paused {
		return Standing{Verdict: Paused}, nil
	}
	frozen, err := t.readBool(ctx, "is_frozen", account)
	if err != nil {
		return Standing{}, err
	}
	if frozen {
		return Standing{Verdict: Frozen}, nil
	}

	registered, err := t.registeredIdentity(ctx, account)
	if err != nil {
		return Standing{}, err
	}
	verifier, err := t.client.readAddress(ctx, t.token, "identity_verifier")
	if err != nil {
		return Standing{}, err
	}
	accepted, err := t.client.accepts(ctx, verifier, "verify_identity", account)
	if err != nil {
		return Standing{}, err
	}

	switch {
	case registered == "" && accepted:
		return Standing{}, errors.New("the token accepts this wallet but the registry does not know it: check that the registry is the token's")
	case registered == "":
		return Standing{Verdict: NotRegistered}, nil
	case registered != identity:
		return Standing{Verdict: OtherIdentity, Identity: registered}, nil
	case accepted:
		return Standing{Verdict: Passes}, nil
	}

	// The token has said no. If finding out why fails, the no still stands.
	why, err := t.missing(ctx, verifier, identity)
	if err != nil || len(why.Missing) == 0 {
		return Standing{Verdict: Refused}, nil
	}
	why.Verdict = MissingClaim
	return why, nil
}

// registeredIdentity is the identity contract the registry has for account, or
// "" if it has none.
func (t *Token) registeredIdentity(ctx context.Context, account xdr.ScVal) (string, error) {
	resp, _, err := t.client.simulate(ctx, readSource, 0, t.registry, "stored_identity", account)
	if err != nil {
		return "", err
	}
	// The one way stored_identity refuses is that there is no identity.
	if isContractError(resp.Error) {
		return "", nil
	}
	v, err := result("stored_identity", resp)
	if err != nil {
		return "", err
	}
	return addressString("stored_identity", v)
}

// missing finds the topics the token requires for which identity holds no claim
// that a trusted issuer accepts, the way verify_identity decides it. It fills
// in everything a Standing says about a MissingClaim but the Verdict.
func (t *Token) missing(ctx context.Context, verifier, identity string) (Standing, error) {
	topics, err := t.client.readAddress(ctx, verifier, "claim_topics_and_issuers")
	if err != nil {
		return Standing{}, err
	}
	v, err := t.client.read(ctx, topics, "get_claim_topics_and_issuers")
	if err != nil {
		return Standing{}, err
	}
	required, ok := v.GetMap()
	if !ok || required == nil {
		return Standing{}, fmt.Errorf("get_claim_topics_and_issuers: contract returned %s, want a map", v.Type)
	}

	found := Standing{Topics: topics}
	for _, entry := range *required {
		topic, ok1 := entry.Key.GetU32()
		issuers, ok2 := entry.Val.GetVec()
		if !ok1 || !ok2 || issuers == nil {
			return Standing{}, errors.New("get_claim_topics_and_issuers: the contract returned an unexpected shape")
		}
		// A topic nobody is trusted for is skipped by the token too.
		if len(*issuers) == 0 {
			continue
		}
		trusted := make([]string, 0, len(*issuers))
		for _, i := range *issuers {
			address, err := addressString("get_claim_topics_and_issuers", i)
			if err != nil {
				return Standing{}, err
			}
			trusted = append(trusted, address)
		}
		ours := slices.Contains(trusted, t.client.issuer)
		if ours {
			found.Ours = append(found.Ours, uint32(topic))
		}
		has, err := t.hasClaim(ctx, identity, uint32(topic), trusted)
		if err != nil {
			return Standing{}, err
		}
		if !has {
			found.Missing = append(found.Missing, Missing{Topic: uint32(topic), Trusted: ours})
		}
	}
	return found, nil
}

// hasClaim reports whether identity holds a claim for topic that one of issuers
// accepts.
func (t *Token) hasClaim(ctx context.Context, identity string, topic uint32, issuers []string) (bool, error) {
	v, err := t.client.read(ctx, identity, "get_claim_ids_by_topic", u32Val(topic))
	if err != nil {
		return false, err
	}
	ids, ok := v.GetVec()
	if !ok || ids == nil {
		return false, fmt.Errorf("get_claim_ids_by_topic: contract returned %s, want a list", v.Type)
	}
	for _, issuer := range issuers {
		want, err := claim.ID(issuer, topic)
		if err != nil {
			return false, err
		}
		if !hasID(*ids, want[:]) {
			continue
		}
		stored, err := t.client.read(ctx, identity, "get_claim", bytesVal(want[:]))
		if err != nil {
			return false, err
		}
		c, by, err := decodeClaim(stored)
		if err != nil {
			return false, err
		}
		if by != issuer {
			continue
		}
		accepted, err := t.client.claimAccepted(ctx, issuer, identity, topic, c.Scheme, c.Signature, c.Data)
		if err != nil {
			return false, err
		}
		if accepted {
			return true, nil
		}
	}
	return false, nil
}

func (t *Token) readBool(ctx context.Context, function string, args ...xdr.ScVal) (bool, error) {
	v, err := t.client.read(ctx, t.token, function, args...)
	if err != nil {
		return false, err
	}
	b, ok := v.GetB()
	if !ok {
		return false, fmt.Errorf("%s: contract returned %s, want a bool", function, v.Type)
	}
	return b, nil
}

func (c *Client) readAddress(ctx context.Context, contract, function string) (string, error) {
	v, err := c.read(ctx, contract, function)
	if err != nil {
		return "", err
	}
	return addressString(function, v)
}

// accepts calls a function that returns nothing and refuses by failing. It is
// false with no error only when the contract itself said no.
func (c *Client) accepts(ctx context.Context, contract, function string, args ...xdr.ScVal) (bool, error) {
	resp, _, err := c.simulate(ctx, readSource, 0, contract, function, args...)
	if err != nil {
		return false, err
	}
	switch {
	case resp.Error == "":
		return true, nil
	case isContractError(resp.Error):
		return false, nil
	default:
		return false, fmt.Errorf("%s: %s", function, firstLine(resp.Error))
	}
}

func isContractError(message string) bool {
	return strings.Contains(firstLine(message), "Error(Contract,")
}

func addressString(function string, v xdr.ScVal) (string, error) {
	a, ok := v.GetAddress()
	if !ok {
		return "", fmt.Errorf("%s: contract returned %s, want an address", function, v.Type)
	}
	return a.String()
}
