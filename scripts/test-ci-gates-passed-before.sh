#!/usr/bin/env bash
# test-ci-gates-passed-before.sh — prove the integration shards start early only
# after the pull request's last gate verdict was a pass.
#
# The case that costs is a wrong `early=true`: a broken change then holds a
# full lane of runners that its red gates would have spared. `gh` is stubbed on
# PATH, so no case reaches the network.
set -euo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
stub_dir="$(mktemp -d)"
trap 'rm -rf "$stub_dir"' EXIT
failures=0

# The stub answers the run list from STUB_RUNS and each run's jobs from
# STUB_JOBS_<id>, applies the --jq filter the script passes, and fails a read
# whose variable is FAIL.
cat >"$stub_dir/gh" <<'STUB'
#!/usr/bin/env bash
filter=""
endpoint=""
while [[ $# -gt 0 ]]; do
	case "$1" in
	api | --paginate) shift ;;
	--jq) filter="$2"; shift 2 ;;
	*) endpoint="$1"; shift ;;
	esac
done
case "$endpoint" in
*/workflows/ci.yml/runs\?*) body="$STUB_RUNS" ;;
*/runs/*/jobs\?*)
	[[ "$endpoint" =~ /runs/([0-9]+)/jobs ]]
	jobs_var="STUB_JOBS_${BASH_REMATCH[1]}"
	body="${!jobs_var:?unexpected read of run ${BASH_REMATCH[1]}}"
	;;
*) echo "unexpected gh call: $endpoint" >&2; exit 1 ;;
esac
[[ "$body" != FAIL ]] || { echo "HTTP 502" >&2; exit 1; }
jq -r "$filter" <<<"$body"
STUB
chmod +x "$stub_dir/gh"
export PATH="$stub_dir:$PATH"

run() { printf '{"id":%s,"head_repository":{"full_name":"%s"}}' "$1" "${2:-owner/repo}"; }
runs() { local IFS=,; printf '{"workflow_runs":[%s]}' "$*"; }
job() { printf '{"name":"%s","conclusion":%s}' "$1" "$2"; }
jobs() { local IFS=,; printf '{"jobs":[%s]}' "$*"; }
# gates <unit> <solo> <lint>: one run's gate jobs, each a JSON conclusion.
gates() {
	jobs "$(job 'deterministic-gates (unit)' "$1")" "$(job 'deterministic-gates (solo)' "$2")" \
		"$(job 'backend-lint (strict)' "$3")" "$(job 'frontend / fe-unit' '"failure"')"
}

green="$(gates '"success"' '"success"' '"success"')"
red="$(gates '"success"' '"failure"' '"success"')"
cancelled="$(gates '"success"' '"cancelled"' null)"
skipped="$(gates '"skipped"' '"skipped"' '"skipped"')"
lint_skipped="$(gates '"success"' '"success"' '"skipped"')"

# expect <name> <want-output> [VAR=value...]
expect() {
	local name="$1" want="$2" got
	shift 2
	got="$(env REPO=owner/repo RUN_ID=100 HEAD_REPO=owner/repo HEAD_BRANCH=fix/thing \
		"$@" "$root/scripts/ci-gates-passed-before.sh" 2>/dev/null)" || got="exit $?"
	if [[ "$got" == "$want" ]]; then
		echo "ok   $name"
	else
		echo "FAIL $name: got '$got', want '$want'" >&2
		failures=$((failures + 1))
	fi
}

expect "the first run of a pull request waits" early=false \
	STUB_RUNS="$(runs "$(run 100)")"
expect "a run after a green gate verdict starts early" early=true \
	STUB_RUNS="$(runs "$(run 100)" "$(run 90)")" STUB_JOBS_90="$green"
expect "a run after a red gate verdict waits" early=false \
	STUB_RUNS="$(runs "$(run 100)" "$(run 90)")" STUB_JOBS_90="$red"
expect "the newest verdict decides, not an older green one" early=false \
	STUB_RUNS="$(runs "$(run 90)" "$(run 80)")" STUB_JOBS_90="$red" STUB_JOBS_80="$green"
expect "a cancelled run is passed over for the verdict before it" early=false \
	STUB_RUNS="$(runs "$(run 90)" "$(run 80)")" STUB_JOBS_90="$cancelled" STUB_JOBS_80="$red"
expect "a cancelled run is passed over, and a green one before it counts" early=true \
	STUB_RUNS="$(runs "$(run 90)" "$(run 80)")" STUB_JOBS_90="$cancelled" STUB_JOBS_80="$green"
expect "a run that skipped every gate is passed over" early=false \
	STUB_RUNS="$(runs "$(run 90)" "$(run 80)")" STUB_JOBS_90="$skipped" STUB_JOBS_80="$red"
expect "a gate that skipped while the others passed is a pass" early=true \
	STUB_RUNS="$(runs "$(run 90)")" STUB_JOBS_90="$lint_skipped"
expect "a fork's branch of the same name is not this pull request" early=false \
	STUB_RUNS="$(runs "$(run 90 fork/repo)")" STUB_JOBS_90="$green"
expect "a later run of the branch is not an earlier verdict" early=false \
	STUB_RUNS="$(runs "$(run 110)")" STUB_JOBS_110="$green"
expect "no more than five earlier runs are read" early=false \
	STUB_RUNS="$(runs "$(run 95)" "$(run 94)" "$(run 93)" "$(run 92)" "$(run 91)" "$(run 90)")" \
	STUB_JOBS_95="$cancelled" STUB_JOBS_94="$cancelled" STUB_JOBS_93="$cancelled" \
	STUB_JOBS_92="$cancelled" STUB_JOBS_91="$cancelled" STUB_JOBS_90="$green"
expect "a failed run list waits" early=false STUB_RUNS=FAIL
expect "a failed job read waits" early=false \
	STUB_RUNS="$(runs "$(run 90)")" STUB_JOBS_90=FAIL

if [[ "$failures" -gt 0 ]]; then
	echo "$failures case(s) failed" >&2
	exit 1
fi
