package chain

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/holderpass/holderpass/claim"
	"github.com/stellar/go-stellar-sdk/keypair"
	"github.com/stellar/go-stellar-sdk/network"
	"github.com/stellar/go-stellar-sdk/strkey"
	"github.com/stellar/go-stellar-sdk/txnbuild"
	"github.com/stellar/go-stellar-sdk/xdr"
)

var (
	issuerID   = contractID(1)
	otherID    = contractID(2)
	identityID = contractID(3)
)

func contractID(b byte) string {
	raw := make([]byte, 32)
	raw[31] = b
	return strkey.MustEncode(strkey.VersionByteContract, raw)
}

// fakeRPC is a Stellar RPC server that answers from the functions a test sets.
type fakeRPC struct {
	t        *testing.T
	simulate func(contract, function string, args []xdr.ScVal) map[string]any
	txStatus string
	sent     []string // envelopes given to sendTransaction
	// sendStatus is what sendTransaction answers each time, the last one from then on. PENDING if empty;
	// "NO ANSWER" is a server that fails instead of answering.
	sendStatus []string
}

func (f *fakeRPC) client() *Client {
	srv := httptest.NewServer(http.HandlerFunc(f.serve))
	f.t.Cleanup(srv.Close)
	c, err := New(srv.URL, network.TestNetworkPassphrase, issuerID)
	if err != nil {
		f.t.Fatal(err)
	}
	c.retryWait = 0
	return c
}

