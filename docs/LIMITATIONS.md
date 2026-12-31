# Limitations

What Holderpass does not do, and what it does not prove. Written 20 December 2026, updated 31 December 2026. If you are
deciding whether to rely on it, read this before the README.

## What has and has not been checked

| Claim | Evidence | Not shown |
|---|---|---|
| Our claims are byte-identical to OpenZeppelin's | 9 vectors printed by OpenZeppelin's own code, and `scripts/check-against-openzeppelin.sh` against a deployed OpenZeppelin issuer on testnet | `stellar-tokens` versions other than 0.8.0 (the signed message is the same in 0.7.2 and 0.9.0-rc.1 when read from source, but nothing was run against them) |
| Cancelling blocks one holder and not others | `scripts/check-cancel-on-a-real-token.sh`, on OpenZeppelin's unmodified token on testnet, cancelling through the code behind the screen's button (31 Dec 2026) | the same on a token that is not OpenZeppelin's; sending a cancellation again when the network is busy, which has only been tried against a stand-in |
| The investor page adds a claim with a real wallet | tried with the Varial extension (formerly Freighter) on testnet on 24 December 2026, after the move to `@stellar/varial-sdk`, and again on 31 December 2026 with that day's page served from the same computer ([transaction](https://stellar.expert/explorer/testnet/tx/1a2e988b8ca0680be3da166e1b9f10b7f8378ee2ab38bfeef593f1d2eb204bc9)) | any other wallet, phones, smart wallets; sending again when the network is busy and the message for removed contracts did not come up in that run, and are tested against stand-ins only |
| The screen's statuses are right | a table of 15 situations against a fake chain; on testnet, the screen's own reads of a real holder before and after a cancel and a restore (22 Dec 2026); what it says about the token, against what the token does, in each state `scripts/check-what-the-screen-says.sh` sets up (31 Dec 2026) | long holder lists (each load checks at most 50); an archived identity read through the screen's own code (only a read of other archived contracts was tried, 22 Dec 2026) |
| It is secure | strict headers, constant-time login, refusal tests | **no independent review. No audit.** |

## Product limits

- **The demo depends on public testnet.** If friendbot or the RPC server is busy it stops and says so. It takes about a minute. It plays both the company and the investor, so it shows what the contracts do, not the issuer's screen or the wallet step. Its contracts have to be rebuilt by hand when OpenZeppelin's version changes.
- **Testnet only.** `holderpass serve` refuses mainnet. `holderpass sign -network mainnet` still prints a claim, because `scripts/check-against-openzeppelin.sh` uses one to prove the contract refuses a claim signed for another network; the README says not to use it otherwise.
- **The fee limit is 200 XLM, for testnet.** It was 5 XLM until testnet's storage fees rose about two hundred times in December 2026 for part of a day, and both the investor page and the screen's Cancel button would have refused honest transactions. Fees returned to normal the same day, so the higher limit has been tested with the fees quoted then, not against a live network at those fees. It bounds what a dishonest server or a hostile link can make a key pay in fees to 200 XLM of test money. That is far too high for mainnet (roadmap 7.6).
- **SEP-57 is a Draft** and OpenZeppelin's contracts are still changing. A release of either can break Holderpass.
- **Pinned to OpenZeppelin `stellar-tokens` 0.8.0.** A token on 0.9 has not been tried.
- **One issuer, one network, one file.** `holders.json` holds everything and is bound to one issuer contract.
- **One process per file.** A second copy started on the same `holders.json` refuses to start, because two would lose each other's changes. The lock is the operating system's, so it goes away with the process, even after a crash. Two copies on two machines sharing a network drive are not protected: network file systems may not honour the lock.
- **One password.** There are no accounts, roles or record of who approved whom.
- **The investor needs a G-address wallet,** and today that means one browser extension, Varial (formerly Freighter), on a computer. Smart-wallet (C-address) identities are refused.
- **A valid claim is not the whole check.** Without `-token` the screen checks claims only. With it, it also asks whether the token is paused, the wallet frozen, and the verifier willing, but **not the compliance contract's transfer rules** (limits on amounts or holders), nor how much of a balance is frozen.
- **The token check needs the wallet typed in.** The identity registry cannot be searched by identity, so a holder with no wallet recorded is shown as not checked.
- **The token check expects OpenZeppelin's token and identity registry (0.8.0).** A token that lacks `paused`, `is_frozen` or `identity_verifier` shows "could not check". A verifier that decides some other way still gives a true yes or no, but the screen may not be able to say why.
- **The screen reads the claim the token reads.** OpenZeppelin keeps at most one claim per issuer and topic on an identity, under an id made from the two; the screen looks up that id, as the token's check does, and reads nothing else. An identity contract that is not OpenZeppelin's and stores claims some other way is not supported.
- **Up to five RPC calls per holder checked,** about twice that with a token set and more for a holder the token refuses. The token check has been run with two holders, not with 50. The list reuses a check for a minute, so what it shows can be a minute old (it says so), and one load checks at most 50 holders, those waiting longest first; the others are listed as "Not checked yet". A holder's own page always checks now. With more than 50 holders, one load does not show everyone who needs renewing: reload until none are left unchecked.
- **The cancelled flag is extended once, when it is set** (to about 120 days), not when it is read. That is enough: once archived, the flag is restored with its value by the call that needs it (Protocol 23), so the holder stays cancelled. A contract test leaves a cancellation untouched for 140 days and a claim signed after it is still refused, and testnet reads of archived contracts behave the same way (22 Dec 2026). A transaction that leaves an archived flag out of its restore list fails rather than passes. Claims signed before the cancellation stay dead either way, because the nonce moved.
- **Rotating the signing key means re-approving everybody.**
- **No recovery path** for a holder who loses their wallet.
- **No "hold".** A holder is active or cancelled.
- **Sessions are lost when the service restarts.** After five wrong passwords in a minute the screen refuses every login, the right one included, until the minute has passed. That stops guessing, but someone who can reach the screen can keep the issuer out by sending wrong passwords; keep it on a private network.
- **No notifications.** An issuer finds out who needs chasing by opening the screen.

## What Holderpass cannot do

- It cannot tell whether someone passed KYC. The issuer decides.
- It cannot take a claim back from a holder's identity contract. Cancelling makes the token refuse it.
- It cannot stop a second trusted issuer's claim for the same topic from verifying.
- It cannot protect a leaked signing key. The cancel-only key limits the damage of a leaked server key only if the signing key was kept somewhere else.
- It cannot make an RPC server tell the truth. A server that lies about a holder's status is trusted for what the screen shows; the token's contracts still enforce the real state.
- It cannot hide that a holder was approved: the claim is on the holder's identity contract on a public chain, and the link that carries it reveals the approval to whoever sees it.

## Evidence and use

- **No issuer, investor or integrator has used Holderpass or asked for it.** The need is inferred from OpenZeppelin's own guide and from other projects that wrote their own signing.
- No version of the issuer contract has had an independent review.
- The cancel scripts take up to an hour on a first run and are not part of CI.
