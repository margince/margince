#!/bin/bash
# build.sh <tree> <out>: every world -> the scenario that <tree>'s own fact builder makes. Needs `make db-up`. No model, no network.
set -euo pipefail
H="$(cd "$(dirname "$0")" && pwd)"; T="$(cd "$1" && pwd)"; mkdir -p "$2"; O="$(cd "$2" && pwd)"; C="$T/backend/internal/compose"
export WORLDS="${WORLDS:-$H/worlds}" SCENARIOS="$O"
put() { cp "$H/tool/$1" "$2"; P+=("$2"); }; P=(); trap 'rm -f "${P[@]}"' EXIT
put sellerday_capture.go.txt "$C/sellerday/zz_capture.go"; grep -q "mail.records()" "$C/sellerday/schedule.go" || { sed "s/, mail.records())/)/" "$C/sellerday/zz_capture.go" > "$O/.z"; mv "$O/.z" "$C/sellerday/zz_capture.go"; }  # trees differ in this one argument
put compose_capture.go.txt "$C/zz_capture.go"; put worlds_integration_test.go.txt "$C/integration/jobfanout/zz_worlds_integration_test.go"
echo "$(git -C "$T" rev-parse HEAD) uncommitted=$(git -C "$T" diff HEAD | shasum | cut -c1-12)" > "$O/sha.txt"
cd "$T" && make test-it DIR=backend/internal/compose/integration/jobfanout RUN="TestZZHomeWorlds${ONLY:+/$ONLY}" 2>&1 | grep -E 'WORLD|FAIL|---|_test.go|\.go:[0-9]+|ok |rror' | cut -c1-400
