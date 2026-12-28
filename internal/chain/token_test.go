package chain

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/holderpass/holderpass/claim"
	"github.com/stellar/go-stellar-sdk/keypair"
	"github.com/stellar/go-stellar-sdk/xdr"
)

var (
	tokenID    = contractID(10)
	registryID = contractID(11)
	verifierID = contractID(12)
	topicsID   = contractID(13)
)

// fakeToken answers as a token, its registry, verifier and topic list, plus
// the identity and issuer contracts. The zero value is a token that accepts
// the wallet.
type fakeToken struct {
	paused, frozen bool
	registered     string // "" is not registered
	refuses        bool   // the verifier's answer
	required       map[uint32][]string
	held           map[uint32][]string // topic -> issuers with a claim on the identity
	invalid        map[string]bool     // issuers that no longer accept their claim
	broken         string              // this function cannot be asked
}

func (f *fakeToken) reader(t *testing.T) *Token {
	rpc := &fakeRPC{t: t}
	rpc.simulate = func(contract, function string, args []xdr.ScVal) map[string]any {
		if function == f.broken {
			return fails("HostError: Error(Storage, MissingValue)")
		}
		switch function {
		case "paused":
			return returns(t, boolean(f.paused))
		case "is_frozen":
			return returns(t, boolean(f.frozen))
		case "stored_identity":
			if f.registered == "" {
				return fails("HostError: Error(Contract, #320)")
			}
			return returns(t, addr(t, f.registered))
		case "identity_verifier":
			return returns(t, addr(t, verifierID))
		case "verify_identity":
			if f.refuses {
				return fails("HostError: Error(Contract, #304)")
			}
			return returns(t, xdr.ScVal{Type: xdr.ScValTypeScvVoid})
		case "claim_topics_and_issuers":
			return returns(t, addr(t, topicsID))
		case "get_claim_topics_and_issuers":
			var m xdr.ScMap
			for _, topic := range sortedTopics(f.required) {
				var issuers []xdr.ScVal
				for _, i := range f.required[topic] {
					issuers = append(issuers, addr(t, i))
				}
				m = append(m, xdr.ScMapEntry{Key: u32(topic), Val: vec(issuers...)})
			}
			p := &m
			return returns(t, xdr.ScVal{Type: xdr.ScValTypeScvMap, Map: &p})
		case "get_claim_ids_by_topic":
			topic, _ := args[0].GetU32()
			var ids []xdr.ScVal
			for _, i := range f.held[uint32(topic)] {
				ids = append(ids, idFor(t, i, uint32(topic)))
			}
			return returns(t, vec(ids...))
		case "get_claim":
			want, _ := args[0].GetBytes()
			for topic, issuers := range f.held {
				for _, i := range issuers {
					id, _ := claim.ID(i, topic)
					if string(id[:]) == string(want) {
						return returns(t, claimVal(t, i, topic, []byte("sig"), []byte("data")))
					}
				}
			}
			return fails("HostError: Error(Contract, #1)")
		case "is_claim_valid":
			if f.invalid[contract] {
				return fails("HostError: Error(Contract, #7003)")
			}
			return returns(t, xdr.ScVal{Type: xdr.ScValTypeScvVoid})
		}
		t.Errorf("unexpected call %s", function)
		return fails("unexpected")
	}
	token, err := rpc.client().Token(tokenID, registryID)
	if err != nil {
		t.Fatal(err)
	}
	return token
}

func sortedTopics(m map[uint32][]string) []uint32 {
	var topics []uint32
	for topic := range m {
		topics = append(topics, topic)
	}
	slices.Sort(topics)
	return topics
}

func idFor(t *testing.T, issuer string, topic uint32) xdr.ScVal {
	t.Helper()
	id, err := claim.ID(issuer, topic)
	if err != nil {
		t.Fatal(err)
	}
	return bytesVal(id[:])
}

