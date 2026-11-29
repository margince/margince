#!/usr/bin/env bash
set -euo pipefail

source "$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/lib-lanebinaries.sh"
lane_bin_name "${GITHUB_RUN_ATTEMPT:?}" "${BUILT_ARTIFACT:-}"
