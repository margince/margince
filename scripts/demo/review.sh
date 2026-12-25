#!/usr/bin/env bash
set -euo pipefail
. scripts/lib-devstate.sh
[[ "${DEV_SLUG:-}" =~ ^fictional-demo-(en|de|vi)-[a-z0-9-]+$ ]]
[[ "$(dev_recorded_stack DB)" == "margince_dev_$DEV_SLUG" ]]
dir="$(dev_state_dir "$DEV_SLUG")/edition"
base="$(dev_default_app_dsn)"
runner="$(mktemp -d)"
trap 'rm -rf "$runner"' EXIT
(cd backend && go test -p 2 -tags demoseed -c -o "$runner/review" ./internal/compose/integration/demoreview) </dev/null
python3 -B scripts/demo/review.py "$dir" "$(dev_recorded_stack API_PORT)" |
  DEMO_LOCAL_BASE="${base%/*}/" "$runner/review"
