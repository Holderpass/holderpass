#![no_std]
//! A claim issuer for OpenZeppelin's Stellar RWA tokens (SEP-57) that can
//! cancel one holder's claims.
//!
//! Signing keys and claim checks work as in OpenZeppelin's example issuer. On
//! top of that, the owner can:
//!
//! - [`Issuer::cancel`] a holder for a claim topic: every claim they hold from
//!   this issuer for that topic stops verifying, and so does any claim signed
//!   for them later. Other holders are not affected.
//! - [`Issuer::restore`] them: new claims can verify again. Claims signed
//!   before the cancellation stay dead.
//! - [`Issuer::set_canceller`]: name a second address that can cancel holders
//!   and do nothing else, for a key that has to live on a server.
//!
//! `identity` is the holder's identity contract, the address their claims are
//! about, not their wallet address.

use soroban_sdk::{
    contract, contracterror, contractevent, contractimpl, contracttype, panic_with_error, Address,
    Bytes, Env,
};
use stellar_access::ownable::{self, Ownable};
use stellar_macros::only_owner;
use stellar_tokens::rwa::identity_verification::claim_issuer::{
    allow_key, get_current_nonce_for, invalidate_claim_signatures, is_claim_expired,
    is_key_allowed_for_registry, is_key_allowed_for_topic, remove_key, ClaimIssuer,
    Ed25519Verifier, SignatureVerifier,
};

#[cfg(test)]
mod test;

pub const ED25519_SCHEME: u32 = 101;

const DAY_IN_LEDGERS: u32 = 17_280;
const TTL_THRESHOLD: u32 = 30 * DAY_IN_LEDGERS;
const TTL_EXTEND_TO: u32 = 120 * DAY_IN_LEDGERS;

#[contracterror]
#[derive(Copy, Clone, Debug, Eq, PartialEq)]
#[repr(u32)]
pub enum Error {
    /// The signature scheme is not Ed25519 (101).
    UnsupportedScheme = 7001,
    /// The signing key is not allowed for this claim topic.
    KeyNotAllowed = 7002,
    /// The claim is past its `valid_until`.
    Expired = 7003,
    /// This holder is cancelled for this claim topic.
    Cancelled = 7004,
    /// `cancel` was called by someone who is neither the owner nor the canceller.
    NotAllowedToCancel = 7007,
    /// `cancel` was called for a holder who is already cancelled.
    AlreadyCancelled = 7005,
    /// `restore` was called for a holder who is not cancelled.
    NotCancelled = 7006,
}

#[contracttype]
#[derive(Clone)]
enum Key {
    Cancelled(Address, u32),
    Canceller,
}

#[contractevent]
#[derive(Clone, Debug, Eq, PartialEq)]
pub struct HolderCancelled {
    #[topic]
    pub identity: Address,
    #[topic]
    pub claim_topic: u32,
}

#[contractevent]
#[derive(Clone, Debug, Eq, PartialEq)]
pub struct HolderRestored {
    #[topic]
    pub identity: Address,
    #[topic]
    pub claim_topic: u32,
}

#[contract]
pub struct Issuer;

#[contractimpl]
impl Issuer {
    pub fn __constructor(e: &Env, owner: Address) {
        ownable::set_owner(e, &owner);
    }

    /// Lets `public_key` sign claims for `claim_topic`. `registry` is the
    /// claim-topics-and-issuers contract that trusts this issuer.
    #[only_owner]
    pub fn allow_key(e: &Env, public_key: Bytes, registry: Address, claim_topic: u32) {
        allow_key(e, &public_key, &registry, ED25519_SCHEME, claim_topic);
    }

    /// Stops `public_key` signing for `claim_topic`. This invalidates the
    /// claims of *every* holder that key signed for. To act against one
    /// holder, use [`Self::cancel`].
    #[only_owner]
    pub fn remove_key(e: &Env, public_key: Bytes, registry: Address, claim_topic: u32) {
        remove_key(e, &public_key, &registry, ED25519_SCHEME, claim_topic);
    }

