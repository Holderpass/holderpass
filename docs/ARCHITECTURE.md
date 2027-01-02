# Architecture

Written 20 December 2026 from the code as built. A one-page version of the decisions an agent must
not break is [`ARCHITECTURE_ESSENTIALS.md`](ARCHITECTURE_ESSENTIALS.md). The folders are in
[`project_structure.md`](project_structure.md). What the product must do is in [`PRD.md`](PRD.md).

## 1. The rule that shapes everything

The token's contracts, not Holderpass, decide who may hold. Holderpass signs a claim and keeps a
list; the chain is the only source of truth about whether a holder is verified, and the screen
re-reads it: a holder's page every time, the list at most a minute later.

| Part | Does | Never does |
|---|---|---|
| **OpenZeppelin's contracts** | check a holder's claims on every transfer | trust Holderpass's list |
| **Issuer contract** (`contracts/issuer`) | accepts claims from allowed keys, refuses expired, cancelled or wrong-topic ones | hold tokens or move money |
| **Signing key** | signs claims | cancel anybody |
| **Cancel key** | cancels one holder | approve, restore, change keys |
| **Owner key** | allows or removes signing keys, restores holders, names the cancel key | live on the server |
| **Issuer's screen** (`holderpass serve`) | signs, keeps the holder list, shows status from the chain | decide whether KYC passed; store documents or names |
| **Investor page** | builds one `add_claim` call and has the holder's wallet sign it | sign anything else; send the claim to any server |

## 2. Tech stack

| Layer | Choice | Why |
|---|---|---|
| Command and service | Go 1.26, `go-stellar-sdk`, standard library HTTP and `html/template` | one binary the issuer downloads and runs; no install step |
| Issuer contract | Rust, `soroban-sdk 28`, `stellar-tokens`, `stellar-access` and `stellar-macros` pinned to 0.8.0 | reuses OpenZeppelin's own claim helpers, so verification matches theirs |
| Investor page | plain JavaScript, `@stellar/stellar-sdk 17`, `@stellar/varial-sdk 7`, bundled by esbuild | wallets only run in a browser; no framework needed for one screen |
| Tests | `go test -race`, `cargo test`, `node --test` | no extra tools |
| Format vectors | a small Rust program (`testdata/oz-vectors`) that prints OpenZeppelin's own answers | the Go tests compare against the real implementation, not our reading of it |
| CI | GitHub Actions: gofmt, vet, `go mod tidy -diff`, tests; contract fmt, clippy, tests, wasm build; page tests and build | actions pinned to commit SHAs |
| Hosting | none for us. The page is on GitHub Pages; the issuer runs the binary themselves | zero cost |

## 3. System overview

```mermaid
flowchart LR
  A[Issuer, in a browser] -->|password| S[holderpass serve, on the issuer's machine]
  S -->|reads and cancels| R[Stellar RPC]
  S -->|asks, if a token is set| T
  S -->|signs claims| H[(holders.json)]
  S -->|link with the claim after #| I[Investor page, static]
  I -->|add_claim, signed by the holder's wallet| R
  R --> C[Issuer contract]
  R --> D[Holder's identity contract]
  T[OpenZeppelin token] -->|asks| V[Identity verifier] --> D --> C
```

There is no Holderpass server. The only thing we host is a static page.

**What the token says.** With `-token` and `-identity-registry`, the screen asks the token about each
holder's wallet (`internal/chain/token.go`). The yes or no is the verifier's `verify_identity`, the
call the token makes during a transfer, so Holderpass does not rebuild the token's rules. `paused`,
`is_frozen` and the registry's `stored_identity` say why, and only after a refusal are the required
claim topics and trusted issuers read, to name what is missing. `internal/desk/token.go` decides
whether that needs the issuer's attention, and `internal/web/token.go` words it and writes the
commands. Every call is a simulation: nothing is signed or sent.

## 4. The claim

- **Data:** 8 bytes created-at, 8 bytes valid-until (Unix seconds, big-endian), then an optional payload. We never put a payload in.
- **Message signed:** `0x01` || network id || issuer contract (XDR) || identity (XDR) || topic (4 bytes) || nonce (4 bytes) || data. This is OpenZeppelin's `build_claim_message`. It is identical in `stellar-tokens` 0.7.2, 0.8.0 and 0.9.0-rc.1.
- **Signature data:** 32-byte public key then 64-byte Ed25519 signature, scheme number 101.
- **Nonce:** read from the issuer contract. Cancelling moves it on, which is why a claim signed before a cancellation stays dead after a restore.

