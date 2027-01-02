# Roadmap

Everything that remains before Holderpass can be called finished for what it sets out to do, in
order. Sizes: **S** (an hour or two), **M** (a day), **L** (several days). `[x]` means done and dated.

**Every contribution updates this file** (see [`CLAUDE.md`](CLAUDE.md)): tick what you finished, add
what you discovered, move what you deferred. A change that touches no item says why in a commit
message: `Roadmap: none - <reason>`. CI checks it.

The rest of the documentation: [`PRD`](docs/PRD.md), [`ARCHITECTURE`](docs/ARCHITECTURE.md),
[`ESSENTIALS`](docs/ARCHITECTURE_ESSENTIALS.md), [`structure`](docs/project_structure.md),
[`LIMITATIONS`](docs/LIMITATIONS.md), [`THREAT_MODEL`](docs/THREAT_MODEL.md).

## Where it stands (2 January 2027)

Built, tested, and run on testnet: signing in OpenZeppelin's exact format, the issuer contract with
cancel and restore, the issuer's screen (which can also say what the token would do), the investor
page, the browser demo, tagged releases, and Phase 1. Parts of later phases are done and
ticked below; the rest is not built. Testnet only, unaudited, no outside user yet.

## Phase 0: the project is easy to enter

Documents, checks and housekeeping. Nothing here changes behaviour.

- [x] 0.1 PRD, architecture, essentials, project structure, limitations, threat model (S, 2026-12-20)
- [x] 0.2 AGENTS.md and CLAUDE.md, including the rule that every contribution updates this file (S, 2026-12-20)
- [x] 0.3 CI fails when a change neither updates this file nor says why (S, 2026-12-20)
- [x] 0.4 Issue forms (bug, feature, question) and a pull request template that asks about this file (S, 2026-12-24)
- [x] 0.5 CODEOWNERS (S, 2026-12-24)
- [x] 0.6 Dependabot for Go modules, npm, Cargo and the GitHub Actions pins. Its pull requests will not touch this file, so decide how the roadmap check treats them (S, 2026-12-24)
- [x] 0.7 README: link the documents, show the roadmap rule in CONTRIBUTING (S, 2026-12-20)
- [ ] 0.8 Remove the old `../claims/test/` leftovers from the author's machine so nobody confuses them with the repository (S, local only)
- [x] 0.9 One command brings up a token on testnet that trusts a new issuer, with one investor approved and the screen running, so anyone can try it without copying addresses (M, 2026-12-26: `scripts/test-stack.sh`)

## Phase 1: the screen tells the truth under load and under accident

Problems found by reading the code and trying it, all described in [`LIMITATIONS`](docs/LIMITATIONS.md).

