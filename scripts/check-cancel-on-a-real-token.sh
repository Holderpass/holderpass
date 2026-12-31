#!/usr/bin/env bash
# Deploys OpenZeppelin's regulated token (stellar-contracts v0.8.0) to Stellar
# testnet with the Holderpass issuer contract as its trusted KYC issuer, gives
# three investors some tokens, then cancels one of them, through the code behind the
# screen's Cancel button, and tries to move money.
#
# Needs: bash 4+, curl, git, go, cargo with wasm32v1-none, and stellar-cli.
# Uses throwaway testnet accounts. The first run compiles a lot; allow an hour.
# Set OZ_DIR to reuse an existing checkout of stellar-contracts v0.8.0.
set -euo pipefail
set -E

here=$(cd "$(dirname "$0")/.." && pwd)
work=$(mktemp -d)
log="$work/commands.log"
: >"$log"
# The error message goes to fd 3, the terminal: a failing command may have
# its own output pointed at the log, and tail must not write into that.
exec 3>&2
trap 'status=$?; { echo "Failed on line $LINENO (exit $status). Last output:"; tail -25 "$log"; } >&3' ERR
export STELLAR_CONFIG_HOME="$work/config"
export CARGO_TARGET_DIR="${CARGO_TARGET_DIR:-$work/target}"
mkdir -p "$STELLAR_CONFIG_HOME"
net=(--network testnet)
wasm="$CARGO_TARGET_DIR/wasm32v1-none/release"

echo "Building holderpass and its issuer contract"
(cd "$here" && go build -o "$work/holderpass" ./cmd/holderpass)
stellar contract build --manifest-path "$here/contracts/issuer/Cargo.toml" >>"$log" 2>&1

echo "Building OpenZeppelin's contracts at v0.8.0"
oz=${OZ_DIR:-}
if [ -z "$oz" ]; then
  oz="$work/oz"
  git -c advice.detachedHead=false clone -q --depth 1 --branch v0.8.0 https://github.com/OpenZeppelin/stellar-contracts.git "$oz"
fi
for c in claim-topics-and-issuers identity identity-registry identity-verifier compliance token; do
  stellar contract build --manifest-path "$oz/examples/rwa/$c/Cargo.toml" >>"$log" 2>&1
done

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
people=(alice bob carol)
for who in admin signer guard "${people[@]}"; do
  new_account "$who"
done
admin=$(stellar keys address admin)
guard=$(stellar keys address guard)
declare -A wallet identity
for who in "${people[@]}"; do wallet[$who]=$(stellar keys address "$who"); done

deploy() { # deploy <wasm name> [constructor args...] -> contract id
  local name=$1 id; shift
  for _ in 1 2 3 4; do # public testnet RPC drops a request now and then
    if id=$(stellar contract deploy "${net[@]}" --source admin --wasm "$wasm/$name.wasm" -- "$@" 2>>"$log"); then
      printf '%s\n' "$id"
      return
    fi
    sleep 5
  done
  return 1
}
invoke() { # invoke <source> <contract id> <function> [args...]
  local source=$1 id=$2; shift 2
  stellar contract invoke "${net[@]}" --source "$source" --id "$id" -- "$@"
}
quietly() { "$@" >>"$log" 2>&1; }

echo "Deploying the token and everything it needs"
topics=$(deploy rwa_claim_topics_and_issuers_example --admin "$admin" --manager "$admin")
issuer=$(deploy holderpass_issuer --owner "$admin")
quietly invoke admin "$topics" add_claim_topic --claim_topic 1 --operator "$admin"
quietly invoke admin "$topics" add_trusted_issuer --trusted_issuer "$issuer" --claim_topics '[1]' --operator "$admin"
signer_key=$(stellar strkey decode "$(stellar keys address signer)" | grep -oE '[0-9a-f]{64}' | head -1)
quietly invoke admin "$issuer" allow_key --public_key "$signer_key" --registry "$topics" --claim_topic 1
# guard can cancel holders and nothing else.
quietly invoke admin "$issuer" set_canceller --canceller "$guard"

registry=$(deploy rwa_identity_registry_example --admin "$admin" --manager "$admin")
verifier=$(deploy rwa_identity_verifier_example --admin "$admin" --manager "$admin" \
  --identity_registry_storage "$registry" --claim_topics_and_issuers "$topics")
compliance=$(deploy rwa_compliance_example --admin "$admin" --manager "$admin")
token=$(deploy rwa_token_example --name "Holderpass Test Fund" --symbol HPTF \
  --admin "$admin" --manager "$admin" --compliance "$compliance" --identity_verifier "$verifier")
quietly invoke admin "$registry" bind_token --token "$token" --operator "$admin"
quietly invoke admin "$compliance" bind_token --token "$token" --operator "$admin"

profile='[{"map":[{"key":{"symbol":"country"},"val":{"vec":[{"symbol":"Individual"},{"vec":[{"symbol":"Residence"},{"u32":566}]}]}},{"key":{"symbol":"metadata"},"val":"void"}]}]'

