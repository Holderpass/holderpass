package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"time"

	"github.com/holderpass/holderpass/internal/chain"
	"github.com/holderpass/holderpass/internal/desk"
	"github.com/holderpass/holderpass/internal/web"
	"github.com/stellar/go-stellar-sdk/keypair"
	"github.com/stellar/go-stellar-sdk/network"
	"github.com/stellar/go-stellar-sdk/strkey"
)

const serveUsage = `usage: holderpass serve -network testnet -issuer C... [-token C... -identity-registry C...] [-rpc URL] [-data holders.json] [-listen 127.0.0.1:8787] [-investor-page URL] [-behind-tls-proxy]

Runs the issuer's screen. With -token and -identity-registry (the addresses of the
token and of the registry it looks holders up in), the screen also says whether the token would accept each
holder's wallet. -behind-tls-proxy marks the session cookie Secure when
HTTPS ends at a proxy in front of it. Keys and the password are read from the environment:
  HOLDERPASS_SIGNING_KEY     signs claims (S... secret key, allowed on the issuer contract)
  HOLDERPASS_ADMIN_PASSWORD  the password for the screen, 16 characters or more
  HOLDERPASS_CANCELLER_KEY   optional; enables cancelling (S... secret key of the contract's canceller)`

type serveSettings struct {
	network, passphrase, issuer string
	token, registry             string // both set, or neither
	rpc, data, listen           string
	signer, canceller           *keypair.Full
	password                    string
	investorPage                string
	behindTLSProxy              bool
}

// defaultInvestorPage is investor/ as this repository publishes it.
const defaultInvestorPage = "https://holderpass.github.io/holderpass/"

func checkInvestorPage(address string) error {
	u, err := url.Parse(address)
	if err != nil || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return errors.New("-investor-page must be the address where you host the page, like https://kyc.example.com/")
	}
	local := u.Hostname() == "localhost" || u.Hostname() == "127.0.0.1"
	if u.Scheme != "https" && !(u.Scheme == "http" && local) {
		return errors.New("-investor-page must start with https:// (http:// is allowed for localhost)")
	}
	return nil
}

func readServeSettings(args []string, getenv func(string) string) (*serveSettings, error) {
	var s serveSettings
	fs := flag.NewFlagSet("serve", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.StringVar(&s.network, "network", "", "")
	fs.StringVar(&s.issuer, "issuer", "", "")
	fs.StringVar(&s.token, "token", "", "")
	fs.StringVar(&s.registry, "identity-registry", "", "")
	fs.StringVar(&s.rpc, "rpc", "", "")
	fs.StringVar(&s.data, "data", "holders.json", "")
	fs.StringVar(&s.listen, "listen", "127.0.0.1:8787", "")
	fs.StringVar(&s.investorPage, "investor-page", "", "")
	fs.BoolVar(&s.behindTLSProxy, "behind-tls-proxy", false, "")
	// flag's own errors quote the offending value, which could be a secret.
	if err := fs.Parse(args); err != nil || fs.NArg() != 0 {
		return nil, errors.New("could not read the arguments\n" + serveUsage)
	}

	switch s.network {
	case "testnet":
		s.passphrase = network.TestNetworkPassphrase
		if s.rpc == "" {
			s.rpc = "https://soroban-testnet.stellar.org"
		}
		if s.investorPage == "" {
			s.investorPage = defaultInvestorPage
		}
		if err := checkInvestorPage(s.investorPage); err != nil {
			return nil, err
		}
	case "mainnet":
		// Not reviewed for real assets. Mainnet comes back with roadmap Phase 7.
		return nil, errors.New("holderpass serve is testnet only: it has not had an independent review for real assets (see ROADMAP.md, Phase 7)")
	default:
		return nil, errors.New("-network must be testnet")
	}
	if !strkey.IsValidContractAddress(s.issuer) {
		return nil, errors.New("-issuer must be the address of your issuer contract (C...)")
	}
	if s.token != "" || s.registry != "" {
		if !strkey.IsValidContractAddress(s.token) || !strkey.IsValidContractAddress(s.registry) {
			return nil, errors.New("-token and -identity-registry go together: the address of the token (C...) and of its identity registry (C...)")
		}
	}

	var err error
	if s.signer, err = keypair.ParseFull(getenv("HOLDERPASS_SIGNING_KEY")); err != nil {
		return nil, errors.New("HOLDERPASS_SIGNING_KEY must be set to a Stellar secret key (S...)")
	}
	if key := getenv("HOLDERPASS_CANCELLER_KEY"); key != "" {
		if s.canceller, err = keypair.ParseFull(key); err != nil {
			return nil, errors.New("HOLDERPASS_CANCELLER_KEY is set, but it is not a Stellar secret key (S...)")
		}
	}
	if s.password = getenv("HOLDERPASS_ADMIN_PASSWORD"); s.password == "" {
		return nil, errors.New("HOLDERPASS_ADMIN_PASSWORD must be set: it is the password for the screen")
	}
	return &s, nil
}

// The limits on one connection to the screen. A cancellation is the slowest answer: loading the account, trying the
// signed transaction, then up to 90 seconds for the network to confirm, each call to the RPC server given 20 seconds.
// writeTimeout is longer than all of that, so that its outcome still reaches the browser.
const (
	headerTimeout = 10 * time.Second
	readTimeout   = 30 * time.Second // the whole request, body included
	writeTimeout  = 5 * time.Minute
	idleTimeout   = 2 * time.Minute
)

func newServer(handler http.Handler) *http.Server {
	return &http.Server{
		Handler: handler, ReadHeaderTimeout: headerTimeout, ReadTimeout: readTimeout,
		WriteTimeout: writeTimeout, IdleTimeout: idleTimeout,
	}
}

func serve(args []string, getenv func(string) string, out io.Writer) error {
	s, err := readServeSettings(args, getenv)
	if err != nil {
		return err
	}
	client, err := chain.New(s.rpc, s.passphrase, s.issuer)
	if err != nil {
		return err
	}
	ctx, stop := context.WithTimeout(context.Background(), setupTimeout)
	defer stop()
	warnings, err := checkSetup(ctx, client, s.passphrase, s.issuer, s.canceller)
	if err != nil {
		return err
	}
	config := desk.Config{
		Path: s.data, Passphrase: s.passphrase, Issuer: s.issuer,
		Signer: s.signer, Canceller: s.canceller, Chain: client,
	}
	if s.token != "" {
		if config.Token, err = client.Token(s.token, s.registry); err != nil {
			return err
		}
	}
	d, err := desk.Open(config)
	if err != nil {
		return err
	}
	handler, err := web.New(web.Config{
		Desk: d, Token: s.password, Issuer: s.issuer, Network: s.network, CanCancel: s.canceller != nil,
		InvestorPage: s.investorPage, BehindTLSProxy: s.behindTLSProxy, Registry: s.registry,
	})
	if err != nil {
		return err
	}

	listener, err := net.Listen("tcp", s.listen)
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "Holderpass is running at http://%s\n", listener.Addr())
	if addr, ok := listener.Addr().(*net.TCPAddr); ok && !addr.IP.IsLoopback() && !s.behindTLSProxy {
		fmt.Fprintln(out, "Warning: it is reachable from other machines and speaks plain HTTP. Put it behind something that does TLS, and start it with -behind-tls-proxy.")
	}
	if s.canceller == nil {
		fmt.Fprintln(out, "Cancelling is off: HOLDERPASS_CANCELLER_KEY is not set.")
	}
	for _, warning := range warnings {
		fmt.Fprintln(out, "Warning:", warning)
	}
	return newServer(handler).Serve(listener)
}
