#!/usr/bin/env bash
# Runs the issuer's screen against a token on testnet, puts the token in each
# state that can stop a holder, and compares what the screen says with what the
# token does. Where the screen shows a command that fixes it, runs that command
# as the token's admin and checks it did.
#
# Needs: what scripts/test-stack.sh needs, and python3. It takes a few minutes
# and uses its own throwaway setup, which it deletes. HOLDERPASS_LISTEN changes
# the screen's address (default 127.0.0.1:8797).
set -euo pipefail

here=$(cd "$(dirname "$0")/.." && pwd)
work=$(mktemp -d)
log="$work/commands.log"
export HOLDERPASS_STACK_DIR="$work/stack"
export HOLDERPASS_LISTEN=${HOLDERPASS_LISTEN:-127.0.0.1:8797}
export HOLDERPASS_ADMIN_PASSWORD="testnet-only-$RANDOM$RANDOM$RANDOM"
export STELLAR_CONFIG_HOME="$HOLDERPASS_STACK_DIR/stellar"
export STELLAR_INCLUSION_FEE=${STELLAR_INCLUSION_FEE:-10000} # as in test-stack.sh
url="http://$HOLDERPASS_LISTEN"
net=(--network testnet)
stack=
: >"$log"

finish() {
  status=$?
  if [ -n "$stack" ]; then
    kill "$stack" 2>/dev/null || true
    wait "$stack" 2>/dev/null || true
  fi
  if [ "$status" != 0 ]; then
    echo "Failed (exit $status). Last output:" >&2
    tail -n 20 "$log" >&2
    [ -f "$work/stack.out" ] && tail -n 10 "$work/stack.out" >&2
  fi
  rm -rf "$work"
}
trap finish EXIT
trap 'exit 130' INT TERM

echo "Setting up a token and the screen (a few minutes)"
"$here/scripts/test-stack.sh" >"$work/stack.out" 2>&1 &
stack=$!
for _ in $(seq 900); do
  grep -q 'The screen is running at' "$work/stack.out" && break
  kill -0 "$stack" 2>/dev/null || break
  sleep 1
done
grep -q 'The screen is running at' "$work/stack.out" || { echo "The setup did not finish." >&2; exit 1; }
. "$HOLDERPASS_STACK_DIR/stack.env"
admin=$(stellar keys address admin)

printf '%s' "$HOLDERPASS_ADMIN_PASSWORD" |
  curl -sS -o /dev/null -c "$work/cookies" --data-urlencode token@- "$url/login"
