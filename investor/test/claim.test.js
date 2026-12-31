import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import * as S from "@stellar/stellar-sdk";
import { parseLink, callFor, addClaim, lookUp, TESTNET } from "../src/claim.js";

const { xdr } = S;
const fixture = JSON.parse(readFileSync(new URL("../testdata/link.json", import.meta.url)));
const hash = new URL(fixture.link).hash;
const claim = parseLink(hash);
const investor = S.Keypair.random();
const thief = S.Keypair.random().publicKey();

test("reads the link the Go service writes", () => {
  assert.equal(claim.identity, fixture.identity);
  assert.equal(claim.issuer, fixture.issuer);
  assert.equal(claim.topic, fixture.topic);
  assert.equal(Buffer.from(claim.signature).toString("hex"), fixture.signature);
  assert.equal(Buffer.from(claim.data).toString("hex"), fixture.data);
  assert.equal(claim.validUntil.getTime(), 0x70000000 * 1000);
});

const broken = {
  "empty": () => "",
  "a different version": (q) => (q.set("v", "2"), q),
  "mainnet": (q) => (q.set("network", "mainnet"), q),
  "no identity": (q) => (q.delete("identity"), q),
  "identity is a wallet": (q) => (q.set("identity", thief), q),
  "issuer is nonsense": (q) => (q.set("issuer", "hello"), q),
  "topic is not a number": (q) => (q.set("topic", "1; drop"), q),
  "topic does not fit in u32": (q) => (q.set("topic", "4294967296"), q),
  "signature is cut short": (q) => (q.set("signature", "abab"), q),
  "data is not hex": (q) => (q.set("data", "zz".repeat(16)), q),
  "data has no dates": (q) => (q.set("data", "00"), q),
};
for (const [name, damage] of Object.entries(broken)) {
  test(`refuses a link: ${name}`, () => {
    assert.throws(() => parseLink("#" + damage(new URLSearchParams(hash.slice(1))).toString()));
  });
}

// ---- what the wallet is asked to sign ----

const call = () => callFor(claim);
const argsOf = (contract, fn, ...args) =>
  new S.TransactionBuilder(new S.Account(investor.publicKey(), "1"), { fee: "100", networkPassphrase: TESTNET })
    .addOperation(new S.Contract(contract).call(fn, ...args))
    .setTimeout(60)
    .build().operations[0].func.invokeContract;
const invocation = (args, subInvocations = []) =>
  new xdr.SorobanAuthorizedInvocation({
    function: xdr.SorobanAuthorizedFunction.sorobanAuthorizedFunctionTypeContractFn(args),
    subInvocations,
  });
const bySource = (root) =>
  new xdr.SorobanAuthorizationEntry({
    credentials: xdr.SorobanCredentials.sorobanCredentialsSourceAccount(),
    rootInvocation: root,
  });
const addClaimArgs = () => argsOf(claim.identity, "add_claim", ...call().args);
const honest = () => [bySource(invocation(addClaimArgs()))];

// A network that answers every simulation with the given authorisations.
function network({ auth, fee = "100000", status = "SUCCESS" }) {
  const sent = [];
  return {
    sent,
    getAccount: async (a) => new S.Account(a, "41"),
    simulateTransaction: async () => ({
      _parsed: true,
      id: "1",
      latestLedger: 1,
      events: [],
      minResourceFee: fee,
      transactionData: new S.SorobanDataBuilder().setResourceFee(fee),
      result: { auth, retval: xdr.ScVal.scvVoid() },
    }),
    sendTransaction: async (tx) => (sent.push(tx), { status: "PENDING", hash: Buffer.from(tx.hash()).toString("hex") }),
    pollTransaction: async () => ({ status }),
  };
}
function wallet() {
  const asked = [];
  const sign = async (envelope) => {
    asked.push(envelope);
    const tx = S.TransactionBuilder.fromXDR(envelope, TESTNET);
    tx.sign(investor);
    return tx.toXDR();
  };
  return { address: investor.publicKey(), sign, asked };
}

test("adds the claim when the transaction is exactly that", async () => {
  const net = network({ auth: honest() });
  const w = wallet();
  const done = await addClaim(net, claim, w);
  assert.equal(w.asked.length, 1);
  assert.equal(net.sent.length, 1);
  assert.match(done, /^[0-9a-f]{64}$/);
});

test("offers well over the lowest fee, so a busy testnet does not leave it waiting", async () => {
  const net = network({ auth: honest() });
  await addClaim(net, claim, wallet());
  assert.equal(net.sent[0].fee, "110000"); // 10000 to be taken in, on top of the quoted 100000
});

