package claim

import (
	"bytes"
	"crypto/ed25519"
	"encoding/hex"
	"encoding/json"
	"os"
	"strconv"
	"testing"

	"github.com/stellar/go-stellar-sdk/keypair"
)

// vector is one case produced by OpenZeppelin's own code.
// See testdata/oz-vectors at the repository root.
type vector struct {
	Name              string `json:"name"`
	NetworkPassphrase string `json:"networkPassphrase"`
	Issuer            string `json:"issuer"`
	Identity          string `json:"identity"`
	Topic             uint32 `json:"topic"`
	Nonce             uint32 `json:"nonce"`
	CreatedAt         string `json:"createdAt"`
	ValidUntil        string `json:"validUntil"`
	Payload           string `json:"payload"`
	ClaimData         string `json:"claimData"`
	Message           string `json:"message"`
	Identifier        string `json:"identifier"`
	ClaimID           string `json:"claimId"`
}

func (v vector) subject() Subject {
	return Subject{
		NetworkPassphrase: v.NetworkPassphrase,
		Issuer:            v.Issuer,
		Identity:          v.Identity,
		Topic:             v.Topic,
	}
}

func vectors(t *testing.T) []vector {
	t.Helper()
	raw, err := os.ReadFile("testdata/vectors.json")
	if err != nil {
		t.Fatal(err)
	}
	var vs []vector
	if err := json.Unmarshal(raw, &vs); err != nil {
		t.Fatal(err)
	}
	if len(vs) < 9 {
		t.Fatalf("expected at least 9 vectors, got %d", len(vs))
	}
	return vs
}

func unhex(t *testing.T, s string) []byte {
	t.Helper()
	b, err := hex.DecodeString(s)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func u64(t *testing.T, s string) uint64 {
	t.Helper()
	n, err := strconv.ParseUint(s, 10, 64)
	if err != nil {
		t.Fatal(err)
	}
	return n
}

func TestEncodeDataMatchesOpenZeppelin(t *testing.T) {
	for _, v := range vectors(t) {
		t.Run(v.Name, func(t *testing.T) {
			got, err := EncodeData(Data{u64(t, v.CreatedAt), u64(t, v.ValidUntil), unhex(t, v.Payload)})
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(got, unhex(t, v.ClaimData)) {
				t.Fatalf("got  %x\nwant %s", got, v.ClaimData)
			}
		})
	}
}

func TestDecodeDataReadsOpenZeppelinData(t *testing.T) {
	for _, v := range vectors(t) {
		t.Run(v.Name, func(t *testing.T) {
			got, err := DecodeData(unhex(t, v.ClaimData))
			if err != nil {
				t.Fatal(err)
			}
			if got.CreatedAt != u64(t, v.CreatedAt) || got.ValidUntil != u64(t, v.ValidUntil) || !bytes.Equal(got.Payload, unhex(t, v.Payload)) {
				t.Fatalf("got %+v", got)
			}
		})
	}
}

func TestMessageMatchesOpenZeppelin(t *testing.T) {
	for _, v := range vectors(t) {
		t.Run(v.Name, func(t *testing.T) {
			got, err := Message(v.subject(), v.Nonce, unhex(t, v.ClaimData))
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(got, unhex(t, v.Message)) {
				t.Fatalf("got  %x\nwant %s", got, v.Message)
			}
		})
	}
}

func TestIdentifierMatchesOpenZeppelin(t *testing.T) {
	for _, v := range vectors(t) {
		t.Run(v.Name, func(t *testing.T) {
			got, err := Identifier(v.subject(), unhex(t, v.ClaimData))
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(got, unhex(t, v.Identifier)) {
				t.Fatalf("got  %x\nwant %s", got, v.Identifier)
			}
		})
	}
}

func TestIDMatchesOpenZeppelin(t *testing.T) {
	for _, v := range vectors(t) {
		t.Run(v.Name, func(t *testing.T) {
			got, err := ID(v.Issuer, v.Topic)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(got[:], unhex(t, v.ClaimID)) {
				t.Fatalf("got  %x\nwant %s", got, v.ClaimID)
			}
		})
	}
}

func TestIDRefusesAnIssuerThatIsNotAContract(t *testing.T) {
	for _, issuer := range []string{"", "GARCEIRCEIRCEIRCEIRCEIRCEIRCEIRCEIRCEIRCEIRCEIRCEIRCFRVX", "nonsense"} {
		if _, err := ID(issuer, 1); err == nil {
			t.Fatalf("accepted issuer %q", issuer)
		}
	}
}

func TestEncodeDataRejectsExpiryNotAfterCreation(t *testing.T) {
	for _, d := range []Data{{CreatedAt: 10, ValidUntil: 10}, {CreatedAt: 10, ValidUntil: 9}, {}} {
		if _, err := EncodeData(d); err == nil {
			t.Fatalf("accepted created %d, valid until %d", d.CreatedAt, d.ValidUntil)
		}
	}
}

func TestDecodeDataRejectsShortData(t *testing.T) {
	for _, n := range []int{0, 1, 15} {
		if _, err := DecodeData(make([]byte, n)); err == nil {
			t.Fatalf("accepted %d bytes", n)
		}
	}
}

func TestRejectsBadSubjects(t *testing.T) {
	good := vectors(t)[0].subject()
	account := good.Identity
	cases := map[string]func(*Subject){
		"no network":         func(s *Subject) { s.NetworkPassphrase = "" },
		"no issuer":          func(s *Subject) { s.Issuer = "" },
		"issuer is account":  func(s *Subject) { s.Issuer = account },
		"issuer bad check":   func(s *Subject) { s.Issuer = s.Issuer[:55] + "A" },
		"no identity":        func(s *Subject) { s.Identity = "" },
		"identity is secret": func(s *Subject) { s.Identity = keypair.MustRandom().Seed() },
		"identity is junk":   func(s *Subject) { s.Identity = "alice" },
	}
	for name, breakIt := range cases {
		t.Run(name, func(t *testing.T) {
			s := good
			breakIt(&s)
			if _, err := Message(s, 0, make([]byte, 16)); err == nil {
				t.Fatalf("Message accepted %+v", s)
			}
			if _, err := Identifier(s, make([]byte, 16)); err == nil {
				t.Fatalf("Identifier accepted %+v", s)
			}
		})
	}
}

func TestSignIsPublicKeyThenSignature(t *testing.T) {
	kp := keypair.MustRandom()
	v := vectors(t)[0]
	data := unhex(t, v.ClaimData)
	sig, err := Sign(kp, v.subject(), v.Nonce, data)
	if err != nil {
		t.Fatal(err)
	}
	if len(sig) != 96 {
		t.Fatalf("got %d bytes, OpenZeppelin expects 96", len(sig))
	}
	pub := ed25519.PublicKey(sig[:32])
	if !ed25519.Verify(pub, unhex(t, v.Message), sig[32:]) {
		t.Fatal("signature does not verify over OpenZeppelin's message")
	}
}
