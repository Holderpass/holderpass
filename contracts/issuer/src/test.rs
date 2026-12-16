extern crate std;

use ed25519_dalek::{Signer, SigningKey};
use soroban_sdk::{
    contract, contractimpl,
    testutils::{Address as _, Ledger, MockAuth, MockAuthInvoke},
    Address, Bytes, BytesN, Env, IntoVal,
};
use stellar_tokens::rwa::identity_verification::claim_issuer::{
    encode_claim_data_expiration, Ed25519Verifier, SignatureVerifier,
};

use crate::{Issuer, IssuerClient};

/// Stands in for OpenZeppelin's claim-topics-and-issuers contract, which
/// `allow_key` asks whether this issuer may sign for a topic.
#[contract]
struct Registry;

#[contractimpl]
impl Registry {
    pub fn has_claim_topic(_e: &Env, _issuer: Address, _claim_topic: u32) -> bool {
        true
    }
}

const KYC: u32 = 1;
const ACCREDITED: u32 = 2;
const NOW: u64 = 1_797_000_000;
const YEAR: u64 = 365 * 24 * 60 * 60;

struct Claim {
    data: Bytes,
    signature: Bytes,
}

struct Setup {
    env: Env,
    client: IssuerClient<'static>,
    owner: Address,
    registry: Address,
    key: SigningKey,
    alice: Address,
    bob: Address,
}

impl Setup {
    fn new() -> Self {
        let env = Env::default();
        env.mock_all_auths();
        env.ledger().set_timestamp(NOW);
        let owner = Address::generate(&env);
        let registry = env.register(Registry, ());
        let id = env.register(Issuer, (owner.clone(),));
        let client = IssuerClient::new(&env, &id);
        let key = SigningKey::from_bytes(&[7; 32]);
        let s = Setup {
            alice: Address::generate(&env),
            bob: Address::generate(&env),
            env,
            client,
            owner,
            registry,
            key,
        };
        for topic in [KYC, ACCREDITED] {
            s.client.allow_key(&s.public_key(), &s.registry, &topic);
        }
        s
    }

    fn public_key(&self) -> Bytes {
        Bytes::from_array(&self.env, &self.key.verifying_key().to_bytes())
    }

    /// Signs a claim the way an issuer does: over the message for the
    /// holder's *current* nonce on this contract.
    fn sign(&self, identity: &Address, topic: u32) -> Claim {
        self.sign_with(&self.key, identity, topic)
    }

    fn sign_with(&self, key: &SigningKey, identity: &Address, topic: u32) -> Claim {
        let env = &self.env;
        let data = encode_claim_data_expiration(env, NOW, NOW + YEAR, &Bytes::new(env));
        let message = env.as_contract(&self.client.address, || {
            Ed25519Verifier::build_message(env, identity, topic, &data)
        });
        let raw: std::vec::Vec<u8> = message.iter().collect();
        let mut signature = Bytes::from_array(
            env,
            &BytesN::from_array(env, &key.verifying_key().to_bytes()).to_array(),
        );
        signature.extend_from_array(&key.sign(&raw).to_bytes());
        Claim { data, signature }
    }

    fn accepts(&self, identity: &Address, topic: u32, claim: &Claim) -> bool {
        self.client
            .try_is_claim_valid(identity, &topic, &101, &claim.signature, &claim.data)
            .is_ok()
    }
}

// ---- the same rules as OpenZeppelin's example issuer ----

#[test]
fn accepts_a_claim_from_an_allowed_key() {
    let s = Setup::new();
    let claim = s.sign(&s.alice, KYC);
    assert!(s.accepts(&s.alice, KYC, &claim));
}

#[test]
fn refuses_a_claim_made_for_someone_else() {
    let s = Setup::new();
    let claim = s.sign(&s.alice, KYC);
    assert!(!s.accepts(&s.bob, KYC, &claim));
}

#[test]
fn refuses_a_claim_made_for_another_topic() {
    let s = Setup::new();
    let claim = s.sign(&s.alice, KYC);
    assert!(!s.accepts(&s.alice, ACCREDITED, &claim));
}

#[test]
fn refuses_a_key_that_was_never_allowed() {
    let s = Setup::new();
    let claim = s.sign_with(&SigningKey::from_bytes(&[9; 32]), &s.alice, KYC);
    assert!(!s.accepts(&s.alice, KYC, &claim));
}

#[test]
fn refuses_a_key_that_was_removed() {
    let s = Setup::new();
    let claim = s.sign(&s.alice, KYC);
    s.client.remove_key(&s.public_key(), &s.registry, &KYC);
    assert!(!s.accepts(&s.alice, KYC, &claim));
}

#[test]
fn refuses_an_expired_claim() {
    let s = Setup::new();
    let claim = s.sign(&s.alice, KYC);
    s.env.ledger().set_timestamp(NOW + YEAR - 1);
    assert!(s.accepts(&s.alice, KYC, &claim));
    s.env.ledger().set_timestamp(NOW + YEAR);
    assert!(!s.accepts(&s.alice, KYC, &claim));
}

#[test]
fn refuses_another_signature_scheme() {
    let s = Setup::new();
    let claim = s.sign(&s.alice, KYC);
    assert!(s
        .client
        .try_is_claim_valid(&s.alice, &KYC, &102, &claim.signature, &claim.data)
        .is_err());
}

