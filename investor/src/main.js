import * as S from "@stellar/stellar-sdk";
import { parseLink, lookUp, addClaim, Explained, RPC } from "./claim.js";
import { connect, short } from "./wallet.js";

const $ = (id) => document.getElementById(id);
const server = new S.rpc.Server(RPC);
const date = (d) => d.toLocaleDateString("en-GB", { day: "numeric", month: "long", year: "numeric", timeZone: "UTC" });

function show(title, text) {
  $("title").textContent = title;
  $("text").textContent = text;
}

function fail(e) {
  console.error(e);
  $("problem").textContent = e instanceof Explained ? e.message : "Something went wrong reaching the Stellar network. Wait a moment and try again.";
  $("problem").hidden = false;
}

function done(title, text) {
  show(title, text);
  $("add").hidden = $("note").hidden = $("progress").hidden = $("problem").hidden = true;
}

async function start() {
  // The plain address, with no link on it: say what the page is for instead of calling it broken.
  if (!location.hash.slice(1)) {
    $("demo").hidden = false;
    return done("This page is for verified investors", "To add your verification, open the link the company sent you. It works on Stellar testnet only for now.");
  }
  let claim, found;
  try {
    claim = parseLink(location.hash);
  } catch (e) {
    return done("This link doesn’t work", e.message);
  }
  try {
    found = await lookUp(server, claim);
  } catch (e) {
    show("We couldn’t check your link", "");
    fail(e);
    $("add").textContent = "Try again";
    $("add").onclick = () => location.reload();
    $("add").hidden = false;
    return;
  }

  const until = date(found.validUntil);
  switch (found.state) {
    case "added":
      return done("You’re all set", `Your verification is already added. It’s valid until ${until}.`);
    case "newer":
      return done("You’re all set", `You already have a newer verification, valid until ${until}. You don’t need this link.`);
    case "expired":
      return done("This link has expired", "Ask the company that sent it to you for a new one.");
    case "cancelled":
      return done("This verification was cancelled", "Contact the company that sent you this link if you think that’s a mistake.");
    case "invalid":
      return done("This link doesn’t work", "The company that sent it needs to send you a new one.");
    case "missing":
      return done("This link doesn’t work any more", "What it points to is not on Stellar testnet, which is wiped from time to time. Ask the company that sent it for a new one.");
  }
  if (!found.owner.startsWith("G")) {
    return done("This is for a smart wallet", "This page can’t connect to smart wallets yet. Ask the company that sent you this link for another way to add it.");
  }

  show("You’ve been verified", "One last step: add your verification to your wallet’s identity, so you can receive and send the token.");
  $("wallet").textContent = short(found.owner);
  $("wallet").title = found.owner;
  $("until").textContent = until;
  $("issuer").textContent = short(claim.issuer);
  $("issuer").title = claim.issuer;
  $("facts").hidden = $("add").hidden = $("note").hidden = false;

  $("add").onclick = async () => {
    const step = (text) => {
      $("progress").textContent = text;
      $("progress").hidden = false;
    };
    $("add").disabled = true;
    $("problem").hidden = true;
    try {
      step("Connecting to your wallet…");
      const wallet = await connect(found.owner);
      step("Checking the transaction…");
      const hash = await addClaim(server, claim, wallet, (s) =>
        step(s === "sign" ? "Approve it in your wallet." : "Waiting for Stellar to confirm. This takes a few seconds."));
      done("You’re all set", `Your verification is added and valid until ${until}. You can close this page.`);
      $("receipt").querySelector("a").href = `https://stellar.expert/explorer/testnet/tx/${hash}`;
      $("receipt").hidden = false;
    } catch (e) {
      $("progress").hidden = true;
      $("add").disabled = false;
      $("add").textContent = "Try again";
      fail(e);
    }
  };
}

// Pasting a link into a tab already on this page changes only the part after the #, so read it again.
addEventListener("hashchange", () => location.reload());

start();
