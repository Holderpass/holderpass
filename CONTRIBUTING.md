# Contributing

Thanks for helping. Holderpass has three parts, and you only need the tools for the one you're working on.

| You want to change | Where it lives | You need |
| --- | --- | --- |
| The issuer's screen, the `holderpass` command, claim signing | `cmd/`, `internal/`, `claim/` | Go 1.26 |
| The page investors open | `investor/` | Node 24 |
| The claim issuer contract | `contracts/issuer/` | Rust with the `wasm32v1-none` target, and [stellar-cli](https://developers.stellar.org/docs/tools/cli) |

## Running the tests

None of these need a network connection to Stellar, an account or any keys.

```sh
# Go
go test ./...

# Investor page
cd investor
npm ci
npm test
npm run build

# Contract
cd contracts/issuer
cargo test --locked
cargo fmt -- --check
cargo clippy --all-targets --locked -- -D warnings
stellar contract build
```

CI runs the same things on every pull request.

To try a change on testnet, `./scripts/test-stack.sh` sets up a token with one investor and runs the screen built from your working copy. The contracts it deploys are the compiled ones in `investor/demo-contracts`, so a change to `contracts/issuer` does not show there.

If you changed how claims are signed, verified or cancelled, also run `scripts/check-against-openzeppelin.sh` and `scripts/check-cancel-on-a-real-token.sh`. If you changed what the screen says about a holder and the token, run `scripts/check-what-the-screen-says.sh`. All three deploy OpenZeppelin's contracts to testnet with throwaway accounts and check the real behaviour. They're slow and they aren't part of CI, so say in your pull request whether you ran them.

## Sending a change

- For anything bigger than a small fix, open an issue first so we can agree on the approach before you spend time on it. The [roadmap](ROADMAP.md) shows where the project is going.
- Keep a pull request to one thing.
- Update [ROADMAP.md](ROADMAP.md) in the same pull request: tick what you finished, add what you found. If the change touches no roadmap item, put `Roadmap: none - <reason>` on a line of its own in a commit message. CI checks this.
- If you add, move or remove a file, update [docs/project_structure.md](docs/project_structure.md). If you change a design decision, update [docs/ARCHITECTURE_ESSENTIALS.md](docs/ARCHITECTURE_ESSENTIALS.md).
- A bug fix comes with a test that fails without the fix.
- Say how you checked it. For anything on a screen, add a screenshot.
- Use plain language in anything an issuer or an investor will read. Most of them don't know what Soroban is.

## Things we're strict about

- **No secret keys** in code, tests, logs, error messages or pull requests. Tests generate their own.
- **No personal data.** Not on chain, not in `holders.json`, not in a link, not in a log.
- **The investor page opens a wallet for one call only.** A change that widens what `investor/src/claim.js` will ask somebody to sign needs a very good reason and tests for what it still refuses.
- **When the network doesn't answer, we don't guess.** A holder we couldn't check is shown as unchecked, never as fine.

## Security problems

Please don't open a public issue with the details. See [SECURITY.md](SECURITY.md).
