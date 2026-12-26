#!/usr/bin/env bash
# Environment-read gate. OPS-CFG-2: config
# is read ONCE at the composition root into a typed, validated struct, and
# everything below it receives its slice by dependency injection rather than
# reaching for the environment itself. A read under backend/internal is
# therefore a package deciding its own configuration, which makes that
# configuration invisible to the process that is supposed to own it — and
# untestable without mutating the environment.
#
# Exempt, for reasons that are categorical rather than historical:
#   - cmd/**            the composition roots; reading the environment is their job
#   - *_test.go         a test may stage its own environment
#   - //go:build integration
#                       the real-infra lane's harnesses (apptest, testdb,
#                       redistest, the integration harness) read MARGINCE_TEST_*
#                       to find the cluster they were pointed at; they ARE the
#                       composition root of that lane
#   - platform/config   the seam itself: the ONE os.Getenv the product holds, so
#                       that every package below the root can take a Lookup
#                       instead of reaching for the environment. Exempting it is
#                       what makes the rule satisfiable at all
set -euo pipefail
cd "$(dirname "$0")/.."

# Files behind the integration tag are the test lane's own composition roots.
# Detected by the tag rather than by directory name, so a harness that moves
# does not silently lose its exemption — and a product file cannot gain one by
# being named like a test.
tagged_integration() {
    grep -q '^//go:build .*\binteg''ration\b' < <(head -20 "$1")
}

# Every way the standard library hands out the environment, not just the one
# spelling in the tree today: a gate that matches os.Getenv alone is satisfied
# by rewriting the call as os.LookupEnv, which reads the same value.
#
# The leading boundary keeps the match to the `os` package itself. Without it a
# receiver whose name merely ENDS in os — myos.Getenv(, _os.LookupEnv( — is read
# as a violation, and a gate that cries wolf gets ignored rather than fixed.
ENV_READ='(^|[^[:alnum:]_.])os\.(Getenv|LookupEnv|Environ)\('

fail=0
while IFS= read -r file; do
    case "$file" in
        backend/internal/platform/config/*) continue ;;
    esac
    tagged_integration "$file" && continue
    # -o counts CALLS, not matching lines: two reads can share one physical line.
    count=$(grep -oE "$ENV_READ" "$file" | grep -c '' || true)
    echo "FAIL: $file reads the environment ($count call(s)) below the composition root — OPS-CFG-2: take the value as a parameter and let cmd/ resolve it"
    fail=1
done < <(grep -rlE "$ENV_READ" backend/internal --include='*.go' | grep -v '_test\.go$' | sort)

if [[ "$fail" -ne 0 ]]; then
    echo "FAIL: env-reads — configuration belongs to the composition root"
    exit 1
fi
echo "OK: env-reads — no environment read below the composition root"
