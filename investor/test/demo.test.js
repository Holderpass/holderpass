import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import * as S from "@stellar/stellar-sdk";
import { claimMessage, signClaim } from "../src/demo/signing.js";
import { testnet } from "../src/demo/chain.js";
import { runStory, STEPS } from "../src/demo/story.js";

// The same answers from OpenZeppelin's own code that the Go tests use.
const vectors = JSON.parse(readFileSync(new URL("../../claim/testdata/vectors.json", import.meta.url)));
const hex = (bytes) => Buffer.from(bytes).toString("hex");

test("signs the same message OpenZeppelin builds, for every vector", () => {
  assert.ok(vectors.length > 0);
  for (const v of vectors) {
    const message = claimMessage({ passphrase: v.networkPassphrase, ...v, data: Buffer.from(v.claimData, "hex") });
    assert.equal(hex(message), v.message, v.name);
  }
});

test("a signature is the public key, then a signature over that message", () => {
  const key = S.Keypair.random();
  const v = vectors[0];
  const subject = { passphrase: v.networkPassphrase, ...v, data: Buffer.from(v.claimData, "hex") };
  const signature = signClaim(key, subject);
  assert.equal(signature.length, 96);
  assert.equal(hex(signature.slice(0, 32)), hex(key.rawPublicKey()));
  assert.ok(key.verify(Buffer.from(v.message, "hex"), Buffer.from(signature.slice(32))));
});

const contract = S.StrKey.encodeContract(Buffer.alloc(32, 7));
const answers = (sim) => testnet({
  getAccount: async (address) => new S.Account(address, "1"),
  simulateTransaction: async () => sim,
});

test("the demo offers well over the lowest fee, so a busy testnet does not leave it waiting", async () => {
  const offered = [];
  const chain = testnet({
    getAccount: async (address) => new S.Account(address, "1"),
    prepareTransaction: async (tx) => (offered.push(tx.fee), tx),
    sendTransaction: async () => ({ status: "PENDING", hash: "00" }),
    pollTransaction: async () => ({ status: "SUCCESS" }),
  });
  await chain.call(S.Keypair.random(), contract, "mint", []);
  assert.deepEqual(offered, ["10000"]);
});

test("a refusal is the contract's error number", async () => {
  const chain = answers({ error: "HostError: Error(Contract, #304)\n\nEvent log ..." });
  assert.equal(await chain.refusal(S.Keypair.random(), contract, "mint", []), 304);
});

test("a call that would go through is not a refusal", async () => {
  assert.equal(await answers({ result: {} }).refusal(S.Keypair.random(), contract, "mint", []), null);
});

test("any other failure is an error, never a refusal", async () => {
  const chain = answers({ error: "HostError: Error(WasmVm, UnexpectedSize)" });
  await assert.rejects(chain.refusal(S.Keypair.random(), contract, "mint", []), /UnexpectedSize/);
});

// A chain that only remembers what it was asked. `refusals` are its answers,
// in order, to "would this send be refused?".
function fakeChain(refusals = [304, 304]) {
  const calls = [];
  let deployed = 0;
  const receipt = (what) => ({ tx: `tx-${calls.push(what)}` });
  return {
    calls,
    fund: async () => {},
    install: async (_key, codes) => codes,
    deploy: async (_key, hash) => ({ id: S.StrKey.encodeContract(Buffer.alloc(32, ++deployed)), ...receipt(`deploy ${hash}`) }),
    call: async (_key, _id, fn) => receipt(fn),
    read: async (_id, fn) => (fn === "balance" ? 1_000_000_000n : 0),
    refusal: async () => refusals.shift(),
  };
}
const codes = Object.fromEntries(["topics", "issuer", "registry", "verifier", "compliance", "token", "identity"].map((n) => [n, n]));

async function run(chain) {
  const seen = [];
  await runStory(chain, codes, (step, state, info) => seen.push({ step, state, ...info }));
  return seen;
}

test("tells the whole story in order", async () => {
  const chain = fakeChain();
  const seen = await run(chain);
  const ended = seen.filter((s) => s.state !== "working");
  assert.deepEqual(ended.map((s) => s.step), STEPS);
  // A refused send must not end looking like one that arrived.
  assert.deepEqual(ended.map((s) => s.state), ["done", "refused", "done", "done", "done", "refused"]);
  const after = chain.calls.slice(chain.calls.indexOf("add_identity") + 1);
  assert.deepEqual(after, ["add_claim", "mint", "cancel"]);
  assert.match(seen.find((s) => s.step === "send" && s.state === "done").note, /100/);
});

test("stops if the unverified investor would have received the token", async () => {
  const chain = fakeChain([null, 304]);
  await assert.rejects(run(chain), /should have been refused/);
  assert.ok(!chain.calls.includes("add_claim"));
});

test("stops if a cancelled investor would still receive the token", async () => {
  await assert.rejects(run(fakeChain([304, null])), /should have been refused/);
});

test("stops if the send is refused for some other reason", async () => {
  await assert.rejects(run(fakeChain([1002, 304])), /should have been refused/);
});

// Node has Buffer and a browser does not, so a test run alone would never notice.
test("the demo's code does not use what only Node has", () => {
  for (const name of ["signing.js", "chain.js", "story.js", "page.js"]) {
    assert.doesNotMatch(readFileSync(new URL(`../src/demo/${name}`, import.meta.url), "utf8"), /\bBuffer\.|\bprocess\./, name);
  }
});
