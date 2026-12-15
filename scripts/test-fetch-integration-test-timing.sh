#!/usr/bin/env bash
# test-fetch-integration-test-timing.sh — prove fetch-integration-test-timing.sh
# weighs the shards by this repository's newest timing artifacts, and leaves
# its output alone when it cannot.
#
# The quiet failure is a partial or empty file: the build would pack it and
# every shard would deal by it. So each refusal also checks OUT is untouched.
#
# `gh` is stubbed on PATH. The list call runs the script's own --jq filter
# through jq over ARTIFACTS_JSON, so the fork and expiry filter is the real one.
set -euo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT
failures=0

cat >"$work/gh" <<'STUB'
#!/usr/bin/env bash
[[ "$1" == api ]] || { echo "unexpected gh call: $*" >&2; exit 1; }
case "$2" in
*actions/artifacts\?*) jq -r "$4" <<<"$ARTIFACTS_JSON" ;;
https://zips/*) cat "$ZIPS/${2#https://zips/}.zip" ;;
*) echo "unexpected gh call: $*" >&2; exit 1 ;;
esac
STUB
chmod +x "$work/gh"
export PATH="$work:$PATH" ZIPS="$work/zips" REPO=owner/repo COMMITTED_TIMING="$work/committed.txt"
printf '%s\n' '# committed weights' 'backend|./p|*|0.500' 'backend|./p|TestSlow|1.00' 'backend|./p|TestNew|140.00' >"$COMMITTED_TIMING"
mkdir -p "$ZIPS"

# zip_of <name> <test-timing lines> — the artifact a fan-in uploads. Built with
# python3: the CI image has unzip and python3 but no zip.
zip_of() {
  mkdir -p "$work/src/$1"
  printf '%s\n' "$2" >"$work/src/$1/test-timing.txt"
  (cd "$work/src/$1" && python3 -m zipfile -c "$ZIPS/$1.zip" test-timing.txt)
}

# artifact <name> <own: true|false> <expired: true|false>
artifact() {
  local head=1
  [[ "$2" == true ]] || head=2
  printf '{"expired":%s,"archive_download_url":"https://zips/%s","workflow_run":{"repository_id":1,"head_repository_id":%s}}' "$3" "$1" "$head"
}

zip_of a 'backend|./p|TestSlow|300'
zip_of b 'backend|./p|TestSlow|500'
zip_of fork 'backend|./p|TestSlow|9000'
zip_of old 'backend|./p|TestSlow|9000'

# expect <name> <want-exit> <want TestSlow row, or "untouched"> <artifacts...>
expect() {
  local name="$1" want_exit="$2" want_row="$3" status got
  shift 3
  printf 'previous\n' >"$work/out.txt"
  set +e
  ARTIFACTS_JSON="{\"artifacts\":[$(IFS=,; echo "$*")]}" "$root/scripts/fetch-integration-test-timing.sh" "$work/out.txt" >"$work/log" 2>&1
  status=$?
  set -e
  if [[ "$want_row" == untouched ]]; then
    got="$(cat "$work/out.txt")"
    [[ "$got" == previous ]] && got=untouched
  else
    got="$(grep '|TestSlow|' "$work/out.txt" || true)"
  fi
  if [[ "$status" -ne "$want_exit" || "$got" != "$want_row" ]]; then
    echo "FAIL: $name"
    echo "  exit want $want_exit got $status; row want '$want_row' got '$got'"
    sed -n 1,5p "$work/log" | sed 's/^/  /'
    failures=$((failures + 1))
  else
    echo "ok: $name"
  fi
}

expect "weighs each test by its mean over this repository's artifacts" 0 'backend|./p|TestSlow|400.00' \
  "$(artifact a true false)" "$(artifact fork false false)" "$(artifact old true true)" "$(artifact b true false)"
TIMING_RUNS=1 expect "takes only the newest TIMING_RUNS artifacts" 0 'backend|./p|TestSlow|300.00' \
  "$(artifact a true false)" "$(artifact b true false)"
expect "refuses when only forks and expired artifacts are left" 1 untouched \
  "$(artifact fork false false)" "$(artifact old true true)"
expect "refuses and keeps OUT when a download fails" 1 untouched \
  "$(artifact a true false)" "$(artifact gone true false)"

# A test no artifact ran keeps its committed weight; one they ran is never
# weighed twice, and the committed package mean is not mixed in.
ARTIFACTS_JSON="{\"artifacts\":[$(artifact a true false)]}" "$root/scripts/fetch-integration-test-timing.sh" "$work/out.txt" >"$work/log" 2>&1
got="$(grep -v '^#' "$work/out.txt" | LC_ALL=C sort | tr '\n' ' ')"
want='backend|./p|TestNew|140.00 backend|./p|TestSlow|300.00 '
if [[ "$got" == "$want" ]]; then
  echo "ok: a test no artifact ran keeps its committed weight"
else
  echo "FAIL: a test no artifact ran keeps its committed weight"
  echo "  want '$want' got '$got'"
  failures=$((failures + 1))
fi

if ((failures > 0)); then
  echo "FAIL: $failures case(s) of fetch-integration-test-timing.sh"
  exit 1
fi
echo "OK: fetch-integration-test-timing.sh weighs by the newest own artifacts and keeps OUT when it cannot"
