// Everything the investor page does with a claim. No DOM and no wallet code
// here, so all of it runs under `node --test`.
import * as S from "@stellar/stellar-sdk";

export const TESTNET = S.Networks.TESTNET;
export const RPC = "https://soroban-testnet.stellar.org";

const SCHEME = 101; // Ed25519, in OpenZeppelin's numbering
const URI = "https://github.com/Holderpass/holderpass";
// The most the wallet may be asked to pay. A testnet figure: testnet's storage fees rose about two
// hundred times in December 2026 (a first add_claim was quoted 28 XLM, and up to 48 was charged)
// and its XLM is free. This page needs a much lower limit before it ever works on mainnet.
const MAX_FEE = 2_000_000_000n; // 200 XLM, in stroops

/** An error whose message is written for the investor to read. */
export class Explained extends Error {}

/** Reads the claim out of the part of the link after the #. */
export function parseLink(hash) {
  const q = new URLSearchParams(hash.replace(/^#/, ""));
  const bad = () => new Explained("This link is incomplete. Ask for it to be sent again.");
  if (q.get("v") !== "1") throw bad();
  if (q.get("network") !== "testnet") throw new Explained("This page only works on Stellar testnet for now.");

  const identity = q.get("identity") ?? "";
  const issuer = q.get("issuer") ?? "";
  if (!S.StrKey.isValidContract(identity) || !S.StrKey.isValidContract(issuer)) throw bad();

  const topicText = q.get("topic") ?? "";
  const topic = Number(topicText);
  if (!/^\d+$/.test(topicText) || topic > 0xffffffff) throw bad();

  const signature = fromHex(q.get("signature") ?? "");
  const data = fromHex(q.get("data") ?? "");
  if (signature?.length !== 96 || !data || data.length < 16) throw bad();

  return { identity, issuer, topic, signature, data, validUntil: expiry(data) };
}

function fromHex(text) {
  if (!/^([0-9a-f]{2})+$/.test(text)) return null;
  return Uint8Array.from(text.match(/../g), (byte) => parseInt(byte, 16));
}

// Claim data starts with two u64s: created_at, then valid_until.
function expiry(data) {
  const seconds = new DataView(data.buffer, data.byteOffset).getBigUint64(8);
  return new Date(Number(seconds) * 1000);
}

/** The one contract call this page will ever ask anybody to sign. */
export function callFor(claim) {
  return {
    contract: claim.identity,
    function: "add_claim",
    args: [
      u32(claim.topic),
      u32(SCHEME),
      new S.Address(claim.issuer).toScVal(),
      S.xdr.ScVal.scvBytes(claim.signature),
      S.xdr.ScVal.scvBytes(claim.data),
      S.nativeToScVal(URI, { type: "string" }),
    ],
  };
}

// The lowest fee there is, 100 stroops, can be left waiting on a busy testnet until it times out. This is what is
// offered to be taken in, before the cost of running the call. Testnet XLM is free.
const INCLUSION_FEE = "10000";

const u32 = (n) => S.nativeToScVal(n, { type: "u32" });

function transaction(account, contract, fn, args) {
  return new S.TransactionBuilder(account, { fee: INCLUSION_FEE, networkPassphrase: TESTNET })
    .addOperation(new S.Contract(contract).call(fn, ...args))
    .setTimeout(300)
    .build();
}

/**
 * Says where this claim stands, without needing a wallet.
 * state is one of: ready, added, newer, expired, cancelled, invalid, missing.
 */
export async function lookUp(server, claim) {
  try {
    return await standing(server, claim);
  } catch (e) {
    // The network's answer for a contract that is not there. Testnet is wiped from time to time, and then a link made
    // before names contracts that are gone: waiting will not bring them back, so this is not a network problem.
    if (e.message.includes("Error(Storage, MissingValue)")) return { state: "missing", validUntil: claim.validUntil };
    throw e;
  }
}

async function standing(server, claim) {
  const read = async (contract, fn, ...args) => {
    const nobody = new S.Account(S.Keypair.random().publicKey(), "0");
    const sim = await server.simulateTransaction(transaction(nobody, contract, fn, args));
    if (S.rpc.Api.isSimulationError(sim)) throw new Error(sim.error);
    return sim.result.retval;
  };
  // null if the issuer contract accepts the claim, otherwise why not.
  const refusal = async (signature, data) => {
    try {
      await read(claim.issuer, "is_claim_valid", new S.Address(claim.identity).toScVal(),
        u32(claim.topic), u32(SCHEME), S.xdr.ScVal.scvBytes(signature), S.xdr.ScVal.scvBytes(data));
      return null;
    } catch (e) {
      if (/Error\((Contract|Crypto),/.test(e.message)) return e.message;
      throw e;
    }
  };

  const owner = S.scValToNative(await read(claim.identity, "get_owner"));
  const at = (state, validUntil = claim.validUntil) => ({ state, owner, validUntil });

  const why = await refusal(claim.signature, claim.data);
  if (why?.includes("#7004")) return at("cancelled");
  if (why?.includes("#7003")) return at("expired");
  if (why) return at("invalid");

  const ids = S.scValToNative(await read(claim.identity, "get_claim_ids_by_topic", u32(claim.topic)));
  for (const id of ids) {
    const have = S.scValToNative(await read(claim.identity, "get_claim", S.xdr.ScVal.scvBytes(id)));
    if (have.issuer !== claim.issuer) continue;
    const signature = new Uint8Array(have.signature);
    const data = new Uint8Array(have.data);
    if (same(signature, claim.signature) && same(data, claim.data)) return at("added");
    if (data.length >= 16 && expiry(data) >= claim.validUntil && !(await refusal(signature, data))) {
      return at("newer", expiry(data));
    }
  }
  return at("ready");
}

const same = (a, b) => a.length === b.length && a.every((byte, i) => byte === b[i]);

/**
 * Has `wallet` ({ address, sign }) add the claim, and waits until the network
 * confirms it. Returns the transaction hash.
 */
export async function addClaim(server, claim, wallet, onStep = () => {}, pause = (ms) => new Promise((r) => setTimeout(r, ms))) {
  let account;
  try {
    account = await server.getAccount(wallet.address);
  } catch (e) {
    if (/not found/i.test(e.message)) {
      throw new Explained("Your wallet needs a little XLM to pay the network fee. Add some, then try again.");
    }
    throw e;
  }

  const call = callFor(claim);
  const draft = transaction(account, call.contract, call.function, call.args);
  const sim = await server.simulateTransaction(draft);
  if (S.rpc.Api.isSimulationError(sim)) throw new Error(sim.error);
  if (S.rpc.Api.isSimulationRestore(sim)) {
    throw new Explained("Your identity contract has been archived by the network and has to be restored first. Contact the company that sent you this link.");
  }
  const tx = S.rpc.assembleTransaction(draft, sim).build();
  checkBeforeSigning(tx, claim, wallet.address);

  onStep("sign");
  const signed = S.TransactionBuilder.fromXDR(await wallet.sign(tx.toXDR()), TESTNET);
  if (!same(new Uint8Array(signed.hash()), new Uint8Array(tx.hash()))) {
    throw new Explained("Your wallet returned a different transaction from the one this page made, so nothing was sent.");
  }

  onStep("send");
  let sent = await server.sendTransaction(signed);
  // "Try again later" means the network did not take it, so the same signed transaction can go again.
  for (let attempt = 1; sent.status === "TRY_AGAIN_LATER" && attempt < 5; attempt++) {
    await pause(3000);
    sent = await server.sendTransaction(signed);
  }
  if (sent.status === "TRY_AGAIN_LATER") throw new Explained("The network is busy, so nothing was sent. Wait a minute, then try again.");
  if (sent.status !== "PENDING" && sent.status !== "DUPLICATE") {
    throw new Explained("The network did not accept the transaction. Check that your wallet has some XLM for the fee, then try again.");
  }
  const result = await server.pollTransaction(sent.hash, { attempts: 40 });
  if (result.status === "SUCCESS") return sent.hash;
  if (result.status === "FAILED") throw new Explained("The transaction did not go through. Nothing was added. Try again.");
  throw new Explained("The network is taking longer than usual. Reload this page in a minute to see whether it went through.");
}

// The link came from outside and names the contract to call. So before the
// wallet opens: this must be that one call, authorising that one call and
// nothing underneath it.
function checkBeforeSigning(tx, claim, address) {
  const refuse = (what) => {
    throw new Explained(`This link asks for more than adding your verification (${what}), so your wallet was not opened. Do not sign anything from it, and tell the company it claims to be from.`);
  };
  const call = callFor(claim);
  const isTheCall = (args) =>
    S.Address.fromScAddress(args.contractAddress).toString() === call.contract &&
    String(args.functionName) === call.function &&
    args.args.length === call.args.length &&
    args.args.every((arg, i) => arg.toXDR("base64") === call.args[i].toXDR("base64"));

  if (tx.source !== address) refuse("a different account");
  if (tx.operations.length !== 1) refuse("extra operations");
  const op = tx.operations[0];
  if (op.type !== "invokeHostFunction" || op.source) refuse("a different operation");
  if (op.func.type !== "hostFunctionTypeInvokeContract" || !isTheCall(op.func.invokeContract)) refuse("a different call");
  if (op.auth?.length !== 1) refuse("unexpected permissions");
  const { credentials, rootInvocation } = op.auth[0];
  if (credentials.type !== "sorobanCredentialsSourceAccount") refuse("unexpected permissions");
  if (rootInvocation.function.type !== "sorobanAuthorizedFunctionTypeContractFn" || !isTheCall(rootInvocation.function.contractFn)) {
    refuse("permission for a different call");
  }
  if (rootInvocation.subInvocations.length !== 0) refuse("permission to do something else as well");
  // Last, so a link that asks for more is told so even when its fee is also high.
  if (BigInt(tx.fee) > MAX_FEE) {
    throw new Explained("The network fee for this is more than the 200 XLM this page allows, so your wallet was not opened and nothing was sent. Try again later, or tell the company that sent you the link.");
  }
}
