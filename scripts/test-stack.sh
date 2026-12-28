#!/usr/bin/env bash
# One command for a working testnet setup: OpenZeppelin's RWA token (v0.8.0)
# that trusts a new Holderpass issuer contract, one investor registered with it
# and approved, and the issuer's screen running.
#
#   ./scripts/test-stack.sh           set up if there is nothing yet, then run the screen
#   ./scripts/test-stack.sh accept    as the test investor, add the claim (second terminal)
#   ./scripts/test-stack.sh --fresh   forget the last setup and make a new one
#
# Needs: bash, curl, stellar-cli, and go (or HOLDERPASS_BIN=/path/to/holderpass).
# The contracts are the compiled ones in investor/demo-contracts, so no Rust.
#
# INVESTOR=G... makes your own wallet the investor, to try the investor page.
# HOLDERPASS_LISTEN changes the screen's address (default 127.0.0.1:8787).
# HOLDERPASS_ADMIN_PASSWORD is asked for if it is not set.
#
# Everything is kept in .test-stack/ (or HOLDERPASS_STACK_DIR), which git ignores. Its keys are for
# testnet only and are worth nothing.
set -euo pipefail

here=$(cd "$(dirname "$0")/.." && pwd)
dir=${HOLDERPASS_STACK_DIR:-$here/.test-stack}
wasm="$here/investor/demo-contracts"
log="$dir/setup.log"
listen=${HOLDERPASS_LISTEN:-127.0.0.1:8787}
url="http://$listen"
net=(--network testnet)
export STELLAR_CONFIG_HOME="$dir/stellar"
# stellar-cli offers the lowest fee there is (100 stroops), which a busy testnet
# leaves waiting until it times out. Testnet XLM is free.
export STELLAR_INCLUSION_FEE=${STELLAR_INCLUSION_FEE:-10000}

die() { echo "$*" >&2; exit 1; }
need() { command -v "$1" >/dev/null || die "This needs $1, which was not found. $2"; }
failed() {
  tail -n 15 "$log" >&2
  die "That step failed (all of it is in $log). Testnet drops a request now and then: running this again usually works."
}
quietly() { "$@" >>"$log" 2>&1 || failed; }
invoke() { # invoke <source> <contract id> <function> [args...]
  local source=$1 id=$2
  shift 2
  stellar contract invoke "${net[@]}" --source "$source" --id "$id" -- "$@"
}

action=run
case "$#:${1:-}" in
0:) ;;
1:--fresh) rm -rf "$dir" ;;
1:accept) action=accept ;;
*) die "usage: $0 [--fresh | accept]" ;;
esac
need stellar "See https://developers.stellar.org/docs/tools/cli"
need curl ""

# sent <command...>: run a transaction, printing only its link, or why it failed.
sent() {
  local out
  out=$("$@" 2>&1) || { printf '%s\n' "$out" | tail -n 5 >&2; return 1; }
  printf '%s\n' "$out" | grep -oE 'https://stellar\.expert/explorer/testnet/tx/[0-9a-f]+' | tail -1 | sed 's/^/  /' || true
}

# ---- accept: play the investor ----

# field <name>: that value of the claim signed for the test investor, as hex.
field() {
  awk -v id="\"$identity\"" -v name="\"$1\":" '
    index($0, id) { found = 1 }
    found && index($0, name) { split($0, part, "\""); print part[4]; exit }' "$dir/holders.json" |
    base64 -d | od -An -v -tx1 | tr -d ' \n'
}

if [ "$action" = accept ]; then
  [ -f "$dir/stack.env" ] || die "Nothing is set up yet. Run $0 first."
  . "$dir/stack.env"
  [ "$own_wallet" = no ] || die "This setup uses your own wallet: add the claim with the link on the holder's page."
  signature=$(field Signature)
  data=$(field Data)
  [ -n "$signature" ] && [ -n "$data" ] || die "There is no signed claim for the test investor in $dir/holders.json."
  echo "Adding the claim as the investor"
  sent invoke investor "$identity" add_claim --topic 1 --scheme 101 --issuer "$issuer" \
    --signature "$signature" --data "$data" --uri https://github.com/Holderpass/holderpass ||
    die "The identity contract refused the claim. That is expected if you cancelled this investor."
  echo "Sending them 100 tokens"
  sent invoke admin "$token" mint --to "$wallet" --amount 1000000000 \
    --operator "$(stellar keys address admin)" ||
    die "The token refused them."
  echo "Done: the token accepted them. Reload the screen and they show a valid claim."
  exit 0
