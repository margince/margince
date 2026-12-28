#!/usr/bin/env bash
# The machine applier: move this host's wall clock, prove it moved, put it back.
#
# Why the host's clock and not a fake one: Go reads the wall clock through the
# vDSO, so no LD_PRELOAD shim reaches time.Now(), and Linux has no
# CLOCK_REALTIME namespace, so a container cannot hold a wall clock of its own.
# Moving the host's is the only shift that reaches the Go test process and the
# compose Postgres as one clock. Several hundred test files compare against
# Postgres' now(); a shift reaching only Go would fail them all, and those reds
# would be the lane's fault rather than the tree's.
#
# Not for a developer machine: a 200-day jump expires its credentials and
# certificates. This is for a disposable CI runner.
set -euo pipefail
cd "$(dirname "$0")/.."

# Where the real instant is parked while the clock is moved. Under RUNNER_TEMP
# when the job has one: that directory is per-job, where a fixed path under /tmp
# is guessable by anything else sharing a self-hosted runner, and a planted
# baseline would make `assert` pass over a clock that never moved.
BASELINE="${CLOCK_DRIFT_BASELINE:-${RUNNER_TEMP:-${TMPDIR:-/tmp}}/clock-drift-baseline}"

# How far short of the full offset the clock may read before this calls it
# unshifted. Generous, because it only ever has to separate "moved 200 days"
# from "did not move at all".
SHORTFALL_TOLERANCE_SECONDS=600

usage() {
	echo "usage: $0 move <days> | assert <days> | restore <days> | run <days> <slice> | renewals" >&2
	exit 2
}

# days validates the offset before it reaches arithmetic.
#
# Bash evaluates a variable's VALUE recursively inside $(( )), so a non-numeric
# argument is both a confusing failure and a way to smuggle an expression in.
#
# A LEADING ZERO is rejected rather than normalised, and it is the case with
# teeth: `08` is octal to the shell and aborts the arithmetic, but `move` has
# already jumped the clock by then — so the run ends with the machine shifted,
# time sync off, and a `restore 08` that dies the same way. Bare `0` goes with
# it: it makes the wanted offset nothing, which the shortfall check then reads
# as satisfied by a clock that never moved.
days() {
	case "$1" in
	'' | 0 | *[!0-9]* | 0[0-9]*)
		echo "clock-drift-host: $1 is not a positive number of days without a leading zero" >&2
		exit 2
		;;
	esac
	echo "$1"
}

# shortfall is how far short of the full offset the clock currently reads.
#
# Negative means it reads FURTHER out than the offset, which is the ordinary
# case after the suites have run: the moved clock keeps ticking, so an hour of
# testing puts it an hour past where the jump left it.
shortfall() {
	local want drift
	want=$(($1 * 86400))
	drift=$(($(date -u +%s) - $(cat "$BASELINE")))
	echo $((want - drift))
}

# move parks the real instant and jumps the clock forward.
#
# Time sync goes off FIRST. A runner whose NTP client is still running snaps the
# clock back mid-suite, and the half of the run after the snap is an ordinary
# run reporting under the drift lane's name — a green that means nothing.
move() {
	local days real
	days=$(days "$1")
	real=$(date -u +%s)
	# Record recovery before mutation: an interrupted move must still restore.
	printf '%s\n' "$real" >"$BASELINE"
	sudo timedatectl set-ntp false
	sudo date -s "+${days} days" >/dev/null
	assert "$days"
}

# assert proves the clock is still the moved one, before the suites and after.
#
# One-sided on purpose: the baseline is frozen at move time while the moved
# clock keeps ticking, so after an hour of suites the drift is the offset plus
# an hour. Only a shortfall says something put the clock back.
assert() {
	local days short
	days=$(days "$1")
	if [[ ! -r "$BASELINE" ]]; then
		echo "clock-drift-host: no baseline at $BASELINE — nothing recorded the real instant, so the" >&2
		echo "                  shift cannot be proven and a green run would prove nothing." >&2
		exit 1
	fi
	short=$(shortfall "$days")
	if [[ "$short" -gt "$SHORTFALL_TOLERANCE_SECONDS" ]]; then
		echo "clock-drift-host: the clock reads ${short}s short of the ${days}-day offset." >&2
		echo "                  Either the jump did not take or a time service re-synced during the" >&2
		echo "                  run; in both cases the suite ran at a clock nobody chose, so this run" >&2
		echo "                  is void rather than a finding about the tree." >&2
		exit 1
	fi
	echo "clock-drift-host: +${days} days still in force."
}

# restore puts the clock back and hands timekeeping to the machine again.
#
# It subtracts the offset rather than rewinding to the baseline, which would
# leave the machine however long the suite took in the past. It re-proves the
# shift first: a baseline can outlive a jump a time service undid, and
# subtracting from a clock nobody moved poisons the runner from the other side.
#
# Each failure returns its own status: run from an exit trap, a bare `return`
# reports the status from before the trap in bash 5.
restore() {
	local days short drift
	days=$(days "$1")
	if [[ ! -r "$BASELINE" ]]; then
		echo "clock-drift-host: no baseline, so the clock was never moved — leaving it where it is."
		sudo timedatectl set-ntp true || return $?
		return 0
	fi
	short=$(shortfall "$days") || return $?
	if [[ "$short" -gt "$SHORTFALL_TOLERANCE_SECONDS" ]]; then
		echo "clock-drift-host: the clock is already back (${short}s short of the offset) — leaving it alone."
	else
		sudo date -s "-${days} days" >/dev/null || return $?
	fi
	sudo timedatectl set-ntp true || return $?
	# Half a day separates the two clocks: no run lasts that long, and the
	# smallest offset is a day.
	drift=$(($(date -u +%s) - $(cat "$BASELINE"))) || return $?
	if [[ "$drift" -lt "-$SHORTFALL_TOLERANCE_SECONDS" || "$drift" -gt 43200 ]]; then
		echo "clock-drift-host: the clock still reads ${drift}s from the real instant it left." >&2
		return 1
	fi
	rm -f "$BASELINE" || return $?
	echo "clock-drift-host: clock restored, time sync back on."
}

