# Issue plan

The remaining work cut into tasks for contributors, in the order to open them. **No issue has been
created.** Issues are opened when there are people to work on them, a few at a time, so that none
sits stale. Finished work is in [`ROADMAP.md`](../ROADMAP.md), not here.

Each issue, when it is written, has: the roadmap item, why it matters in one sentence, the files to
touch, what "done" means, and the check to run (`go test -race ./...`, `npm test`, `cargo test`).
Template:

> **Item N.N: title.** What is wrong or missing, in plain words, and who it affects.
> **Where:** the files. **Done when:** a test that fails before the change and passes after.
> **Not part of this:** what to leave alone. **Roadmap:** the item to tick.

To see a change on testnet, `./scripts/test-stack.sh` sets up a token, an investor and the screen.

## Open first (8)

| Task | Where | Done when | Roadmap | Size |
|---|---|---|---|---|
| **Show how to restore a cancelled holder** *(good first issue)* | `internal/web/` | a cancelled holder's page shows the `restore` call with issuer, identity and topic filled in, and says only the owner can run it; a web test covers it. The owner key never enters Holderpass | 4.7 | S |
| **Back up and restore `holders.json`** *(good first issue)* | `cmd/holderpass/`, `internal/desk/` | a command writes a copy while the screen is stopped; a restore refuses a file for another issuer or network; tests cover both | 4.6 | S |
| **Time limits on the web server** *(good first issue)* | `cmd/holderpass/serve.go` | a request body sent too slowly is closed by the server, shown by a test | 1.16 | S |
| **Guide: a holder loses their wallet** *(good first issue)* | `docs/` | it covers recovering the identity and the balance with real commands, run once on testnet, and says which steps only the token's admin can do | 4.5 | S |
| **Keyboard and screen reader pass** *(good first issue)* | `internal/web/pages/`, `investor/` | every action on both screens works with a keyboard alone; what was found and fixed is listed in the pull request | 4.10 | S |
| **Check our issuer with tokens set up other ways** | `scripts/`, `docs/LIMITATIONS.md` | a written result for BootNode's registry, an OpenZeppelin Wizard export and an IssuerDesk token: trusts our issuer, accepts our claim, refuses after a cancel. Failures are recorded | 2.5, 2.7 | M |
| **Keep the reason for a cancellation** | `internal/desk/`, `internal/web/` | the confirm page asks for a reason and the holder's page shows it; it asks for no personal data; old files still load | 6.1 (the reason) | M |
| **`holderpass list`: who needs chasing** | `cmd/holderpass/`, `internal/desk/` | CSV or JSON with the same statuses as the screen; it can run from a scheduler while the screen is running, without writing to the file | 4.8 | M |

## Next

| Task | Waits for | Done when | Roadmap | Size |
|---|---|---|---|---|
| **Approve several holders from a file** | nothing | a dry run lists what would be signed and signs nothing; bad rows are reported by line | 4.3 | M |
| **Investor page reads the claim by its id** | nothing | the number of network calls does not grow with the number of claims; the refusal tests still pass | 3.6 | S |
| **Run our checks against OpenZeppelin 0.9** | a stable 0.9 release | contract tests, vectors and both testnet scripts pass, or the differences are listed and the pinned version stays | 2.1, 2.2 | M |
| **Testnet scripts on a schedule in CI** | a decision on throwaway funds | a weekly run fails loudly on a real break | 5.3 | L |

## Security sensitive

The maintainer writes or reviews the test first.

| Task | Done when | Roadmap | Size |
|---|---|---|---|
| **Status that matches the token** | given the token's identity registry, the screen says when a wallet is not registered, is registered to another identity, is missing another required claim, or is frozen; a testnet script proves each against the token | 1.15 | L |
| **Show what a new holder still needs** (after the one above) | the holder's page shows the filled-in commands for whatever is missing; the admin's keys never enter Holderpass | 4.11 | M |
| **Cancel a holder who is not on the list** | identity and topic can be typed in, confirmed and cancelled, and it is recorded; same permission checks as today | 4.9 | M |
| **Rotate the signing key** | a guide and a command; a testnet run shows whether old claims stay valid until replaced | 4.4 | M |
| **Decide how a fixed issuer contract replaces a live one** (maintainer only) | a written decision with the cost of each way, and a contract test if code changes | 4.12 | M |

## Waits for a real need

Phones and more wallets (3.1 to 3.4), reminders (4.1), putting a holder on hold (4.2), accounts and a
database (6.2, 6.3), and mainnet (Phase 7).

## Rules for issues

- One thing per issue; an issue that needs another issue first is not ready.
- Never an issue to change what the investor page will sign, or the format of a claim, without a maintainer writing the test first.
- No issue asks for anything that costs money or touches mainnet.
