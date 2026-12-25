#!/usr/bin/env bash
# gate-slot.sh's own test: one slot per 8 GiB by default, a run past the last slot waits,
# a dead holder is reclaimed, and CI, GATE_SLOTS=0 and a nested call take none.
#
# Usage: bash scripts/gate-slot.test.sh
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
SLOT="$SCRIPT_DIR/gate-slot.sh"

TMP="$(mktemp -d)"
PIDS=()
cleanup() {
	local p
	for p in "${PIDS[@]:-}"; do
		[[ -n "$p" ]] && pkill -P "$p" 2>/dev/null || true
		[[ -n "$p" ]] && kill "$p" 2>/dev/null || true
	done
	rm -rf "$TMP"
}
trap cleanup EXIT
FAILURES=0
fail() { echo "FAIL: $*" >&2; FAILURES=$((FAILURES + 1)); }

slot() { env -u CI -u GATE_SLOT_HELD GATE_SLOTS="${SLOTS:-2}" GATE_SLOT_DIR="$TMP/slots" GATE_SLOT_POLL=1 GATE_SLOT_REPORT_EVERY=1 bash "$SLOT" "$@"; }
taken() { find "$TMP/slots" -maxdepth 1 -name 'slot-*' 2>/dev/null | wc -l | tr -d ' '; }
# Polls instead of sleeping a fixed time, so a loaded machine is slow, not red.
within() {
	local seconds="$1" deadline
	shift
	deadline=$(($(date +%s) + seconds))
	until "$@"; do
		(($(date +%s) < deadline)) || return 1
		sleep 0.2
	done
}
says() { grep -q "$1" "$2" 2>/dev/null; }
gone() { ! kill -0 "$1" 2>/dev/null; }
taken_in() { find "$1" -maxdepth 1 -name 'slot-*' 2>/dev/null | wc -l | tr -d ' '; }
slots_taken_in() { [[ "$(taken_in "$1")" == "$2" ]]; }

sleep 300 &
HOLD1=$!
sleep 300 &
HOLD2=$!
PIDS+=("$HOLD1" "$HOLD2")

slot acquire first "$HOLD1" 2>/dev/null
slot acquire second "$HOLD2" 2>/dev/null
[[ "$(taken)" == 2 ]] || fail "two acquires should hold two slots, found $(taken)"

slot acquire third "$$" >"$TMP/third.out" 2>&1 &
WAITER=$!
PIDS+=("$WAITER")
within 60 says "all 2 gate slots are taken" "$TMP/third.out" || fail "a waiting run does not say the slots are taken: $(cat "$TMP/third.out")"
kill -0 "$WAITER" 2>/dev/null || fail "the third run did not wait for a slot"
within 60 says "target first" "$TMP/third.out" || fail "a waiting run does not name a holder's target: $(cat "$TMP/third.out")"

kill "$HOLD1"
wait "$HOLD1" 2>/dev/null || true
if ! within 60 gone "$WAITER"; then
	fail "the waiting run did not take the slot of a dead holder"
else
	wait "$WAITER" || fail "the waiting run failed after reclaiming a slot"
	grep -q "got slot-" "$TMP/third.out" || fail "the reclaimed slot is not reported: $(cat "$TMP/third.out")"
fi

before="$(taken)"
CI=1 GATE_SLOT_DIR="$TMP/slots" bash "$SLOT" acquire ci "$$" 2>/dev/null
[[ "$(taken)" == "$before" ]] || fail "CI=1 took a slot"
GATE_SLOTS=0 GATE_SLOT_DIR="$TMP/slots" bash "$SLOT" acquire off "$$" 2>/dev/null
[[ "$(taken)" == "$before" ]] || fail "GATE_SLOTS=0 took a slot"

# run holds a slot for its command, passes the exit status on and frees the
# slot on failure.
rm -rf "$TMP/slots"
status=0
slot run failing -- bash -c 'ls "$GATE_SLOT_DIR"/slot-* >/dev/null && exit 7' || status=$?
[[ "$status" == 0 ]] && fail "run hid the failure of its command"
[[ "$(taken)" == 0 ]] || fail "run left a slot behind after its command failed"

