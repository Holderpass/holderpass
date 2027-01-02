# Product requirements (PRD)

Written 20 December 2026, four days after the project started. It says what Holderpass is for, who
it is for and what it must do, and marks honestly what is built and what is not. The work that
remains is in [`ROADMAP.md`](../ROADMAP.md).

## 1. What we are building

**Holderpass is the issuer's side of KYC for regulated tokens on Stellar.**

Tokens built on OpenZeppelin's Stellar RWA contracts ([SEP-57](https://github.com/stellar/stellar-protocol/blob/master/ecosystem/sep-0057.md))
only let a wallet hold them if a trusted issuer has signed a claim saying the holder passed KYC.
OpenZeppelin ships the contracts that check those claims. Holderpass is for the person who has to
sign them, renew them before they run out, and withdraw one when somebody fails a check.

It has four parts:

1. **An issuer's screen** (`holderpass serve`): approve a holder, see who needs renewing or chasing, cancel somebody.
2. **An investor's page**: they open a link, connect a wallet and add their claim in one step.
3. **An issuer contract**: OpenZeppelin's claim checks plus the ability to cancel one holder without removing the signing key for everyone.
4. **A command and Go package** (`holderpass sign`, `claim`): sign claims in the exact format OpenZeppelin's contracts check.

There is also a [demo](https://holderpass.github.io/holderpass/demo.html): anyone can watch a holder be refused, verified, cancelled and refused again, on testnet, with no wallet. It exists so that someone can see what Holderpass does before setting anything up.

We never do KYC. Holderpass carries a decision that a person or a KYC provider has already made.

## 2. Who it is for

**Primary user (an assumption, not a confirmed customer):** a team that issues a regulated token
on Stellar (fund shares, property, bonds) and has to onboard and maintain holders. The second user
is their investor, who only wants to finish the last step without a terminal.

Be honest about the evidence:

- OpenZeppelin's own guide signs a claim with a Rust command that prints two hex values to paste into a CLI call, one holder at a time, using a published test key (`examples/rwa/README.md`).
- BootNode's strata-vault-kit [issue #238](https://github.com/BootNodeDev/strata-vault-kit/issues/238) (26 Oct 2026) records that no SEP-57 or ERC-3643 identity registry was live on Stellar mainnet and that outside issuers only "sign KYC claims". They chose to ship their own registry and accept claims signed by an outside issuer.
- Two other repositories (DiamondzShadow/diamondz-tokenize-public, Parikshit7319/laissez) each wrote their own claim signing.
- **SEP-57 is a Draft** (status "Draft", version 0.4.0, updated 8 Sep 2026), and OpenZeppelin's latest stable release is v0.8.0 (20 Oct 2026) with release candidates for v0.9.0 since (rc.2 on 30 Dec 2026, claim signing unchanged from rc.1).
- **No named issuer or investor has used Holderpass or asked for it.** BootNode's work is evidence of the problem, not of demand for this tool. Everything about the user is an assumption until a real issuer uses it.

### How the user works today, and what that means

| Today | What the product must do |
|---|---|
| A compliance person decides a holder passed KYC, in their own system | take that decision as a person pressing Approve; never ask for documents or names |
| The holder has an identity contract and only they can add a claim to it | give them a link and a one-button page, or a ready `stellar` command for people who prefer a terminal |
| Claims expire (a year is common) | show who needs renewing, and who has been sent a renewal but has not added it |
| Somebody who passed KYC last year fails a sanctions check today | cancel that one holder at once, without invalidating everyone else's claim |
| The signing key lives on a server | cancel with a second key that can do nothing else, so the owner key stays off the server |
| The network is slow or down | never guess: a holder that could not be checked is shown as unchecked, never as fine; a page stops asking after 2 minutes rather than never answering |

## 3. Goals and non-goals

**Goals**

1. Claims Holderpass signs are accepted by OpenZeppelin's contracts, byte for byte.
2. An issuer can approve, renew and cancel a holder without a terminal.
3. An investor adds their claim with one button and cannot be tricked into signing anything else.
4. No personal data on chain, in a link, in logs or in the issuer's file.
5. Every claim in the README can be repeated by a stranger on testnet.

**Non-goals (out of scope)**

Doing KYC, holding other people's keys, running a hosted service for issuers, mainnet, mobile
wallets, KYC provider integrations, team accounts, any paid service.

## 4. The flow that must be perfect

1. An issuer deploys the issuer contract and says which key may sign claims for which topic.
2. A holder passes KYC elsewhere. The issuer enters the holder's identity contract address and presses **Approve**. Holderpass signs a claim and asks the issuer contract whether it would accept it before keeping it.
3. The issuer sends the holder the link it gives. The link carries the signed claim after the `#`, which browsers do not send to the web server hosting the page.
4. The holder opens the page, which looks the claim up on chain and says where it stands (ready, already added, newer one added, expired, cancelled, invalid, or naming contracts that are no longer on testnet).
5. The holder presses the button. The page builds exactly one `add_claim` call, checks that the transaction and its permissions are that call and nothing else, and only then opens the wallet.
6. If the wallet is also registered with the token and not frozen, it can now receive and send. The issuer's screen shows **Claim valid**, and with a token set it says whether the token would accept the wallet.
7. Thirty days before expiry the screen shows **Renew**. The issuer signs a renewal and sends a new link.
8. If the holder fails a check, the issuer presses **Cancel**. Every claim of theirs from this issuer stops verifying immediately.

## 5. Functional requirements

Status: **Built** (code, tests and a testnet run), **Partial**, **Not built**.

| ID | Requirement | Status |
|---|---|---|
| FR-1 | Sign claims byte-identical to OpenZeppelin's `stellar-tokens` 0.8.0 | Built (`claim/`, vectors from OpenZeppelin's own code) |
| FR-2 | `holderpass sign` command | Built |
| FR-3 | Issuer contract: claim checks, `allow_key`, `remove_key`, `cancel`, `restore`, `set_canceller`, `nonce` | Built (33 contract tests) |
| FR-4 | Cancelling one holder leaves others alone, and restoring does not revive old claims | Built, run on OpenZeppelin's unmodified token on testnet |
| FR-5 | Issuer screen: approve, renew, status table, history, cancel | Built (`holderpass serve`) |
| FR-6 | One password for the screen; a separate cancel-only key; a `Secure` session cookie behind a TLS proxy (`-behind-tls-proxy`) | Built |
| FR-7 | Investor page: look up, connect Varial (formerly Freighter), add one claim | Built, live on GitHub Pages, tried with the real extension on testnet on 24 December 2026, on the current `@stellar/varial-sdk` |
| FR-8 | The page refuses anything that is not exactly one `add_claim` call | Built (tests for each refusal) |
| FR-18 | A demo anyone can run in a browser with no wallet, on a test token made for that visit | Built (`demo.html`, run in a browser against testnet) |
| FR-9 | Status never guesses when the network does not answer | Built |
| FR-19 | With a token set, the screen says whether the token would accept each holder's wallet and why not, and shows the command for what the token's admin can fix | Built, checked against OpenZeppelin's token on testnet (`scripts/check-what-the-screen-says.sh`); not in a release yet |
| FR-10 | Tagged releases with binaries for five systems and the compiled contract | Built (v0.1.2) |
| FR-11 | Check against BootNode's issuer as well as OpenZeppelin's | **Not built** |
| FR-12 | More wallets, phones | **Not built** |
| FR-13 | Renewal reminders (an email or message to the issuer) | **Not built** |
| FR-14 | KYC provider integrations | **Not built** |
| FR-15 | Team accounts, who-approved-whom history, a real database | **Not built** |
| FR-16 | Put a holder on hold without cancelling | **Not built** |
| FR-17 | Mainnet, an independent review | **Not built**, and stated so |

