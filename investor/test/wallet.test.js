import assert from "node:assert/strict";
import { test } from "node:test";
import { TESTNET } from "../src/claim.js";
import { connect } from "../src/wallet.js";

const owner = "GAAAABBBBCCCCDDDD";

/** A wallet that answers like the real library, with one thing changed per test. */
function wallet(changes = {}) {
  const asked = [];
  return {
    asked,
    isConnected: async () => ({ isConnected: true }),
    requestAccess: async () => ({ address: owner }),
    getNetworkDetails: async () => ({ networkPassphrase: TESTNET }),
    signTransaction: async (xdr, options) => {
      asked.push({ xdr, options });
      return { signedTxXdr: `signed ${xdr}` };
    },
    ...changes,
  };
}

test("asks the right wallet, on testnet, to sign with the linked account", async () => {
  const api = wallet();
  const connected = await connect(owner, api);
  assert.equal(await connected.sign("tx"), "signed tx");
  assert.deepEqual(api.asked, [{ xdr: "tx", options: { networkPassphrase: TESTNET, address: owner } }]);
});

for (const [name, changes, message] of [
  ["there is no wallet", { isConnected: async () => ({ isConnected: false }) }, /couldn’t find/],
  ["the wallet refuses the site", { requestAccess: async () => ({ address: "", error: { code: -4 } }) }, /didn’t connect/],
  ["the wallet is on another account", { requestAccess: async () => ({ address: "GZZZZYYYY" }) }, /This link is for wallet/],
  ["the wallet is on another network", { getNetworkDetails: async () => ({ networkPassphrase: "other" }) }, /different network/],
]) {
  test(`does not go on if ${name}`, async () => {
    await assert.rejects(connect(owner, wallet(changes)), message);
  });
}

test("says nothing was sent when the signature is refused", async () => {
  const api = wallet({ signTransaction: async () => ({ signedTxXdr: "", error: { code: -4 } }) });
  const connected = await connect(owner, api);
  await assert.rejects(connected.sign("tx"), /nothing was sent/);
});
