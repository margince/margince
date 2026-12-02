#!/usr/bin/env bash
# SPDX-License-Identifier: BUSL-1.1
# SPDX-FileCopyrightText: 2026 Gradion
#
# aicert-run-cost.sh's own test. A journal is reused across runs, so the case
# plants a row from an older run beside this run's rows: a count that took it in
# would overstate the run, and look just as plausible as the right one.
#
# Usage: bash scripts/aicert-run-cost.test.sh

set -euo pipefail

SCRIPT="$(cd "$(dirname "$0")" && pwd)/aicert-run-cost.sh"
TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT

FAILURES=0
fail() { echo "FAIL: $*" >&2; FAILURES=$((FAILURES + 1)); }

now=$(date +%s)
iso() { jq -nr --argjson t "$1" '$t | strftime("%Y-%m-%dT%H:%M:%S.000000Z")'; }
mkdir -p "$TMP/aicert/resume"
{
	printf '{"at":"%s","outcome":{"served_model":"vendor/model-a","tokens_in":1000000,"tokens_out":200000}}\n' "$(iso $((now - 100)))"
	printf '{"at":"%s","outcome":{"served_model":"vendor/model-a","tokens_in":500000,"tokens_out":100000}}\n' "$(iso $((now - 50)))"
	printf '{"at":"%s","outcome":{"served_model":"vendor/model-a","tokens_in":9000000,"tokens_out":9000000}}\n' "$(iso $((now - 86400)))"
} >"$TMP/aicert/resume/aicert-resume.jsonl"
trace="$TMP/aicert/$(jq -nr --argjson t $((now - 150)) '$t | strftime("aicert-trace-%Y%m%dT%H%M%SZ")').jsonl"
{
	echo '{"role":"candidate","served_model":"vendor/model-a","served_provider":"Alpha"}'
	echo '{"role":"candidate","served_model":"vendor/model-a","served_provider":"Alpha"}'
	echo '{"role":"candidate","served_model":"vendor/model-a","served_provider":"Beta"}'
	echo '{"role":"judge","served_model":"claude","served_provider":""}'
} >"$trace"
{
	echo '2026/01/01 00:00:00 INFO ai.call task=summarize provider=openai_compatible tokens_in=1'
	echo '2026/01/01 00:00:01 INFO ai.call task=cert_judge provider=claude_cli tokens_in=1'
	echo '--- PASS: TestE2ECertify (120.40s)'
} >"$TMP/run.log"

out=$(PRICE_vendor_model_a="2,10" bash "$SCRIPT" "$TMP/run.log" "$TMP/aicert/resume")

grep -q '^Time: 2 minutes (120s)$' <<<"$out" || fail "time: $out"
grep -q '^Model calls: 1 (judge calls: 1)$' <<<"$out" || fail "calls: $out"
# 1.5M in at $2 and 0.3M out at $10: the older run's row is left out.
grep -qF "vendor/model-a: served by Alpha, 2 runs, tokens in / out 1500000 / 300000, cost \$6.00" <<<"$out" ||
	fail "model line: $out"

# A vendor that lists a cheaper tier first is priced at its standard tier, the one tagged with its own name.
mkdir -p "$TMP/bin"
cat >"$TMP/bin/curl" <<'STUB'
#!/usr/bin/env bash
echo '{"data":{"endpoints":[
 {"provider_name":"Alpha","tag":"alpha/flex","pricing":{"prompt":"0.0000005","completion":"0.0000025"}},
 {"provider_name":"Alpha","tag":"alpha","pricing":{"prompt":"0.000001","completion":"0.000005"}}]}}'
STUB
chmod +x "$TMP/bin/curl"
out=$(PATH="$TMP/bin:$PATH" bash "$SCRIPT" "$TMP/run.log" "$TMP/aicert/resume")
grep -qF "tokens in / out 1500000 / 300000, cost \$3.00 (at \$1 / \$5 per million)" <<<"$out" ||
	fail "tier price: $out"

# A vendor whose name has spaces tags its standard tier with the name as a slug.
cat >"$TMP/bin/curl" <<'STUB'
#!/usr/bin/env bash
echo '{"data":{"endpoints":[
 {"provider_name":"Google AI Studio","tag":"google-ai-studio/flex","pricing":{"prompt":"0.0000005","completion":"0.0000025"}},
 {"provider_name":"Google AI Studio","tag":"google-ai-studio","pricing":{"prompt":"0.000001","completion":"0.000005"}}]}}'
STUB
echo '{"role":"candidate","served_model":"vendor/model-a","served_provider":"Google AI Studio"}' >"$TMP/google-trace.jsonl"
out=$(PATH="$TMP/bin:$PATH" bash "$SCRIPT" "$TMP/run.log" "$TMP/aicert/resume" "$TMP/google-trace.jsonl")
grep -qF "served by Google AI Studio, 2 runs, tokens in / out 1500000 / 300000, cost \$3.00 (at \$1 / \$5 per million)" <<<"$out" ||
	fail "slug tier price: $out"

# Several tiers and none tagged with the vendor name: the price stays unknown rather than the first listed.
cat >"$TMP/bin/curl" <<'STUB'
#!/usr/bin/env bash
echo '{"data":{"endpoints":[
 {"provider_name":"Alpha","tag":"alpha/flex","pricing":{"prompt":"0.0000005","completion":"0.0000025"}},
 {"provider_name":"Alpha","tag":"alpha/fast","pricing":{"prompt":"0.000002","completion":"0.00001"}}]}}'
STUB
out=$(PATH="$TMP/bin:$PATH" bash "$SCRIPT" "$TMP/run.log" "$TMP/aicert/resume")
grep -qF 'cost unknown: set PRICE_vendor_model_a=' <<<"$out" || fail "ambiguous tiers: $out"

if bash "$SCRIPT" "$TMP/missing.log" "$TMP/aicert/resume" 2>/dev/null; then
	fail "a missing run log must fail"
fi

[[ $FAILURES -eq 0 ]] || exit 1
echo "aicert-run-cost: all cases pass"
