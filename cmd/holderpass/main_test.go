package main

import (
	"bytes"
	"crypto/ed25519"
	"encoding/hex"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/holderpass/holderpass/claim"
	"github.com/stellar/go-stellar-sdk/keypair"
)

const (
	issuer   = "CAIRCEIRCEIRCEIRCEIRCEIRCEIRCEIRCEIRCEIRCEIRCEIRCEIRDB3V"
	identity = "GARCEIRCEIRCEIRCEIRCEIRCEIRCEIRCEIRCEIRCEIRCEIRCEIRCFRVX"
)

var now = time.Unix(1_797_000_000, 0)

func TestSignProducesAVerifiableClaim(t *testing.T) {
	kp := keypair.MustRandom()
	var out bytes.Buffer
	args := []string{"sign", "-issuer", issuer, "-identity", identity, "-network", "testnet", "-topic", "7", "-nonce", "3", "-valid-for", "30d"}
	if err := run(args, kp.Seed(), now, &out); err != nil {
		t.Fatal(err)
	}

	var got output
	if err := json.Unmarshal(out.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	data, _ := hex.DecodeString(got.Data)
	sig, _ := hex.DecodeString(got.Signature)

	d, err := claim.DecodeData(data)
	if err != nil {
		t.Fatal(err)
	}
	if d.CreatedAt != 1_797_000_000 || d.ValidUntil != 1_797_000_000+30*86400 {
		t.Fatalf("wrong dates: %+v", d)
	}
	msg, err := claim.Message(claim.Subject{
		NetworkPassphrase: "Test SDF Network ; September 2015",
		Issuer:            issuer, Identity: identity, Topic: 7,
	}, 3, data)
	if err != nil {
		t.Fatal(err)
	}
	if len(sig) != 96 || !ed25519.Verify(sig[:32], msg, sig[32:]) {
		t.Fatal("signature does not verify for the requested network, issuer, identity, topic and nonce")
	}
}

func TestSignRefuses(t *testing.T) {
	seed := keypair.MustRandom().Seed()
	ok := []string{"sign", "-issuer", issuer, "-identity", identity, "-network", "testnet"}
	cases := map[string]struct {
		args []string
		key  string
	}{
		"no command":         {nil, seed},
		"unknown command":    {[]string{"mint"}, seed},
		"no key":             {ok, ""},
		"key is not a seed":  {ok, identity},
		"no network":         {[]string{"sign", "-issuer", issuer, "-identity", identity}, seed},
		"unknown network":    {append(append([]string{}, ok...), "-network", "somenet"), seed},
		"zero validity":      {append(append([]string{}, ok...), "-valid-for", "0d"), seed},
		"negative validity":  {append(append([]string{}, ok...), "-valid-for", "-1d"), seed},
		"junk validity":      {append(append([]string{}, ok...), "-valid-for", "a year"), seed},
		"topic too large":    {append(append([]string{}, ok...), "-topic", "4294967296"), seed},
		"nonce too large":    {append(append([]string{}, ok...), "-nonce", "4294967296"), seed},
		"stray argument":     {append(append([]string{}, ok...), "extra"), seed},
		"secret as identity": {[]string{"sign", "-issuer", issuer, "-identity", seed, "-network", "testnet"}, seed},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			var out bytes.Buffer
			err := run(c.args, c.key, now, &out)
			if err == nil {
				t.Fatal("expected an error")
			}
			if out.Len() != 0 {
				t.Fatalf("printed output despite the error: %s", out.String())
			}
			if strings.Contains(err.Error(), seed) {
				t.Fatal("the error message contains the secret key")
			}
		})
	}
}

func TestParseValidFor(t *testing.T) {
	for in, want := range map[string]time.Duration{"365d": 365 * 24 * time.Hour, "1d": 24 * time.Hour, "90s": 90 * time.Second, "12h": 12 * time.Hour} {
		got, err := parseValidFor(in)
		if err != nil || got != want {
			t.Errorf("%s: got %v, %v", in, got, err)
		}
	}
	for _, in := range []string{"", "d", "0s", "500ms", "36501d", "999999999999d"} {
		if _, err := parseValidFor(in); err == nil {
			t.Errorf("%q was accepted", in)
		}
	}
}

func TestVersionString(t *testing.T) {
	for _, c := range []struct{ stamped, module, want string }{
		{"v0.1.0", "(devel)", "v0.1.0"}, // a release binary
		{"", "v0.1.0", "v0.1.0"},        // go install ...@v0.1.0
		{"", "(devel)", "dev"},          // go build in a checkout
		{"", "", "dev"},
	} {
		if got := versionString(c.stamped, c.module); got != c.want {
			t.Errorf("versionString(%q, %q) = %q, want %q", c.stamped, c.module, got, c.want)
		}
	}
}
