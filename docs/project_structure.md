# Project structure

The repository as it is on 20 December 2026. Update this file in the same change as any file or
folder is added, moved or removed.

```
holderpass/
  README.md                       what it is, how to run it, what was checked, what you must trust
  ROADMAP.md                      the remaining work, by phase; updated by every contribution
  AGENTS.md                       the rule every coding agent follows
  CLAUDE.md                       how a coding agent works in this repository
  CONTRIBUTING.md  SECURITY.md    for people sending changes, and for people reporting problems
  LICENSE                         MIT
  go.mod  go.sum                  one Go module for the command, the service and the claim package
  .gitattributes  .gitignore

  claim/                          builds and signs claims in OpenZeppelin's exact byte format
    claim.go                      EncodeData, DecodeData, Message, Identifier, Sign
    claim_test.go                 every format checked against output from OpenZeppelin's own code
    testdata/vectors.json         that output, produced by testdata/oz-vectors

  cmd/holderpass/                 the `holderpass` command
    main.go                       `sign` and `version`
    serve.go                      `serve`: reads settings and starts the issuer's screen
    startup.go                    what `serve` checks against the network before anybody needs it
    *_test.go

  internal/chain/                 talks to Stellar RPC: reads the issuer and identity contracts, sends cancellations
    token.go                      asks a token whether it would accept a wallet, and why not
    setup.go                      the network, the issuer contract's owner and canceller, for the checks at startup
    testnet_test.go               reads and cancels a real holder the way the screen does; built only with -tags testnet, run by check-cancel-on-a-real-token.sh
  internal/desk/                  the issuer's work: who is approved, who needs chasing; keeps holders.json
                                  (lock*.go: one process per file, with the code for each operating system;
                                  token.go: the wallet, and whether the token's answer needs a look)
  internal/web/                   the issuer's screen: server-rendered pages, login, security headers
    token.go                      how the token's answer is worded, and the commands that fix it
    pages/*.html  pages/style.css the pages (embedded into the binary)

  contracts/issuer/               the issuer contract: OpenZeppelin's claim checks plus cancel and restore
    src/lib.rs                    the contract
    src/test.rs                   its tests
    Cargo.toml  Cargo.lock

  investor/                       the page an investor opens to add their claim (static, no backend)
    index.html  style.css
    src/claim.js                  everything about a claim; no wallet and no page code, so it runs under node --test
    src/wallet.js                 connects the wallet (Varial, formerly Freighter)
    src/main.js                   the page itself
    demo.html                     the demo: watch a holder refused, verified and cancelled, with no wallet
    src/demo/                     story.js (the steps), chain.js (testnet calls), signing.js, page.js
    demo-contracts/               the compiled contracts the demo creates for each visitor, with their sources
    build.js                      bundles both pages into investor/dist
    test/  testdata/link.json     tests; the link fixture is shared with the Go tests

  testdata/oz-vectors/            a small Rust program that prints OpenZeppelin's own answers for the Go tests to compare with

  scripts/
    check-against-openzeppelin.sh      deploys OpenZeppelin's example issuer to testnet and checks our signatures against it
    test-stack.sh                      one command: a testnet token that trusts a new issuer, one investor approved, the screen running
    check-cancel-on-a-real-token.sh    deploys OpenZeppelin's token, cancels one holder through the screen's code, shows only they are blocked, and reads each step
    check-what-the-screen-says.sh      puts OpenZeppelin's token in each state that stops a holder and compares the screen with it
    check_roadmap.py                   fails CI when a change neither updates ROADMAP.md nor says why not
    test_check_roadmap.py              tests for that check, using throwaway git repositories

  docs/
    PRD.md                        what Holderpass is for and what it must do
    ARCHITECTURE.md               the design in full
    ARCHITECTURE_ESSENTIALS.md    the decisions an agent must not break (one page)
    project_structure.md          this file
    LIMITATIONS.md                what has and has not been checked, and what it cannot do
    THREAT_MODEL.md               what is protected, who attacks, what is left
    ISSUE_PLAN.md                 the contributor issues in the order to open them (none created)
    investor-page.jpg  issuer-screen.jpg   screenshots used in the README

  .github/ISSUE_TEMPLATE/         bug, feature and question forms
  .github/PULL_REQUEST_TEMPLATE.md
  .github/CODEOWNERS              who is asked to review
  .github/dependabot.yml          monthly version updates
  .github/workflows/
    ci.yml                        Go, contract, investor page and roadmap checks on every push and pull request
    pages.yml                     publishes investor/ to GitHub Pages, only if its tests pass
    release.yml                   a v* tag builds the binaries and wasm, tries them on three systems, leaves a draft release
```

## Not in Git (by design)

`holders.json` (a running issuer's list of holders) and its `holders.json.lock`, `.env*`, `*.key`, `bin/`, `dist/`,
`contracts/*/target/`, `investor/node_modules/`, `investor/dist/`.

## Where a new thing goes

| Adding | Put it in |
|---|---|
| a new byte format or signing rule | `claim/`, with a vector from OpenZeppelin's own code in `testdata/oz-vectors` first |
| a new question asked of the chain | `internal/chain/`, then add it to the `Chain` interface in `internal/desk/` and to its fake in the tests |
| a new status or decision about a holder | `internal/desk/`, with a row in its status test table |
| a new page or button on the issuer's screen | `internal/web/` (handler and test) and `internal/web/pages/` |
| a new contract function | `contracts/issuer/src/lib.rs`, with a refusal test for every role that must not call it |
| a change to what the investor page will sign | `investor/src/claim.js` only, with a test for what it still refuses |
| a new command | `cmd/holderpass/` |