## 6. Rules that do not bend

- **A claim is signed only after the issuer contract confirms it would accept it.**
- **No personal data anywhere.** The "reference" field is for a number, and the screen says so.
- **The investor page opens a wallet for one call only.** It checks the call, its arguments, the source account, the fee (at most 200 XLM, a testnet figure) and that no other permission is attached.
- **The cancel key can only cancel.** It cannot approve, restore or change keys.
- **A holder that could not be checked is never shown as fine.**
- **The signing key and the passwords never appear in logs, errors, links or the file `holders.json`.**
- **Testnet only, unaudited, and the README says so.**
- **No claim of users, partners or traction that does not exist.**

## 7. Non-functional requirements

| Area | Requirement | Where it stands |
|---|---|---|
| Correctness | byte-identical to OpenZeppelin's format | vectors produced by OpenZeppelin's own code; a script checks 9 cases against a deployed OpenZeppelin issuer |
| Cost | zero: no hosted backend, free static hosting, testnet | holds |
| Security | the issuer's screen and keys are local to the issuer; strict security headers; login with a constant-time comparison, a delay and at most five wrong passwords a minute | tested; not independently reviewed |
| Reproducibility | one binary, no Go or Rust needed to run it | releases for Windows, macOS, Linux |
| Compatibility | OpenZeppelin `stellar-tokens` 0.8.0 | the message format is identical in 0.7.2, 0.8.0 and 0.9.0-rc.1; the contract is built and tested against 0.8.0 only |

