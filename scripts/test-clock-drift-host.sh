#!/usr/bin/env bash
set -euo pipefail
root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
fixtures="$(mktemp -d)"
trap 'rm -rf "$fixtures"' EXIT
mkdir "$fixtures/bin"
export CLOCK_STATE="$fixtures/clock" CLOCK_ACTIONS="$fixtures/actions"
export CLOCK_NTP_STATE="$fixtures/ntp"
export CLOCK_DRIFT_BASELINE="$fixtures/baseline"
export GOCACHE="$fixtures/gocache"
mkdir "$GOCACHE"
export PATH="$fixtures/bin:$PATH"

cat >"$fixtures/bin/date" <<'STUB'
#!/usr/bin/env bash
set -euo pipefail
if [[ "$*" == '-u +%s' ]]; then cat "$CLOCK_STATE"; exit; fi
if [[ "$1" != '-s' ]]; then exit 90; fi
if [[ "${MOCK_RESTORE_FAIL:-0}" == 1 && "$2" == -* ]]; then exit 91; fi
if [[ "${MOCK_RESTORE_IGNORED:-0}" == 1 && "$2" == -* ]]; then exit 0; fi
if [[ "${MOCK_MOVE_FAIL:-0}" == 1 && "$2" == +* ]]; then exit 92; fi
amount="${2%% days}"
echo "$(( $(cat "$CLOCK_STATE") + amount * 86400 ))" >"$CLOCK_STATE"
printf 'date %s\n' "$2" >>"$CLOCK_ACTIONS"
STUB
cat >"$fixtures/bin/sudo" <<'STUB'
#!/usr/bin/env bash
set -euo pipefail
if [[ "$1" == timedatectl ]]; then
	printf '%s\n' "$3" >"$CLOCK_NTP_STATE"
	printf 'ntp %s\n' "$3" >>"$CLOCK_ACTIONS"
	exit 0
fi
exec "$@"
STUB
cat >"$fixtures/bin/make" <<'STUB'
#!/usr/bin/env bash
set -euo pipefail
[[ "$*" == backend-clock-drift ]]
[[ "$BACKEND_CLOCK_SKEW" == machine:200 ]]
[[ "$(cat "$CLOCK_STATE")" == 19000000 ]]
echo suite >>"$CLOCK_ACTIONS"
echo "slice $BACKEND_CLOCK_SLICE" >>"$CLOCK_ACTIONS"
exit "${MOCK_SUITE_STATUS:-0}"
STUB
cat >"$fixtures/bin/timeout" <<'STUB'
#!/usr/bin/env bash
set -euo pipefail
[[ "$1 $2" == '--signal=TERM --kill-after=30s' ]]
[[ "$3" == *m ]]
minutes="${3%m}"
(( minutes > 0 && minutes < 60 ))
echo budget >>"$CLOCK_ACTIONS"
shift 3
if [[ "${MOCK_TERMINATE:-0}" == 1 ]]; then kill -TERM "$PPID"; exit 0; fi
if [[ "${MOCK_TIMEOUT:-0}" == 1 ]]; then exit 124; fi
exec "$@"
STUB
chmod +x "$fixtures/bin/"*