#[test]
fn reports_whether_a_key_is_allowed() {
    let s = Setup::new();
    assert!(s.client.is_key_allowed(&s.public_key(), &s.registry, &KYC));
    assert!(!s
        .client
        .is_key_allowed(&s.public_key(), &Address::generate(&s.env), &KYC));
    s.client.remove_key(&s.public_key(), &s.registry, &KYC);
    assert!(!s.client.is_key_allowed(&s.public_key(), &s.registry, &KYC));
}

// ---- cancelling one holder ----

#[test]
fn cancelling_a_holder_refuses_the_claim_they_already_have() {
    let s = Setup::new();
    let claim = s.sign(&s.alice, KYC);
    s.client.cancel(&s.alice, &KYC);
    assert!(!s.accepts(&s.alice, KYC, &claim));
}

#[test]
fn cancelling_one_holder_leaves_everyone_else_alone() {
    let s = Setup::new();
    let claim = s.sign(&s.bob, KYC);
    s.client.cancel(&s.alice, &KYC);
    assert!(s.accepts(&s.bob, KYC, &claim));
    assert!(!s.client.is_cancelled(&s.bob, &KYC));
    assert_eq!(s.client.nonce(&s.bob, &KYC), 0);
}

#[test]
fn cancelling_one_topic_leaves_the_holders_other_topics_alone() {
    let s = Setup::new();
    let claim = s.sign(&s.alice, ACCREDITED);
    s.client.cancel(&s.alice, &KYC);
    assert!(s.accepts(&s.alice, ACCREDITED, &claim));
}

#[test]
fn a_claim_signed_after_the_cancellation_is_still_refused() {
    let s = Setup::new();
    s.client.cancel(&s.alice, &KYC);
    // For example, a renewal job that did not know about the cancellation.
    let renewed = s.sign(&s.alice, KYC);
    assert!(!s.accepts(&s.alice, KYC, &renewed));
}

#[test]
fn a_holder_can_be_cancelled_before_any_claim_exists() {
    let s = Setup::new();
    assert!(!s.client.is_cancelled(&s.alice, &KYC));
    s.client.cancel(&s.alice, &KYC);
    assert!(s.client.is_cancelled(&s.alice, &KYC));
}

#[test]
fn cancelling_moves_the_nonce_on() {
    let s = Setup::new();
    assert_eq!(s.client.nonce(&s.alice, &KYC), 0);
    s.client.cancel(&s.alice, &KYC);
    assert_eq!(s.client.nonce(&s.alice, &KYC), 1);
}

#[test]
fn cancelling_twice_is_refused() {
    let s = Setup::new();
    s.client.cancel(&s.alice, &KYC);
    assert!(s.client.try_cancel(&s.alice, &KYC).is_err());
    assert_eq!(s.client.nonce(&s.alice, &KYC), 1);
}

// ---- restoring ----

#[test]
fn restoring_does_not_bring_the_old_claim_back() {
    let s = Setup::new();
    let old = s.sign(&s.alice, KYC);
    s.client.cancel(&s.alice, &KYC);
    s.client.restore(&s.alice, &KYC);
    assert!(!s.client.is_cancelled(&s.alice, &KYC));
    assert!(!s.accepts(&s.alice, KYC, &old));
}

#[test]
fn after_restoring_a_new_claim_is_accepted() {
    let s = Setup::new();
    s.client.cancel(&s.alice, &KYC);
    s.client.restore(&s.alice, &KYC);
    let new = s.sign(&s.alice, KYC);
    assert!(s.accepts(&s.alice, KYC, &new));
}

#[test]
fn restoring_someone_who_is_not_cancelled_is_refused() {
    let s = Setup::new();
    assert!(s.client.try_restore(&s.alice, &KYC).is_err());
}

// ---- only the owner ----

fn auth_as(s: &Setup, who: &Address, fn_name: &str) {
    s.env.mock_auths(&[MockAuth {
        address: who,
        invoke: &MockAuthInvoke {
            contract: &s.client.address,
            fn_name,
            args: (s.alice.clone(), KYC).into_val(&s.env),
            sub_invokes: &[],
        },
    }]);
}

#[test]
fn only_the_owner_can_cancel() {
    let s = Setup::new();
    auth_as(&s, &s.bob, "cancel");
    assert!(s.client.try_cancel(&s.alice, &KYC).is_err());
    assert!(!s.client.is_cancelled(&s.alice, &KYC));
    auth_as(&s, &s.owner, "cancel");
    assert!(s.client.try_cancel(&s.alice, &KYC).is_ok());
}

#[test]
fn only_the_owner_can_restore() {
    let s = Setup::new();
    s.client.cancel(&s.alice, &KYC);
    auth_as(&s, &s.alice, "restore");
    assert!(s.client.try_restore(&s.alice, &KYC).is_err());
    assert!(s.client.is_cancelled(&s.alice, &KYC));
    auth_as(&s, &s.owner, "restore");
    assert!(s.client.try_restore(&s.alice, &KYC).is_ok());
}

#[test]
fn only_the_owner_can_allow_or_remove_keys() {
    let s = Setup::new();
    s.env.mock_auths(&[]);
    assert!(s
        .client
        .try_allow_key(&s.public_key(), &s.registry, &3)
        .is_err());
    assert!(s
        .client
        .try_remove_key(&s.public_key(), &s.registry, &KYC)
        .is_err());
}