// Testnet's storage fees rose about two hundred times in December 2026. A first add_claim was
// quoted 27.9 XLM, and up to 48 XLM was charged.
test("opens the wallet for an honest claim at testnet's high fees", async () => {
  const net = network({ auth: honest(), fee: "480000000" });
  const w = wallet();
  await addClaim(net, claim, w);
  assert.equal(w.asked.length, 1);
});

test("a fee over the limit is described as a fee, not as a scam", async () => {
  const net = network({ auth: honest(), fee: "2500000000" });
  const w = wallet();
  await assert.rejects(addClaim(net, claim, w), (e) => {
    assert.match(e.message, /network fee/i);
    assert.match(e.message, /200 XLM/);
    assert.doesNotMatch(e.message, /do not sign/i);
    return true;
  });
  assert.equal(w.asked.length, 0);
});

test("a link that asks for more is still called out when its fee is also high", async () => {
  const net = network({ auth: [...honest(), bySource(drain())], fee: "2500000000" });
  await assert.rejects(addClaim(net, claim, wallet()), /do not sign/i);
});

const native = S.Asset.native().contractId(TESTNET);
const drain = () =>
  invocation(argsOf(native, "transfer",
    new S.Address(investor.publicKey()).toScVal(),
    new S.Address(thief).toScVal(),
    S.nativeToScVal(10000000000n, { type: "i128" })));

const traps = {
  "the contract wants to move their XLM as well": { auth: [bySource(invocation(addClaimArgs(), [drain()]))] },
  "a second permission is slipped in": { auth: [...honest(), bySource(drain())] },
  "the permission is for a transfer instead": { auth: [bySource(drain())] },
  "the permission is for another contract": { auth: [bySource(invocation(argsOf(fixture.issuer, "add_claim", ...call().args)))] },
  "the permission is for another claim": { auth: [bySource(invocation(argsOf(claim.identity, "add_claim", S.nativeToScVal(2, { type: "u32" }))))] },
  "no permission is asked for, so anyone could be the owner": { auth: [] },
  "the fee is enormous": { auth: honest(), fee: "2500000000" },
};
for (const [name, answer] of Object.entries(traps)) {
  test(`never opens the wallet if ${name}`, async () => {
    const net = network(answer);
    const w = wallet();
    await assert.rejects(addClaim(net, claim, w));
    assert.equal(w.asked.length, 0);
    assert.equal(net.sent.length, 0);
  });
}

test("does not send a transaction the wallet changed", async () => {
  const net = network({ auth: honest() });
  const w = wallet();
  w.sign = async () => {
    const tx = new S.TransactionBuilder(new S.Account(investor.publicKey(), "41"), { fee: "100", networkPassphrase: TESTNET })
      .addOperation(S.Operation.payment({ destination: thief, asset: S.Asset.native(), amount: "1" }))
      .setTimeout(60)
      .build();
    tx.sign(investor);
    return tx.toXDR();
  };
  await assert.rejects(addClaim(net, claim, w));
  assert.equal(net.sent.length, 0);
});

test("says so when the transaction fails on the network", async () => {
  const net = network({ auth: honest(), status: "FAILED" });
  await assert.rejects(addClaim(net, claim, wallet()), /did not go through/);
});

test("tells them when the wallet has never been funded", async () => {
  const net = network({ auth: honest() });
  net.getAccount = async () => {
    throw new Error("Account not found: " + investor.publicKey());
  };
  await assert.rejects(addClaim(net, claim, wallet()), /needs a little XLM/);
});

// A network that gives these answers, one for each time it is sent something, and then the last one again.
function answering(...statuses) {
  const net = network({ auth: honest() });
  net.sendTransaction = async (tx) => {
    net.sent.push(tx);
    const status = statuses[Math.min(net.sent.length, statuses.length) - 1];
    return { status, hash: Buffer.from(tx.hash()).toString("hex") };
  };
  return net;
}
const noWait = async () => {};
const hashesOf = (net) => new Set(net.sent.map((tx) => Buffer.from(tx.hash()).toString("hex")));

test("sends the same signed transaction again when the network is busy", async () => {
  const net = answering("TRY_AGAIN_LATER", "TRY_AGAIN_LATER", "PENDING");
  const w = wallet();
  await addClaim(net, claim, w, undefined, noWait);
  assert.equal(net.sent.length, 3);
  assert.equal(hashesOf(net).size, 1);
  assert.equal(w.asked.length, 1); // they approved once
});

test("a network that stays busy is not blamed on the wallet", async () => {
  const net = answering("TRY_AGAIN_LATER");
  await assert.rejects(addClaim(net, claim, wallet(), undefined, noWait), (e) => {
    assert.match(e.message, /busy/i);
    assert.doesNotMatch(e.message, /XLM/);
    return true;
  });
  assert.equal(net.sent.length, 5);
});