run_case() {
	local name="$1" expected="$2" status=0
	shift 2
	echo 1720000 >"$CLOCK_STATE"
	echo true >"$CLOCK_NTP_STATE"
	: >"$CLOCK_ACTIONS"
	rm -f "$CLOCK_DRIFT_BASELINE"
	env "$@" bash "$root/scripts/clock-drift-host.sh" run 200 "${SLICE:-unit-cached}" >"$fixtures/output" 2>&1 || status=$?
	if [[ "$status" != "$expected" ]]; then
		cat "$fixtures/output" >&2
		echo "$name: status $status, want $expected" >&2
		exit 1
	fi
	if [[ "$(cat "$CLOCK_STATE")" != 1720000 || -e "$CLOCK_DRIFT_BASELINE" ]]; then
		echo "$name: clock or recovery state was not restored" >&2
		exit 1
	fi
	[[ "$(cat "$CLOCK_NTP_STATE")" == true ]]
	echo "PASS: $name"
}
run_case success 0
# Go reads the last trim as today, so a cache compiled at the real date survives the move.
[[ "$(cat "$GOCACHE/trim.txt")" == 19000000 ]] || { echo "the build cache trim was not dated at the moved clock" >&2; exit 1; }
run_case 'caller applier cannot double the shift' 0 BACKEND_CLOCK_SKEW=database:200
grep -q '^suite$' "$CLOCK_ACTIONS"
# Taken from the slice list, so a change to the slice count leaves these cases whole.
named="$(bash "$root/scripts/backend-clock-drift.sh" slices | grep '^integration:' | sed -n 2p)"
past="integration:$(( ${named##*/} + 1 ))/${named##*/}"
SLICE=$named run_case 'a run moves the clock once for the slice it names' 0
[[ "$(sed -n 's/^slice //p' "$CLOCK_ACTIONS")" == "$named" ]]
[[ "$(grep -c '^date +200 days$' "$CLOCK_ACTIONS")" == 1 ]]
[[ "$(grep -c '^date -200 days$' "$CLOCK_ACTIONS")" == 1 ]]
grep -qF "slice $named ran 0s at the moved clock" "$fixtures/output"
SLICE=$past run_case 'a misspelt slice moves no clock' 2
[[ ! -s "$CLOCK_ACTIONS" ]]
run_case 'suite failure stays red' 23 MOCK_SUITE_STATUS=23
run_case 'timeout restores clock' 124 MOCK_TIMEOUT=1
run_case 'termination restores clock' 143 MOCK_TERMINATE=1
run_case 'failed move restores time sync' 92 MOCK_MOVE_FAIL=1

# MOCK_RESTORE_FAIL refuses the jump back; MOCK_RESTORE_IGNORED accepts it and moves nothing.
for refusal in MOCK_RESTORE_FAIL MOCK_RESTORE_IGNORED; do
	echo 1720000 >"$CLOCK_STATE"
	: >"$CLOCK_ACTIONS"
	status=0
	env "$refusal=1" bash "$root/scripts/clock-drift-host.sh" run 200 unit-cached >"$fixtures/output" 2>&1 || status=$?
	if [[ "$status" == 0 || ! -e "$CLOCK_DRIFT_BASELINE" || "$(cat "$CLOCK_STATE")" != 19000000 ]] ||
		! grep -q 'restoration failed' "$fixtures/output"; then
		cat "$fixtures/output" >&2
		echo "$refusal: status $status, want a loud failure and the baseline kept" >&2
		exit 1
	fi
	bash "$root/scripts/clock-drift-host.sh" restore 200
	[[ "$(cat "$CLOCK_STATE")" == 1720000 && ! -e "$CLOCK_DRIFT_BASELINE" ]]
	echo "PASS: restoration failure remains recoverable ($refusal)"
done

status=0
bash "$root/scripts/clock-drift-host.sh" run 08 unit-cached >"$fixtures/output" 2>&1 || status=$?
[[ "$status" == 2 && ! -e "$CLOCK_DRIFT_BASELINE" ]]
echo 'PASS: invalid offset changes no clock'

