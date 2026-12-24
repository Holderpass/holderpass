// Signs a claim in OpenZeppelin's format, for the demo page only. A real issuer
// signs in Go (claim/claim.go); both are tested against the same vectors.
import * as S from "@stellar/stellar-sdk";

const MESSAGE_DOMAIN = 0x01;

/** Claim data: when it was made and when it stops being valid, in Unix seconds. */
export function claimData(createdAt, validUntil) {
  const data = new Uint8Array(16);
  const view = new DataView(data.buffer);
  view.setBigUint64(0, BigInt(createdAt));
  view.setBigUint64(8, BigInt(validUntil));
  return data;
}

/** The bytes a claim signature covers: OpenZeppelin's build_claim_message. */
export function claimMessage({ passphrase, issuer, identity, topic, nonce, data }) {
  const address = (a) => new S.Address(a).toScVal().toXDR();
  return join(
    Uint8Array.of(MESSAGE_DOMAIN),
    S.hash(new TextEncoder().encode(passphrase)),
    address(issuer),
    address(identity),
    u32be(topic),
    u32be(nonce),
    data,
  );
}

/** Signature data as the Ed25519 verifier reads it: public key, then signature. */
export function signClaim(key, subject) {
  return join(key.rawPublicKey(), key.sign(claimMessage(subject)));
}

function u32be(n) {
  const out = new Uint8Array(4);
  new DataView(out.buffer).setUint32(0, n);
  return out;
}

function join(...parts) {
  const out = new Uint8Array(parts.reduce((n, p) => n + p.length, 0));
  let at = 0;
  for (const part of parts) {
    out.set(part, at);
    at += part.length;
  }
  return out;
}
