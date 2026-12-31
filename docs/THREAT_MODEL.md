# Threat model

Written 20 December 2026. It names what Holderpass protects, who could attack it, and what
happens for each attack. It describes the code as built. It is our own analysis, not an
independent review.

## What is protected

| Asset | Why it matters |
|---|---|
| The **signing key** | whoever has it can approve anybody who owns an identity contract |
| The **cancel key** | can stop one holder; lower value, but it can cut people off |
| The **owner key** | can allow keys, name the canceller and restore holders; lives off the server |
| The **screen password** | lets someone approve and cancel through the screen |
| **`holders.json`** | who was approved and when; contains the holder's identity address, and the reference and wallet address the issuer typed |
| The **investor's wallet** | must only ever sign the one call the page promises |
| **Whether a holder is verified** | the token's rule; must match what the issuer decided |

## Who attacks

| Attacker | Can do |
|---|---|
| Someone who gets a holder's link | learns that the holder was approved; can add the claim only to that holder's identity contract (an `add_claim` for another identity fails the contract's own checks) |
| A malicious or compromised RPC server | lies to the screen and to the page about the chain |
| A web attacker (another site the issuer visits) | tries to make the issuer's browser act on the screen |
| Someone on the issuer's network | guesses the password; reads traffic if the screen is not served over TLS |
| Someone who steals the server's environment | gets the signing key and the cancel key |
| A malicious or mistaken issuer | approves someone who should not be verified |
| A supply-chain attacker | changes a dependency, a GitHub Action, or the published investor page |

## What happens for each

| Threat | Defence | What is left |
|---|---|---|
| A holder's link is forwarded | the link carries the claim after `#`, so no web server logs it; it can only be added to the identity it names | whoever sees the link knows that identity was approved |
| The RPC server lies about a cancellation's permissions | the service refuses unless exactly one permission is requested, for exactly the cancel call, with no sub-calls and a fee of at most 200 XLM | it can make the key pay up to 200 XLM of test money, and a lie about status still misleads the screen |
| The RPC server lies to the investor page | the page rebuilds the call itself and refuses anything other than one `add_claim` with the exact arguments, one permission, same source account, fee of at most 200 XLM; it rejects a wallet's reply that is a different transaction | the page can be told a claim is "ready" when it is not; the wallet shows the real call |
| A command shown on a holder's page does the wrong thing to the token | it is built from the issuer's own settings, checked addresses and the contract addresses the token's verifier names; Holderpass runs none of them and never holds the token admin's key | a lying RPC server could name the wrong claim-topics contract, so whoever runs the command should check the address |
| A fake or modified investor page | the page is served from GitHub Pages and built by CI; the `-investor-page` flag lets an issuer host their own | a user who opens a look-alike page can be tricked; the wallet shows the call before signing |
| CSRF against the screen | session cookie is `SameSite=Strict`, and Go's cross-origin protection rejects cross-site POSTs | none known |
| Script injection into the screen | pages are server-rendered with escaping and a content security policy | a future template that bypasses escaping |
| Guessing the password | at least 16 characters, constant-time comparison, 300 ms delay, at most five wrong passwords a minute for the whole screen (attempts are counted before they are checked, so a burst gets no more) | someone who can reach the screen can keep the issuer out a minute at a time by sending wrong passwords; keep the screen on a private network |
| Reading traffic | the service listens on `127.0.0.1` by default and warns loudly otherwise | **the service does not terminate TLS**; put it behind a reverse proxy to expose it. Behind a proxy, start it with `-behind-tls-proxy` so the session cookie is marked `Secure`; without the flag it is not, because the service itself sees plain HTTP. The flag is a setting, not read from request headers, which anyone can send |
| The server's environment is stolen | the cancel key is a separate key that cannot approve | the signing key is still exposed if it is in the same environment |
| A key in logs | keys and the password are read from the environment and never printed; flag errors do not quote values | a future change that logs a request or an environment |
| A claim is signed for the wrong thing | `Issue` asks the issuer contract whether it would accept the claim before keeping it | a claim for the wrong holder that the issuer typed |
| An old claim comes back after a cancel and restore | cancelling moves the nonce on, so older claims fail | none known; tested |
| A cancelled holder is quietly un-cancelled | only the owner can restore | the owner key's safety |
| The cancel key does too much | tested: it cannot approve, restore, allow keys or name another canceller | none known |
| A holder with an expired or missing claim looks fine | a failed read is an error, never "false" or "Claim valid" | a wrong clock on the issuer's machine (status uses the machine's clock; expiry uses the ledger's) |
| A dependency or GitHub Action is swapped | actions are pinned to commit SHAs; Go modules are checked by hash; `go mod tidy -diff` in CI | Dependabot proposes updates only once a month, and somebody has to read them; the npm packages are not audited |
| A tampered release | the release workflow builds from the tag and tries each binary on three systems | the binaries are not signed |

## Out of scope

- **KYC itself.** Holderpass trusts whoever presses Approve.
- **The token and its compliance rules.** They are OpenZeppelin's.
- **Legal status of any token.** Nothing here is legal or compliance advice.
- **Key management at the issuer** beyond keeping the owner key off the server.
- **Mainnet.** Nothing here has been assessed for real assets.

## Reporting a problem

See [`SECURITY.md`](../SECURITY.md).
