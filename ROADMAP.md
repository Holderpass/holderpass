# Roadmap

Where Holderpass is going. It grows as people use it and as OpenZeppelin's contracts change, so the order will move.

There are no dates here, and nothing under Next or Later is built yet. The screens below are sketches of what we have in mind.

## Works today

- An issuer approves a holder, sees who needs chasing, renews and cancels
- An investor opens a link and adds their verification with Varial (formerly Freighter)
- OpenZeppelin's token enforces all of it on testnet

## Next

### More wallets, and phones

Today the investor needs Varial (formerly Freighter) on a computer. Most people will open a link on their phone, with whichever wallet they already have.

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

### Renewal reminders

Today an issuer has to open the screen to notice a claim is running out. It should come to them.

```text
From:    holderpass
Subject: 3 holders need you this week

  customer 119   claim runs out in 6 days    not signed
  customer 204   claim runs out in 11 days   signed, waiting for them
  customer 87    claim runs out in 12 days   not signed

Open the screen: https://kyc.example.com
```

## Later

### KYC provider integrations

Today a person presses Approve. An issuer who already pays a KYC provider shouldn't have to copy the result over by hand.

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

The provider suggests and a person decides. No documents or names pass through Holderpass.

### Team accounts

Today there is one password. A compliance team needs to know who approved whom.

```text
customer 118   History

  16 Dec 2026  Approved for 365 days      Amara
  16 Dec 2026  Added by the holder
   3 Mar 2027  Cancelled                  Tunde
               "Matched a sanctions list"
```

This is also the point where the single `holders.json` file becomes a real database.

### Mainnet

The same product with real assets. Before this is switched on:

- the issuer contract has had an independent security review
- signing keys can live in a hardware wallet or a KMS instead of an environment variable
- the investor page has been tested with every wallet it lists

### More control in the issuer contract

Cancelling is all or nothing today. Sometimes an issuer only wants to stop somebody while they look into it.

```text
customer 204   Active

  [ Put on hold ]   They can't trade until you release them.
  [ Cancel ]        They can't trade again unless the owner restores them.
```

### A docs site

The README is enough for now. Once there is more than one way to run Holderpass, the guides move to their own site: running it, hosting the investor page, key management, upgrading.

## Not planned

- Doing KYC ourselves. Holderpass carries a decision that an issuer has made.
- Putting names, documents or any other personal data on chain.
- Holding issuers' keys for them.