fi

# ---- run ----

password=${HOLDERPASS_ADMIN_PASSWORD:-}
if [ -z "$password" ]; then
  read -rsp "Choose a password for the screen (16 characters or more): " password ||
    die "Set HOLDERPASS_ADMIN_PASSWORD."
  echo
fi
[ "${#password}" -ge 16 ] || die "The password needs 16 characters or more."

investor_wallet=${INVESTOR:-}
if [ -n "$investor_wallet" ]; then
  [[ $investor_wallet =~ ^G[A-Z2-7]{55}$ ]] || die "INVESTOR must be a wallet address: G followed by 55 characters."
fi

# A setup that did not finish is thrown away.
[ -f "$dir/stack.env" ] || rm -rf "$dir"
mkdir -p "$STELLAR_CONFIG_HOME"

bin=${HOLDERPASS_BIN:-}
if [ -z "$bin" ]; then
  need go "Or download holderpass from the releases page and set HOLDERPASS_BIN."
  echo "Building holderpass"
  bin="$dir/holderpass"
  (cd "$here" && go build -o "$bin" ./cmd/holderpass)
fi

# The testnet faucet fails now and then, and stellar-cli does not always say
# so. Ask Horizon whether the account is really there, and retry if not.
fund() { # fund <address>
  for _ in 1 2 3 4 5 6; do
    curl -fsS -o /dev/null "https://horizon-testnet.stellar.org/accounts/$1" 2>>"$log" && return
    curl -fsS -o /dev/null "https://friendbot.stellar.org/?addr=$1" 2>>"$log" || true
    sleep 5
  done
  die "Could not fund a testnet account. The faucet may be down."
}

deploy() { # deploy <wasm name> [constructor args...] -> contract id
  local name=$1 id
  shift
  for _ in 1 2 3; do
    if id=$(stellar contract deploy "${net[@]}" --source admin --wasm "$wasm/$name.wasm" -- "$@" 2>>"$log"); then
      printf '%s\n' "$id"
      return
    fi
    sleep 5
  done
  return 1
}

if [ ! -f "$dir/stack.env" ]; then
  echo "Making throwaway testnet accounts"
  for who in admin signer guard investor; do
    [ "$who" = investor ] && [ -n "$investor_wallet" ] && continue
    quietly stellar keys generate "$who"
    fund "$(stellar keys address "$who")"
  done
  admin=$(stellar keys address admin)
  own_wallet=yes
  if [ -z "$investor_wallet" ]; then
    own_wallet=no
    wallet=$(stellar keys address investor)
  else
    wallet=$investor_wallet
    fund "$wallet"
  fi

  echo "Deploying the token and what it needs (a few minutes)"
  topics=$(deploy topics --admin "$admin" --manager "$admin") || failed
  issuer=$(deploy issuer --owner "$admin") || failed
  quietly invoke admin "$topics" add_claim_topic --claim_topic 1 --operator "$admin"
  quietly invoke admin "$topics" add_trusted_issuer --trusted_issuer "$issuer" --claim_topics '[1]' --operator "$admin"
  signer_key=$(stellar strkey decode "$(stellar keys address signer)" | grep -oE '[0-9a-f]{64}' | head -1)
  quietly invoke admin "$issuer" allow_key --public_key "$signer_key" --registry "$topics" --claim_topic 1
  # guard can cancel holders and nothing else.
  quietly invoke admin "$issuer" set_canceller --canceller "$(stellar keys address guard)"

  registry=$(deploy registry --admin "$admin" --manager "$admin") || failed
  verifier=$(deploy verifier --admin "$admin" --manager "$admin" \
    --identity_registry_storage "$registry" --claim_topics_and_issuers "$topics") || failed
  compliance=$(deploy compliance --admin "$admin" --manager "$admin") || failed
  token=$(deploy token --name "Holderpass Test Fund" --symbol HPTF \
    --admin "$admin" --manager "$admin" --compliance "$compliance" --identity_verifier "$verifier") || failed
  quietly invoke admin "$registry" bind_token --token "$token" --operator "$admin"
  quietly invoke admin "$compliance" bind_token --token "$token" --operator "$admin"

  echo "Registering the investor"
  identity=$(deploy identity --owner "$wallet") || failed
  # The registry wants a country for each holder. 566 is Nigeria.
  profile='[{"map":[{"key":{"symbol":"country"},"val":{"vec":[{"symbol":"Individual"},{"vec":[{"symbol":"Residence"},{"u32":566}]}]}},{"key":{"symbol":"metadata"},"val":"void"}]}]'
  quietly invoke admin "$registry" add_identity --account "$wallet" --identity "$identity" \
    --initial_profiles "$profile" --operator "$admin"

  printf '%s=%s\n' issuer "$issuer" token "$token" registry "$registry" topics "$topics" \
    identity "$identity" wallet "$wallet" own_wallet "$own_wallet" >"$dir/stack.env"