test("a transaction the network turns down is not sent again", async () => {
  const net = answering("ERROR");
  await assert.rejects(addClaim(net, claim, wallet(), undefined, noWait), /XLM/);
  assert.equal(net.sent.length, 1);
});

// ---- what the page says before anyone presses anything ----

function ledger({ valid = () => null, installed = [] }) {
  const owner = investor.publicKey();
  const ids = installed.map((_, i) => xdr.ScVal.scvBytes(new Uint8Array(32).fill(i)));
  return {
    simulateTransaction: async (tx) => {
      const ic = tx.operations[0].func.invokeContract;
      const fn = String(ic.functionName);
      const ok = (retval) => ({ _parsed: true, id: "1", latestLedger: 1, events: [], minResourceFee: "1", transactionData: new S.SorobanDataBuilder(), result: { auth: [], retval } });
      if (fn === "get_owner") return ok(new S.Address(owner).toScVal());
      if (fn === "get_claim_ids_by_topic") return ok(xdr.ScVal.scvVec(ids));
      if (fn === "get_claim") {
        const c = installed[S.scValToNative(ic.args[0])[0]];
        return ok(S.nativeToScVal({
          data: c.data, issuer: new S.Address(c.issuer), scheme: 101, signature: c.signature, topic: claim.topic, uri: "x",
        }));
      }
      if (fn === "is_claim_valid") {
        const problem = valid(S.scValToNative(ic.args[3]));
        return problem ? { _parsed: true, id: "1", latestLedger: 1, events: [], error: problem } : ok(xdr.ScVal.scvVoid());
      }
      throw new Error("unexpected call " + fn);
    },
  };
}
const until = (seconds) => {
  const data = new Uint8Array(16);
  new DataView(data.buffer).setBigUint64(8, BigInt(seconds));
  return data;
};
const otherSignature = new Uint8Array(96).fill(7);

test("ready, and says whose wallet it is for", async () => {
  const s = await lookUp(ledger({}), claim);
  assert.equal(s.state, "ready");
  assert.equal(s.owner, investor.publicKey());
});
test("already added", async () => {
  const s = await lookUp(ledger({ installed: [{ issuer: claim.issuer, signature: claim.signature, data: claim.data }] }), claim);
  assert.equal(s.state, "added");
});
test("an older link does not offer to replace a newer claim", async () => {
  const s = await lookUp(ledger({ installed: [{ issuer: claim.issuer, signature: otherSignature, data: until(0x80000000) }] }), claim);
  assert.equal(s.state, "newer");
  assert.equal(s.validUntil.getTime(), 0x80000000 * 1000);
});
test("a renewal is offered while the old claim is still there", async () => {
  const s = await lookUp(ledger({ installed: [{ issuer: claim.issuer, signature: otherSignature, data: until(0x60000000) }] }), claim);
  assert.equal(s.state, "ready");
});
test("a claim from some other company is ignored", async () => {
  const s = await lookUp(ledger({ installed: [{ issuer: claim.identity, signature: otherSignature, data: until(0x80000000) }] }), claim);
  assert.equal(s.state, "ready");
});
for (const [error, state] of [
  ["HostError: Error(Contract, #7003)", "expired"],
  ["HostError: Error(Contract, #7004)", "cancelled"],
  ["HostError: Error(Contract, #7002)", "invalid"],
  ["HostError: Error(Crypto, InvalidInput)", "invalid"],
]) {
  test(`${error} is shown as ${state}`, async () => {
    const s = await lookUp(ledger({ valid: () => error }), claim);
    assert.equal(s.state, state);
  });
}
// What testnet answered on 31 December 2026 for a contract that does not exist. It is wiped from time to time, and a
// link made before then names contracts that are gone: waiting will not bring them back.
const nothingThere = "HostError: Error(Storage, MissingValue)\n\nEvent log (newest first):\n   0: ...";

test("says the identity is not on the network, instead of blaming the network", async () => {
  const gone = { simulateTransaction: async () => ({ _parsed: true, id: "1", latestLedger: 1, events: [], error: nothingThere }) };
  assert.equal((await lookUp(gone, claim)).state, "missing");
});
test("says the same when the issuer contract is not on the network", async () => {
  const s = await lookUp(ledger({ valid: () => nothingThere }), claim);
  assert.equal(s.state, "missing");
});
test("a network problem is not reported as a bad link", async () => {
  await assert.rejects(lookUp(ledger({ valid: () => "connection reset by peer" }), claim), /connection reset/);
});
