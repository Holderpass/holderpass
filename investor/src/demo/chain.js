// The demo's calls to Stellar testnet. Every key it is given was made in this
// browser a moment ago; it has no way to open a wallet.
import * as S from "@stellar/stellar-sdk";

export const RPC = "https://soroban-testnet.stellar.org";
const FRIENDBOT = "https://friendbot.stellar.org";
const PASSPHRASE = S.Networks.TESTNET;
// The lowest fee there is, 100 stroops, can be left waiting on a busy testnet until it times out. This is what is
// offered to be taken in, before the cost of running the call. Testnet XLM is free.
const INCLUSION_FEE = "10000";

export function testnet(server, fetch = globalThis.fetch, pause = (ms) => new Promise((r) => setTimeout(r, ms))) {
  // For questions only: public testnet drops a request now and then. Sending is
  // never repeated blindly.
  async function retry(ask) {
    for (let attempt = 1; ; attempt++) {
      try {
        return await ask();
      } catch (e) {
        if (attempt === 4) throw e;
        await pause(2000);
      }
    }
  }

  const build = (account, operation) =>
    new S.TransactionBuilder(account, { fee: INCLUSION_FEE, networkPassphrase: PASSPHRASE })
      .addOperation(operation)
      .setTimeout(120)
      .build();

  const operation = (contract, fn, args) => new S.Contract(contract).call(fn, ...args);

  async function send(key, op) {
    const account = await retry(() => server.getAccount(key.publicKey()));
    const tx = await retry(() => server.prepareTransaction(build(account, op)));
    tx.sign(key);
    let sent = await server.sendTransaction(tx);
    // "Try again later" means it was not taken, so the same signed transaction can go again.
    for (let attempt = 0; sent.status === "TRY_AGAIN_LATER" && attempt < 4; attempt++) {
      await pause(3000);
      sent = await server.sendTransaction(tx);
    }
    if (sent.status !== "PENDING" && sent.status !== "DUPLICATE") throw new Error(`not accepted: ${sent.status}`);
    const result = await server.pollTransaction(sent.hash, { attempts: 60 });
    if (result.status !== "SUCCESS") throw new Error(`transaction ${sent.hash}: ${result.status}`);
    return { tx: sent.hash, value: result.returnValue };
  }

  // What the network says would happen, without sending anything.
  async function simulate(account, contract, fn, args) {
    const sim = await server.simulateTransaction(build(account, operation(contract, fn, args)));
    return S.rpc.Api.isSimulationError(sim) ? { error: sim.error } : { value: sim.result?.retval };
  }

  return {
    /** Gives a new account free test XLM. */
    fund: (key) =>
      retry(async () => {
        const answer = await fetch(`${FRIENDBOT}/?addr=${key.publicKey()}`);
        if (!answer.ok) throw new Error(`friendbot answered ${answer.status}`);
      }),

    /**
     * Makes sure each contract's code is on testnet, which is wiped now and
     * then, and returns its hash by name. `codes` is name -> bytes.
     */
    async install(key, codes) {
      const hashes = Object.fromEntries(Object.entries(codes).map(([name, wasm]) => [name, S.hash(wasm)]));
      const there = await Promise.all(
        Object.values(hashes).map((hash) => server.getContractWasmByHash(hash).then(() => true, () => false)),
      );
      // One at a time: they all come from the same account.
      for (const [i, wasm] of Object.values(codes).entries()) {
        if (!there[i]) await send(key, S.Operation.uploadContractWasm({ wasm }));
      }
      return hashes;
    },

    async deploy(key, wasmHash, constructorArgs) {
      const { tx, value } = await send(key, S.Operation.createCustomContract({
        address: new S.Address(key.publicKey()),
        wasmHash,
        constructorArgs,
        salt: crypto.getRandomValues(new Uint8Array(32)),
      }));
      return { tx, id: S.Address.fromScVal(value).toString() };
    },

    call: (key, contract, fn, args) => send(key, operation(contract, fn, args)),

    async read(contract, fn, args = []) {
      const nobody = new S.Account(S.Keypair.random().publicKey(), "0");
      const answer = await retry(() => simulate(nobody, contract, fn, args));
      if (answer.error) throw new Error(answer.error);
      return S.scValToNative(answer.value);
    },

    /**
     * The contract's error number if this call would be refused, null if it
     * would go through. Any other failure is thrown.
     */
    async refusal(key, contract, fn, args) {
      const account = await retry(() => server.getAccount(key.publicKey()));
      const answer = await retry(() => simulate(account, contract, fn, args));
      if (!answer.error) return null;
      const number = answer.error.match(/Error\(Contract, #(\d+)\)/);
      if (!number) throw new Error(answer.error);
      return Number(number[1]);
    },
  };
}
