#!/usr/bin/env bash
set -euo pipefail
. scripts/lib-devstate.sh
[[ "${DEV_SLUG:-}" =~ ^fictional-demo-(en|de|vi)-[a-z0-9-]+$ ]]
[[ "$(dev_recorded_stack DB)" == "margince_dev_$DEV_SLUG" ]]
dir="$(dev_edition_dir)"
port="$(dev_recorded_stack API_PORT)"
script="$PWD/scripts/demo/review.py"
runner="$(mktemp -d)"
trap 'rm -rf "$runner"' EXIT
(cd backend && go test -p 2 -tags demoseed -c -o "$runner/review" ./internal/compose/integration/demoreview) </dev/null
(cd "$dir" && python3 -B "$script" "$port") | "$runner/review"
