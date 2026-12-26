#!/usr/bin/env bash
set -euo pipefail
. scripts/lib-devstate.sh
[[ "${DEV_SLUG:-}" =~ ^fictional-demo-(en|de|vi)-[a-z0-9-]+$ ]] || exit 1
db="$(dev_recorded_stack DB)"
[[ "$db" == "margince_dev_$DEV_SLUG" ]] || exit 1
export DEMO_LOGOS="$(dev_edition_dir)/logos"
export MARGINCE_BLOBSTORE_BUCKET="$(dev_bucket_for_slug "$DEV_SLUG")"
(cd backend && go test -count=1 -p 2 -tags demoseed ./internal/compose/integration/demologos)

# An empty queue alone misses activity events still on their way to the worker.
container="$(dev_redis_container "$REDIS_PORT")"
bus="$(dev_recorded_stack REDIS_DB)"
stream=gw:events:crm:activity
for ((attempt=0; attempt<90; attempt++)); do
  published="$(bash scripts/dev-psql.sh 15432 "$db" -Atc \
    "SELECT NOT EXISTS (SELECT FROM event_outbox WHERE stream='$stream' AND published_at IS NULL)")"
  if [[ "$published" == t ]] && docker exec "$container" redis-cli -n "$bus" --json XINFO GROUPS "$stream" |
    python3 -c 'import json,sys
groups=json.load(sys.stdin)
sys.exit(not any(g["name"]=="cg:standing-line" and g["pending"]==g["lag"]==0 for g in groups))'; then
    running="$(bash scripts/dev-psql.sh 15432 "$db" -Atc \
      "SELECT count(*) FROM river_job WHERE kind='standing_line_check' AND state='running'")"
    if [[ "$running" == 0 ]]; then exit 0; fi
  fi
  sleep 2
done
echo 'Activity processing has not finished. Keep AI offline and resume the seed.' >&2
exit 1