else
  . "$dir/stack.env"
  if [ -n "$investor_wallet" ] && [ "$investor_wallet" != "$wallet" ]; then
    die "This setup was made for another investor. Start over with: $0 --fresh"
  fi
  invoke admin "$issuer" nonce --identity "$identity" --claim_topic 1 >/dev/null 2>&1 ||
    die "Could not read the issuer contract. Testnet may be unreachable, or may have been reset. Try again, or start over with: $0 --fresh"
fi

# Emptied here, not by the redirect below: that happens in the background, and
# the last run's "running" line must not be there to be read before it does.
: >"$dir/screen.log"
# The screen also reports what the token says, unless HOLDERPASS_BIN is an
# older holderpass that cannot.
token_flags=()
# -help prints the usage and exits with an error, hence the "|| true".
usage=$("$bin" serve -help 2>&1 || true)
if grep -q -- -identity-registry <<<"$usage"; then
  token_flags=(-token "$token" -identity-registry "$registry")
fi
HOLDERPASS_SIGNING_KEY=$(stellar keys secret signer) \
  HOLDERPASS_CANCELLER_KEY=$(stellar keys secret guard) \
  HOLDERPASS_ADMIN_PASSWORD=$password \
  "$bin" serve -network testnet -issuer "$issuer" -data "$dir/holders.json" -listen "$listen" \
  ${token_flags[@]+"${token_flags[@]}"} \
  >>"$dir/screen.log" 2>&1 &
screen=$!
trap 'kill "$screen" 2>/dev/null || true' EXIT
trap 'exit 130' INT TERM

# Send the password only once our own screen says it has the address: if the
# port was taken, something else is answering there.
for _ in $(seq 100); do
  grep -q 'Holderpass is running' "$dir/screen.log" && break
  kill -0 "$screen" 2>/dev/null || break
  sleep 0.2
done
grep -q 'Holderpass is running' "$dir/screen.log" || {
  cat "$dir/screen.log" >&2
  die "The screen did not start. If $listen is taken, set HOLDERPASS_LISTEN to another address."
}

# Approve the investor through the screen's own form, the first time.
if ! grep -q "$identity" "$dir/holders.json" 2>/dev/null; then
  echo "Approving the investor"
  printf '%s' "$password" | curl -sS -o /dev/null -c "$dir/cookies" --data-urlencode token@- "$url/login"
  code=$(curl -sS -o "$dir/approve.html" -w '%{http_code}' -b "$dir/cookies" \
    -d "identity=$identity" -d topic=1 -d days=365 -d reference=test-investor -d "wallet=$wallet" "$url/holders")
  rm -f "$dir/cookies"
  [ "$code" = 303 ] || die "The screen did not approve the investor (HTTP $code). See $dir/approve.html."
  rm -f "$dir/approve.html"
fi

echo
echo "The screen is running at $url  (Ctrl+C stops it)"
echo "  token     $token"
echo "  issuer    $issuer"
echo "  registry  $registry"
echo "  investor  $identity (identity contract), wallet $wallet"
echo
if [ "$own_wallet" = no ]; then
  echo "Sign in. A new investor shows as \"Waiting for them\". To add their claim for them,"
  echo "run this in a second terminal:  ./scripts/test-stack.sh accept"
else
  echo "Sign in, open the investor, and open the link there in a browser with your wallet."
fi
wait "$screen"