## 5. The issuer contract

| Function | Who signs | Effect |
|---|---|---|
| `allow_key`, `remove_key` | owner | which key may sign for which topic; removing a key invalidates every claim it signed |
| `set_canceller`, `remove_canceller` | owner | names the cancel-only key |
| `cancel(identity, topic, operator)` | owner or canceller | one holder's claims for that topic stop verifying now |
| `restore(identity, topic)` | owner | lets a new claim verify; old ones stay dead |
| `is_claim_valid` | none (called by OpenZeppelin) | panics unless: scheme 101, not cancelled, key allowed, not expired, signature verifies |
| `is_cancelled`, `nonce`, `canceller`, `is_key_allowed` | none | reads |

Errors are 7001 to 7007. A cancelled holder is a persistent entry whose lifetime is extended to
about 120 days when it is set (and only then: reads do not extend it). Soroban archives a
persistent entry whose lifetime runs out. Since Protocol 23 a simulation that touches archived
entries succeeds, answers with the stored values, and lists the entries to restore in the
transaction it returns; sending that transaction restores them first, at the sender's cost. A
transaction that leaves an archived entry out of that list fails. Checked on testnet on 22 Dec 2026
against two contracts whose instance and code had been archived: no error, no restore preamble,
the stored value returned, both entries listed for restoring. The contract test
`a_cancellation_left_alone_past_its_lifetime_still_refuses_a_later_claim` does the same with the
flag itself: after 140 days untouched, a claim signed after the cancellation is still refused as
cancelled, and the flag comes back at the minimum lifetime, which shows it had been archived and
was restored (roadmap 1.6). So the flag is not extended on read; it does not need to be. Claims signed before the cancellation stay dead regardless,
because cancelling moves the nonce on.

## 6. The issuer's service

- **`chain`** is the only code that talks to Stellar RPC. Reads are simulated and never submitted. The issuer's claim on an identity is found the way OpenZeppelin's `verify_identity` finds it: list the ids for the topic, and read only the one `generate_claim_id` makes from this issuer and topic. A cancellation is simulated, then checked, then signed: the service refuses unless the RPC server asked for exactly one permission, for exactly that call, with no sub-calls, and a resource fee of at most 200 XLM (a testnet figure; see [limitations](LIMITATIONS.md)). A network too busy to take it is sent the same transaction again, up to five times. A cancellation that was sent with no word of how it ended comes back with its hash, which the holder's history keeps.
- **`desk`** is the logic. For each holder it asks: cancelled? which claim is installed? is it valid? is a newer one signed here that they have not added? Status (in order of urgency): unknown, locked out, waiting for holder, renewal waiting, renew soon, claim valid, cancelled, and not checked by this load. The list reuses a holder's status for a minute and checks at most 50 holders a load, those waiting longest for a check first, so loading again reaches the rest; a holder's own page always checks; a failed check is never kept, and approving, renewing or cancelling drops the saved status (a per-holder counter stops a check that overlapped the change from being kept). It keeps `holders.json`, written atomically, and holds an operating-system lock on `holders.json.lock` while it runs so a second process on the same file refuses to start.
- **`web`** renders the pages, with a login limited to five wrong passwords a minute for the whole screen, `SameSite=Strict` session cookies, cross-origin protection, a strict content security policy and a 16 kB request limit. One request may ask the network for 2 minutes, after which nothing is signed and unchecked holders are shown as unchecked; a cancellation already started is not stopped. The server gives 30 seconds to receive a request and 5 minutes to answer it, longer than the slowest cancellation.
- **`cmd/holderpass`** reads settings and starts it. Keys come only from the environment. As it starts it asks the network the things that would otherwise surface late: that the RPC server is on testnet (it refuses to start if not), that the issuer contract is there, and that the cancel key is its canceller or owner and has an account. All but the first are warnings, since the network itself may be at fault.

## 7. The investor page

- `claim.js` has everything about a claim and no page code. `wallet.js` connects the wallet. `main.js` is the screen.
- The link's data is in the part after `#`. `parseLink` refuses anything incomplete.
- `lookUp` asks the chain where the claim stands, with no wallet.
- `addClaim` builds the call, simulates it, and calls `checkBeforeSigning`: same source account, one operation, the exact function and arguments, exactly one permission for exactly that call, no sub-invocations, and last a fee of at most 200 XLM, which has its own message. It then refuses if the wallet returns a different transaction from the one it built. If the network answers "try again later", the same signed transaction is sent again, up to five times.

