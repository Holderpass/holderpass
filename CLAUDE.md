# CLAUDE.md

How a coding agent works in this repository. Read `AGENTS.md` first (one rule about how to build),
then this file, then `docs/ARCHITECTURE_ESSENTIALS.md` before changing any code.

## What this is

Holderpass issues, renews and cancels KYC claims for regulated tokens on Stellar (SEP-57, built on
OpenZeppelin's RWA contracts): a Go command and issuer's screen, an issuer contract, and a static
investor page. What it must do: `docs/PRD.md`. How it is built: `docs/ARCHITECTURE.md`. Where files
go: `docs/project_structure.md`.

## Keep ROADMAP.md up to date (every contribution, no exception)

`ROADMAP.md` lists all remaining work to reach 100% readiness, by phase. **Every change that
completes, starts, adds, removes or re-scopes a roadmap item must update `ROADMAP.md` in the same
commit or pull request.** Tick the item and date it, add the item you discovered, move what you
deferred. A change that touches no roadmap item says why on a line of its own in a commit message:
`Roadmap: none - <reason>`. CI enforces this with `scripts/check_roadmap.py`. If you change a file or
folder, update `docs/project_structure.md`; if you change a design decision, update
`docs/ARCHITECTURE_ESSENTIALS.md` and `docs/ARCHITECTURE.md`; if you change behaviour, update the
README and `docs/PRD.md`.

## Commands

```bash
# Go (Go 1.26)
gofmt -l .                      # must print nothing
go vet ./...
go mod tidy -diff
go test -race ./...

# investor page (Node 24)
cd investor && npm ci && npm test && npm run build

# contract (Rust with the wasm32v1-none target, stellar-cli 30)
cd contracts/issuer
cargo fmt -- --check
cargo clippy --all-targets --locked -- -D warnings
cargo test --locked
stellar contract build

# ROADMAP.md updated, or a commit says why not (CI runs both)
python3 scripts/check_roadmap.py origin/main
python3 -m unittest discover -s scripts

# proof on testnet (slow: the first run compiles OpenZeppelin's contracts, up to an hour; uses throwaway accounts)
./scripts/check-against-openzeppelin.sh
./scripts/check-cancel-on-a-real-token.sh
```

On the author's Windows machine run the contract and the scripts in WSL with a separate
`CARGO_TARGET_DIR`, through a login shell (`wsl bash -lc "..."`); `/tmp` in WSL is small.
Do not run several builds or test suites at once; this machine slows to a crawl.

## Rules that do not bend

1. **Match OpenZeppelin byte for byte.** A new format needs a vector from OpenZeppelin's own code first.
2. **The chain is the source of truth.** Never decide a holder is fine from our own file.
3. **Never guess.** A failed read is an error, not "false", not "Active".
4. **No personal data anywhere,** and no secrets in logs, errors, links, files or flag messages.
5. **Do not widen what the investor page will sign** or what the service will sign. Add the refusal test first.
6. **The cancel key can only cancel.**
7. **Prove tests can fail.** Write the test first and see it fail, or break the code on purpose and watch the test notice. Run the whole suite, not a filter, before trusting a result.
8. **A change to claim checking, cancelling or restoring runs both testnet scripts** and says so in the pull request.
9. **Honest wording:** testnet only, unaudited, SEP-57 is a Draft, no claim of users, partners or traction.
10. **No mainnet, nothing that costs money, and no release, tag or publish without the owner's yes.**

## How to work

- **Understand before you build.** Read the code that does something similar and follow its patterns.
- **Small, single-purpose commits** with a message that says what and why. No trailers that name an AI tool as author or co-author. Chain commands with `&&`, never `;`, so a failed test blocks the commit. Push after each commit.
- **Do not add a dependency** without a reason written in the pull request.
- **Wait for CI** before pushing again when its result matters.
- **Stop only the processes you started,** by id.

## When a feature does not fit

If you cannot build something cleanly in the existing structure, stop before writing it and say so,
with the refactor you would recommend (see `AGENTS.md`). Do not bolt it on.
