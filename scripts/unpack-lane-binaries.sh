#!/usr/bin/env bash
# Usage: unpack-lane-binaries.sh BIN_DIR
#
# Unpacks the integration build job's test binaries from $RUNNER_TEMP into
# BIN_DIR while `make test-db-up` builds the migrated template. The unpack
# waits on the disk and the template on Postgres, so side by side they take
# about as long as the slower of the two. The template needs only cmd/migrate,
# which the build job packs on its own as migrate.zst.
set -euo pipefail

bin_dir="${1:?usage: unpack-lane-binaries.sh BIN_DIR}"
packs="${RUNNER_TEMP:?RUNNER_TEMP must name the folder the artifact was downloaded to}"
root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
source "$root/scripts/lib-lanebinaries.sh"

mkdir -p "$bin_dir"
tar -I "$LANE_BIN_ZSTD" -xf "$packs/integration-bin.tar.zst" -C "$bin_dir" &
unpack=$!

zstd -q -d -f "$packs/migrate.zst" -o "$packs/migrate"
chmod +x "$packs/migrate"
MARGINCE_MIGRATE_BIN="$packs/migrate" make -C "$root/backend" test-db-up

wait "$unpack"
test -x "$bin_dir/migrate"
