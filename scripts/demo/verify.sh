#!/usr/bin/env bash
set -euo pipefail
. scripts/lib-devstate.sh
[[ "${DEV_SLUG:-}" =~ ^fictional-demo-(en|de|vi)-[a-z0-9-]+$ ]] || { echo 'Expected a fictional demo slug' >&2; exit 1; }
dir="$(dev_edition_dir)"
rm -f "$dir/verified.json"
database="$(dev_recorded_stack DB)"
[[ "$database" == "margince_dev_$DEV_SLUG" ]] || exit 1
bash scripts/dev-psql.sh 15432 "$database" -v anchor="$(cat "$dir/anchor")" < scripts/demo/verify.sql
port="$(dev_recorded_stack FE_PORT)"
script="$PWD/scripts/demo/verify.mjs"
cd "$dir"
DEMO_FE_PORT="$port" node "$script"
