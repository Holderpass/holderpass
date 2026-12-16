# Holderpass

Issue KYC claims for regulated tokens on Stellar.

Tokens built on OpenZeppelin's Stellar RWA contracts ([SEP-57](https://github.com/stellar/stellar-protocol/blob/master/ecosystem/sep-0057.md)) only let a wallet hold them if a trusted issuer has signed a claim saying the holder passed KYC. OpenZeppelin provides the contracts that check those claims. Holderpass is for the other side: the issuer who has to sign them and keep them up to date.

It has two parts today:

- a command and Go package that **sign claims** in the format OpenZeppelin's contracts check
- a claim issuer contract that can **cancel one holder**, for when somebody who passed KYC last year fails a sanctions check today

**Status: early. Both are checked against OpenZeppelin's contracts on testnet. The issuer service is not built yet. Not audited. Don't use it on mainnet.**

## Cancel one holder

OpenZeppelin's example claim issuer can remove a signing key, which invalidates the claims of everyone that key signed for. It has no call that stops one holder and leaves the others alone. [`contracts/issuer`](contracts/issuer) adds that:

| Call | Effect |
| --- | --- |
| `cancel(identity, claim_topic)` | The holder's claims for that topic stop verifying, and so does any claim signed for them later. |
| `restore(identity, claim_topic)` | The holder can be verified again, with a new claim. Claims from before the cancellation stay dead. |
| `is_cancelled(identity, claim_topic)` | Whether the holder is cancelled. |
| `nonce(identity, claim_topic)` | The nonce to sign the holder's next claim with (`holderpass sign -nonce`). |

`cancel` and `restore` are owner only. `identity` is the holder's identity contract, not their wallet.

This is what it did to OpenZeppelin's unmodified RWA token (v0.8.0) on testnet on 16 December 2026, with three investors who had all passed KYC:

| Step | Result |
| --- | --- |
| Alice sends Bob a token | [allowed](https://stellar.expert/explorer/testnet/tx/00a4b3ba41ea4fa0d9d4da7fe1303ee8e6d2043d66a6b6edae72c7c0d34769ae) |
| The issuer cancels Alice | [done](https://stellar.expert/explorer/testnet/tx/63f9f1eae7b3254dd1cc62c92c2f9217b5bdf89539d444c0675b11ee6aeab854) |
| Alice sends Bob a token | blocked |
| Bob sends Alice a token | blocked |
| Bob sends Carol a token | [allowed](https://stellar.expert/explorer/testnet/tx/d5746e39dce8ef489a2a25594e683f946703e9c50d3da0af83b506fe03ffe882) |
| A renewal job signs Alice a fresh claim by mistake | the claim is refused |
| The issuer restores Alice | [done](https://stellar.expert/explorer/testnet/tx/eaf701315ef63506e2ad8892b17d30c7e0b5dc2e7d821ef3678360bee8f87f89) |
| Alice sends Bob a token, still holding only her old claim | blocked |
| Alice gets a new claim and sends Bob a token | [allowed](https://stellar.expert/explorer/testnet/tx/a8614141473561d7fc5da5ecbc8ecbda5d8f44d6687627f2aa9bbf41b5e13dda) |

Blocked transfers fail in simulation with OpenZeppelin's `IdentityVerificationFailed` (304), so they never become transactions and have no link. To run all of it yourself, against contracts you deploy:

```sh
./scripts/check-cancel-on-a-real-token.sh
```

Before you rely on it:

- **It only speaks for this issuer.** OpenZeppelin's verifier accepts a holder if *any* issuer trusted for the topic has a valid claim for them. If your token trusts two KYC issuers, both have to cancel.
- **It does not move tokens.** A cancelled holder keeps their balance and cannot send it. Freezing, seizing or returning it is a decision for the token's admin, with the token's own functions.

## Does the signing work?

[`scripts/check-against-openzeppelin.sh`](scripts/check-against-openzeppelin.sh) deploys OpenZeppelin's own example claim issuer (v0.8.0) to testnet, signs claims with Holderpass and asks the contract about each one. Output from 16 December 2026:

```text
Asking OpenZeppelin's contract
  ok    accepted a claim signed by holderpass
  ok    refused  the same claim, used by another wallet
  ok    refused  the same claim, used for another topic
  ok    refused  the same claim, with the expiry edited
  ok    refused  a claim signed by a key the issuer never allowed
  ok    refused  a claim signed for mainnet
  ok    refused  a claim signed with the wrong nonce
  ok    refused  a claim that has expired
  ok    refused  the first claim, after the issuer removed the key
All as expected.
```

Run it yourself (needs Go, Rust with `wasm32v1-none`, and [stellar-cli](https://developers.stellar.org/docs/tools/cli); the first run compiles OpenZeppelin's contracts, which can take half an hour):

```sh
./scripts/check-against-openzeppelin.sh
```

## Sign a claim

```sh
go install github.com/holderpass/holderpass/cmd/holderpass@main

export HOLDERPASS_SIGNING_KEY=S...   # a key your claim issuer contract allows

holderpass sign \
  -network testnet \
  -issuer C...   \
  -identity C... \
  -topic 1 \
  -valid-for 365d
```

It prints the `data` and `signature` the holder passes to `add_claim` on their identity contract. The key is read from the environment and is never printed or sent anywhere.

From Go, use the [`claim`](claim/claim.go) package directly.

## How it is tested

- `go test ./...` compares every byte format against output from OpenZeppelin's `stellar-tokens` 0.8.0. The program that produces those vectors is in [`testdata/oz-vectors`](testdata/oz-vectors).
- `cargo test` in `contracts/issuer` covers the issuer contract, including who is allowed to cancel and restore.
- The two scripts in [`scripts`](scripts) check both parts end to end, against contracts deployed to testnet.

## What Holderpass does not do

It does not perform KYC and does not store identity documents. It signs a decision that a person or a KYC provider has already made. Claims live on a public ledger, so no personal data belongs in them.

## Licence

[MIT](LICENSE)
