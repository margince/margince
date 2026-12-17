#!/bin/bash
# visible.sh <tree> <scenarios>: request size of each scenario at <tree>, and whether the deciding words reach the model. No model is called.
set -euo pipefail
H="$(cd "$(dirname "$0")" && pwd)"; T="$(cd "$1" && pwd)"; export SCENARIOS="$(cd "$2" && pwd)"; F="$T/backend/internal/compose/zz_dry_test.go"
rm -f "$SCENARIOS"/*.request.txt; cp "$H/tool/dry_test.go.txt" "$F"; trap 'rm -f "$F"' EXIT
(cd "$T/backend" && go test ./internal/compose/ -run TestZZHomeDry -count=1 -v 2>&1) | grep -E '^DRY|FAIL|\.go:' | while IFS=$'\t' read -r _ name tokens note; do
  all=0; seen=0; missing=""
  while IFS= read -r want; do
    all=$((all + 1))
    if grep -qE -- "$want" "$SCENARIOS/$name.request.txt" 2>/dev/null; then seen=$((seen + 1)); else missing+=$'\n'"    NOT SENT: $want"; fi
  done < <(grep "^$name	" "$H/see.txt" | cut -f2)
  printf '%-52s %7s  key facts visible: %s of %s %s%s\n' "$name" "$tokens" "$seen" "$all" "$([ "$note" = ok ] || echo "$note" | cut -c1-120)" "$missing"
done