func TestTokenStanding(t *testing.T) {
	wallet := keypair.MustRandom().Address()
	ours := []string{issuerID}
	cases := []struct {
		name  string
		token fakeToken
		want  Standing
	}{
		{"accepted", fakeToken{registered: identityID}, Standing{Verdict: Passes}},
		{"paused comes first", fakeToken{paused: true, frozen: true, refuses: true}, Standing{Verdict: Paused}},
		{"frozen wallet", fakeToken{frozen: true, registered: identityID}, Standing{Verdict: Frozen}},
		{"not registered", fakeToken{refuses: true}, Standing{Verdict: NotRegistered}},
		{"registered to another identity, even if accepted", fakeToken{registered: otherID},
			Standing{Verdict: OtherIdentity, Identity: otherID}},
		{"our claim not added yet",
			fakeToken{registered: identityID, refuses: true, required: map[uint32][]string{1: ours}},
			Standing{Verdict: MissingClaim, Missing: []Missing{{Topic: 1, Trusted: true}}, Topics: topicsID, Ours: []uint32{1}}},
		{"a second topic is required",
			fakeToken{registered: identityID, refuses: true, required: map[uint32][]string{1: ours, 2: {otherID}},
				held: map[uint32][]string{1: ours}},
			Standing{Verdict: MissingClaim, Missing: []Missing{{Topic: 2, Trusted: false}}, Topics: topicsID, Ours: []uint32{1}}},
		{"a claim the issuer no longer accepts",
			fakeToken{registered: identityID, refuses: true, required: map[uint32][]string{1: ours},
				held: map[uint32][]string{1: ours}, invalid: map[string]bool{issuerID: true}},
			Standing{Verdict: MissingClaim, Missing: []Missing{{Topic: 1, Trusted: true}}, Topics: topicsID, Ours: []uint32{1}}},
		{"a second trusted issuer's claim counts",
			fakeToken{registered: identityID, refuses: true, required: map[uint32][]string{1: {issuerID, otherID}, 2: ours},
				held: map[uint32][]string{1: {otherID}}},
			Standing{Verdict: MissingClaim, Missing: []Missing{{Topic: 2, Trusted: true}}, Topics: topicsID, Ours: []uint32{1, 2}}},
		{"a topic nobody is trusted for is not required",
			fakeToken{registered: identityID, refuses: true, required: map[uint32][]string{3: nil}},
			Standing{Verdict: Refused}},
		{"refused for a reason we cannot find", fakeToken{registered: identityID, refuses: true}, Standing{Verdict: Refused}},
		{"refused and the reason cannot be read",
			fakeToken{registered: identityID, refuses: true, broken: "claim_topics_and_issuers"},
			Standing{Verdict: Refused}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := c.token.reader(t).Standing(context.Background(), wallet, identityID)
			if err != nil {
				t.Fatal(err)
			}
			if got.Verdict != c.want.Verdict || got.Identity != c.want.Identity || got.Topics != c.want.Topics ||
				!slices.Equal(got.Missing, c.want.Missing) || !slices.Equal(got.Ours, c.want.Ours) {
				t.Fatalf("got %+v, want %+v", got, c.want)
			}
		})
	}
}

func TestTokenThatCannotBeAskedIsAnError(t *testing.T) {
	wallet := keypair.MustRandom().Address()
	for _, function := range []string{"paused", "is_frozen", "stored_identity", "identity_verifier", "verify_identity"} {
		t.Run(function, func(t *testing.T) {
			got, err := (&fakeToken{registered: identityID, broken: function}).reader(t).
				Standing(context.Background(), wallet, identityID)
			if err == nil || got.Verdict != NoVerdict {
				t.Fatalf("got %+v, %v; want an error and no verdict", got, err)
			}
		})
	}
}

func TestTokenWithTheWrongRegistryIsAnError(t *testing.T) {
	_, err := (&fakeToken{}).reader(t).Standing(context.Background(), keypair.MustRandom().Address(), identityID)
	if err == nil || !strings.Contains(err.Error(), "registry") {
		t.Fatalf("got %v, want an error about the registry", err)
	}
}

func TestTokenNeedsContractAddresses(t *testing.T) {
	c, err := New("http://localhost", "x", issuerID)
	if err != nil {
		t.Fatal(err)
	}
	for _, pair := range [][2]string{{"", registryID}, {tokenID, "G"}} {
		if _, err := c.Token(pair[0], pair[1]); err == nil {
			t.Fatalf("Token(%q, %q) was accepted", pair[0], pair[1])
		}
	}
}
