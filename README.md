# Holderpass

Issue KYC claims for regulated tokens on Stellar.

Tokens built on OpenZeppelin's Stellar RWA contracts ([SEP-57](https://github.com/stellar/stellar-protocol/blob/master/ecosystem/sep-0057.md)) only let a wallet hold them if a trusted issuer has signed a claim saying the holder passed KYC. OpenZeppelin provides the contracts that check those claims. Holderpass is for the other side: the issuer who has to sign them and keep them up to date.

**Status: early. Signing works and is checked against OpenZeppelin's contract on testnet. The issuer service is not built yet. Not audited. Don't use it on mainnet.**

## Does it work?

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
- The script above checks the same thing end to end, against the deployed contract.

## What Holderpass does not do

It does not perform KYC and does not store identity documents. It signs a decision that a person or a KYC provider has already made. Claims live on a public ledger, so no personal data belongs in them.

## Licence

[MIT](LICENSE)
