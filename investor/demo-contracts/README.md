# The demo's contracts

The demo page ([`../demo.html`](../demo.html)) creates a fresh copy of these for each visitor. It
carries them so that it keeps working after testnet is reset: if the code is not there, the page
puts it back.

| File | Built from |
|---|---|
| `issuer.wasm` | this repository, [`contracts/issuer`](../../contracts/issuer) |
| `topics.wasm` | OpenZeppelin `examples/rwa/claim-topics-and-issuers` |
| `registry.wasm` | OpenZeppelin `examples/rwa/identity-registry` |
| `verifier.wasm` | OpenZeppelin `examples/rwa/identity-verifier` |
| `compliance.wasm` | OpenZeppelin `examples/rwa/compliance` |
| `token.wasm` | OpenZeppelin `examples/rwa/token` |
| `identity.wasm` | OpenZeppelin `examples/rwa/identity` |

OpenZeppelin's are [`stellar-contracts`](https://github.com/OpenZeppelin/stellar-contracts) at tag
`v0.8.0`, unmodified, built with `stellar contract build`. Its licence is in
[`LICENSE-OpenZeppelin`](LICENSE-OpenZeppelin). On 24 December 2026 the claim topics, registry,
verifier, compliance and token files were byte for byte the code the 16 December run of
`scripts/check-cancel-on-a-real-token.sh` put on testnet.

SHA-256:

```text
128d88bd6c16ad060bcdb8100e0f5993f9428d65a24f3de3b4245a4f333bb7b4  compliance.wasm
fbb2520ac780796dbae56d2f112c6c3fb20ae42d34e4758113e56e88047a4a64  identity.wasm
482b7ab3588f260b28752168bee55873287a3f35da237f056fbabe0d626487a7  issuer.wasm
2f8937489ae4582667a11c61c4455aa64c98d362842c37d9869098850c9891d8  registry.wasm
6e510f4b351df90fc0f239f8e6521a99ce6a7bde14543a9e78b2ce1ec42927ce  token.wasm
216826356f2883f07d029293e17fc7eaecec5d0800c8de133fd8a1c3aee0691e  topics.wasm
dd8c795a1f046210c6f7c0781f69b5dac57ac828c15c41f35e44d5898ceb37d3  verifier.wasm
```