- [x] 1.1 Two processes on one `holders.json` lose updates. Take a lock file for the life of the process and refuse to start if it is held (M, 2026-12-21)
- [x] 1.2 A claim valid for 30 days or less shows "Renew soon" as soon as it is added. Make the renewal window the smaller of 30 days and a third of the claim's length, and test it (S, 2026-12-21)
- [x] 1.3 Status costs several RPC calls per holder per page load. Cache a status for a short time and cap the calls one page may make (M, 2026-12-21: the list reuses a check for a minute and checks at most 50 holders a load; a holder's page always checks)
- [x] 1.4 A holder with thousands of claims costs one call each. Stop after a fixed number and say so on the screen (S, 2026-12-21: done another way. The issuer's claim is read by the id OpenZeppelin stores it under, as the token's own check does, so any number of claims costs two calls and there is nothing to stop)
- [x] 1.5 Show a holder whose identity contract has been archived by the network as such, with what to do (M, 2026-12-22: checked on testnet, no change needed. Reads of two archived contracts returned their stored values with no error, and the transaction that comes back restores them automatically. The screen shows the real status and there is nothing for the issuer to do)
- [x] 1.6 Find out what happens to the cancelled flag after months untouched, with a test that moves the ledger forward past its lifetime. It is extended to about 120 days when set and not when read. Expected, from the testnet reads of 22 Dec 2026 (see 1.5): it still reads "cancelled" because simulation restores it, a transaction that skips restoring it fails, and claims signed before the cancellation stay dead because the nonce moved. Prove it, and extend the flag when it is read if that is what it takes (M, 2026-12-22: the contract test leaves a cancellation untouched for 140 days; the archived flag is restored with its value by the call that needs it, so a claim signed after the cancellation is still refused. No change to the contract)
- [x] 1.7 Limit failed logins (for example five a minute) and test it (S, 2026-12-21: five a minute for the whole screen)
- [x] 1.8 Mark the session cookie `Secure` when the service is told it sits behind a proxy that speaks TLS (S, 2026-12-21: `-behind-tls-proxy`)
- [x] 1.9 Ignore a mainnet setting in `holderpass serve` until Phase 7, or make it fail with a clear message (S, 2026-12-21: it fails and says why; `sign` keeps mainnet for the wrong-network test)
- [x] 1.10 Prove the screen's status reading against a real identity contract on testnet. The testnet scripts sign with `holderpass sign` and do the rest with stellar-cli, so the Go code that finds the issuer's claim (by OpenZeppelin's claim id since 2026-12-21) is tested only against a fake server and OpenZeppelin's vectors. Have `check-cancel-on-a-real-token.sh` read the holder through it before and after the cancel (M, 2026-12-22: the script reads Alice and Bob through `internal/chain` at every step; on testnet the screen's reading matched the token's verdict each time, and asking for a wrong answer fails)
- [x] 1.11 Testnet's storage fees rose about two hundred times, so the 5 XLM fee limit refused an investor's first claim and the screen's Cancel button. Raise it to 200 XLM, give a high fee its own message instead of the scam warning, and test both (S, 2026-12-22: fees returned to normal the same day; the higher limit is for the next time)
- [x] 1.12 Release the fee limit: v0.1.0's binary still has 5 XLM, so it would refuse to cancel if fees rose again (S, 2026-12-24: released in v0.1.1)
- [x] 1.13 With more than 50 holders, the list never reached the later ones unless it was reloaded within a minute, because the first 50 used up every load. Check those waiting longest first, and list the unchecked apart (S, 2026-12-26: released in v0.1.2)
- [x] 1.14 The screen called a holder "Active" after checking only their claim. Say "Claim valid" and what is not checked (S, 2026-12-26: released in v0.1.2)
- [x] 1.15 Match what the token does: given its identity registry, say when a wallet is not registered, is frozen, or is missing a claim on another topic (L, 2026-12-28: `serve -token -identity-registry` and a wallet per holder; the yes or no is the token verifier's own `verify_identity`, compared with OpenZeppelin's token on testnet by `scripts/check-what-the-screen-says.sh`. The compliance contract's transfer rules are not checked. Not in a release yet)
- [x] 1.16 The web server limits only how long request headers may take. Limit the whole request too (S, 2027-01-02: a half-sent request is cut off after 30 seconds and an answer must be written within 5 minutes; a page stops asking the network after 2 minutes and shows what it could not check as not checked, while a cancellation already started runs on. Not in a release yet)
- [x] 1.17 The demo and the investor page offered the lowest network fee, which a busy testnet can leave waiting until it times out, as it did to stellar-cli on 28 December. Offer 10000 stroops, as `scripts/test-stack.sh` does (S, 2026-12-30)
- [x] 1.18 When the network answered "try again later", the investor page told the holder to check their XLM. Send the same signed transaction again, and if it stays busy say that it is busy (S, 2026-12-31)
- [x] 1.19 A link whose contracts are no longer on testnet, which is wiped from time to time, showed "We couldn't check your link" and offered to try again for ever. Say it no longer works and that a new one is needed (S, 2026-12-31)
- [x] 1.20 A network too busy to take a cancellation made the screen's Cancel fail at once. Send the same transaction again, up to five times. No script had run the button's own code on testnet: `check-cancel-on-a-real-token.sh` now cancels through it (S, 2026-12-31)
- [x] 1.21 A cancellation that was sent but not confirmed showed its transaction hash once and left no record of it. Keep it in the holder's history (S, 2026-12-31)
- [x] 1.22 A wrong address on the approve form answered with the network's codes, such as Error(Storage, MissingValue). Say that there is no contract there, or that it is not the kind expected (S, 2026-12-31)
- [x] 1.23 The reference limit counted bytes while the form counts characters, so a shorter reference with accented or non-Latin letters was refused (S, 2026-12-31)

## Phase 2: it keeps working when OpenZeppelin moves

- [ ] 2.1 Build and run the contract tests against OpenZeppelin 0.9 once it is stable, and note any change (M)
- [ ] 2.2 Run `scripts/check-against-openzeppelin.sh` against the 0.9 example issuer (M)
- [ ] 2.3 Run the nightly or weekly check from CI so a break in the pinned versions is seen (L)
- [ ] 2.4 Read the issuer's claim in more than one topic and show them together on the screen (M)
- [ ] 2.5 Check against BootNode's identity registry, which accepts claims signed by an outside issuer (M)
- [ ] 2.6 Rebuild the demo's contracts (`investor/demo-contracts/`) when moving to a new OpenZeppelin version (S)
- [ ] 2.7 Check the issuer against a token set up by OpenZeppelin's Wizard and by IssuerDesk (M)

## Phase 3: the investor can finish on a phone

Today the investor needs Varial (formerly Freighter) on a computer.

```text
┌──────────────────────────────┐
│  You've been verified        │
│                              │
│  Add it with                 │
│  ┌────────────────────────┐  │
│  │  Varial                │  │
│  ├────────────────────────┤  │
│  │  LOBSTR                │  │
│  ├────────────────────────┤  │
│  │  xBull                 │  │
│  └────────────────────────┘  │
│  On a phone? Scan to open    │
└──────────────────────────────┘
```

The page must keep its one rule with every wallet: it only opens a wallet for that exact `add_claim` call.

- [ ] 3.1 Put the wallet behind one small interface so a second wallet is one new file (M)
- [ ] 3.2 A second wallet, with the same refusal tests (L)
- [ ] 3.3 A link that works when opened on a phone and handed to a desktop, for example as a QR code on the issuer's screen (M)
- [ ] 3.4 Smart-wallet (C-address) identities, or a clearer message than "not supported" (L)
- [x] 3.5 Move the investor page from `@stellar/freighter-api`, which its makers have marked deprecated, to `@stellar/varial-sdk`, and try it with the real wallet (M). 2026-12-24: moved, tests pass, and a claim added with the real extension on testnet (transaction 1881567a)
- [ ] 3.6 The investor page reads a holder's claims one by one. Read the issuer's claim by its id, as the screen does (S)

## Phase 4: running it every week

- [ ] 4.1 Renewal reminders to the issuer (M). The reminder says who, and never names a holder

```text
From:    holderpass
Subject: 3 holders need you this week

  customer 119   claim runs out in 6 days    not signed
  customer 204   claim runs out in 11 days   signed, waiting for them
  customer 87    claim runs out in 12 days   not signed

Open the screen: https://kyc.example.com
```

- [ ] 4.2 Put a holder on hold without cancelling (L). Needs a contract change and both testnet scripts
- [ ] 4.3 Approve or renew several holders at once (M)
- [ ] 4.4 Guidance and a command for rotating the signing key (M)
- [ ] 4.5 What an issuer does when a holder loses their wallet (S, a guide first)
- [ ] 4.6 Back up and restore `holders.json` (S)
- [ ] 4.7 A cancelled holder's page shows how the owner restores them (S)
- [ ] 4.8 `holderpass list`: who needs chasing, as CSV or JSON (M)
- [ ] 4.9 Cancel a holder who is not on the list, for when the file is lost or the claim was signed on the command line (M)
- [ ] 4.10 Keyboard and screen reader pass on the screen and the investor page (S)
- [x] 4.11 After 1.15: show the commands for whatever a new holder is still missing (M, 2026-12-28: the holder's page shows the filled-in command to register the wallet or to make the token accept the issuer contract, both run on testnet by `scripts/check-what-the-screen-says.sh`. A claim that must come from somebody else's issuer has no command)
- [ ] 4.12 Decide how a fixed issuer contract would replace a live one (M)
- [x] 4.13 A failed approval redrew the form empty, and a failed renewal from a holder's page landed on the home page. Give back what was typed, and stay on the holder (S, 2026-12-31)
- [x] 4.14 `serve` started without complaint with a cancel key the contract would refuse, or an issuer contract testnet had wiped, so the first sign was a Cancel that did not work. Check both as it starts and warn, and refuse an RPC server on another network (S, 2026-12-31)

## Phase 5: proof anyone can repeat

- [ ] 5.1 One command that runs the whole story on testnet with throwaway accounts and prints what happened (M)
- [~] 5.2 A short recording of the issuer's screen and the investor page (S, made by the maintainer). 2026-12-24: the README has a video of the live demo; the two screens appear in it as still pictures, not yet recorded in use
- [ ] 5.3 The two testnet scripts run in CI on a schedule (L)
- [ ] 5.4 Publish the test counts and what each proves in the README, generated so they cannot go stale (S)
- [x] 5.5 A demo anyone can run in a browser with no wallet: a test token made for that visit, a holder refused, verified, cancelled and refused again (M, 2026-12-24: `demo.html`, run in a browser against testnet in 53 seconds)

## Phase 6: for teams

- [ ] 6.1 Who approved and who cancelled, with a reason (L)
- [ ] 6.2 Accounts instead of one shared password (L)
- [ ] 6.3 A real database in place of `holders.json`, with a way to move over (L)
- [ ] 6.4 KYC provider integrations: the provider suggests and a person decides. No documents or names pass through Holderpass (L)

```text
┌───────────────────────────────────────────┐
│  2 passed their check and need approving  │
│                                           │
│  customer 311   passed today    [Approve] │
│  customer 312   passed today    [Approve] │
│                                           │
│  customer 309   failed a re-check         │
│  They are still active.        [Cancel]   │
└───────────────────────────────────────────┘
```

## Phase 7: mainnet

Only when everything above that is marked needed has been done and a real issuer asks for it.

- [ ] 7.1 An independent security review of the issuer contract (L, needs money and the owner's decision)
- [ ] 7.2 Signing keys in a hardware wallet or a KMS instead of an environment variable (L)
- [ ] 7.3 The investor page tested with every wallet it lists (M)
- [ ] 7.4 Signed release binaries (M)
- [ ] 7.5 A docs site, once there is more than one way to run it (M)
- [ ] 7.6 Let `holderpass serve` accept mainnet again, with a required `-rpc` the issuer trusts (S). It refuses mainnet since 21 Dec 2026 (item 1.9). Set a much lower fee limit for mainnet, in the service and in the investor page (item 1.11)

## Waits for a real need

Not on the list because nobody has hit the problem: hosting for issuers, a mobile app, other
networks, other signature schemes, putting anything beyond the expiry into a claim.

## Not planned

- Doing KYC ourselves. Holderpass carries a decision that an issuer has made.
- Putting names, documents or any other personal data on chain.
- Holding issuers' keys for them.

## Change log

| Date | Change |
|---|---|
| 2027-01-02 | The screen limits how long a request may take, not only its headers: 1.16 done |
| 2026-12-31 | Reference limit counted in characters: 1.23 found and done |
| 2026-12-31 | A wrong address is explained in words: 1.22 found and done |
| 2026-12-31 | `serve` checks its settings against the network as it starts: 4.14 found and done |
| 2026-12-31 | A failed approval keeps what was typed: 4.13 found and done |
| 2026-12-31 | An unconfirmed cancellation is kept in the holder's history: 1.21 found and done |
| 2026-12-31 | The screen's Cancel holds on through a busy network, and is proven on testnet: 1.20 found and done |
| 2026-12-31 | The investor page says when a link's contracts are gone from testnet: 1.19 found and done |
| 2026-12-31 | The investor page sends again when the network is busy: 1.18 found and done |
| 2026-12-30 | The demo and the investor page offer more than the lowest network fee: 1.17 done |
| 2026-12-26 | Version 0.1.2 released with the two screen fixes: 1.13 and 1.14 are now in a download |
| 2026-12-26 | Issue plan rewritten without the finished work, and the tasks that had no item added here: 1.16, 2.7, 3.6, 4.7 to 4.12 |
| 2026-12-26 | `scripts/test-stack.sh` sets up a token, the issuer contract, one investor and the screen with one command: 0.9 done |
| 2026-12-26 | Two faults on the issuer's screen fixed: holders past the 50th are now reached, and "Active" is now "Claim valid": 1.13 and 1.14 done, 1.15 added |
| 2026-12-24 | A short video of the demo added to the README: 5.2 started |
| 2026-12-24 | The current investor page tried with the real Varial wallet on testnet: 3.5 done |
| 2026-12-24 | Version 0.1.1 released with the higher fee limit and the Phase 1 fixes: 1.12 done |
| 2026-12-24 | A demo page with no wallet added: 5.5 done, 2.6 added |
| 2026-12-24 | Investor page moved to `@stellar/varial-sdk`, with tests for the connection checks: 3.5 started |
| 2026-12-24 | Dependency updates merged; building from source now needs Go 1.26; the wallet library is deprecated, so 3.5 added |
| 2026-12-24 | Private vulnerability reporting switched on, topics and the investor page link added (repository settings) |
| 2026-12-24 | Monthly Dependabot updates added, and the roadmap check lets its commits through: 0.6 done |
| 2026-12-24 | CODEOWNERS added: 0.5 done |
| 2026-12-24 | Issue forms and a pull request template added: 0.4 done |
| 2026-12-22 | Fee limit raised for testnet's high fees: 1.11 done, 1.12 added, 7.6 widened; "Where it stands" brought up to date |
| 2026-12-20 | Rewritten into phases; 0.1 to 0.3 and 0.7 done. Earlier content (Works today / Next / Later / Not planned) is folded in and the sketches kept |
