#!/usr/bin/env bash
# Typechecks every spec, runs the scenario tests, checks that every action is reachable and
# simulates each invariant on its own. VIOLATED lines are findings about the shop, not errors here.
#   JOBS, SAMPLES, STEPS and BACKEND (typescript or rust) can be set in the environment.
set -uo pipefail
cd "$(dirname "$0")" || exit
export SAMPLES=${SAMPLES:-1500} STEPS=${STEPS:-60} BACKEND=${BACKEND:-typescript}
JOBS=${JOBS:-$(( ($(nproc) * 2 + 2) / 3 ))}
export QUINT="$PWD/../node_modules/.bin/quint"

# file main module defining the invariants
models="shop shop_small shop
cache cache_small cache
events events_small events
dashboard dashboard_small dashboard
locks locks_small locks
ui uiFetchUnguarded uiFetch
ui uiFetchGuarded uiFetch
ui uiCart uiCart
ui uiStepper uiStepper
ui uiProductForm uiProductForm
ui uiPlaceOrder uiPlaceOrder
ui uiOrderLive uiOrderLive"

invariants() { awk -v m="$2" '/^module/ {on = ($2 == m)} on && $1 == "invariant" {sub(":", "", $2); print $2}' "$1.qnt"; }

job() {
  local kind=$1 file=$2 main=$3 inv=${4:-} out
  case $kind in
    typecheck) out=$("$QUINT" typecheck "$file.qnt" 2>&1) && echo "ok        typecheck $file" || { echo "ERROR     typecheck $file"; echo "$out"; } ;;
    test) out=$("$QUINT" test "$file.qnt" --main "$main" --backend "$BACKEND" --max-samples 50 2>&1) &&
      echo "ok        test $main:$(grep passing <<<"$out")" || { echo "ERROR     test $main"; echo "$out"; } ;;
    reach) out=$("$QUINT" run "$file.qnt" --main "$main" --backend "$BACKEND" --no-invariant --verbosity 1 \
      --max-samples "$SAMPLES" --max-steps "$STEPS" 2>&1)
      if grep -q '^\[ok\]' <<<"$out"; then echo "ok        reachable $main"; else echo "ERROR     reachable $main"; echo "$out"; fi ;;
    inv) out=$("$QUINT" run "$file.qnt" --main "$main" --backend "$BACKEND" --invariant "$inv" --verbosity 1 \
      --max-samples "$SAMPLES" --max-steps "$STEPS" 2>&1)
      if grep -q '\[violation\]' <<<"$out"; then echo "VIOLATED  $main.$inv ($(grep -o 'seed=[^ ]*' <<<"$out" | head -1))"
      elif grep -q 'No violation found' <<<"$out"; then
        # Random walks miss rare interleavings; a directed test may still break the rule.
        # The uiFetch scenario runs the unguarded instance, so it says nothing about the guarded one.
        if [[ $main != uiFetchGuarded ]] && grep -q "not(\(\w*::\)\?$inv)" ./*_test.qnt; then echo "VIOLATED  $main.$inv (by a scenario test)"
        else echo "unbroken  $main.$inv"; fi
      else echo "ERROR     $main.$inv"; echo "$out"; fi ;;
  esac
}
export -f job

log=$(mktemp)
trap 'rm -f "$log"' EXIT
{
  for f in *.qnt; do echo "typecheck ${f%.qnt} -"; done
  echo "test shop_test shop_test"
  for m in cache events dashboard locks ui ui_fetch; do echo "test parts_test ${m}_test"; done
  while read -r file main def; do
    echo "reach $file $main"
    for inv in $(invariants "$file" "$def"); do echo "inv $file $main $inv"; done
  done <<<"$models"
} | xargs -P "$JOBS" -L 1 bash -c 'job "$@"' _ > "$log"
grep -E '^(ok|VIOLATED|unbroken) ' "$log" | sort
grep -vE '^(ok|VIOLATED|unbroken) ' "$log"
! grep -q '^ERROR' "$log"
