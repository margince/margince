#!/usr/bin/env bash
# test-testdb-redis.sh — prove both integration entry points settle on the SAME
# Redis address and MinIO settings, and that an override reaches either of them.
#
# The failure this replaces: test-integration-one.sh, invoked the way its own
# usage block invites, left MARGINCE_TEST_REDIS unset. The Redis-using fixtures
# fail loudly and never skip, so nine tests in one package failed naming Redis
# and telling the reader to run `make db-up` — on a machine where Redis was
# already up. The message pointed at the environment and its remedy was already
# done, so it cost a detour to establish the tests had nothing to do with the
# change under test.
#
# The lane's posture is that a thinner run must never read as a passing one.
# This is the mirror of that: a run must never read as broken when it is only
# under-provisioned by its own launcher.
set -euo pipefail

root="$(git rev-parse --show-toplevel)"
failures=0

check() { # want got description
    if [[ "$1" = "$2" ]]; then
        printf '  ok   %s\n' "$3"
    else
        printf '  FAIL %s\n       want: %s\n       got:  %s\n' "$3" "$1" "$2" >&2
        failures=$((failures + 1))
    fi
}

# What the script route resolves, from a shell carrying neither variable.
resolved() { # [TEST_REDIS_PORT]
    env -u MARGINCE_TEST_REDIS ${1:+TEST_REDIS_PORT="$1"} \
        bash -c "source '$root/scripts/lib-testdb.sh'; resolve_test_redis; echo \"\$MARGINCE_TEST_REDIS\""
}

# What the make route resolves, asked of make itself rather than parsed out of
# the Makefile: a regex over the assignment would agree with a line that no
# longer takes effect.
from_make() { # [TEST_REDIS_PORT]
    # Asked as a make VARIABLE EXPANSION, through a throwaway target appended
    # with a second -f. `make -p` reports the assignment unexpanded — the answer
    # would be the literal `localhost:$(TEST_REDIS_PORT)`, which agrees with nothing
    # and proves nothing.
    ( cd "$root/backend" \
        && make -s --no-print-directory ${1:+TEST_REDIS_PORT="$1"} \
             -f Makefile -f <(printf 'margince-test-redis-addr:;@echo $(MARGINCE_TEST_REDIS)\n') \
             margince-test-redis-addr )
}

echo "the two integration entry points agree on the Redis address"

# THE DEFAULT. Two entry points that disagree here send one lane at a Redis the
# other is not using, and the fixtures FLUSHDB — so a disagreement is a
# corruption of somebody else's run, not merely a miss.
script_default="$(resolved)"
make_default="$(from_make)"
check "$make_default" "$script_default" \
    "the script route resolves the same default the make route does ($make_default)"

# The default must be the port compose publishes redis-test on, or both routes
# agree on a server nothing starts.
compose_port="$(awk '/^  redis-test:/ { inside = 1; next } inside && /^  [a-z]/ { exit }
    inside && /- "[0-9]+:6379"/ { gsub(/[^0-9:]/, ""); split($0, port, ":"); print port[1]; exit }' \
    "$root/docker-compose.dev.yml")"
check "localhost:${compose_port}" "$make_default" \
    "the default names the port compose publishes redis-test on"

# AND AN OVERRIDE REACHES BOTH. A default that agreed while an override reached
# only one is the same defect one turn of the knob later.
check "$(from_make 26379)" "$(resolved 26379)" \
    "TEST_REDIS_PORT reaches both routes"

# The address is never empty, which is the specific shape the failure took: the
# variable was ABSENT rather than wrong, and the fixtures reported that as a
# provisioning problem. A check that only compared the two routes would pass on
# two empties.
check "present" "${script_default:+present}" \
    "the resolved address is not empty"

echo "the two integration entry points agree on the MinIO address and keys"
blobstore_resolved() { # VARIABLE [MINIO_PORT]
    env -u "$1" ${2:+MINIO_PORT="$2"} \
        bash -c "source '$root/scripts/lib-testdb.sh'; resolve_test_blobstore; echo \"\$$1\""
}
blobstore_from_make() { # VARIABLE [MINIO_PORT]
    ( cd "$root/backend" \
        && env -u "$1" make -s --no-print-directory ${2:+MINIO_PORT="$2"} \
             -f Makefile -f <(printf 'margince-test-blobstore:;@echo $(%s)\n' "$1") \
             margince-test-blobstore )
}
for variable in MARGINCE_TEST_BLOBSTORE_ENDPOINT MARGINCE_TEST_BLOBSTORE_ACCESS_KEY MARGINCE_TEST_BLOBSTORE_SECRET_KEY; do
    script_value="$(blobstore_resolved "$variable")"
    check "$(blobstore_from_make "$variable")" "$script_value" "the script route resolves the make route's $variable"
    check present "${script_value:+present}" "the resolved $variable is not empty"
done
check "$(blobstore_from_make MARGINCE_TEST_BLOBSTORE_ENDPOINT 29123)" \
    "$(blobstore_resolved MARGINCE_TEST_BLOBSTORE_ENDPOINT 29123)" "MINIO_PORT reaches both routes"

source "$root/scripts/lib-testdb.sh"
batch_fixture="$(mktemp -d)"
trap 'rm -rf "$batch_fixture"' EXIT
printf '%s\n' one two three four five > "$batch_fixture/work"
run_one() {
    printf '%s|%s\n' "$PPID" "$1" > "$3/$2"
}
export -f run_one
run_integration_packages "$batch_fixture/work" 2 "$batch_fixture"
subjects="$(cat "$batch_fixture/"{1,2,3,4,5} | cut -d'|' -f2 | paste -sd, -)"
check one,two,three,four,five "$subjects" "every package runs once, under its own line number"
# A worker makes its clone through db_admin, so the migrate tool must reach it.
printf '#!/usr/bin/env bash\necho "migrate $1"\n' > "$batch_fixture/migrate"
chmod +x "$batch_fixture/migrate"
run_one() {
    MARGINCE_MIGRATE_BIN="$3/migrate" db_admin "$1" > "$3/$2" 2>&1
}
export -f run_one
run_integration_packages "$batch_fixture/work" 2 "$batch_fixture" || true
check "migrate one" "$(cat "$batch_fixture/1")" "a worker reaches the migrate tool through db_admin"
if run_integration_packages "$batch_fixture/work" 0 "$batch_fixture" 2>/dev/null; then
    check rejected accepted "zero jobs is rejected"
fi

# Staleness is judged over a whole lane only; a slice's census is short by design.
stale_repeated_gates() { echo judged; }
check judged "$(settle_repeated_gates /dev/null 0 "")" "a whole lane judges stale repeated-gate entries"
check "" "$(settle_repeated_gates /dev/null 3 "" | grep -x judged || true)" "a shard without a fan-in judges none"
mkdir "$batch_fixture/shard-out"
settle_repeated_gates "$batch_fixture/work" 3 "$batch_fixture/shard-out" > /dev/null
check present "$([[ -s "$batch_fixture/shard-out/repeated-gates.txt" ]] && echo present)" "a shard with a fan-in hands its seen senders on"

if [[ "$failures" -ne 0 ]]; then
    echo "FAIL: $failures check(s) failed" >&2
    exit 1
fi
echo "OK: both entry points resolve one Redis address and one MinIO address"