func (f *fakeRPC) serve(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ID     json.RawMessage `json:"id"`
		Method string          `json:"method"`
		Params map[string]any  `json:"params"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		f.t.Errorf("bad request: %v", err)
		return
	}
	var result any
	switch req.Method {
	case "simulateTransaction":
		var env xdr.TransactionEnvelope
		if err := xdr.SafeUnmarshalBase64(req.Params["transaction"].(string), &env); err != nil {
			f.t.Errorf("bad envelope: %v", err)
			return
		}
		call := env.Operations()[0].Body.MustInvokeHostFunctionOp().HostFunction.MustInvokeContract()
		contract, err := call.ContractAddress.String()
		if err != nil {
			f.t.Errorf("bad contract address: %v", err)
			return
		}
		result = f.simulate(contract, string(call.FunctionName), call.Args)
	case "getLedgerEntries":
		result = map[string]any{"latestLedger": 10, "entries": []any{map[string]any{
			"xdr": mustB64(f.t, xdr.LedgerEntryData{
				Type:    xdr.LedgerEntryTypeAccount,
				Account: &xdr.AccountEntry{AccountId: xdr.MustAddress(keypair.MustRandom().Address()), SeqNum: 41},
			}),
			"lastModifiedLedgerSeq": 9,
		}}}
	case "getNetwork":
		result = map[string]any{"passphrase": network.TestNetworkPassphrase, "protocolVersion": 27}
	case "sendTransaction":
		f.sent = append(f.sent, req.Params["transaction"].(string))
		status := "PENDING"
		if n := min(len(f.sent), len(f.sendStatus)); n > 0 {
			status = f.sendStatus[n-1]
		}
		if status == "NO ANSWER" {
			http.Error(w, "bad gateway", http.StatusBadGateway)
			return
		}
		result = map[string]any{"status": status, "hash": "abc123", "latestLedger": 10, "latestLedgerCloseTime": "1"}
	case "getTransaction":
		result = map[string]any{"status": f.txStatus, "latestLedger": 11, "latestLedgerCloseTime": "1", "oldestLedgerCloseTime": "1"}
	default:
		f.t.Errorf("unexpected method %s", req.Method)
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]any{"jsonrpc": "2.0", "id": req.ID, "result": result})
}

func mustB64(t *testing.T, v any) string {
	t.Helper()
	s, err := xdr.MarshalBase64(v)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func returns(t *testing.T, v xdr.ScVal) map[string]any {
	return map[string]any{"latestLedger": 10, "results": []any{map[string]any{"xdr": mustB64(t, v)}}}
}

func fails(message string) map[string]any {
	return map[string]any{"latestLedger": 10, "error": message}
}

func u32(n uint32) xdr.ScVal { return u32Val(n) }

func boolean(b bool) xdr.ScVal { return xdr.ScVal{Type: xdr.ScValTypeScvBool, B: &b} }

func vec(items ...xdr.ScVal) xdr.ScVal {
	v := xdr.ScVec(items)
	p := &v
	return xdr.ScVal{Type: xdr.ScValTypeScvVec, Vec: &p}
}

func addr(t *testing.T, s string) xdr.ScVal {
	t.Helper()
	v, err := addressVal(s)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func addressOf(t *testing.T, v xdr.ScVal) string {
	t.Helper()
	s, err := v.MustAddress().String()
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestNonce(t *testing.T) {
	f := &fakeRPC{t: t}
	f.simulate = func(contract, function string, args []xdr.ScVal) map[string]any {
		if contract != issuerID || function != "nonce" || len(args) != 2 ||
			addressOf(t, args[0]) != identityID || args[1].MustU32() != 7 {
			t.Errorf("unexpected call: %s %s %v", contract, function, args)
		}
		return returns(t, u32(3))
	}
	got, err := f.client().Nonce(context.Background(), identityID, 7)
	if err != nil || got != 3 {
		t.Fatalf("Nonce = %d, %v; want 3", got, err)
	}
}

func TestIsCancelled(t *testing.T) {
	for _, want := range []bool{true, false} {
		f := &fakeRPC{t: t}
		f.simulate = func(contract, function string, args []xdr.ScVal) map[string]any {
			if contract != issuerID || function != "is_cancelled" {
				t.Errorf("unexpected call: %s %s", contract, function)
			}
			return returns(t, boolean(want))
		}
		got, err := f.client().IsCancelled(context.Background(), identityID, 1)
		if err != nil || got != want {
			t.Fatalf("IsCancelled = %v, %v; want %v", got, err, want)
		}
	}
}

func TestReadThatFailsIsAnError(t *testing.T) {
	f := &fakeRPC{t: t}
	f.simulate = func(string, string, []xdr.ScVal) map[string]any {
		return fails("HostError: Error(Storage, MissingValue)")
	}
	if _, err := f.client().IsCancelled(context.Background(), identityID, 1); err == nil {
		t.Fatal("a failed read must not look like \"not cancelled\"")
	}
}

func TestIsClaimValid(t *testing.T) {
	cases := []struct {
		name      string
		answer    map[string]any
		want      bool
		wantError bool
	}{
		{"accepted", map[string]any{"latestLedger": 10, "results": []any{map[string]any{"xdr": "AAAAAQ=="}}}, true, false},
		{"refused by the contract", fails("HostError: Error(Contract, #7004)"), false, false},
		{"signature does not verify", fails("HostError: Error(Crypto, InvalidInput)"), false, false},
		{"no such contract", fails("HostError: Error(Storage, MissingValue)"), false, true},
		{"not an issuer contract", fails("HostError: Error(WasmVm, MissingValue)"), false, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := &fakeRPC{t: t}
			f.simulate = func(contract, function string, args []xdr.ScVal) map[string]any {
				if contract != issuerID || function != "is_claim_valid" || len(args) != 5 || args[2].MustU32() != 101 ||
					hex.EncodeToString(args[3].MustBytes()) != "aabb" || hex.EncodeToString(args[4].MustBytes()) != "ccdd" {
					t.Errorf("unexpected call: %s %s %v", contract, function, args)
				}
				return tc.answer
			}
			got, err := f.client().IsClaimValid(context.Background(), identityID, 1, []byte{0xaa, 0xbb}, []byte{0xcc, 0xdd})
			if (err != nil) != tc.wantError || got != tc.want {
				t.Fatalf("got %v, %v; want %v, error=%v", got, err, tc.want, tc.wantError)
			}
		})
	}
}

func TestUnreachableServerIsAnError(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	srv.Close()
	c, err := New(srv.URL, network.TestNetworkPassphrase, issuerID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.IsClaimValid(context.Background(), identityID, 1, []byte{1}, []byte{2}); err == nil {
		t.Fatal("an unreachable server must be an error, not a refused claim")
	}
}

func claimVal(t *testing.T, issuer string, topic uint32, sig, data []byte) xdr.ScVal {
	sym := func(s string) xdr.ScVal {
		v := xdr.ScSymbol(s)
		return xdr.ScVal{Type: xdr.ScValTypeScvSymbol, Sym: &v}
	}
	uri := xdr.ScString("https://example.com")
	m := xdr.ScMap{
		{Key: sym("data"), Val: bytesVal(data)},
		{Key: sym("issuer"), Val: addr(t, issuer)},
		{Key: sym("scheme"), Val: u32(101)},
		{Key: sym("signature"), Val: bytesVal(sig)},
		{Key: sym("topic"), Val: u32(topic)},
		{Key: sym("uri"), Val: xdr.ScVal{Type: xdr.ScValTypeScvString, Str: &uri}},
	}
	p := &m
	return xdr.ScVal{Type: xdr.ScValTypeScvMap, Map: &p}
}

// idOf is the key OpenZeppelin stores an issuer's claim for topic 1 under.
func idOf(t *testing.T, issuer string) xdr.ScVal {
	t.Helper()
	id, err := claim.ID(issuer, 1)
	if err != nil {
		t.Fatal(err)
	}
	return bytesVal(id[:])
}

// The screen finds the issuer's claim the way the token does: it lists the
// ids for the topic and reads only the one made from this issuer and topic.
func TestInstalledClaim(t *testing.T) {
	ours, theirs := idOf(t, issuerID), idOf(t, otherID)
	stored := map[string]xdr.ScVal{
		string(theirs.MustBytes()): claimVal(t, otherID, 1, []byte{1}, []byte{2}),
		string(ours.MustBytes()):   claimVal(t, issuerID, 1, []byte{3}, []byte{4}),
	}
	ask := func(ids ...xdr.ScVal) (*Claim, int) {
		t.Helper()
		calls := 0
		f := &fakeRPC{t: t}
		f.simulate = func(contract, function string, args []xdr.ScVal) map[string]any {
			calls++
			if contract != identityID {
				t.Errorf("asked %s, want the identity contract", contract)
			}
			if function == "get_claim_ids_by_topic" {
				return returns(t, vec(ids...))
			}
			if function != "get_claim" || string(args[0].MustBytes()) != string(ours.MustBytes()) {
				t.Errorf("read a claim that is not this issuer's: %s %v", function, args)
			}
			return returns(t, stored[string(args[0].MustBytes())])
		}
		c, err := f.client().InstalledClaim(context.Background(), identityID, 1)
		if err != nil {
			t.Fatal(err)
		}
		return c, calls
	}

	if c, _ := ask(); c != nil {
		t.Fatalf("no claims at all: got %+v", c)
	}
	if c, calls := ask(theirs); c != nil || calls != 1 {
		t.Fatalf("only another issuer's claim: got %+v after %d calls, want nothing after 1", c, calls)
	}
	c, _ := ask(theirs, ours)
	if c == nil || c.Signature[0] != 3 || c.Data[0] != 4 {
		t.Fatalf("want this issuer's claim, got %+v", c)
	}

	// 2,000 other claims cost nothing extra (on 20 Dec 2026 they cost 2,001 calls).
	many := []xdr.ScVal{}
	for i := range 2000 {
		other := make([]byte, 32)
		other[0], other[1] = byte(i>>8), byte(i)
		many = append(many, bytesVal(other))
	}
	if c, calls := ask(append(many, ours)...); c == nil || calls != 2 {
		t.Fatalf("2,000 other claims: got %+v after %d calls, want this issuer's after 2", c, calls)
	}
}

// If the claim under this issuer's id names someone else, something is wrong
// with the identity contract; that is an error, not "no claim".
func TestInstalledClaimUnderOurIDFromAnotherIssuerIsAnError(t *testing.T) {
	f := &fakeRPC{t: t}
	f.simulate = func(contract, function string, args []xdr.ScVal) map[string]any {
		if function == "get_claim_ids_by_topic" {
			return returns(t, vec(idOf(t, issuerID)))
		}
		return returns(t, claimVal(t, otherID, 1, []byte{1}, []byte{2}))
	}
	if c, err := f.client().InstalledClaim(context.Background(), identityID, 1); err == nil {
		t.Fatalf("got %+v and no error", c)
	}
}

// ---- cancel ----

func simulatedCancel(t *testing.T, fee string, auth ...xdr.SorobanAuthorizationEntry) map[string]any {
	encoded := []string{}
	for _, a := range auth {
		encoded = append(encoded, mustB64(t, a))
	}
	return map[string]any{
		"latestLedger":    10,
		"minResourceFee":  fee,
		"transactionData": mustB64(t, xdr.SorobanTransactionData{}),
		"results":         []any{map[string]any{"xdr": mustB64(t, xdr.ScVal{Type: xdr.ScValTypeScvVoid}), "auth": encoded}},
	}
}

func sourceAuth(t *testing.T, function string, args []xdr.ScVal, subs ...xdr.SorobanAuthorizedInvocation) xdr.SorobanAuthorizationEntry {
	contract := addr(t, issuerID).MustAddress()
	return xdr.SorobanAuthorizationEntry{
		Credentials: xdr.SorobanCredentials{Type: xdr.SorobanCredentialsTypeSorobanCredentialsSourceAccount},
		RootInvocation: xdr.SorobanAuthorizedInvocation{
			Function: xdr.SorobanAuthorizedFunction{
				Type:       xdr.SorobanAuthorizedFunctionTypeSorobanAuthorizedFunctionTypeContractFn,
				ContractFn: &xdr.InvokeContractArgs{ContractAddress: contract, FunctionName: xdr.ScSymbol(function), Args: args},
			},
			SubInvocations: subs,
		},
	}
}

func TestCancelSignsExactlyTheCancelCall(t *testing.T) {
	kp := keypair.MustRandom()
	f := &fakeRPC{t: t, txStatus: "SUCCESS"}
	f.simulate = func(contract, function string, args []xdr.ScVal) map[string]any {
		return simulatedCancel(t, "100000", sourceAuth(t, function, args))
	}
	hash, err := f.client().Cancel(context.Background(), kp, identityID, 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(f.sent) != 1 {
		t.Fatalf("sent %d transactions, want 1", len(f.sent))
	}
	generic, err := txnbuild.TransactionFromXDR(f.sent[0])
	if err != nil {
		t.Fatal(err)
	}
	tx, _ := generic.Transaction()
	if tx.SourceAccount().AccountID != kp.Address() || tx.SequenceNumber() != 42 {
		t.Fatalf("source %s seq %d", tx.SourceAccount().AccountID, tx.SequenceNumber())
	}
	h, err := tx.Hash(network.TestNetworkPassphrase)
	if err != nil {
		t.Fatal(err)
	}
	if len(tx.Signatures()) != 1 || kp.Verify(h[:], tx.Signatures()[0].Signature) != nil {
		t.Fatal("transaction is not signed by the canceller key for testnet")
	}
	if hash != hex.EncodeToString(h[:]) {
		t.Fatalf("returned hash %s is not the hash of what was signed", hash)
	}
	env := tx.ToXDR()
	call := env.Operations()[0].Body.MustInvokeHostFunctionOp().HostFunction.MustInvokeContract()
	if string(call.FunctionName) != "cancel" || len(call.Args) != 3 ||
		addressOf(t, call.Args[0]) != identityID || call.Args[1].MustU32() != 1 || addressOf(t, call.Args[2]) != kp.Address() {
		t.Fatalf("unexpected call %s %v", call.FunctionName, call.Args)
	}
}

func TestCancelErrors(t *testing.T) {
	kp := keypair.MustRandom()
	transfer := xdr.SorobanAuthorizedInvocation{Function: xdr.SorobanAuthorizedFunction{
		Type:       xdr.SorobanAuthorizedFunctionTypeSorobanAuthorizedFunctionTypeContractFn,
		ContractFn: &xdr.InvokeContractArgs{ContractAddress: addr(t, otherID).MustAddress(), FunctionName: "transfer"},
	}}
	cases := []struct {
		name   string
		answer func(function string, args []xdr.ScVal) map[string]any
		want   error
	}{
		{"already cancelled", func(string, []xdr.ScVal) map[string]any { return fails("HostError: Error(Contract, #7005)") }, ErrAlreadyCancelled},
		{"key is not the canceller", func(string, []xdr.ScVal) map[string]any { return fails("HostError: Error(Contract, #7007)") }, ErrNotCanceller},
		{"server quotes a huge fee", func(fn string, a []xdr.ScVal) map[string]any {
			return simulatedCancel(t, "2000000001", sourceAuth(t, fn, a)) // one stroop over 200 XLM
		}, ErrRefusedToSign},
		{"server adds a nested permission", func(fn string, a []xdr.ScVal) map[string]any {
			return simulatedCancel(t, "100000", sourceAuth(t, fn, a, transfer))
		}, ErrRefusedToSign},
		{"server adds a second permission", func(fn string, a []xdr.ScVal) map[string]any {
			return simulatedCancel(t, "100000", sourceAuth(t, fn, a), sourceAuth(t, "transfer", nil))
		}, ErrRefusedToSign},
		{"server asks permission for another function", func(fn string, a []xdr.ScVal) map[string]any {
			return simulatedCancel(t, "100000", sourceAuth(t, "restore", a))
		}, ErrRefusedToSign},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := &fakeRPC{t: t, txStatus: "SUCCESS"}
			f.simulate = func(_, function string, args []xdr.ScVal) map[string]any { return tc.answer(function, args) }
			_, err := f.client().Cancel(context.Background(), kp, identityID, 1)
			if !errors.Is(err, tc.want) {
				t.Fatalf("got %v, want %v", err, tc.want)
			}
			if len(f.sent) != 0 {
				t.Fatal("a transaction was sent")
			}
		})
	}
}

// Testnet's storage fees rose about two hundred times in December 2026, and a first cancellation
// was quoted 117 XLM.
func TestCancelAtHighNetworkFeesIsStillSigned(t *testing.T) {
	f := &fakeRPC{t: t, txStatus: "SUCCESS"}
	f.simulate = func(_, function string, args []xdr.ScVal) map[string]any {
		return simulatedCancel(t, "1173503297", sourceAuth(t, function, args))
	}
	if _, err := f.client().Cancel(context.Background(), keypair.MustRandom(), identityID, 1); err != nil {
		t.Fatal(err)
	}
	if len(f.sent) != 1 {
		t.Fatalf("sent %d transactions, want 1", len(f.sent))
	}
}

func TestCancelThatFailsOnChainIsAnError(t *testing.T) {
	f := &fakeRPC{t: t, txStatus: "FAILED"}
	f.simulate = func(contract, function string, args []xdr.ScVal) map[string]any {
		return simulatedCancel(t, "100000", sourceAuth(t, function, args))
	}
	if _, err := f.client().Cancel(context.Background(), keypair.MustRandom(), identityID, 1); err == nil {
		t.Fatal("a failed transaction was reported as a cancellation")
	}
}

func cancels(t *testing.T, sendStatus ...string) *fakeRPC {
	f := &fakeRPC{t: t, txStatus: "SUCCESS", sendStatus: sendStatus}
	f.simulate = func(_, function string, args []xdr.ScVal) map[string]any {
		return simulatedCancel(t, "100000", sourceAuth(t, function, args))
	}
	return f
}

func TestCancelSendsAgainWhenTheNetworkIsBusy(t *testing.T) {
	f := cancels(t, "TRY_AGAIN_LATER", "TRY_AGAIN_LATER", "PENDING")
	if _, err := f.client().Cancel(context.Background(), keypair.MustRandom(), identityID, 1); err != nil {
		t.Fatal(err)
	}
	if len(f.sent) != 3 || f.sent[0] != f.sent[1] || f.sent[1] != f.sent[2] {
		t.Fatalf("sent %d transactions, want the same one 3 times", len(f.sent))
	}
}

func TestCancelGivesUpOnANetworkThatStaysBusy(t *testing.T) {
	f := cancels(t, "TRY_AGAIN_LATER")
	_, err := f.client().Cancel(context.Background(), keypair.MustRandom(), identityID, 1)
	if err == nil || errors.Is(err, ErrUnconfirmed) || !strings.Contains(err.Error(), "busy") {
		t.Fatalf("got %v, want to be told the network is busy and nothing was taken", err)
	}
	if len(f.sent) != 5 {
		t.Fatalf("sent %d times, want 5", len(f.sent))
	}
}

func TestCancelTheNetworkTurnsDownIsNotSentAgain(t *testing.T) {
	f := cancels(t, "ERROR")
	if _, err := f.client().Cancel(context.Background(), keypair.MustRandom(), identityID, 1); err == nil {
		t.Fatal("a refused transaction was reported as a cancellation")
	}
	if len(f.sent) != 1 {
		t.Fatalf("sent %d times, want 1", len(f.sent))
	}
}

// The hash is all there is to look it up by, so it must come back with the error.
func TestCancelThatIsNotConfirmedGivesItsHash(t *testing.T) {
	for name, f := range map[string]*fakeRPC{
		"the network never says":  cancels(t),
		"the send gets no answer": cancels(t, "NO ANSWER"),
	} {
		t.Run(name, func(t *testing.T) {
			f.t, f.txStatus = t, "NOT_FOUND"
			ctx, stop := context.WithTimeout(context.Background(), 2*time.Second)
			defer stop()
			hash, err := f.client().Cancel(ctx, keypair.MustRandom(), identityID, 1)
			if !errors.Is(err, ErrUnconfirmed) || len(hash) != 64 {
				t.Fatalf("got hash %q and %v, want the hash and ErrUnconfirmed", hash, err)
			}
		})
	}
}
