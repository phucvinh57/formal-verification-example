#!/usr/bin/env bash
# Typechecks every spec, runs the scenario tests, checks that every action is reachable and
# simulates every invariant. Exits with 1 if a rule is VIOLATED or a spec is broken.
#   JOBS, SAMPLES, STEPS and BACKEND (typescript or rust) can be set in the environment.
set -uo pipefail
cd "$(dirname "$0")" || exit
export SAMPLES=${SAMPLES:-1500} STEPS=${STEPS:-60} BACKEND=${BACKEND:-typescript}
JOBS=${JOBS:-$(( ($(nproc) * 2 + 2) / 3 ))}
export QUINT="$PWD/../node_modules/.bin/quint"

# file, main, module defining the invariants, and the init and step to use if not the default ones
models="shop shop_small shop
shop shop_small shop initOrdered stepOrdered
cache cache_small cache
events events_small events
dashboard dashboard_small dashboard
locks locks_small locks
ui uiFetchGuarded uiFetch
ui uiCart uiCart
ui uiStepper uiStepper
ui uiProductForm uiProductForm
ui uiQuote uiQuote
ui uiPlaceOrder uiPlaceOrder
ui uiOrderLive uiOrderLive"

invariants() { awk -v m="$2" '/^module/ {on = ($2 == m)} on && $1 == "invariant" {sub(":", "", $2); print $2}' "$1.qnt"; }

simulate() {
  "$QUINT" run "$1.qnt" --main "$2" --init "$3" --step "$4" --backend "$BACKEND" --verbosity 1 \
    --max-samples "$SAMPLES" --max-steps "$STEPS" "${@:5}" 2>&1
}

verdict() {
  local name=$1 inv=$2 out=$3
  if grep -q '\[violation\]' <<<"$out"; then echo "VIOLATED  $name.$inv ($(grep -o 'seed=[^ ]*' <<<"$out" | head -1))"
  elif grep -q 'No violation found' <<<"$out"; then
    # Random walks miss rare interleavings; a directed test may still break the rule.
    if grep -q "not(\(\w*::\)\?$inv)" ./*_test.qnt; then echo "VIOLATED  $name.$inv (by a scenario test)"
    else echo "unbroken  $name.$inv"; fi
  else echo "ERROR     $name.$inv"; echo "$out"; fi
}

job() {
  local kind=$1 file=$2 main=$3 init=${4:-init} step=${5:-step} def=${6:-} inv out name=$3
  [[ $init == init ]] || name="$main/$init"
  case $kind in
    typecheck) out=$("$QUINT" typecheck "$file.qnt" 2>&1) && echo "ok        typecheck $file" || { echo "ERROR     typecheck $file"; echo "$out"; } ;;
    test) out=$("$QUINT" test "$file.qnt" --main "$main" --backend "$BACKEND" --max-samples 50 2>&1) &&
      echo "ok        test $main:$(grep passing <<<"$out")" || { echo "ERROR     test $main"; echo "$out"; } ;;
    reach) out=$(simulate "$file" "$main" "$init" "$step" --no-invariant)
      # The second walk skips checkout and the catalogue on purpose.
      [[ $init == init ]] || out=${out/no trace reached wKeyUsed, wCreated, wRestocked, wEdited (/[ok] (}
      if grep -q '\[ok\]' <<<"$out"; then echo "ok        reachable $name"; else echo "ERROR     reachable $name"; echo "$out"; fi ;;
    inv)
      # All rules of the model in one run. Only if that finds something, one run per rule.
      local rules; rules=$(invariants "$file" "$def")
      out=$(simulate "$file" "$main" "$init" "$step" --invariants $rules)
      if grep -q 'No violation found' <<<"$out"; then
        for inv in $rules; do verdict "$name" "$inv" "$out"; done
      else
        for inv in $rules; do verdict "$name" "$inv" "$(simulate "$file" "$main" "$init" "$step" --invariant "$inv")"; done
      fi ;;
  esac
}
export -f invariants simulate verdict job

log=$(mktemp)
trap 'rm -f "$log"' EXIT
{
  for f in *.qnt; do echo "typecheck ${f%.qnt} -"; done
  echo "test shop_test shop_test"
  for m in cache events events_wait dashboard locks ui ui_fetch ui_fetch_unguarded; do echo "test parts_test ${m}_test"; done
  while read -r file main def init step; do
    echo "reach $file $main ${init:=init} ${step:=step}"
    echo "inv $file $main $init $step $def"
  done <<<"$models"
} | xargs -P "$JOBS" -L 1 bash -c 'job "$@"' _ > "$log"
grep -E '^(ok|VIOLATED|unbroken) ' "$log" | sort
grep -vE '^(ok|VIOLATED|unbroken) ' "$log"
! grep -qE '^(ERROR|VIOLATED) ' "$log"
