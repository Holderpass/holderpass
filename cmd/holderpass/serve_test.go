package main

import (
	"strings"
	"testing"

	"github.com/stellar/go-stellar-sdk/keypair"
)

func TestServeSettings(t *testing.T) {
	signer, canceller := keypair.MustRandom(), keypair.MustRandom()
	good := map[string]string{
		"HOLDERPASS_SIGNING_KEY":    signer.Seed(),
		"HOLDERPASS_ADMIN_PASSWORD": "correct horse battery staple",
	}
	env := func(m map[string]string) func(string) string { return func(k string) string { return m[k] } }

	s, err := readServeSettings([]string{"-network", "testnet", "-issuer", issuer}, env(good))
	if err != nil {
		t.Fatal(err)
	}
	if s.rpc != "https://soroban-testnet.stellar.org" || s.listen != "127.0.0.1:8787" || s.data != "holders.json" || s.canceller != nil || s.investorPage != "https://holderpass.github.io/holderpass/" || s.behindTLSProxy {
		t.Fatalf("defaults: %+v", s)
	}

	s, err = readServeSettings([]string{"-network", "testnet", "-issuer", issuer, "-behind-tls-proxy"}, env(good))
	if err != nil || !s.behindTLSProxy {
		t.Fatalf("-behind-tls-proxy: %+v, %v", s, err)
	}

	s, err = readServeSettings([]string{"-network", "testnet", "-issuer", issuer, "-token", issuer, "-identity-registry", issuer}, env(good))
	if err != nil || s.token != issuer || s.registry != issuer {
		t.Fatalf("-token and -identity-registry: %+v, %v", s, err)
	}

	for _, page := range []string{"https://kyc.example.com/", "http://localhost:8788/"} {
		s, err := readServeSettings([]string{"-network", "testnet", "-issuer", issuer, "-investor-page", page}, env(good))
		if err != nil || s.investorPage != page {
			t.Fatalf("-investor-page %s: %v", page, err)
		}
	}

	with := map[string]string{"HOLDERPASS_CANCELLER_KEY": canceller.Seed()}
	for k, v := range good {
		with[k] = v
	}
	s, err = readServeSettings([]string{"-network", "testnet", "-issuer", issuer}, env(with))
	if err != nil || s.canceller == nil || s.canceller.Address() != canceller.Address() {
		t.Fatalf("with a canceller key: %+v, %v", s, err)
	}
}

func TestServeRefuses(t *testing.T) {
	seed := keypair.MustRandom().Seed()
	ok := []string{"-network", "testnet", "-issuer", issuer}
	env := func(signing, cancelling, password string) func(string) string {
		return func(k string) string {
			return map[string]string{
				"HOLDERPASS_SIGNING_KEY": signing, "HOLDERPASS_CANCELLER_KEY": cancelling, "HOLDERPASS_ADMIN_PASSWORD": password,
			}[k]
		}
	}
	password := "correct horse battery staple"
	cases := map[string]struct {
		args []string
		env  func(string) string
	}{
		"investor page over http": {append(append([]string{}, ok...), "-investor-page", "http://kyc.example/"), env(seed, "", password)},
		"investor page not a URL": {append(append([]string{}, ok...), "-investor-page", "javascript:alert(1)"), env(seed, "", password)},
		"no network":              {[]string{"-issuer", issuer}, env(seed, "", password)},
		"no issuer":               {[]string{"-network", "testnet"}, env(seed, "", password)},
		"issuer is a wallet":      {[]string{"-network", "testnet", "-issuer", identity}, env(seed, "", password)},
		"secret pasted as issuer": {[]string{"-network", "testnet", "-issuer", seed}, env(seed, "", password)},
		"no signing key":          {ok, env("", "", password)},
		"bad canceller key":       {ok, env(seed, "SNOTAKEY", password)},
		"no password":             {ok, env(seed, "", "")},
		"stray argument":          {append(append([]string{}, ok...), seed), env(seed, "", password)},
		"token without registry":  {append(append([]string{}, ok...), "-token", issuer), env(seed, "", password)},
		"registry without token":  {append(append([]string{}, ok...), "-identity-registry", issuer), env(seed, "", password)},
		"token is a wallet":       {append(append([]string{}, ok...), "-token", identity, "-identity-registry", issuer), env(seed, "", password)},
		"secret pasted as token":  {append(append([]string{}, ok...), "-token", seed, "-identity-registry", issuer), env(seed, "", password)},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := readServeSettings(c.args, c.env)
			if err == nil {
				t.Fatal("expected an error")
			}
			if strings.Contains(err.Error(), seed) {
				t.Fatal("the error message contains a secret key")
			}
		})
	}
}

// The screen has not been reviewed for real assets, so it refuses mainnet
// however completely it is set up, and says why.
func TestServeIsTestnetOnly(t *testing.T) {
	seed := keypair.MustRandom().Seed()
	env := func(k string) string {
		return map[string]string{"HOLDERPASS_SIGNING_KEY": seed, "HOLDERPASS_ADMIN_PASSWORD": "correct horse battery staple"}[k]
	}
	for name, args := range map[string][]string{
		"with an RPC":                     {"-network", "mainnet", "-issuer", issuer, "-rpc", "https://rpc.example"},
		"without an RPC":                  {"-network", "mainnet", "-issuer", issuer},
		"with an investor page":           {"-network", "mainnet", "-issuer", issuer, "-rpc", "https://rpc.example", "-investor-page", "https://kyc.example/"},
		"with the testnet RPC by mistake": {"-network", "mainnet", "-issuer", issuer, "-rpc", "https://soroban-testnet.stellar.org"},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := readServeSettings(args, env)
			if err == nil {
				t.Fatal("serve accepted mainnet")
			}
			if !strings.Contains(err.Error(), "testnet only") {
				t.Fatalf("the refusal does not say why: %v", err)
			}
		})
	}
}