sign() { # sign <person> -> "<data> <signature>", using the holder's current nonce
  local who=$1 nonce out
  nonce=$(invoke admin "$issuer" nonce --identity "${identity[$who]}" --claim_topic 1 2>>"$log")
  out=$(HOLDERPASS_SIGNING_KEY=$(stellar keys secret signer) "$work/holderpass" sign \
    -network testnet -issuer "$issuer" -identity "${identity[$who]}" -topic 1 -nonce "$nonce")
  printf '%s %s\n' "$(grep '"data"' <<<"$out" | cut -d'"' -f4)" "$(grep '"signature"' <<<"$out" | cut -d'"' -f4)"
}
stamp() { # sign a claim for <person> and have them add it to their identity
  local who=$1 data sig
  read -r data sig < <(sign "$who")
  quietly invoke "$who" "${identity[$who]}" add_claim --topic 1 --scheme 101 \
    --issuer "$issuer" --signature "$sig" --data "$data" --uri https://example.com/kyc
}

for who in "${people[@]}"; do
  identity[$who]=$(deploy rwa_identity_example --owner "${wallet[$who]}")
  quietly invoke admin "$registry" add_identity --account "${wallet[$who]}" \
    --identity "${identity[$who]}" --initial_profiles "$profile" --operator "$admin"
  stamp "$who"
  quietly invoke admin "$token" mint --to "${wallet[$who]}" --amount 1000000000 --operator "$admin"
done
echo "  token:  $token"
echo "  issuer: $issuer"

failed=0
report() { # report <passed 0|1> <result> <description> [link]
  if [ "$1" = 0 ]; then printf '  ok    %-8s %s\n' "$2" "$3"; else printf '  FAIL  %-8s %s\n' "$2" "$3"; failed=1; fi
  [ -z "${4:-}" ] || printf '                 %s\n' "$4"
}
link_in() { grep -oE 'https://stellar.expert/explorer/testnet/tx/[0-9a-f]+' <<<"$1" | tail -1 || true; }

# screen_reads <person> <valid|cancelled|stale>: reads the holder through the
# Go code the issuer's screen uses (internal/chain, testnet_test.go).
screen_reads() {
  local out ok=0
  if ! out=$(cd "$here" && HOLDERPASS_ISSUER="$issuer" HOLDERPASS_IDENTITY="${identity[$1]}" HOLDERPASS_WANT="$2" \
    go test -tags testnet -count=1 -run '^TestReadARealHolder$' ./internal/chain/ 2>&1); then
    ok=1
    printf '%s\n' "$out" | grep -E 'read |testnet_test' | head -3
  fi
  report "$ok" "$2" "The screen reads ${1^}"
}

# screen_cancels <person>: cancels with the guard key through the Go code the
# screen's Cancel button runs (internal/chain, testnet_test.go).
screen_cancels() {
  local out ok=0
  if ! out=$(cd "$here" && HOLDERPASS_ISSUER="$issuer" HOLDERPASS_IDENTITY="${identity[$1]}" \
    HOLDERPASS_CANCELLER_KEY="$(stellar keys secret guard)" \
    go test -tags testnet -count=1 -v -run '^TestCancelARealHolder$' ./internal/chain/ 2>&1) || ! grep -q '^--- PASS' <<<"$out"; then
    ok=1
    printf '%s\n' "$out" | grep -E 'cancel|testnet_test|SKIP' | head -5
  fi
  printf '%s\n' "$out" >>"$log"
  report "$ok" "done" "The screen's Cancel stops ${1^}, and says so if pressed again" "$(link_in "$out")"
}

# send <allowed|blocked> <from> <to>
send() {
  local want=$1 from=$2 to=$3 out got
  local what="${from^} sends 1 token to ${to^}"
  if out=$(invoke "$from" "$token" transfer --from "${wallet[$from]}" --to "${wallet[$to]}" --amount 10000000 2>&1); then
    got=allowed
  elif grep -q '#304' <<<"$out"; then
    got=blocked # RWAError::IdentityVerificationFailed
  else
    got=error
    printf '%s\n' "$out" | tail -15
  fi
  local ok=0
  [ "$got" = "$want" ] || ok=1
  report "$ok" "$got" "$what" "$(link_in "$out")"
}
restore() { # restore <person>: only the owner key can
  local out
  out=$(invoke admin "$issuer" restore --identity "${identity[$1]}" --claim_topic 1 2>&1)
  printf '%s\n' "$out" >>"$log"
  report 0 "done" "The issuer restores ${1^}" "$(link_in "$out")"
}

echo
echo "Everyone has passed KYC"
screen_reads alice valid
send allowed alice bob
echo
echo "Alice fails a sanctions check"
screen_cancels alice
screen_reads alice cancelled
screen_reads bob valid
send blocked alice bob
send blocked bob alice
send allowed bob carol
echo
echo "A renewal job signs Alice a fresh claim by mistake"
read -r data sig < <(sign alice)
if out=$(invoke admin "$issuer" is_claim_valid --identity "${identity[alice]}" --claim_topic 1 --scheme 101 --claim_data "$data" --sig_data "$sig" 2>&1); then
  report 1 accepted "Alice's fresh claim"
else
  ok=0
  grep -q '#7004' <<<"$out" || ok=1 # Error::Cancelled
  report "$ok" refused "Alice's fresh claim"
fi
echo
echo "Alice is cleared"
restore alice
screen_reads alice stale
send blocked alice bob
stamp alice
report 0 "done" "Alice gets a new claim"
screen_reads alice valid
send allowed alice bob

echo
if [ "$failed" = 0 ]; then echo "All as expected."; else echo "Something was not as expected."; exit 1; fi
