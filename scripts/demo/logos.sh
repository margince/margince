#!/usr/bin/env bash
set -euo pipefail
. scripts/lib-devstate.sh
[[ "${DEV_SLUG:-}" =~ ^fictional-demo-(en|de|vi)-[a-z0-9-]+$ ]]
[[ "$(dev_recorded_stack DB)" == "margince_dev_$DEV_SLUG" ]]
export DEMO_LOGOS="$(dev_edition_dir)/logos"
export MARGINCE_BLOBSTORE_BUCKET="$(dev_bucket_for_slug "$DEV_SLUG")"
cd backend
go test -count=1 -p 2 -tags demoseed ./internal/compose/integration/demologos