# What must run, taken from the Makefile and the shard numbering, not from the
# script under test: the job matrix holds every unit leg and every shard.
want="$(sed -n 's/^test:[[:space:]]*\([^#]*\).*/\1/p' "$root/backend/Makefile" | tr ' ' '\n' | sed '/^$/d; s/^test-/unit-/')"
listed="$(bash "$root/scripts/backend-clock-drift.sh" matrix | grep -o '"slice":"[^"]*"' | sed 's/^"slice":"//; s/"$//')"
total="$(sed -n 's|^integration:[0-9]*/||p' <<<"$listed" | sort -n | tail -1)"
for ((k = 1; k <= total; k++)); do want="$want"$'\n'"integration:$k/$total"; done
grep -q '^unit-' <<<"$want"
(( total > 1 ))
[[ "$(sort <<<"$listed")" == "$(sort <<<"$want")" ]] || { echo "the job matrix differs from the Makefile's test legs and every shard:" >&2; diff <(sort <<<"$want") <(sort <<<"$listed") >&2 || true; exit 1; }
echo 'PASS: the job matrix holds every slice'

verdict_case() {
	local name="$1" expected="$2" status=0 slice
	shift 2
	rm -rf "$fixtures/verdicts"
	mkdir "$fixtures/verdicts"
	for slice in $listed; do
		echo pass >"$fixtures/verdicts/$(tr ':/' '--' <<<"$slice")"
	done
	"$@"
	bash "$root/scripts/backend-clock-drift.sh" verdict "$fixtures/verdicts" >"$fixtures/output" 2>&1 || status=$?
	if [[ "$status" != "$expected" ]]; then
		cat "$fixtures/output" >&2
		echo "$name: status $status, want $expected" >&2
		exit 1
	fi
	echo "PASS: $name"
}
verdict_case 'every slice passed' 0 true
verdict_case 'a calendar red is a finding' 1 eval 'echo calendar >"$fixtures/verdicts/integration-3-$total"'
verdict_case 'a slice with no verdict is no verdict' 3 rm "$fixtures/verdicts/unit-solo"
verdict_case 'a calendar red outranks a missing slice' 1 eval 'echo calendar >"$fixtures/verdicts/unit-cached"; rm "$fixtures/verdicts/unit-solo"'
verdict_case 'an unreadable verdict is no verdict' 3 eval 'echo pas >"$fixtures/verdicts/unit-solo"'

# retry_case <name> <slices that run again> <change to a directory where all passed>
retry_case() {
	local name="$1" want="$2" got
	shift 2
	verdict_case "$name: a verdict directory" "$@" >/dev/null
	bash "$root/scripts/backend-clock-drift.sh" retry-matrix "$fixtures/verdicts" >"$fixtures/retry" 2>"$fixtures/output"
	got="$(jq -r 'map(.slice) | join(" ")' "$fixtures/retry")"
	if [[ "$got" != "$want" ]]; then
		cat "$fixtures/output" >&2
		echo "$name: '$got' run again, want '$want'" >&2
		exit 1
	fi
	echo "PASS: $name"
}
retry_case 'exactly the slices with no verdict run again' "unit-solo integration:3/$total" \
	3 eval 'rm "$fixtures/verdicts/unit-solo" "$fixtures/verdicts/integration-3-$total"'
retry_case 'a verdict file that says neither word is no verdict' unit-solo 3 eval 'echo pas >"$fixtures/verdicts/unit-solo"'
retry_case 'a calendar red never runs again' '' 1 eval 'echo calendar >"$fixtures/verdicts/unit-solo"'
retry_case 'nothing missing gives an empty matrix' '' 0 true
[[ "$(cat "$fixtures/retry")" == '[]' ]] || { echo 'an empty matrix is not the [] the workflow skips on' >&2; exit 1; }
all=$(wc -l <<<"$listed")
drop() { local slice; for slice in $(sed -n "1,$1p" <<<"$listed"); do rm "$fixtures/verdicts/$(tr ':/' '--' <<<"$slice")"; done; }
retry_case 'a quarter of the slices still run again' "$(sed -n "1,$((all / 4))p" <<<"$listed" | paste -sd' ' -)" 3 drop $((all / 4))
retry_case 'more than a quarter missing runs none again' '' 3 drop $((all / 4 + 1))
retry_case 'no verdict directory at all runs none again' '' 3 rm -r "$fixtures/verdicts"

# second_round <verdict>... — two slices are lost, then those the matrix names report in turn.
second_round() {
	local key verdicts=("$@") i=0
	rm "$fixtures/verdicts/unit-solo" "$fixtures/verdicts/integration-3-$total"
	for key in $(bash "$root/scripts/backend-clock-drift.sh" retry-matrix "$fixtures/verdicts" 2>/dev/null | jq -r '.[].key'); do
		[[ "${verdicts[$i]}" == lost ]] || echo "${verdicts[$i]}" >"$fixtures/verdicts/$key"
		i=$((i + 1))
	done
	[[ "$i" == 2 ]] || echo calendar >"$fixtures/verdicts/unit-cached"
}
verdict_case 'slices that pass in the second round turn the lane green' 0 second_round pass pass
verdict_case 'a slice lost in both rounds is no verdict' 3 second_round pass lost
verdict_case 'a calendar red in the second round is a finding' 1 second_round lost calendar

# The two rounds run one set of steps, and the round the retry adds never decides
# whether the verdict is reached.
job_block() { awk -v job="  $1:" '$0 == job { inside=1; next } inside && /^  [^ #][^:]*:/ { exit } inside' "$root/.github/workflows/scheduled.yml"; }
wired() { grep -qF -- "$2" <<<"$(job_block "$1")" || { echo "scheduled.yml's $1 lacks: $2" >&2; exit 1; }; }
wired backend-clock-drift-slice 'steps: &clock-drift-steps'
wired backend-clock-drift-retry 'steps: *clock-drift-steps'
wired backend-clock-drift-retry "&& needs.backend-clock-drift-missing.outputs.matrix != ''"
wired backend-clock-drift-retry "&& needs.backend-clock-drift-missing.outputs.matrix != '[]'"
wired backend-clock-drift-missing './scripts/backend-clock-drift.sh retry-matrix '
wired backend-clock-drift 'needs: [backend-clock-drift-slices, backend-clock-drift-slice, backend-clock-drift-missing, backend-clock-drift-retry]'
for job in backend-clock-drift-missing backend-clock-drift-retry backend-clock-drift; do wired "$job" '      !cancelled()'; done
echo 'PASS: a lost round-one job, a skipped second round and a failed list all reach the verdict'

# The runner's own log, read through a process that carries the runner's name.
if [[ -e /proc/self/exe ]]; then
	mkdir -p "$fixtures/runner/bin" "$fixtures/runner/_diag"
	cp "$(command -v bash)" "$fixtures/runner/bin/Runner.Listener"
	as_runner() { "$fixtures/runner/bin/Runner.Listener" -c "bash '$root/scripts/clock-drift-host.sh' renewals; echo \"exit \$?\""; }
	cat >"$fixtures/runner/_diag/Runner_20261228-040000-utc.log" <<'LOG'
[2026-12-28 04:01:00Z INFO JobDispatcher] Successfully renew job 0a1b-SECRET, job is valid till 12/28/2026 04:11:00
[2027-07-16 04:02:01Z INFO JobDispatcher] Successfully renew job 0a1b-SECRET, job is valid till 12/28/2026 4:12:01 PM SECRET
[2027-07-16 04:03:02Z ERR  RunServer] Catch exception during request
[2027-07-16 04:03:02Z ERR  RunServer] System.Net.Http.HttpRequestException: https://SECRET.example/?token=SECRET
 ---> System.Security.Authentication.AuthenticationException: SECRET
[2027-07-16 04:03:03Z ERR  BrokerServer] Catch exception during request
[2027-07-16 04:03:03Z ERR  BrokerServer] System.SECRETException: SECRET
[2027-07-16 04:04:00Z INFO JobDispatcher] Job SECRET is valid till SECRET
SECRET Successfully renew job 1, job is valid till 12/28/2026 04:11:00
LOG
	[[ "$(as_runner)" == "2026-12-28 04:01:00Z renewed, valid until 12/28/2026 04:11:00
2027-07-16 04:02:01Z renewed, valid until 12/28/2026 4:12:01 PM
2027-07-16 04:03:02Z error System.Net.Http.HttpRequestException
  caused by System.Security.Authentication.AuthenticationException
exit 0" ]] || { as_runner >&2; echo 'the renewal lines are not the time, the word and the type alone' >&2; exit 1; }
	: >"$fixtures/runner/_diag/Runner_20261228-040000-utc.log"
	[[ "$(as_runner)" == "clock-drift-host: the runner's own log names no renewal of its job lock.
exit 0" ]]
	rm -r "$fixtures/runner/_diag"
	[[ "$(as_runner)" == "clock-drift-host: the runner's own log cannot be read here.
exit 0" ]]
	[[ "$(bash "$root/scripts/clock-drift-host.sh" renewals)" == "clock-drift-host: the runner's own log cannot be read here." ]]
	echo 'PASS: only renewal times and error types leave the runner log'
fi

awk '
 /^  backend-clock-drift-slice:/ { inside=1; next }
 inside && /^  [^ #][^:]*:/ { exit }
 inside && /^[[:space:]]*#/ { next }
 inside { print }
' "$root/.github/workflows/scheduled.yml" >"$fixtures/job"
# Matched anywhere in a step, comments left out: the suites step wraps its call to read the verdict.
grep -Fq './scripts/clock-drift-host.sh run ' "$fixtures/job"
if grep -Fq './scripts/clock-drift-host.sh move ' "$fixtures/job"; then
 echo 'the runner must not manage a new step while its clock is shifted' >&2
 exit 1
fi
grep -Fq 'run: ./scripts/clock-drift-host.sh restore ' "$fixtures/job"
# Without pipefail, `run ... | tee` takes tee's status, and a red slice reads as passed.
grep -Fq 'set -o pipefail' "$fixtures/job"
echo 'PASS: workflow keeps shift and recovery in one shell'
grep -Fq './scripts/backend-clock-drift.sh matrix' "$root/.github/workflows/scheduled.yml"
grep -Fq './scripts/backend-clock-drift.sh verdict ' "$root/.github/workflows/scheduled.yml"
echo 'PASS: the workflow takes its slices and its verdict from the slice script'
