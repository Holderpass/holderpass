#!/usr/bin/env bash
# Deploys OpenZeppelin's own example claim issuer (v0.8.0) to Stellar testnet,
# signs claims with holderpass, and asks the contract whether it accepts them.
#
# Needs: bash, curl, git, go, cargo with wasm32v1-none, and stellar-cli.
# Uses throwaway testnet accounts in a temporary directory. Takes a few minutes.
set -euo pipefail

here=$(cd "$(dirname "$0")/.." && pwd)
work=$(mktemp -d)
log="$work/commands.log"
: >"$log"
# The error message goes to fd 3, the terminal: a failing command may have
# its own output pointed at the log, and tail must not write into that.
exec 3>&2
trap 'status=$?; { echo "Failed on line $LINENO (exit $status). Last output:"; tail -25 "$log"; } >&3' ERR
set -E
export STELLAR_CONFIG_HOME="$work/config"
export CARGO_TARGET_DIR="${CARGO_TARGET_DIR:-$work/target}"
mkdir -p "$STELLAR_CONFIG_HOME"
net=(--network testnet)

echo "Building holderpass"
(cd "$here" && go build -o "$work/holderpass" ./cmd/holderpass)

echo "Building OpenZeppelin's contracts at v0.8.0"
# Set OZ_DIR to reuse an existing checkout of v0.8.0.
oz=${OZ_DIR:-}
if [ -z "$oz" ]; then
  oz="$work/oz"
  git -c advice.detachedHead=false clone -q --depth 1 --branch v0.8.0 https://github.com/OpenZeppelin/stellar-contracts.git "$oz"
fi
for c in claim-topics-and-issuers claim-issuer; do
  stellar contract build --manifest-path "$oz/examples/rwa/$c/Cargo.toml" >>"$log" 2>&1
done
wasm="$CARGO_TARGET_DIR/wasm32v1-none/release"

# The testnet faucet fails now and then, and stellar-cli does not always say
# so. Ask Horizon whether the account is really there, and retry if not.
new_account() {
  local who=$1
  stellar keys generate "$who" >>"$log" 2>&1
  for _ in 1 2 3 4 5 6; do
    stellar keys fund "$who" "${net[@]}" >>"$log" 2>&1 || true
    curl -fsS -o /dev/null "https://horizon-testnet.stellar.org/accounts/$(stellar keys address "$who")" 2>>"$log" && return
    sleep 5
  done
  echo "could not fund a testnet account for $who; the faucet may be down" >&3
  return 1
}
echo "Funding throwaway accounts"
for who in admin signer stranger holder other; do
  new_account "$who"
done
admin=$(stellar keys address admin)
holder=$(stellar keys address holder)
other=$(stellar keys address other)
hexkey() { # the raw ed25519 public key behind a G... address, as hex
  stellar strkey decode "$(stellar keys address "$1")" | grep -oE '[0-9a-f]{64}' | head -1
}

echo "Deploying"
registry=$(stellar contract deploy "${net[@]}" --source admin \
  --wasm "$wasm/rwa_claim_topics_and_issuers_example.wasm" -- --admin "$admin" --manager "$admin" 2>>"$log")
issuer=$(stellar contract deploy "${net[@]}" --source admin \
  --wasm "$wasm/rwa_claim_issuer_example.wasm" -- --owner "$admin" 2>>"$log")
invoke() { local id=$1; shift; stellar contract invoke "${net[@]}" --source admin --id "$id" -- "$@"; }
invoke "$registry" add_claim_topic --claim_topic 1 --operator "$admin" >>"$log" 2>&1
invoke "$registry" add_trusted_issuer --trusted_issuer "$issuer" --claim_topics '[1]' --operator "$admin" >>"$log" 2>&1
invoke "$issuer" allow_key --public_key "$(hexkey signer)" --registry "$registry" --claim_topic 1 >>"$log" 2>&1
echo "  claim issuer: $issuer"

# sign <key name> [flags...] -> prints "<data> <signature>"
sign() {
  local who=$1; shift
  local out
  out=$(HOLDERPASS_SIGNING_KEY=$(stellar keys secret "$who") "$work/holderpass" sign \
    -network testnet -issuer "$issuer" -identity "$holder" -topic 1 "$@")
  printf '%s %s\n' "$(grep '"data"' <<<"$out" | cut -d'"' -f4)" "$(grep '"signature"' <<<"$out" | cut -d'"' -f4)"
}

failed=0
# check <accepted|refused> <description> <identity> <topic> <data> <signature>
check() {
  local want=$1 what=$2 got=refused out
  if out=$(invoke "$issuer" is_claim_valid --identity "$3" --claim_topic "$4" --scheme 101 --claim_data "$5" --sig_data "$6" 2>&1); then
    got=accepted
  elif ! grep -qiE 'simulation failed|HostError|Error\(' <<<"$out"; then
    got="could not ask: $out"
  fi
  if [ "$got" = "$want" ]; then
    printf '  ok    %-8s %s\n' "$got" "$what"
  else
    printf '  FAIL  %-8s %s (expected %s)\n' "$got" "$what" "$want"
    failed=1
  fi
}

echo "Asking OpenZeppelin's contract"
read -r data sig < <(sign signer)
check accepted "a claim signed by holderpass"               "$holder" 1 "$data" "$sig"
check refused  "the same claim, used by another wallet"     "$other"  1 "$data" "$sig"
check refused  "the same claim, used for another topic"     "$holder" 2 "$data" "$sig"
check refused  "the same claim, with the expiry edited"     "$holder" 1 "${data:0:16}00000000ffffffff" "$sig"
read -r d s < <(sign stranger)
check refused  "a claim signed by a key the issuer never allowed" "$holder" 1 "$d" "$s"
read -r d s < <(sign signer -network mainnet)
check refused  "a claim signed for mainnet"                 "$holder" 1 "$d" "$s"
read -r d s < <(sign signer -nonce 1)
check refused  "a claim signed with the wrong nonce"        "$holder" 1 "$d" "$s"
read -r d s < <(sign signer -valid-for 5s)
sleep 25
check refused  "a claim that has expired"                   "$holder" 1 "$d" "$s"
invoke "$issuer" remove_key --public_key "$(hexkey signer)" --registry "$registry" --claim_topic 1 >>"$log" 2>&1
check refused  "the first claim, after the issuer removed the key" "$holder" 1 "$data" "$sig"

if [ "$failed" = 0 ]; then echo "All as expected."; else echo "Something was not as expected."; exit 1; fi
