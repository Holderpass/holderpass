# Architecture essentials

The decisions that must not be broken by a change. Full reasoning is in
[`ARCHITECTURE.md`](ARCHITECTURE.md). Update this file in the same change as any decision here.

## Roles (never swap them)

- **OpenZeppelin's contracts** decide who may hold a token. **The issuer contract** says whether a claim is acceptable. **Holderpass** signs claims and keeps a list; it is never the authority.
- **Signing key** signs. **Cancel key** cancels, only. **Owner key** manages keys and restores, and never lives on the server.
- **Issuer's screen** reads the chain for status. **Investor page** builds and checks one call.

## Stack

Go 1.26 (`claim`, `internal/chain`, `internal/desk`, `internal/web`, `cmd/holderpass`) | Rust, `soroban-sdk 28`, `stellar-tokens`/`stellar-access`/`stellar-macros` pinned to `=0.8.0` (`contracts/issuer`) | plain JavaScript, `@stellar/stellar-sdk 17`, `@stellar/varial-sdk 7`, esbuild (`investor/`) | GitHub Actions, actions pinned to commit SHAs.

## Invariants

1. **Byte-identical to OpenZeppelin.** `claim` must match `build_claim_message`, `encode_claim_data_expiration`, the identifier format and `generate_claim_id`. A new or changed format needs a vector produced by OpenZeppelin's own code in `testdata/oz-vectors` first.
2. **The chain is the source of truth.** A holder's status is read from the chain. The list may reuse a reading for up to a minute and says so; a holder's own page reads it every time; a load checks at most 50 holders, those waiting longest first; a failed reading is never kept; approving, renewing or cancelling drops the reading for that holder. `holders.json` remembers what we signed, never who is verified.
3. **Never guess.** If the network does not answer, the status is "Could not check", never "Claim valid". A read that fails is an error, never "false". A claim alone never makes a holder "active": registration and freezing are the token's, and the screen reports them only when a token is set.
4. **A claim is signed only after the issuer contract confirms it would accept it** (`Issue` asks `is_claim_valid` first). Nothing is stored otherwise.
5. **No personal data** on chain, in a claim payload, in a link, in a log, or in `holders.json`. The reference field is for a number.
6. **Secrets stay in the environment.** Keys and the password never go into logs, errors, links, files or flag-parse messages (flag errors never quote the value).
7. **The service signs only what it expects.** Before signing a cancellation it checks exactly one permission, for exactly that call, no sub-calls, fee of at most 200 XLM. That limit is for testnet only.
8. **The investor page opens a wallet for exactly one call:** `add_claim` on the identity in the link, with exactly the claim in the link, one permission, no sub-invocations, same source account, fee of at most 200 XLM (testnet only). Anything wider is a vulnerability. Every refusal has a test.
9. **The link carries the claim after `#`,** which browsers do not send to the server hosting the page. Never move it into the path or query.
10. **The cancel key can only cancel.** It cannot approve, restore, allow keys or name another canceller. Each of these has a refusal test.
11. **Cancelling moves the nonce on,** so claims signed before a cancellation stay dead after a restore.
12. **The contract is tested against OpenZeppelin's real token on testnet** (`scripts/check-cancel-on-a-real-token.sh`) whenever claim checking, cancelling or restoring changes.
13. **Testnet only, unaudited.** The README, the page and the screen say so. No mainnet claim without an independent review.
14. **`holders.json` is written atomically** (temp file, sync, rename), is bound to one issuer and network, and is used by one process at a time: the desk holds an operating-system lock on `holders.json.lock` until it closes.
15. **Pinned toolchains and actions.** Do not move `stellar-tokens` or `soroban-sdk` without running both testnet scripts.

16. **The demo page holds only keys it made a moment ago.** It never opens a wallet, and never takes a key or a contract from a link or a form. It shows "refused" only for the token's own error 304.
17. **The token's yes or no is the token's own.** `verify_identity` is asked; its rules are never rebuilt here. Commands that change the token are shown, never run, and no token admin key is read.

## Where things live

| Need | Go to |
|---|---|
| a byte format | `claim/claim.go`; vectors in `claim/testdata/vectors.json` from `testdata/oz-vectors` |
| talking to Stellar | `internal/chain/` only |
| deciding a holder's status | `internal/desk/` |
| the issuer's pages | `internal/web/` and `internal/web/pages/` |
| settings and commands | `cmd/holderpass/` |
| a contract rule | `contracts/issuer/src/lib.rs` and its tests in `src/test.rs` |
| what the investor page will sign | `investor/src/claim.js` |
| the demo | `investor/src/demo/`, `investor/demo-contracts/` |
| proof on testnet | `scripts/check-against-openzeppelin.sh`, `scripts/check-cancel-on-a-real-token.sh` |

## Known limits that shape design

One JSON file, one process. Status costs several RPC calls per holder per page load. Testnet only.
G-address wallets only. Varial (formerly Freighter) only. Pinned to OpenZeppelin 0.8.0. SEP-57 is a Draft.

## Changing a decision here

State the reason in the pull request, update this file and `ARCHITECTURE.md`, and tick or add the
item in `ROADMAP.md`.
