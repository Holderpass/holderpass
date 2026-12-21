//! Prints claim data, claim messages, claim identifiers and claim ids built by
//! `stellar-tokens` 0.8.0 itself. The Go and TypeScript tests compare against this.

use sha2::{Digest, Sha256};
use soroban_sdk::{
    contract, contractimpl,
    testutils::Ledger,
    Address, Bytes, Env, String as SString,
};
use stellar_tokens::rwa::identity_verification::identity_claims::generate_claim_id;
use stellar_tokens::rwa::identity_verification::claim_issuer::{
    build_claim_identifier, encode_claim_data_expiration, ClaimIssuerStorageKey, Ed25519Verifier,
    SignatureVerifier,
};

#[contract]
struct Issuer;

#[contractimpl]
impl Issuer {}

struct Case {
    name: &'static str,
    passphrase: &'static str,
    issuer: &'static str,
    identity: &'static str,
    topic: u32,
    nonce: u32,
    created_at: u64,
    valid_until: u64,
    payload: &'static [u8],
}

const TESTNET: &str = "Test SDF Network ; September 2015";
const MAINNET: &str = "Public Global Stellar Network ; September 2015";
const ISSUER_A: &str = "CAIRCEIRCEIRCEIRCEIRCEIRCEIRCEIRCEIRCEIRCEIRCEIRCEIRDB3V";
const ISSUER_B: &str = "CBCEIRCEIRCEIRCEIRCEIRCEIRCEIRCEIRCEIRCEIRCEIRCEIRCEJ5HZ";
const ACCOUNT: &str = "GARCEIRCEIRCEIRCEIRCEIRCEIRCEIRCEIRCEIRCEIRCEIRCEIRCFRVX";
const CONTRACT: &str = "CAZTGMZTGMZTGMZTGMZTGMZTGMZTGMZTGMZTGMZTGMZTGMZTGMZTGGJH";

fn hex(b: &Bytes) -> std::string::String {
    b.iter().map(|x| format!("{x:02x}")).collect()
}

fn main() {
    let cases = [
        Case { name: "account identity, first claim", passphrase: TESTNET, issuer: ISSUER_A, identity: ACCOUNT, topic: 1, nonce: 0, created_at: 1_797_000_000, valid_until: 1_828_536_000, payload: b"" },
        Case { name: "contract identity", passphrase: TESTNET, issuer: ISSUER_A, identity: CONTRACT, topic: 1, nonce: 0, created_at: 1_797_000_000, valid_until: 1_828_536_000, payload: b"" },
        Case { name: "with a payload", passphrase: TESTNET, issuer: ISSUER_A, identity: CONTRACT, topic: 1, nonce: 0, created_at: 1_797_000_000, valid_until: 1_828_536_000, payload: b"ref:8f2c" },
        Case { name: "another topic", passphrase: TESTNET, issuer: ISSUER_A, identity: CONTRACT, topic: 2, nonce: 0, created_at: 1_797_000_000, valid_until: 1_828_536_000, payload: b"" },
        Case { name: "nonce after one invalidation", passphrase: TESTNET, issuer: ISSUER_A, identity: CONTRACT, topic: 1, nonce: 1, created_at: 1_797_000_000, valid_until: 1_828_536_000, payload: b"" },
        Case { name: "another issuer", passphrase: TESTNET, issuer: ISSUER_B, identity: CONTRACT, topic: 1, nonce: 0, created_at: 1_797_000_000, valid_until: 1_828_536_000, payload: b"" },
        Case { name: "mainnet", passphrase: MAINNET, issuer: ISSUER_A, identity: CONTRACT, topic: 1, nonce: 0, created_at: 1_797_000_000, valid_until: 1_828_536_000, payload: b"" },
        Case { name: "largest numbers", passphrase: TESTNET, issuer: ISSUER_A, identity: ACCOUNT, topic: u32::MAX, nonce: u32::MAX, created_at: u64::MAX - 1, valid_until: u64::MAX, payload: &[0x00, 0xff] },
        Case { name: "smallest numbers", passphrase: TESTNET, issuer: ISSUER_A, identity: ACCOUNT, topic: 0, nonce: 0, created_at: 0, valid_until: 1, payload: b"" },
    ];

    let mut out = std::vec::Vec::new();
    for c in cases {
        let env = Env::default();
        let network_id: [u8; 32] = Sha256::digest(c.passphrase.as_bytes()).into();
        env.ledger().with_mut(|l| l.network_id = network_id);
        let issuer = Address::from_string(&SString::from_str(&env, c.issuer));
        let identity = Address::from_string(&SString::from_str(&env, c.identity));
        env.register_at(&issuer, Issuer, ());
        let (data, message, identifier) = env.as_contract(&issuer, || {
            if c.nonce != 0 {
                env.storage()
                    .persistent()
                    .set(&ClaimIssuerStorageKey::ClaimNonce(identity.clone(), c.topic), &c.nonce);
            }
            let data = encode_claim_data_expiration(
                &env, c.created_at, c.valid_until, &Bytes::from_slice(&env, c.payload),
            );
            let message = Ed25519Verifier::build_message(&env, &identity, c.topic, &data);
            let identifier = build_claim_identifier(&env, &identity, c.topic, &data);
            (data, message, identifier)
        });
        // The key an identity contract stores this issuer's claim under.
        let claim_id = generate_claim_id(&env, &issuer, c.topic);
        let payload: std::string::String = c.payload.iter().map(|x| format!("{x:02x}")).collect();
        out.push(format!(
            "  {{\n    \"name\": \"{}\",\n    \"networkPassphrase\": \"{}\",\n    \"issuer\": \"{}\",\n    \"identity\": \"{}\",\n    \"topic\": {},\n    \"nonce\": {},\n    \"createdAt\": \"{}\",\n    \"validUntil\": \"{}\",\n    \"payload\": \"{}\",\n    \"claimData\": \"{}\",\n    \"message\": \"{}\",\n    \"identifier\": \"{}\",\n    \"claimId\": \"{}\"\n  }}",
            c.name, c.passphrase, c.issuer, c.identity, c.topic, c.nonce, c.created_at, c.valid_until,
            payload, hex(&data), hex(&message), hex(&identifier), hex(&claim_id.into()),
        ));
    }
    let json = format!("[\n{}\n]\n", out.join(",\n"));
    std::fs::write(concat!(env!("CARGO_MANIFEST_DIR"), "/../../claim/testdata/vectors.json"), json).unwrap();
    println!("wrote claim/testdata/vectors.json");
}
