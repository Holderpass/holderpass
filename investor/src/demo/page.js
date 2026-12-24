// The demo page: one button, and the story's steps shown as they happen.
import * as S from "@stellar/stellar-sdk";
import { testnet, RPC } from "./chain.js";
import { runStory, STEPS } from "./story.js";

const CONTRACTS = ["topics", "issuer", "registry", "verifier", "compliance", "token", "identity"];

const $ = (id) => document.getElementById(id);
const step = (name) => document.querySelector(`[data-step="${name}"]`);

async function codes() {
  const read = async (name) => {
    const answer = await fetch(`contracts/${name}.wasm`);
    if (!answer.ok) throw new Error(`contracts/${name}.wasm: ${answer.status}`);
    return [name, new Uint8Array(await answer.arrayBuffer())];
  };
  return Object.fromEntries(await Promise.all(CONTRACTS.map(read)));
}

function report(name, state, { note, tx } = {}) {
  const item = step(name);
  item.dataset.state = state;
  item.querySelector(".note").textContent = note ?? "";
  if (tx) {
    const link = document.createElement("a");
    link.href = `https://stellar.expert/explorer/testnet/tx/${tx}`;
    link.target = "_blank";
    link.rel = "noreferrer";
    link.textContent = "See it on Stellar";
    item.querySelector(".note").append(" ", link);
  }
}

$("start").onclick = async () => {
  $("start").disabled = true;
  $("start").textContent = "Running…";
  $("problem").hidden = true;
  for (const name of STEPS) report(name, "waiting");
  try {
    await runStory(testnet(new S.rpc.Server(RPC)), await codes(), report);
    $("start").textContent = "Run it again";
  } catch (e) {
    console.error(e);
    const at = document.querySelector('[data-state="working"]');
    if (at) at.dataset.state = "failed";
    $("problem").textContent = `It stopped: ${e.message.split("\n")[0].slice(0, 200)}. This is testnet, which is sometimes busy. Try again.`;
    $("problem").hidden = false;
    $("start").textContent = "Try again";
  }
  $("start").disabled = false;
};
