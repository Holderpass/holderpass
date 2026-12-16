# Security

Holderpass is early software. It has not been audited, and it should not be used on mainnet or with real assets yet.

## Reporting a problem

Please don't put the details of a vulnerability in a public issue or pull request.

If there is a **Report a vulnerability** button under this repository's Security tab, use that. Otherwise, open an issue that says only that you have a security report, with no details, and a maintainer will arrange a private way for you to send it.

Include what you did, what happened and what you expected. A failing test or a testnet transaction is ideal.

## What each key can do

| Key | Where it should live | If it leaks |
| --- | --- | --- |
| Owner of the issuer contract | Off the server. A hardware wallet or an offline machine. | They control the issuer: they can allow their own signing key and approve anybody. |
| Signing key (`HOLDERPASS_SIGNING_KEY`) | The machine running `holderpass serve` | They can sign valid claims, so they can approve anybody who has a registered identity. The owner should `remove_key`, which also invalidates every claim that key signed. |
| Cancelling key (`HOLDERPASS_CANCELLER_KEY`) | The machine running `holderpass serve`, or nowhere | They can lock holders out until the owner restores them. They can't approve or restore anybody. |
| Screen password (`HOLDERPASS_ADMIN_PASSWORD`) | With the people who approve holders | They can do anything the screen can: approve, renew, and cancel if a cancelling key is set. |

## Limits you should know about

- **A signed claim can't be unsent.** Once a link has been created, its holder can add that claim until it expires. Deleting `holders.json` doesn't change that. To stop them, cancel them on the issuer contract or remove the signing key.
- **Cancelling only speaks for this issuer.** OpenZeppelin's verifier accepts a holder if any issuer trusted for the topic has a valid claim for them.
- **Cancelling doesn't move tokens.** A cancelled holder keeps their balance. Freezing or recovering it is done with the token's own functions, by its admin.
- **`holderpass serve` speaks plain HTTP and has one shared password.** It listens on 127.0.0.1 by default. Don't expose it to the internet without TLS and proper sign-in in front of it.
- **It believes the RPC server it reads from** for the statuses it shows. Use one you trust. Before it signs a cancellation it checks that the transaction is only that cancellation.
- **Links are not secret, but they are identifying.** A link contains an identity contract address and a signed claim. Only that identity's owner can add it, but anybody who sees it learns that the identity was approved by that issuer.

## The investor page

The page at https://holderpass.github.io/holderpass/ is built from `investor/` on the `main` branch by GitHub Actions, and is only published if its tests pass. It should only ever ask a wallet to sign one `add_claim` call with no other permissions attached. If you can make it open a wallet for anything else, that is a vulnerability and we want to hear about it.
