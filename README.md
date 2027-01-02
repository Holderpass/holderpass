<p align="center"><img src="https://raw.githubusercontent.com/Holderpass/.github/main/profile/logo.svg" alt="Holderpass logo" width="128"></p>

# Holderpass: KYC claims for regulated tokens on Stellar

[![Built for Stellar](https://img.shields.io/badge/built%20for-Stellar-000000?logo=stellar&logoColor=white)](https://stellar.org)
[![Soroban](https://img.shields.io/badge/smart%20contract-Soroban-7B61FF)](https://developers.stellar.org/docs/build/smart-contracts/overview)
[![CI](https://github.com/Holderpass/holderpass/actions/workflows/ci.yml/badge.svg)](https://github.com/Holderpass/holderpass/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/Holderpass/holderpass)](https://github.com/Holderpass/holderpass/releases/latest)
![Network](https://img.shields.io/badge/network-Stellar%20testnet-blue)
![Status](https://img.shields.io/badge/status-early%2C%20not%20audited-orange)
[![Licence](https://img.shields.io/badge/licence-MIT-lightgrey)](LICENSE)

**Built for Stellar. KYC claim issuing for regulated tokens ([SEP-57](https://github.com/stellar/stellar-protocol/blob/master/ecosystem/sep-0057.md)), written in Go with a Soroban contract.**

Some tokens may only be held by people who have passed an identity check (KYC). Holderpass is for whoever has to record
that on chain: approve a holder, see who needs to renew, and cancel one person who fails a later check.

> [!IMPORTANT]
> Holderpass is early and works on Stellar testnet only. It is not audited, so don't use it on mainnet. It does not perform KYC: it signs a decision that a person or a KYC provider has already made.

![The Holderpass screen on testnet: two holders with a valid claim. The token accepts customer 101, and would refuse customer 102 because the wallet is frozen](docs/issuer-screen.jpg)

Both holders have a valid claim; the token treats them differently, and the screen says so. Customer 101 [added their claim](https://stellar.expert/explorer/testnet/tx/5ce77b308d16d3b194b9d0f4f30e216353a25cc2a8f858ced325b746047341f9) and passes. Customer 102 [added theirs](https://stellar.expert/explorer/testnet/tx/f394b5226cb2aca7c792c2fc9b698872bbfac9b491307ab9ed1bafa25284c17a) too, then the token's admin [froze their wallet](https://stellar.expert/explorer/testnet/tx/c04173d94e130f1a55b14c6de506e29568e2cf7e6b5ecf0ecac50895b5ade645), so the token refuses them. Testnet, 28 December 2026; see [what the token says](#what-the-token-says).

## Why this exists

A regulated token, such as a share in a fund or a property, may only be held by people who passed an identity check.
Tokens built on OpenZeppelin's Stellar RWA contracts check that on every transfer: the holder needs a claim signed by a
trusted issuer.

OpenZeppelin ships the contracts that **check** claims. The issuer's daily work is left to whoever runs the token. Their
[example guide](https://github.com/OpenZeppelin/stellar-contracts/tree/main/examples/rwa) signs a claim with a command
that prints two values to paste into another command, for one holder and one topic at a time. Claims also run out, and
people fail later checks: somebody has to know who needs renewing, and be able to stop one person without breaking
everyone else's claim.

## What you get

- [**A screen for the issuer**](#run-the-issuers-screen): approve a holder, see who needs to renew or hasn't added their claim yet, and cancel somebody. Given the token, it also says whether the token would accept each of them (this needs a build newer than the latest release)
- [**A page for the investor**](#the-investors-page): they open a link, connect their wallet and press one button
- [**A claim issuer contract**](#cancel-one-holder) that can cancel one holder, for when somebody who passed KYC last year fails a sanctions check today
- [**A command and Go package**](#sign-a-claim) that sign claims in the format OpenZeppelin's contracts check
- [**A demo**](#try-it) that runs the whole story on testnet in your browser, with no wallet

## What makes it different

- **It is the issuer's side, ready to run:** one program with a screen, a page for the investor and the contract. No
  database, and nothing hosted by us.
- **One holder can be cancelled.** OpenZeppelin's library has the pieces for it, but their example claim issuer can only
  remove a signing key, which cancels everybody that key signed for. Holderpass's contract cancels one holder.
- **Cancelling does not need the owner key.** A second key can stop holders and do nothing else, so the key that
  controls the contract can stay off the server.
- **The screen reports what the chain says.** If the network does not answer, a holder is shown as not checked, never
  as fine.

## What it is, and what it isn't

It is the issuer's side of KYC claims, run by one issuer on their own machine.

It is **not**:

- a KYC provider: it never checks anyone's identity or stores documents. It signs a decision that a person or a KYC
  provider has already made, and no personal data belongs in a claim, which lives on a public ledger;
- a tool to deploy or run the token: freezing, moving and seizing tokens stay with the token's admin;
- a way to stop another issuer's claim: if your token trusts two issuers for a topic, both have to cancel;
- a hosted service or a team product: one password, no accounts;
- ready for real money: testnet only, not audited, SEP-57 is still a Draft, and it is built against OpenZeppelin 0.8.0
  (the 0.9 release candidates are untried).

The full list is in [docs/LIMITATIONS.md](docs/LIMITATIONS.md).

## Try it

A walkthrough in under a minute, filmed from the demo below (the voice is computer generated):

https://github.com/user-attachments/assets/62cee64f-c19f-45fc-b78d-06bbe60d929d

[Open the demo](https://holderpass.github.io/holderpass/demo.html) and press one button. It takes about a minute on Stellar testnet, with no wallet and nothing to type. It creates a test company, token and investor just for you, then:

1. the company tries to send the unverified investor 100 tokens, and the token refuses
2. the investor is verified, and the tokens arrive
3. the company cancels that investor, and the next send is refused

The page plays both sides with throwaway keys made in your browser. To run the real thing, with your own keys and token, see below.

## Try the whole setup with one command

On testnet, with your own copy of everything: OpenZeppelin's token, a new Holderpass issuer it trusts, one investor registered and approved, and the issuer's screen. You need [stellar-cli](https://developers.stellar.org/docs/tools/cli), Go, bash and curl (tried on Linux under WSL).

```sh
git clone https://github.com/Holderpass/holderpass.git
cd holderpass
./scripts/test-stack.sh
```

It asks you to choose a password, deploys for about three minutes, and leaves the screen running at http://127.0.0.1:8787. The investor shows as "Waiting for them", and under it that the token will refuse them. In a second terminal, `./scripts/test-stack.sh accept` plays the investor: they add their claim, the token accepts them and the screen says its checks pass. Then cancel them on the screen.

To be the investor yourself with [the investor's page](#the-investors-page), start it with `INVESTOR=G...` (your wallet's address). Everything it makes is kept in `.test-stack/`; `--fresh` starts over.

## Run the issuer's screen

One binary, no database, nothing hosted by us. From the [latest release](https://github.com/Holderpass/holderpass/releases/latest), download:

- `holderpass` for Windows, macOS or Linux, and unpack it
- `holderpass_issuer.wasm`, the compiled issuer contract

You also need [stellar-cli](https://developers.stellar.org/docs/tools/cli) to set the contract up. You don't need Go or Rust. (The downloads aren't code-signed yet, so Windows and macOS will ask you to confirm the first time.)

**1. Deploy the issuer contract, once.** `owner` is the key that controls it; keep that one off the server.

```sh
stellar contract deploy --network testnet --source owner \
  --wasm holderpass_issuer.wasm \
  -- --owner $(stellar keys address owner)
```

To build the contract yourself instead, run `stellar contract build` in [`contracts/issuer`](contracts/issuer).

**2. Say which keys may do what.** The token's claim-topics-and-issuers contract (the `--registry` below) must already trust the new issuer for the topic.

```sh
# the key that signs claims, for topic 1 (KYC). This prints it as hex:
stellar strkey decode $(stellar keys address signer)

stellar contract invoke --network testnet --source owner --id <issuer> \
  -- allow_key --public_key <that hex> --registry <registry> --claim_topic 1

# optional: a key that can cancel holders and do nothing else
stellar contract invoke --network testnet --source owner --id <issuer> \
  -- set_canceller --canceller $(stellar keys address canceller)
```

**3. Run it.** (If you have Go, `go install github.com/holderpass/holderpass/cmd/holderpass@latest` works instead of the download.)

```sh
export HOLDERPASS_SIGNING_KEY=$(stellar keys secret signer)
export HOLDERPASS_CANCELLER_KEY=$(stellar keys secret canceller)   # leave unset to turn cancelling off
export HOLDERPASS_ADMIN_PASSWORD="16 characters or more"

holderpass serve -network testnet -issuer <issuer>
```

Open http://127.0.0.1:8787. To see what your token says about each holder too, [give it the token](#what-the-token-says) (this needs a newer build than the latest release).

When built from the current source, it also checks your settings as it starts, and warns if there is no contract at the issuer address or if Cancel would not work with your cancel key, so that you do not learn it when you need to stop somebody. It does not check that the signing key is allowed: approving says so.

### What it does

Approving a holder signs their claim. On OpenZeppelin's identity contract only the holder can add a claim, so you then send them the link it gives you to [the investor's page](#the-investors-page) (or a stellar-cli command, if they prefer). From then on the screen reads the chain and tells you where each holder stands:

| Status | Meaning |
| --- | --- |
| Waiting for them | You signed their claim, they haven't added it. They can't use the token yet. |
| Claim valid | A valid claim is on chain, with more than 30 days left (for a claim shorter than 90 days, more than a third of its length). |
| Renew | Their claim runs out within 30 days, or within a third of its length if that is shorter. |
| Chase renewal | It runs out within that window, you signed the renewal, they haven't added it. |
| Locked out | No valid claim on chain and none waiting for them. |
| Cancelled | Cancelled on the issuer contract. |
| Could not check | The network didn't answer. It never guesses that somebody is fine. |
| Not checked yet | One load of the list checks at most 50 holders, those waiting longest first. Reload to check more. |

### What the token says

A valid claim is not the whole check: the token also needs the holder's wallet registered with it and not frozen, and it may require claims on other topics. Give `serve` the token and its identity registry, type in each holder's wallet, and the screen says whether the token would accept them.

```sh
holderpass serve -network testnet -issuer <issuer> -token <token> -identity-registry <identity registry>
```

| The screen says | Meaning |
| --- | --- |
| Token: checks pass | The wallet is registered to this identity, the token is not paused, the wallet is not frozen and the token's verifier accepts it. |
| Token: will refuse (...) | The token is paused, the wallet is frozen or not registered, or there is no valid claim for a topic the token requires. |
| Token: reads another identity | The registry ties this wallet to a different identity contract. |
| Token: still accepts them | You cancelled them, but the token lets them in anyway. |
| Token: not checked, or could not check | Nothing is claimed either way. |

The yes or no is the token's own: its verifier is asked `verify_identity`, the call the token makes during a transfer. **Rules the token's compliance contract applies to a transfer, such as a maximum per holder, are not checked.**

Where a command would fix it (register the wallet, or make the token accept your issuer contract), the holder's page shows it, filled in. Whoever runs the token runs it: Holderpass never holds the token admin's key.

`./scripts/check-what-the-screen-says.sh` compares the screen with OpenZeppelin's token on testnet, state by state, and runs the commands it shows. This part is newer than the latest release: until the next one, get it with `go install github.com/holderpass/holderpass/cmd/holderpass@main`.

### What running it means

- **It holds your signing key.** Whoever controls the machine can approve holders for your token. Treat it like the key.
- **The cancelling key is deliberately weak.** If it leaks, someone can lock your holders out until you restore them, but can't approve anybody. Don't use the owner key here.
- **It listens on 127.0.0.1 and speaks plain HTTP**, with one shared password. For a team, put it behind a VPN or a proxy that does TLS and proper sign-in, and start it with `-behind-tls-proxy` so the browser only sends the session cookie over HTTPS.
- **It does not wait for ever** (in builds from `main`, until the next release). A request that arrives too slowly is cut off after 30 seconds, and a page stops asking the network after two minutes, showing what it could not check as not checked. A cancellation already started is not stopped.
- **What it stores:** one file, `holders.json`, with identity contract addresses, the reference and wallet address you typed, signed claims and dates. No keys. Back it up. Only one copy of Holderpass can use it at a time: a second one refuses to start. It leaves an empty `holders.json.lock` beside it, which is safe to ignore.

## The investor's page

<img src="docs/investor-page.jpg" alt="The investor page: You've been verified, with the wallet it is for, the expiry date, and one button: Add with Varial (Freighter)" width="600">

An investor shouldn't need a terminal to finish KYC. `investor/` is a static page: they open the link from your screen, press one button, approve in Varial (the wallet formerly called Freighter), and they can hold the token. On testnet with the real extension: [an investor adds their claim](https://stellar.expert/explorer/testnet/tx/1a2e988b8ca0680be3da166e1b9f10b7f8378ee2ab38bfeef593f1d2eb204bc9) (31 December 2026). In an earlier run, [the investor adds their claim](https://stellar.expert/explorer/testnet/tx/2d83905b4d8692be684895533c7396fdf4e75d88938fff33cfa57ba71adf5fe3), then [OpenZeppelin's token lets them receive it](https://stellar.expert/explorer/testnet/tx/0f49d4650167e95f212939d049443f0fad455e2c9332cadce8dff8290573e42e).

It is live at https://holderpass.github.io/holderpass/, published from this repository, and on testnet `holderpass serve` links to it with no setup.

There is no backend. The signed claim travels in the part of the link after the `#`, which browsers don't send to the web server. To host it yourself, put the `dist` folder on any static host and tell the issuer's screen where it is:

```sh
cd investor
npm ci
npm run build        # -> investor/dist

holderpass serve -network testnet -issuer <issuer> -investor-page https://kyc.example.com/
```

A page that asks people to sign things from a link deserves suspicion, so this one will only ever open the wallet for one thing: a call to `add_claim` on the identity contract in the link, with exactly the claim in the link, authorising nothing else, for a fee of at most 200 XLM (a testnet figure: fees are normally far below it, but they have risen about two hundred times before, and test XLM is free). If a contract tries to get a token transfer or any other permission signed along with it, the wallet is never opened. Those cases are in `investor/test/`.

For now it works on testnet, with Varial (formerly Freighter), for identity contracts owned by an ordinary (G...) account.

## Cancel one holder

OpenZeppelin's example claim issuer can remove a signing key, which invalidates the claims of everyone that key signed for. It has no call that stops one holder and leaves the others alone. OpenZeppelin's library does have the pieces (revoking one claim, and moving a holder's nonce), but an issuer would have to add calls for them and deploy their own contract. [`contracts/issuer`](contracts/issuer) is that contract:

| Call | Effect |
| --- | --- |
| `cancel(identity, claim_topic, operator)` | The holder's claims for that topic stop verifying, and so does any claim signed for them later. `operator` is the owner or the canceller. |
| `set_canceller(canceller)` | Names a second address that can cancel holders and do nothing else, for a key that has to live on a server. `remove_canceller()` takes it away. |
| `restore(identity, claim_topic)` | The holder can be verified again, with a new claim. Claims from before the cancellation stay dead. |
| `is_cancelled(identity, claim_topic)` | Whether the holder is cancelled. |
| `nonce(identity, claim_topic)` | The nonce to sign the holder's next claim with (`holderpass sign -nonce`). |

`restore` and `set_canceller` are owner only. `identity` is the holder's identity contract, not their wallet.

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

Blocked transfers fail in simulation with OpenZeppelin's `IdentityVerificationFailed` (304), so they never become transactions and have no link.

The script cancels Alice through the code behind the screen's Cancel button, and at each step reads the holder through the screen's own Go code (`internal/chain/testnet_test.go`). On a run on 31 December 2026 [the cancellation](https://stellar.expert/explorer/testnet/tx/cf3ee535e54e85f3a83a98da642a3f2734bf992efb63295eee30e8624b84fb8a) went through, pressing it again said she was already cancelled, and the screen read Alice as valid, then cancelled (Bob still valid), then as holding a claim that is no longer accepted after the restore, then valid again with her new claim: each time the same answer the token gave. To run all of it yourself, against contracts you deploy:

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
- `cargo test` in `contracts/issuer` covers the issuer contract, including who is allowed to cancel and restore, and everything the cancelling key must not be able to do.
- The service's tests include an RPC server that lies (a huge fee, extra permissions slipped into the transaction) to check that it refuses to sign.
- Three scripts check it end to end against contracts deployed to testnet: [signing](scripts/check-against-openzeppelin.sh) against OpenZeppelin's claim issuer, [cancelling](scripts/check-cancel-on-a-real-token.sh) on its token, and [what the screen says](scripts/check-what-the-screen-says.sh) compared with what the token does.

## Documentation

| | |
|---|---|
| [PRD](docs/PRD.md) | what it is for, who for, and what is built and not |
| [Architecture](docs/ARCHITECTURE.md) and [essentials](docs/ARCHITECTURE_ESSENTIALS.md) | how it works, and the decisions not to break |
| [Project structure](docs/project_structure.md) | where every file lives and where a new one goes |
| [Limitations](docs/LIMITATIONS.md) and [threat model](docs/THREAT_MODEL.md) | what has and has not been checked, and who could attack what |
| [Roadmap](ROADMAP.md) | all the work that remains, by phase |
| [Issue plan](docs/ISSUE_PLAN.md) | how the remaining work is cut into small tasks |

## Contributing

[CONTRIBUTING.md](CONTRIBUTING.md) has how to run the tests and send a change. Every change updates [ROADMAP.md](ROADMAP.md) (or says why not in a commit message). For security problems, see [SECURITY.md](SECURITY.md).

## Licence

[MIT](LICENSE)