## 7a. The demo page

`demo.html` is a second static page with its own bundle. It never opens a wallet and takes nothing
from a link or a form: it makes its own testnet accounts, funds them from friendbot, and plays both
the company and the investor.

- `src/demo/story.js` is what happens, in order. `chain.js` is the calls to testnet. `signing.js` signs the claim. `page.js` shows the steps.
- Each visit creates its own issuer contract, registries, compliance contract, token and identity from the code in `demo-contracts/`. Nothing is shared between visitors, so no key has to be published and nobody can break it for anyone else.
- Setup is 13 transactions. The contracts are created from several accounts at once, which took 38 seconds in a browser on 24 December 2026, and 53 seconds for the whole story.
- A step that expects a refusal asks the network without sending, and accepts only the token's own error 304. A send that would go through, or fails for any other reason, stops the demo.

## 8. Architecture decisions

| Decision | Reason | Cost |
|---|---|---|
| One repository for the contract, service, page and package | they share test fixtures and versions; one release carries all of it | a contributor sees four languages |
| Go for the service, JavaScript only where a browser requires it | one downloadable binary; the issuer needs no toolchain | the signing format exists in Go and in the contract's Rust, and again in JavaScript for the demo, tested against the same vectors |
| Reuse OpenZeppelin's helpers in the contract | the check cannot drift from theirs | tied to their versions |
| The demo makes a whole token per visit | no published key and nothing shared that a stranger could break | a visitor waits about 40 seconds for setup |
| No database, one JSON file | one issuer, hundreds of holders at most | one process per file (a second refuses to start); no history across machines |
| The chain is the source of truth | the screen cannot say someone is verified when they are not | every page load is network calls |
| Link carries the claim after `#` | the web server never sees it | anyone who sees the link learns the holder was approved |
| A cancel-only key | a key that lives on a server must not be able to approve | one more key to manage |
| Refuse to sign anything unexpected | the RPC server and a link are both outside input | some honest transactions are refused |

## 9. Security

Keys come from the environment and are never written to logs, errors, links or files. Flag-parse
errors do not quote the value, because it could be a secret. The session cookie is HTTP-only and
`SameSite=Strict`; login uses a constant-time comparison, a delay and a limit of five wrong passwords a minute, counted before the password is checked; pages are never cached.
The service listens on `127.0.0.1` and says so loudly if told otherwise. It has not been
independently reviewed.

## 10. Hard questions

### What do you think would break?

- **Lost updates** if two `holderpass serve` processes use one `holders.json` (checked 20 Dec 2026: both succeed, one holder remains). Fixed 21 Dec 2026 with a lock file; a network drive may not honour it.
- **Slow or rate-limited pages** because every holder cost several RPC calls per page load, with no cache, and a holder with many claims cost one more call each (2,001 calls for 2,000 claims, checked 20 Dec 2026). Fixed 21 Dec 2026: the issuer's claim is read by its OpenZeppelin id, two calls whatever the count; the list reuses a check for a minute and checks at most 50 holders a load.
- **The 30-day renewal window** was longer than a short claim, so a 30-day claim showed "Renew" immediately. Fixed 21 Dec 2026: the window is the smaller of 30 days and a third of the claim's length.
- **The contract against newer OpenZeppelin releases.** It is pinned to 0.8.0 with `soroban-sdk 28`, while the SDK and CLI have moved on (CI uses `stellar-cli 30.1.0`).
- **An archived identity contract** reads normally on the screen: checked on testnet on 22 Dec 2026, a read of an archived contract returns its stored values, and the holder's next transaction restores it automatically, at a small cost to them. Nothing for the issuer to do, so the screen shows no extra label.
- **Browser wallets change.** The page depends on one extension's API and name.

### What edge cases are we missing?

Recovery of a lost holder wallet, key rotation without re-approving everybody, several topics
per holder, smart-wallet (C-address) owners, two issuers trusted for one topic, clock differences
between the issuer's machine and the ledger, bulk approval, and a holder file that grows large.

### What is overengineered?

- Mainnet support in the command, untested and described as unsafe. Removed from `serve` on 21 Dec 2026; `sign` keeps it for the wrong-network test.
- A self-hosting path for the investor page that nobody has asked for.
- Two testnet scripts that each take up to an hour on a first run. They are the evidence, so they stay.

Not overengineered although it looks heavy: the format vectors from OpenZeppelin's own code, the
pre-signing checks on both the service and the page, and the "never guess" status.
