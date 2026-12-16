// Command holderpass issues and manages KYC claims for tokens built on
// OpenZeppelin's Stellar RWA contracts.
package main

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"math"
	"os"
	"runtime/debug"
	"strconv"
	"strings"
	"time"

	"github.com/holderpass/holderpass/claim"
	"github.com/stellar/go-stellar-sdk/keypair"
	"github.com/stellar/go-stellar-sdk/network"
)

const usage = `usage: holderpass sign -network testnet|mainnet -issuer C... -identity C...|G... [-topic 1] [-nonce 0] [-valid-for 365d]

The signing key is read from HOLDERPASS_SIGNING_KEY (an S... secret key).

For the issuer's screen, see: holderpass serve
For the version, see: holderpass version`

// version is set when a release binary is built.
var version string

func versionString(stamped, module string) string {
	switch {
	case stamped != "":
		return stamped
	case module != "" && module != "(devel)":
		return module
	default:
		return "dev"
	}
}

// ed25519Scheme is the scheme number OpenZeppelin's issuers use for Ed25519.
const ed25519Scheme = 101

type output struct {
	Issuer     string `json:"issuer"`
	Identity   string `json:"identity"`
	Topic      uint32 `json:"topic"`
	Scheme     uint32 `json:"scheme"`
	ValidUntil string `json:"validUntil"`
	Data       string `json:"data"`
	Signature  string `json:"signature"`
}

func main() {
	var err error
	if len(os.Args) == 2 && os.Args[1] == "version" {
		info, _ := debug.ReadBuildInfo()
		module := ""
		if info != nil {
			module = info.Main.Version
		}
		fmt.Println(versionString(version, module))
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "serve" {
		err = serve(os.Args[2:], os.Getenv, os.Stderr)
	} else {
		err = run(os.Args[1:], os.Getenv("HOLDERPASS_SIGNING_KEY"), time.Now(), os.Stdout)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "holderpass:", err)
		os.Exit(1)
	}
}

func run(args []string, key string, now time.Time, stdout io.Writer) error {
	if len(args) == 0 || args[0] != "sign" {
		return errors.New(usage)
	}
	fs := flag.NewFlagSet("sign", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	net := fs.String("network", "", "")
	issuer := fs.String("issuer", "", "")
	identity := fs.String("identity", "", "")
	topic := fs.Uint64("topic", 1, "")
	nonce := fs.Uint64("nonce", 0, "")
	validFlag := fs.String("valid-for", "365d", "")
	// flag's own errors quote the offending value, which could be a secret.
	if err := fs.Parse(args[1:]); err != nil || fs.NArg() != 0 {
		return errors.New("could not read the arguments\n" + usage)
	}

	var passphrase string
	switch *net {
	case "testnet":
		passphrase = network.TestNetworkPassphrase
	case "mainnet":
		passphrase = network.PublicNetworkPassphrase
	default:
		return errors.New("-network must be testnet or mainnet")
	}
	if *topic > math.MaxUint32 || *nonce > math.MaxUint32 {
		return errors.New("-topic and -nonce must fit in 32 bits")
	}
	validFor, err := parseValidFor(*validFlag)
	if err != nil {
		return err
	}
	kp, err := keypair.ParseFull(key)
	if err != nil {
		return errors.New("HOLDERPASS_SIGNING_KEY must be set to a Stellar secret key (S...)")
	}

	validUntil := now.Add(validFor)
	data, err := claim.EncodeData(claim.Data{CreatedAt: uint64(now.Unix()), ValidUntil: uint64(validUntil.Unix())})
	if err != nil {
		return err
	}
	subject := claim.Subject{NetworkPassphrase: passphrase, Issuer: *issuer, Identity: *identity, Topic: uint32(*topic)}
	sig, err := claim.Sign(kp, subject, uint32(*nonce), data)
	if err != nil {
		return err
	}

	enc := json.NewEncoder(stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(output{
		Issuer:     *issuer,
		Identity:   *identity,
		Topic:      uint32(*topic),
		Scheme:     ed25519Scheme,
		ValidUntil: validUntil.UTC().Format(time.RFC3339),
		Data:       hex.EncodeToString(data),
		Signature:  hex.EncodeToString(sig),
	})
}

// parseValidFor reads a number of days ("365d") or a Go duration ("12h", "90s").
func parseValidFor(s string) (time.Duration, error) {
	const day, max = 24 * time.Hour, 36500
	bad := errors.New("-valid-for must be between 1s and 36500d, for example 365d or 12h")
	if n, ok := strings.CutSuffix(s, "d"); ok {
		days, err := strconv.Atoi(n)
		if err != nil || days < 1 || days > max {
			return 0, bad
		}
		return time.Duration(days) * day, nil
	}
	d, err := time.ParseDuration(s)
	if err != nil || d < time.Second || d > max*day {
		return 0, bad
	}
	return d, nil
}
