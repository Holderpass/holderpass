// Freighter was renamed Varial in 2026. It is the same extension, with the same API.
import freighter from "@stellar/freighter-api";
import { Explained, TESTNET } from "./claim.js";

export const short = (address) => `${address.slice(0, 4)}…${address.slice(-4)}`;

/** Connects Freighter and checks it is the right wallet, on the right network. */
export async function connect(owner) {
  const found = await freighter.isConnected();
  if (found.error || !found.isConnected) {
    throw new Explained("We couldn’t find the Varial wallet (it used to be called Freighter) in this browser. Install it from freighter.app, then reload this page.");
  }
  const access = await freighter.requestAccess();
  if (access.error || !access.address) {
    throw new Explained("Your wallet didn’t connect. Unlock it, allow this site, and try again.");
  }
  if (access.address !== owner) {
    throw new Explained(`This link is for wallet ${short(owner)}, but your wallet is using ${short(access.address)}. Switch accounts in your wallet and try again.`);
  }
  const network = await freighter.getNetworkDetails();
  if (network.networkPassphrase !== TESTNET) {
    throw new Explained("Your wallet is on a different network. Switch it to Test Net and try again.");
  }
  return {
    address: access.address,
    async sign(transaction) {
      const result = await freighter.signTransaction(transaction, { networkPassphrase: TESTNET, address: access.address });
      if (result.error || !result.signedTxXdr) {
        throw new Explained("It wasn’t approved in your wallet, so nothing was sent.");
      }
      return result.signedTxXdr;
    },
  };
}