# A command under a holder takes no second slot, even when every slot is full.
rm -rf "$TMP/slots"
slot run outer -- bash -c "
	GATE_SLOT_DIR='$TMP/slots' GATE_SLOT_POLL=1 bash '$SLOT' run inner -- true
	GATE_SLOT_DIR='$TMP/slots' GATE_SLOT_POLL=1 bash '$SLOT' run inner2 -- true
	[ \"\$(find '$TMP/slots' -maxdepth 1 -name 'slot-*' | wc -l | tr -d ' ')\" = 1 ]
" || fail "a nested call took a second slot"

# The make that ran an acquire is the holder, so a sub-make under it takes none
# even though the only other slot is full.
rm -rf "$TMP/slots"
slot acquire filler "$HOLD2" 2>/dev/null
env -u CI -u GATE_SLOT_HELD GATE_SLOTS=2 GATE_SLOT_DIR="$TMP/slots" GATE_SLOT_POLL=1 bash -c "
	bash '$SLOT' acquire outer-make \$\$ 2>/dev/null
	bash '$SLOT' acquire sub-make 2>/dev/null
" &
NESTED=$!
PIDS+=("$NESTED")
within 60 gone "$NESTED" || fail "a sub-make of a holder waited for a second slot"

# With GATE_SLOTS unset, memory sets the slots: one per 8 GiB, at least one.
# Each machine fills every slot it should have, then a further run must wait.
# Each case has its own slot directory, so a run left from one case cannot take
# a slot in the next.
default_slots_wait() {
	local gib="$1" want="$2" dir="$TMP/default-$1" i holder waiter
	for ((i = 1; i <= want; i++)); do
		sleep 300 &
		holder=$!
		PIDS+=("$holder")
		# In the background: a machine with too few slots makes this acquire wait, and
		# the test must report that instead of hanging on it.
		env -u CI -u GATE_SLOT_HELD -u GATE_SLOTS MEM_GIB="$gib" GATE_SLOT_DIR="$dir" GATE_SLOT_POLL=1 \
			bash "$SLOT" acquire "holder-$i" "$holder" 2>/dev/null &
		PIDS+=("$!")
		if ! within 60 slots_taken_in "$dir" "$i"; then
			fail "$gib GiB with GATE_SLOTS unset: holder $i of $want got no slot, $(taken_in "$dir") taken"
			return
		fi
	done
	env -u CI -u GATE_SLOT_HELD -u GATE_SLOTS MEM_GIB="$gib" GATE_SLOT_DIR="$dir" GATE_SLOT_POLL=1 GATE_SLOT_REPORT_EVERY=1 \
		bash "$SLOT" acquire one-more "$$" >"$dir.out" 2>&1 &
	waiter=$!
	PIDS+=("$waiter")
	within 60 says "all $want gate slots are taken" "$dir.out" ||
		fail "$gib GiB with GATE_SLOTS unset: run $((want + 1)) did not wait behind $want slots: $(cat "$dir.out")"
	kill "$waiter" 2>/dev/null || true
	wait "$waiter" 2>/dev/null || true
}
default_slots_wait 4 1
default_slots_wait 15 1
default_slots_wait 16 2
default_slots_wait 24 3

# A memory reading that fails stops the run instead of falling to one slot.
if env -u CI -u GATE_SLOT_HELD -u GATE_SLOTS MEM_GIB=16G GATE_SLOT_DIR="$TMP/bad-mem" \
	bash "$SLOT" acquire bad-mem "$$" >/dev/null 2>&1; then
	fail "MEM_GIB=16G with GATE_SLOTS unset took a slot instead of failing"
fi

if [[ "$FAILURES" -gt 0 ]]; then
	echo "gate-slot.test.sh: $FAILURES failure(s)" >&2
	exit 1
fi
echo "gate-slot.test.sh: all cases passed"
