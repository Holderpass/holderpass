# Holderpass

Issue, renew and withdraw KYC claims for regulated tokens on Stellar.

Tokens built on OpenZeppelin's Stellar RWA contracts ([SEP-57](https://github.com/stellar/stellar-protocol/blob/master/ecosystem/sep-0057.md)) only let a wallet hold them if a trusted issuer has signed a claim saying the holder passed KYC. OpenZeppelin provides the contracts that check those claims. Holderpass is for the other side: the issuer who has to sign them, keep them up to date and withdraw them.

**Status: just started. Nothing here is ready to use yet.**

Holderpass does not perform KYC and does not store identity documents or personal data. It carries a decision that a person or a KYC provider has already made.