## 8. Decisions that look like gaps

- **No database.** One JSON file is enough for one issuer's holders today.
- **One shared password.** Putting it behind a VPN or proxy is the issuer's job until team accounts exist.
- **Testnet only.** Mainnet waits for an independent review.
- **The investor page needs a G-address wallet.** Smart wallets come later.

## 9. Acceptance scenarios (all run on testnet)

| | Scenario | Result |
|---|---|---|
| A | OpenZeppelin's example issuer is asked about 9 claims: one valid and eight wrong in different ways | one accepted, eight refused |
| B | A holder who passed KYC is cancelled | their transfers are blocked; another holder's are not |
| C | A renewal job signs the cancelled holder a new claim by mistake | refused |
| D | The holder is restored but still holds only the old claim | blocked; allowed again with a new claim |
| E | A real wallet extension adds a claim from the live page | the token accepts the holder |

## 10. Hard questions

### What do you think would break?

1. **Two copies running against one `holders.json`.** Checked on 20 Dec 2026 with two desks opened on the same file: both reported success and only one holder was on disk, because the second write replaced the first. Fixed on 21 Dec 2026: the desk takes an operating-system lock on `holders.json.lock` for as long as it runs, and a second copy refuses to start and says why.
2. **A claim valid for 30 days or less shows "Renew" the moment it is added.** The 30-day renewal window is longer than the claim. Checked on 20 Dec 2026 with a fresh 30-day claim. Fixed on 21 Dec 2026: the window is 30 days or a third of the claim's length, whichever is shorter, so a fresh 30-day claim shows Active until 10 days are left.
3. **Public RPC servers rate-limit.** Every holder cost several network calls on every page load, plus one per extra claim on their identity contract (2,001 calls for a holder with 2,000 claims, checked on 20 Dec 2026), and holders were checked four at a time with no cache. Fixed on 21 Dec 2026: the issuer's claim is read by the id OpenZeppelin stores it under, as the token does, so a holder costs at most five calls however many claims they hold; the list reuses a check for a minute and checks at most 50 holders a load, showing the rest as not checked yet. A list of hundreds still takes several loads.
4. **An identity contract that nobody touches for a long time can be archived by the network.** Checked on testnet on 22 Dec 2026 with two archived contracts: since Protocol 23 a read returns the stored values and the transaction that comes back restores the archived entries automatically, at a small cost to whoever sends it. So the screen shows an archived holder's real status, and the holder's next transaction restores their identity. The investor page only sends the holder to the issuer if the network asks for a separate restore first, which it now does only in rare cases.
5. **SEP-57 is still a Draft and OpenZeppelin is moving.** The signed message is the same in three releases, but the issuer contract here is built against 0.8.0 only. A token on 0.9 has not been tried.
6. **The signing key is the weak point.** Whoever has it can approve anybody who has an identity contract. The cancel-only key limits the damage of a leak of the server key but does not protect the signing key.
7. **The wallet.** Freighter was renamed Varial this year. The page depends on an extension API that could change again.

### What edge cases are we missing?

- A holder whose wallet is lost: OpenZeppelin has a recovery path, and Holderpass does nothing with it.
- Changing the signing key (rotation): `remove_key` invalidates every claim that key signed, so a rotation means re-approving everyone.
- Several topics for one holder (KYC, accreditation): the code carries a topic per holder, but the screen asks for a topic number (it suggests KYC is usually 1) and has not been tried with several for one holder.
- A holder whose identity contract is owned by a smart wallet (a C address): unsupported, and the page says so.
- Two issuers trusted for the same topic: cancelling here does not stop the other issuer's claim from verifying. Documented.
- The clock: expiry uses the network's ledger time, the status uses the issuer machine's clock.
- A holder's "reference" typed as a name: the screen asks for a number, but nothing stops a name from being stored in `holders.json`.
- Bulk approval and bulk renewal for hundreds of holders.

### What is overengineered?

- **Mainnet code paths.** `holderpass serve -network mainnet` existed (with a required `-rpc`) although the README said do not use mainnet. Since 21 Dec 2026 it refuses, and says it is testnet only until Phase 7. `holderpass sign -network mainnet` still prints a claim, because the testnet check uses one to prove the issuer contract refuses a claim signed for another network.
- **A self-hosting build for the investor page** and a `-investor-page` flag. Nobody has asked to host their own.
- **A three-system release check** for a project with no users yet. It is cheap, and it proves the downloads run, so it stays.
- **A separate cancel key.** More to explain, but it is the one security feature that matters most for a server-held key.

Not overengineered although it looks heavy: the byte vectors from OpenZeppelin's own code, the checks before the wallet opens, and "never guess" statuses.
