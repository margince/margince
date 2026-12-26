#!/usr/bin/env bash
set -euo pipefail
. scripts/lib-devstate.sh
[[ "${DEV_SLUG:-}" =~ ^fictional-demo-(en|de|vi)-[a-z0-9-]+$ ]] || exit 1
db="$(dev_recorded_stack DB)"
[[ "$db" == "margince_dev_$DEV_SLUG" ]] || exit 1
port="$(dev_recorded_stack API_PORT)"
[[ "$port" =~ ^[0-9]+$ ]] || exit 1
curl -fsS "http://127.0.0.1:$port/readyz" | grep -x 'ai: fake' >/dev/null || exit 1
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
    # A worker may claim a job during cancellation. Check again after commit
    # and sweep retries until no fixture work is left.
    remaining="$(bash scripts/dev-psql.sh 15432 "$db" -v ON_ERROR_STOP=1 -qAt <<'SQL'
UPDATE river_job j SET state='cancelled', finalized_at=now()
 FROM activity a WHERE j.kind='standing_line_check'
 AND j.state IN ('available','retryable','scheduled','pending') AND j.args->>'activity_id'=a.id::text
 AND a.source_system IN ('edition','transcript');
SELECT count(*) FROM river_job j JOIN activity a ON j.args->>'activity_id'=a.id::text
 WHERE j.kind='standing_line_check' AND j.state NOT IN ('cancelled','completed','discarded')
 AND a.source_system IN ('edition','transcript');
SQL
)"
    if [[ "$remaining" == 0 ]]; then exit 0; fi
  fi
  sleep 2
done
echo 'Activity processing has not finished. Keep AI offline and resume the seed.' >&2
exit 1
