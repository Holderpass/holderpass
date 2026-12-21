# Issue plan

A plan for contributor issues, by roadmap phase. **No issue has been created.** Each is
independent of the others, small, and says exactly what done looks like. Issues are opened when
there are people to work on them, a few at a time, so that none sits stale.

Each issue, when it is written, has: the phase, why it matters in one sentence, the files to touch,
what "done" means, and the check to run (`go test -race ./...`, `npm test`, `cargo test`). Template:

> **Phase N: title.** What is wrong or missing, in plain words, and who it affects.
> **Where:** the files. **Done when:** a test that fails before the change and passes after.
> **Not part of this:** what to leave alone. **Roadmap:** the item to tick.

## Counts

| Phase | Items | Issues to open | Good first issues |
|---|---|---|---|
| 0 Easy to enter | 8 | 4 | 4 |
| 1 Truth under load | 9 | 8 | 4 |
| 2 OpenZeppelin moves | 5 | 2 | 0 |
| 3 Investor on a phone | 4 | 2 | 0 |
| 4 Weekly running | 6 | 4 | 2 |
| 5 Proof | 4 | 3 | 1 |
| 6 Teams | 4 | 0 | 0 |
| 7 Mainnet | 5 | 0 | 0 |
| **Total** | | **23** | **11** |

## Phase 0: easy to enter (4)

1. **Issue forms for bugs, features and questions** (S). `.github/ISSUE_TEMPLATE/`. Done when each form asks what the reader needs to reproduce. *Good first issue.*
2. **A pull request template** (S). Asks which roadmap item the change ticks and which checks were run. *Good first issue.*
3. **A CODEOWNERS file** (S). *Good first issue.*
4. **Dependabot for Go, npm, Cargo and Actions** (S). Done when the roadmap check treats a Dependabot pull request the way the README says. *Good first issue.*

## Phase 1: truth under load (8)

5. **A lock file so two processes cannot share `holders.json`** (M). Done on 21 Dec 2026 (roadmap 1.1); not an issue any more. 
6. **The renewal window for short claims** (S). Done on 21 Dec 2026 (roadmap 1.2); not an issue any more.
7. **Cap the RPC calls per page** (M). Done on 21 Dec 2026 (roadmap 1.3); not an issue any more.
8. **Stop after a fixed number of claims on one identity** (S). Done another way on 21 Dec 2026 (roadmap 1.4): the issuer's claim is read by its id, so there is nothing to stop; not an issue any more.
9. **Show an archived identity contract on the screen** (M). Checked on 22 Dec 2026 (roadmap 1.5): it reads normally and restores itself on the holder's next transaction, so nothing to show; not an issue any more.
10. **Limit failed logins** (S). Done on 21 Dec 2026 (roadmap 1.7); not an issue any more.
11. **A `Secure` cookie behind a TLS proxy** (S). Done on 21 Dec 2026 (roadmap 1.8); not an issue any more.
12. **Fail clearly when `serve` is given mainnet** (S). Done on 21 Dec 2026 (roadmap 1.9); not an issue any more.

(1.3 caching and 1.6 the cancelled flag's lifetime are bigger and need a decision first; they are
written up as discussions before they become issues.)

## Phase 2: OpenZeppelin moves (2)

13. **Run the contract tests against OpenZeppelin 0.9** when it is stable and report what changes (M).
14. **Check Holderpass's claims against BootNode's registry** (M).

## Phase 3: investor on a phone (2)

15. **Put the wallet behind one small interface** (M). Done when the page's tests pass with a fake wallet.
16. **A QR code for the investor link on the issuer's screen** (M).

## Phase 4: weekly running (4)

17. **A guide for what an issuer does when a holder loses their wallet** (S). Docs only. *Good first issue.*
18. **A command that backs up and restores `holders.json`** (S). *Good first issue.*
19. **A guide and command for key rotation** (M).
20. **Approve several holders at once from a file of identity addresses** (M).

## Phase 5: proof (3)

21. **One command that runs the story on testnet and prints what happened** (M).
22. **Generate the test counts in the README** (S). *Good first issue.*
23. **Run the testnet scripts on a schedule in CI** (L). Needs a decision about throwaway funding first.

## Held back

| Item | Why it waits |
|---|---|
| 1.3, 1.6 | need a decision or an investigation first |
| 2.3, 2.4 | depend on 2.1 and 2.2 |
| 3.2, 3.4 | a wallet and a smart-wallet design must be chosen |
| 4.1, 4.2 | reminders need a delivery choice; "hold" changes the contract and both testnet scripts |
| Phases 6 and 7 | wait for a real issuer asking for them |

## Rules for issues

- One thing per issue; an issue that needs another issue first is not ready.
- Never an issue to change what the investor page will sign, or the format of a claim, without a maintainer writing the test first.
- No issue asks for anything that costs money or touches mainnet.
