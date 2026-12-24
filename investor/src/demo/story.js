// What the demo does, in order. It plays the company and the investor on a test
// token it creates for this one visit, so nothing is shared and there is no key
// to publish. No page code here: `chain` and `report` are handed in.
import * as S from "@stellar/stellar-sdk";
import { claimData, signClaim } from "./signing.js";

export const STEPS = ["setup", "refused", "verify", "send", "cancel", "blocked"];

const TOPIC = 1; // KYC
const SCHEME = 101; // Ed25519, in OpenZeppelin's numbering
const NOT_VERIFIED = 304; // the token's IdentityVerificationFailed
const AMOUNT = 1_000_000_000n; // 100 tokens of 7 decimals
const URI = "https://github.com/Holderpass/holderpass";
const SETUP_TRANSACTIONS = 13;

const address = (a) => new S.Address(a).toScVal();
const u32 = (n) => S.nativeToScVal(n, { type: "u32" });
const i128 = (n) => S.nativeToScVal(n, { type: "i128" });
const text = (s) => S.nativeToScVal(s, { type: "string" });
const bytes = (b) => S.xdr.ScVal.scvBytes(b);
const symbol = (s) => S.xdr.ScVal.scvSymbol(s);
const list = (values) => S.xdr.ScVal.scvVec(values);

// The registry wants a country for each holder. 566 is Nigeria.
function profile() {
  const entry = (key, val) => new S.xdr.ScMapEntry({ key: symbol(key), val });
  return list([S.xdr.ScVal.scvMap([
    entry("country", list([symbol("Individual"), list([symbol("Residence"), u32(566)])])),
    entry("metadata", S.xdr.ScVal.scvVoid()),
  ])]);
}

/**
 * Runs the whole story. `codes` is contract name -> wasm bytes, and
 * report(step, state, { note, tx }) is told as each step starts and ends.
 */
export async function runStory(chain, codes, report) {
  // company owns the token, investor wants it; the helpers only create contracts, so several can be made at once.
  const [company, investor, signer, ...helpers] = Array.from({ length: 6 }, () => S.Keypair.random());
  const [first, second, third] = helpers;
  const A = address(company.publicKey());
  const H = address(investor.publicKey());

  report("setup", "working", { note: "Getting free test XLM" });
  await Promise.all([company, investor, ...helpers].map((key) => chain.fund(key)));
  const hashes = await chain.install(company, codes);

  let made = 0;
  const count = async (work) => {
    const done = await work;
    report("setup", "working", { note: `${++made} of ${SETUP_TRANSACTIONS}` });
    return done;
  };
  const deploy = async (key, name, args) => (await count(chain.deploy(key, hashes[name], args))).id;
  const set = (contract, fn, args) => count(chain.call(company, contract, fn, args));

  const [topics, issuer, registry, compliance, identity] = await Promise.all([
    deploy(first, "topics", [A, A]),
    deploy(second, "issuer", [A]),
    deploy(third, "registry", [A, A]),
    deploy(company, "compliance", [A, A]),
    deploy(investor, "identity", [H]),
  ]);

  // The company's own calls go one by one. The token is made alongside them.
  const trust = async () => {
    await set(topics, "add_claim_topic", [u32(TOPIC), A]);
    await set(topics, "add_trusted_issuer", [address(issuer), list([u32(TOPIC)]), A]);
    await set(issuer, "allow_key", [bytes(signer.rawPublicKey()), address(topics), u32(TOPIC)]);
  };
  const makeToken = async () => {
    const verifier = await deploy(first, "verifier", [A, A, address(registry), address(topics)]);
    return deploy(first, "token", [text("Demo Fund"), text("DEMO"), A, A, address(compliance), address(verifier)]);
  };
  const [, token] = await Promise.all([trust(), makeToken()]);

  await set(registry, "bind_token", [address(token), A]);
  await set(compliance, "bind_token", [address(token), A]);
  await set(registry, "add_identity", [H, address(identity), profile(), A]);
  report("setup", "done", { note: "A new company, token and investor, made just for you." });

  const give = [H, i128(AMOUNT), A];
  const mustBeRefused = async () => {
    const why = await chain.refusal(company, token, "mint", give);
    if (why !== NOT_VERIFIED) {
      throw new Error(`the send should have been refused as not verified, but ${why === null ? "it would go through" : `it failed with error ${why}`}`);
    }
  };

  report("refused", "working");
  await mustBeRefused();
  report("refused", "refused", { note: "Refused, as it should be. The token itself checks, and this investor isn’t verified." });

  report("verify", "working");
  const nonce = await chain.read(issuer, "nonce", [address(identity), u32(TOPIC)]);
  const now = Math.floor(Date.now() / 1000);
  const data = claimData(now, now + 365 * 86400);
  const signature = signClaim(signer, {
    passphrase: S.Networks.TESTNET, issuer, identity, topic: TOPIC, nonce, data,
  });
  const added = await chain.call(investor, identity, "add_claim",
    [u32(TOPIC), u32(SCHEME), address(issuer), bytes(signature), bytes(data), text(URI)]);
  report("verify", "done", { note: "The company signed a claim, and the investor added it.", tx: added.tx });

  report("send", "working");
  const sent = await chain.call(company, token, "mint", give);
  const held = (await chain.read(token, "balance", [H])) / 10_000_000n;
  report("send", "done", { note: `Arrived. The investor now holds ${held} tokens.`, tx: sent.tx });

  report("cancel", "working");
  const cancelled = await chain.call(company, issuer, "cancel", [address(identity), u32(TOPIC), A]);
  report("cancel", "done", { note: "Only this one investor is cancelled.", tx: cancelled.tx });

  report("blocked", "working");
  await mustBeRefused();
  report("blocked", "refused", { note: "Refused, as it should be. They keep what they had, but can’t receive or send." });
}