page() { curl -sS -f -b "$work/cookies" "$url/holders/$1/1"; }
post() { # post <path> <form field>...
  local path=$1 args=() field code
  shift
  for field in "$@"; do args+=(--data-urlencode "$field"); done
  [ ${#args[@]} -gt 0 ] || args=(--data "") # still a POST, not a GET
  code=$(curl -sS -o "$work/post.html" -w '%{http_code}' -b "$work/cookies" "${args[@]}" "$url$path")
  [ "$code" = 303 ] || { sed -n 's/.*class="error">//p' "$work/post.html" >&2; return 1; }
}

invoke() { # invoke <source> <contract> <function> [args...]
  local source=$1 id=$2
  shift 2
  stellar contract invoke "${net[@]}" --source "$source" --id "$id" -- "$@"
}
# as_admin <contract> <function> [args...], retried: testnet drops a request now and then.
as_admin() {
  local id=$1
  shift
  for _ in 1 2 3; do
    invoke admin "$id" "$@" >>"$log" 2>&1 && return
    sleep 5
  done
  return 1
}

failed=0
report() { # report <passed 0|1> <what>
  if [ "$1" = 0 ]; then echo "  ok    $2"; else
    echo "  FAIL  $2"
    failed=1
  fi
}

# says <identity> <the screen's words about the token>
# Testnet drops a request now and then, and the screen then says it could not
# check. The page is loaded again, up to three times, and the reason printed.
says() {
  local got html
  for _ in 1 2 3; do
    html=$(page "$1") || true
    got=$(grep -oE '>Token: [^<]*<' <<<"$html" | head -1 | tr -d '<>') || true
    [ "$got" = "Token: could not check" ] || break
    echo "  ....  the screen could not check: $(grep -A1 '>Token: could not check<' <<<"$html" | sed -n 's/.*class="muted">\([^<]*\)<.*/\1/p')"
    sleep 5
  done
  local ok=0
  [ "$got" = "$2" ] || ok=1
  report "$ok" "screen: $2$([ "$ok" = 0 ] || echo "  (it said: ${got:-nothing})")"
}
# does <wallet> <allowed|refused>: what the token does if sent some of it.
# Nothing is submitted.
does() {
  local out got=allowed ok=0
  out=$(stellar contract invoke "${net[@]}" --source admin --id "$token" --send=no -- \
    mint --to "$1" --amount 1 --operator "$admin" 2>&1) || got=refused
  [ "$got" = "$2" ] || ok=1
  if [ "$got" = refused ] && ! grep -q 'Error(Contract' <<<"$out"; then
    got="not answered" ok=1
    printf '%s\n' "$out" >>"$log"
  fi
  report "$ok" "token:  $got$(grep -oE 'Error\(Contract, #[0-9]+\)' <<<"$out" | head -1 | sed 's/^/ /')"
}
# run_the_fix <identity> <part of the command>: runs the command the holder's
# page shows, as the token's admin.
run_the_fix() {
  local command
  command=$(page "$1" | python3 -c '
import html, re, sys
for found in re.findall(r"<pre class=\"fix\">(.*?)</pre>", sys.stdin.read(), re.S):
    text = html.unescape(found)
    if sys.argv[1] in text:
        print(text)
        break' "$2")
  if [ -z "$command" ]; then
    report 1 "the screen shows a command with $2"
    return
  fi
  command=${command//ADMIN_KEY/admin}
  command=${command//ADMIN_ADDRESS/$admin}
  command=${command//COUNTRY_CODE/566}
  local ok=0
  eval "$command" >>"$log" 2>&1 || ok=1
  report "$ok" "ran the screen's command ($2)"
}
# holder <wallet> <identity>: a new identity contract listed on the screen.
new_identity() {
  local id
  for _ in 1 2 3; do
    id=$(stellar contract deploy "${net[@]}" --source admin --wasm "$here/investor/demo-contracts/identity.wasm" -- --owner "$1" 2>>"$log") && break
    sleep 5
  done
  printf '%s\n' "$id"
}

echo
echo "A claim is signed, but the investor has not added it"
says "$identity" "Token: will refuse (no valid claim for topic 1)"
does "$wallet" refused

echo "The investor adds it"
"$here/scripts/test-stack.sh" accept >>"$log" 2>&1
says "$identity" "Token: checks pass"
does "$wallet" allowed

echo "The token's admin freezes the wallet"
as_admin "$token" set_address_frozen --user_address "$wallet" --freeze true --operator "$admin"
says "$identity" "Token: will refuse (wallet frozen)"
does "$wallet" refused
as_admin "$token" set_address_frozen --user_address "$wallet" --freeze false --operator "$admin"

echo "The token is paused"
as_admin "$token" pause --caller "$admin"
says "$identity" "Token: will refuse (paused)"
does "$wallet" refused
as_admin "$token" unpause --caller "$admin"
says "$identity" "Token: checks pass"

echo "The token starts to require a second claim, from another issuer"
other=
for _ in 1 2 3; do
  other=$(stellar contract deploy "${net[@]}" --source admin --wasm "$here/investor/demo-contracts/issuer.wasm" -- --owner "$admin" 2>>"$log") && break
  sleep 5
done
as_admin "$topics" add_claim_topic --claim_topic 2 --operator "$admin"
as_admin "$topics" add_trusted_issuer --trusted_issuer "$other" --claim_topics '[2]' --operator "$admin"
says "$identity" "Token: will refuse (no valid claim for topic 2)"
does "$wallet" refused

echo "The token trusts our issuer for topic 2 only"
as_admin "$topics" update_issuer_claim_topics --trusted_issuer "$other" --claim_topics '[1]' --operator "$admin"
as_admin "$topics" update_issuer_claim_topics --trusted_issuer "$issuer" --claim_topics '[2]' --operator "$admin"
says "$identity" "Token: will refuse (no valid claim for topic 1 and 2)"
does "$wallet" refused
run_the_fix "$identity" update_issuer_claim_topics
as_admin "$topics" remove_claim_topic --claim_topic 2 --operator "$admin"
says "$identity" "Token: checks pass"
does "$wallet" allowed

echo "The token does not know our issuer at all"
as_admin "$topics" remove_trusted_issuer --trusted_issuer "$issuer" --operator "$admin"
says "$identity" "Token: will refuse (no valid claim for topic 1)"
does "$wallet" refused
run_the_fix "$identity" add_trusted_issuer
says "$identity" "Token: checks pass"
does "$wallet" allowed

echo "A second investor who is not registered with the token"
for _ in 1 2 3 4 5 6; do
  stellar keys generate second >>"$log" 2>&1 || true
  stellar keys fund second "${net[@]}" >>"$log" 2>&1 || true
  curl -fsS -o /dev/null "https://horizon-testnet.stellar.org/accounts/$(stellar keys address second)" 2>>"$log" && break
  sleep 5
done
second=$(stellar keys address second)
second_identity=$(new_identity "$second")
post /holders "identity=$second_identity" topic=1 days=365 "reference=second" "wallet=$second"
says "$second_identity" "Token: will refuse (wallet not registered)"
does "$second" refused
run_the_fix "$second_identity" add_identity
says "$second_identity" "Token: will refuse (no valid claim for topic 1)"

echo "The first investor's wallet against the wrong identity"
post "/holders/$second_identity/1/wallet" "wallet=$wallet"
says "$second_identity" "Token: reads another identity"

echo "The issuer cancels the first investor"
post "/holders/$identity/1/cancel"
says "$identity" "Token: will refuse (no valid claim for topic 1)"
does "$wallet" refused

echo
if [ "$failed" = 0 ]; then echo "The screen and the token agreed every time."; else
  echo "Something was not as expected."
  exit 1
fi