    pub fn is_key_allowed(e: &Env, public_key: Bytes, registry: Address, claim_topic: u32) -> bool {
        is_key_allowed_for_topic(e, &public_key, ED25519_SCHEME, claim_topic)
            && is_key_allowed_for_registry(e, &public_key, ED25519_SCHEME, &registry)
    }

    /// Lets `canceller` cancel holders, replacing any previous canceller. It
    /// cannot restore holders, change keys or name another canceller.
    #[only_owner]
    pub fn set_canceller(e: &Env, canceller: Address) {
        e.storage().instance().set(&Key::Canceller, &canceller);
    }

    #[only_owner]
    pub fn remove_canceller(e: &Env) {
        e.storage().instance().remove(&Key::Canceller);
    }

    pub fn canceller(e: &Env) -> Option<Address> {
        e.storage().instance().get(&Key::Canceller)
    }

    /// Cancels one holder for one claim topic, effective immediately.
    /// `operator` is the owner or the canceller, and must authorise the call.
    pub fn cancel(e: &Env, identity: Address, claim_topic: u32, operator: Address) {
        operator.require_auth();
        let operator = Some(operator);
        if operator != ownable::get_owner(e) && operator != Self::canceller(e) {
            panic_with_error!(e, Error::NotAllowedToCancel);
        }
        let key = Key::Cancelled(identity.clone(), claim_topic);
        if e.storage().persistent().has(&key) {
            panic_with_error!(e, Error::AlreadyCancelled);
        }
        // The flag refuses anything signed from now on. Moving the nonce makes
        // sure what was signed before stays invalid after a restore.
        invalidate_claim_signatures(e, &identity, claim_topic);
        e.storage().persistent().set(&key, &());
        e.storage()
            .persistent()
            .extend_ttl(&key, TTL_THRESHOLD, TTL_EXTEND_TO);
        HolderCancelled {
            identity,
            claim_topic,
        }
        .publish(e);
    }

    /// Lifts a cancellation. The holder needs a new claim, signed with the
    /// current [`Self::nonce`].
    pub fn restore(e: &Env, identity: Address, claim_topic: u32) {
        ownable::enforce_owner_auth(e);
        let key = Key::Cancelled(identity.clone(), claim_topic);
        if !e.storage().persistent().has(&key) {
            panic_with_error!(e, Error::NotCancelled);
        }
        e.storage().persistent().remove(&key);
        HolderRestored {
            identity,
            claim_topic,
        }
        .publish(e);
    }

    pub fn is_cancelled(e: &Env, identity: Address, claim_topic: u32) -> bool {
        e.storage()
            .persistent()
            .has(&Key::Cancelled(identity, claim_topic))
    }

    /// The nonce a new claim for this holder and topic must be signed with.
    pub fn nonce(e: &Env, identity: Address, claim_topic: u32) -> u32 {
        get_current_nonce_for(e, &identity, claim_topic)
    }
}

#[contractimpl]
impl ClaimIssuer for Issuer {
    /// Panics if the claim is not valid, as OpenZeppelin's interface requires.
    fn is_claim_valid(
        e: &Env,
        identity: Address,
        claim_topic: u32,
        scheme: u32,
        sig_data: Bytes,
        claim_data: Bytes,
    ) {
        if scheme != ED25519_SCHEME {
            panic_with_error!(e, Error::UnsupportedScheme);
        }
        if e.storage()
            .persistent()
            .has(&Key::Cancelled(identity.clone(), claim_topic))
        {
            panic_with_error!(e, Error::Cancelled);
        }

        let signature = Ed25519Verifier::extract_signature_data(e, &sig_data);
        let public_key: Bytes = signature.public_key.clone().into();
        if !is_key_allowed_for_topic(e, &public_key, ED25519_SCHEME, claim_topic) {
            panic_with_error!(e, Error::KeyNotAllowed);
        }
        if is_claim_expired(e, &claim_data) {
            panic_with_error!(e, Error::Expired);
        }

        let message = Ed25519Verifier::build_message(e, &identity, claim_topic, &claim_data);
        Ed25519Verifier::verify(e, &message, &signature);
    }
}

#[contractimpl(contracttrait)]
impl Ownable for Issuer {}