# The runner's TLS credentials also expire at the shifted date. Restore in the
# same shell, before returning control to its agent, even on failure or a hang.
finish_run() {
	local status="$1" offset="$2"
	trap - EXIT INT TERM
	if ! restore "$offset"; then
		echo "clock-drift-host: restoration failed; recovery baseline retained." >&2
		[[ "$status" -ne 0 ]] || status=1
	fi
	exit "$status"
}

# The most one slice may run at the moved clock. A slice over it stops and says
# so in its job log, so it reads apart from a runner lost during its slice.
SLICE_BUDGET=10m

# keep_build_cache dates Go's last build-cache trim at the moved instant.
#
# Go trims at most once a day, dropping every entry untouched for five days,
# and keeps the last trim's time in trim.txt. At the moved clock the first go
# command would trim, and every entry compiled at the real date reads as 200
# days old, so the slice would compile the lane again inside its budget.
keep_build_cache() {
	local cache
	cache="${GOCACHE:-$(go env GOCACHE)}"
	printf '%s\n' "$(($(date -u +%s) + $1 * 86400))" >"$cache/trim.txt"
}

# run_shifted runs ONE slice at the moved clock and puts the clock back.
run_shifted() {
	local offset="$1" slice="$2" status=0 window
	offset=$(days "$offset")
	export BACKEND_CLOCK_SKEW="machine:$offset"
	command -v timeout >/dev/null || { echo "clock-drift-host: GNU timeout is required." >&2; exit 1; }
	# Checked before the jump, so a misspelt slice moves no clock.
	if ! grep -Fxq -- "$slice" <<<"$(./scripts/backend-clock-drift.sh slices)"; then
		echo "clock-drift-host: $slice is not a suite slice; see scripts/backend-clock-drift.sh slices." >&2
		exit 2
	fi
	# Expanded now: offset is local and already validated as digits, and a
	# newer bash drops a function's locals before it runs an exit trap.
	trap "finish_run \"\$?\" $offset" EXIT
	trap 'exit 130' INT
	trap 'exit 143' TERM
	keep_build_cache "$offset"
	move "$offset"
	# A relative timer survives wall-clock changes.
	BACKEND_CLOCK_SLICE="$slice" timeout --signal=TERM --kill-after=30s "$SLICE_BUDGET" make backend-clock-drift || status=$?
	# Read before the restore: the shortfall is negative by the time the slice ran.
	window=$((-$(shortfall "$offset")))
	echo "clock-drift-host: slice ${slice} ran ${window}s at the moved clock."
	if [[ "$status" -eq 124 ]]; then
		echo "clock-drift-host: slice ${slice} exceeded its ${SLICE_BUDGET} shifted-clock budget; it gave no verdict." >&2
	fi
	exit "$status"
}

# renewals prints when the runner renewed its job lock, or the type of the error
# it met. Never a whole line: the runner's log can hold tokens, and this is public.
renewals() {
	local pid=$$ diag lines
	local at='[0-9]{4}-[0-9]{2}-[0-9]{2} [0-9:]{8}Z' kind='[A-Za-z0-9_.]+Exception'
	while [[ "${pid:-0}" -gt 1 && "$(cat "/proc/$pid/comm" 2>/dev/null)" != Runner.Listener ]]; do
		pid="$(sed -n 's/^PPid:[[:space:]]*//p' "/proc/$pid/status" 2>/dev/null)"
	done
	diag="$(dirname "$(dirname "$(readlink "/proc/${pid:-0}/exe")")")/_diag"
	if [[ "${pid:-0}" -le 1 ]] || ! lines="$(LC_ALL=C sed -nE "
		/^\[$at INFO JobDispatcher\] Successfully renew job [^,]*, job is valid till [0-9]/ {
			s/^\[($at)[^,]*, job is valid till ([0-9/-]+ [0-9:]+)([^0-9A-Za-z]{1,3}([AP]M))?.*/\1 renewed, valid until \2 \4/
			s/ \$//
			p
		}
		/^\[$at ERR  (JobDispatcher|RunServer)\] Catch exception during (renew|request)/ {
			n
			s/^\[($at) ERR  [A-Za-z]+\] ($kind)[^A-Za-z0-9_.].*/\1 error \2/p
			n
			s/^ ---> ($kind)[^A-Za-z0-9_.].*/  caused by \1/p
		}" "$diag"/Runner_*.log 2>/dev/null)"; then
		echo "clock-drift-host: the runner's own log cannot be read here."
	elif [[ -z "$lines" ]]; then
		echo "clock-drift-host: the runner's own log names no renewal of its job lock."
	else
		echo "$lines"
	fi
}

case "${1:-}" in
move) [[ $# -eq 2 ]] || usage; move "$2" ;;
assert) [[ $# -eq 2 ]] || usage; assert "$2" ;;
restore) [[ $# -eq 2 ]] || usage; restore "$2" ;;
run) [[ $# -eq 3 ]] || usage; run_shifted "$2" "$3" ;;
renewals) [[ $# -eq 1 ]] || usage; renewals || true ;;
*) usage ;;
esac
