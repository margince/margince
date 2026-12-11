#!/usr/bin/env bash
#
# e2e-llm.sh — drive every use case in e2e/llm/scenarios with a REAL assistant
# and check what it said.
#
# The scenario directory is the list; nothing here counts them. It stood at six
# when this was written and is several times that now, and a number in this
# sentence would only ever be the number on the day somebody last read it.
#
# This is the half the Go suite cannot answer. Those tests pin what is
# deterministic — the payloads, the refusals, the legibility fields. This asks
# the only remaining question: can a model actually drive this surface and say
# something true.
#
# It is not deterministic and does not pretend to be. Each scenario runs N times
# and passes at a RATE, because one bad run out of three is the weather and two
# is a defect.
#
# COSTS MONEY. Gated behind MARGINCE_E2E_LLM=1 so no casual `make test` ever
# spends a token.
#
# It never touches :8080. A dedicated DEV_SLUG stack is booted, seeded, driven
# and torn down.

set -euo pipefail

ROOT="$(git rev-parse --show-toplevel)"
SLUG="${E2E_LLM_SLUG:-e2ellm}"
SCENARIO_DIR="${E2E_LLM_SCENARIOS:-$ROOT/e2e/llm/scenarios}"
RECORD_DIR="${E2E_LLM_RECORDS:-$ROOT/e2e/llm/records}"
# SCENARIO names one scenario or several, separated by spaces: one boot and
# one seed serve them all, where a loop of single names pays both each time.
ONLY=" ${SCENARIO:-} "

# THE CANDIDATE AND ITS ROUTE ARE CHOSEN, and the model each names is pinned.
#
# e2e/llm/candidates.json names each candidate's model per route — the model its
# consumer app defaults to — because a pass rate that moves when a CLI changes
# its default cannot be read as the product moving.
#
#   E2E_LLM_CANDIDATE  claude | gpt | gemini | mistral           (default claude)
#   E2E_LLM_VIA        api | openrouter — e2e/llm/drive.py, the neutral bridge:
#                      every vendor offered the same tools under the server's own
#                      instructions. The comparable route, filed under the model.
#                      cli — `claude -p`, `codex exec` or `agy -p`, each with its own system
#                      prompt and tools, filed apart under <model>@<cli>.
#                      sdk — the same claude binary under the Agent SDK, which
#                      answers the server's questions in the chat from the
#                      scenario's `elicitation:` entries; filed under <model>@claude-sdk.
#                                                                (default api)
#   E2E_LLM_MODEL      a different model, or
#   E2E_LLM_EFFORT     a different effort ('reasoning low|medium|high'), measured
#                      deliberately; either needs
#   E2E_LLM_FOLDER     the folder its verdicts belong in.
#   E2E_LLM_VERDICTS   write the verdicts to this directory INSTEAD of the
#                      committed records tree — a run that sets it publishes
#                      nothing.
CANDIDATE="${E2E_LLM_CANDIDATE:-claude}"
VIA="${E2E_LLM_VIA:-api}"
# THE DOOR the assistant works through. mcp (the default) offers the product's own
# MCP tools. rest offers the installed skill and one HTTP tool over /v1 with the
# same passport, which is the other way an assistant is given the product. It runs
# the same scenarios, and each REST call is graded as the verb its operation runs.
DOOR="${E2E_LLM_DOOR:-mcp}"
case "$DOOR" in
  mcp) ;;
  rest)
    [[ "$VIA" = cli ]] || { echo "E2E_LLM_DOOR=rest needs E2E_LLM_VIA=cli: a CLI is what holds the skill" >&2; exit 1; }
    export E2E_LLM_DOOR=rest
    ;;
  *) echo "E2E_LLM_DOOR=$DOOR is not mcp or rest" >&2; exit 1 ;;
esac
export E2E_LLM_JUDGE_VIA="${E2E_LLM_JUDGE_VIA:-cli}"
KEEP="${E2E_LLM_KEEP:-0}"

# THE SEMANTIC HALF OF THE JUDGING IS A MODEL, and this lane spends it live.
#
# A scenario's `judge:` entries are criteria in plain words — "did the answer
# notice that the note and the record disagree" — because the regexes that used
# to carry them scored 15% and 20% of CORRECT answers as failures on two paid
# sweeps, which at pass_at 2 of 3 is two cases a sweep failing for a reason that
# is not the product's. e2e/llm/judge.py has no default backend on purpose: a
# criterion nobody judged must never read as one that passed, so the value is
# set here rather than defaulted there.
export E2E_LLM_JUDGE="${E2E_LLM_JUDGE:-live}"

if [[ "${MARGINCE_E2E_LLM:-0}" != "1" ]]; then
  cat >&2 <<'MSG'
e2e-llm is opt-in: it drives a real model and bills real tokens.

    MARGINCE_E2E_LLM=1 make e2e-llm

Add SCENARIO=<name> to run one, E2E_LLM_KEEP=1 to leave the stack up.
MSG
  exit 2
fi

command -v python3 >/dev/null || { echo "python3 is required to read the scenarios" >&2; exit 1; }

# The whole corpus is linted before the stack boots: an unknown key, a pattern
# that does not compile, a writes:, passport: or setup: value the lane cannot
# act on. A typo in the last scenario would otherwise stop the lane after every
# earlier case was paid for, or switch a check off without a word.
python3 "$ROOT/e2e/llm/scenariolint.py" "$SCENARIO_DIR"/*.yaml || exit 1

# A name SCENARIO lists that no scenario carries would run nothing for it and
# report the sweep as complete, so every listed name is matched before a boot.
if [[ -n "${ONLY// /}" ]]; then
  known=" $(for f in "$SCENARIO_DIR"/*.yaml; do python3 "$ROOT/e2e/llm/check.py" --field name "$f"; done | tr '\n' ' ') "
  for wanted in $ONLY; do
    [[ "$known" == *" $wanted "* ]] || { echo "SCENARIO names $wanted, which no scenario under $SCENARIO_DIR is" >&2; exit 1; }
  done
fi

# MODEL FOLDER WIRE KEY_ENV EFFORT DRIVER, or the reason this candidate has no
# such route — refused here, before anything boots.
ROUTE="$(python3 "$ROOT/e2e/llm/check.py" --candidate "$CANDIDATE" "$VIA" "${E2E_LLM_MODEL:-}" \
  "${E2E_LLM_FOLDER:-}" "${E2E_LLM_EFFORT:-}")"
eval "$ROUTE"
# The VERDICTS are committed and the transcripts are not, so they do not share a
# directory. A verdict is filed the way the certification lane files one: under
# the records tree, in a folder named for the model that produced it, because a
# pass rate belongs to the model it was measured on and nothing else about a
# result survives being read as another model's.
VERDICT_TREE=mcp_e2e
[[ "$DOOR" = rest ]] && VERDICT_TREE=mcp_e2e_rest
VERDICT_DIR="${E2E_LLM_VERDICTS:-$ROOT/backend/internal/compose/aicert/records/$VERDICT_TREE/$FOLDER}"
# A word-overlap search measures a harder tool than a run by hand, so its
# verdicts never land in the published records, where they would replace ones
# made by meaning. The page refuses a folder that mixes the two as well.
if [[ "${E2E_LLM_ALLOW_LEXICAL:-0}" = "1" && -z "${E2E_LLM_VERDICTS:-}" ]]; then
  echo "E2E_LLM_ALLOW_LEXICAL=1 needs E2E_LLM_VERDICTS: a lexical verdict is never filed in the records tree" >&2
  exit 1
fi
SYSTEM_PROMPT=mcp-instructions
[[ "$VIA" = cli || "$VIA" = sdk ]] && SYSTEM_PROMPT=cli-default
# A judge of the candidate's own family grades its own kind, which the page shows.
SELF_JUDGED="$(cd "$ROOT/e2e/llm" && python3 -c 'import sys, judge
print(str(judge.family(judge.pinned_model()) == sys.argv[1]).lower())' "$CANDIDATE")"

if [[ "$WIRE" = claude-cli || "$WIRE" = claude-sdk || "$E2E_LLM_JUDGE_VIA" = cli ]]; then
  command -v claude >/dev/null || { echo "the claude CLI is not on PATH" >&2; exit 1; }
fi
# The runner is no workspace member and has no lockfile, which would put the
# Agent SDK in the source SBOM. So before every SDK lane: an install whose
# versions are not package.json's pins is made again, the registry signatures
# are checked each time (a tree that fails them is removed, so the next lane
# installs anew), and the runner's own self-check runs against what is installed.
if [[ "$WIRE" = claude-sdk ]]; then
  command -v node >/dev/null || { echo "node is not on PATH; the SDK route runs e2e/llm/sdk-runner" >&2; exit 1; }
  runner_dir="$ROOT/e2e/llm/sdk-runner"
  if ! (cd "$runner_dir" && node -e 'const pkg = require("./package.json");
const pins = { ...pkg.dependencies, ...pkg.devDependencies };
for (const [name, pin] of Object.entries(pins)) {
  let have = "";
  try { have = require(`./node_modules/${name}/package.json`).version; } catch {}
  if (have !== pin) process.exit(1);
}'); then
    rm -rf "$runner_dir/node_modules"
    (cd "$runner_dir" && npm install --no-package-lock --ignore-scripts --no-audit --no-fund >/dev/null) ||
      { echo "the SDK runner did not install" >&2; exit 1; }
  fi
  if ! (cd "$runner_dir" && npm audit signatures >/dev/null); then
    rm -rf "$runner_dir/node_modules"
    echo "a registry signature of the SDK runner's packages did not verify; the install was removed" >&2
    exit 1
  fi
  (cd "$runner_dir" && npm run -s selfcheck >/dev/null) ||
    { echo "the SDK runner's self-check failed: cd $runner_dir && npm run selfcheck" >&2; exit 1; }
fi
if [[ "$WIRE" = codex-cli ]]; then
  command -v codex >/dev/null || { echo "the codex CLI is not on PATH" >&2; exit 1; }
fi
if [[ "$WIRE" = agy-cli ]]; then
  command -v agy >/dev/null || { echo "the agy (Antigravity) CLI is not on PATH" >&2; exit 1; }
fi

# E2E_LLM_STACK_PRESET binds the lane's own stack to a committed preset before
# the world is snapshotted — a dev stack otherwise serves margince.dev.yaml's
# Gemini binding, which this worktree's .env.local may hold no key for. The
# preset's key must be in .env.local: the stack reads its environment there.
STACK_PRESET="${E2E_LLM_STACK_PRESET:-}"
if [[ -n "$STACK_PRESET" && ! -f "$ROOT/$STACK_PRESET" && ! -f "$STACK_PRESET" ]]; then
  echo "E2E_LLM_STACK_PRESET=$STACK_PRESET is not a file" >&2
  exit 1
fi
[[ -n "$STACK_PRESET" && -f "$ROOT/$STACK_PRESET" ]] && STACK_PRESET="$ROOT/$STACK_PRESET"

# The credential, resolved in the CLI's own order and named out loud. Both paid
# lanes ask this same question, so the answer lives in one file rather than
# twice — scripts/lib-llm-credential.sh, whose comment carries why the order and
# the naming are load-bearing.
# shellcheck source=scripts/lib-llm-credential.sh
. "$ROOT/scripts/lib-llm-credential.sh"
CREDENTIAL="$(llm_route_credential "$CANDIDATE" "$VIA")"

WORK="$(mktemp -d)"
FAKECHAT_PID=""
cleanup() {
  if [[ "$KEEP" = "1" ]]; then
    echo "stack left up (DEV_SLUG=$SLUG); stop it with: make dev-stop DEV_SLUG=$SLUG"
    if [[ -n "$FAKECHAT_PID" ]]; then echo "fake chat left up at ${E2E_LLM_FAKECHAT_URL:-?}; stop it with: kill $FAKECHAT_PID"; fi
  else
    (cd "$ROOT" && make dev-stop DEV_SLUG="$SLUG" >/dev/null 2>&1) || true
    if [[ -n "$FAKECHAT_PID" ]]; then kill "$FAKECHAT_PID" 2>/dev/null || true; fi
  fi
  rm -rf "$WORK"
}
trap cleanup EXIT

# THE STAMP SAYS WHAT EACH VERDICT MEASURED: the scenario, the copy of the tools
# it names, the instructions, the judge and the grading harness, read from
# committed files by the generator `make e2e-llm-report` uses. A sweep works it
# out once and hands it over in E2E_LLM_STAMP_DIR; a lone run works it out here.
# shellcheck source=scripts/lib-e2e-llm-stamp.sh
. "$ROOT/scripts/lib-e2e-llm-stamp.sh"
STAMP_DIR="${E2E_LLM_STAMP_DIR:-$WORK/stamp}"
if [[ ! -s "$STAMP_DIR/stamps.json" || ! -s "$STAMP_DIR/commit" ]]; then
  echo "==> stamping what this run measures"
  e2e_llm_stamp "$ROOT" "$DOOR" "$STAMP_DIR" || exit 1
fi
COMMIT="$(cat "$STAMP_DIR/commit")"

# --- the stack ---------------------------------------------------------------
#
# One boot here, one seed, one passport — and then a restored DATABASE before
# every run that follows a run, the WORLD_DIRTY loop below, whose own comment
# says why the cheaper rules that preceded it were wrong.
#
# The stack comes up ONCE and stays up. This section used to promise that and
# not keep it: the loop called `dev-fresh`, which rebuilds the composition,
# relinks the api binary and boots three processes — none of which can have
# changed while a sweep is running. Only the database ever needed to go back.
#
# So every scenario is measured against the same world: the one this seeding
# produces and nothing a previous run added to it. That is what makes a case
# free to assert the absence of something — which the ordering could not
# otherwise support, since scenarios are driven in the order the glob below
# yields, filename order and not case number, with case10 second and case9 last.
# THE SERVER'S OWN RECORD of each /mcp call (mcp.call_log). run_once cuts each
# run's lines beside its transcript, and the checker grades the calls from them
# (e2e/llm/calllog.py). A file outlives the restore before every run.
CALL_LOG="$WORK/mcp-calls.jsonl"
export MARGINCE_MCP_CALL_LOG="$CALL_LOG"

# THE CHAT THE CHANNEL CASES LINK TO. A fake Dispact in native mode
# (backend/tools/fakechat), serving e2e/llm/fakechat.json on a free loopback
# port: the bot API and the admin's own account. A dev stack may call a
# loopback chat. No case sees it until its setup step connects it, so a case
# that never asks for a channel reads the world it always read.
echo "==> starting the fake chat"
(cd "$ROOT/backend/tools" && go build -o "$WORK/fakechat" ./fakechat) || exit 1
"$WORK/fakechat" -fixture "$ROOT/e2e/llm/fakechat.json" -ready "$WORK/fakechat.url" 2>"$WORK/fakechat.log" &
FAKECHAT_PID=$!
for _ in $(seq 1 50); do
  [[ -s "$WORK/fakechat.url" ]] && break
  sleep 0.1
done
[[ -s "$WORK/fakechat.url" ]] || { echo "the fake chat did not start:" >&2; cat "$WORK/fakechat.log" >&2; exit 1; }
E2E_LLM_FAKECHAT_URL="$(cat "$WORK/fakechat.url")"
export E2E_LLM_FAKECHAT_URL
echo "==> fake chat at $E2E_LLM_FAKECHAT_URL"

echo "==> booting the $SLUG stack (never :8080)"
# A previous run that was interrupted leaves its api holding :18081, and
# dev-fresh refuses rather than attaching to the wrong stack. Stopping this
# slug first is safe whether or not anything is up, and it never touches :8080.
(cd "$ROOT" && make dev-stop DEV_SLUG="$SLUG" >/dev/null 2>&1) || true
(cd "$ROOT" && make dev-fresh DEV_SLUG="$SLUG" >/dev/null)

# shellcheck source=scripts/lib-devstate.sh
. "$ROOT/scripts/lib-devstate.sh"
APP_BASE="$(DEV_SLUG="$SLUG" dev_app_base_url)"
echo "==> app at $APP_BASE"
echo "==> candidate $DRIVER $MODEL, filed under $FOLDER"
echo "==> credential $CREDENTIAL"
echo "==> judge $E2E_LLM_JUDGE via $E2E_LLM_JUDGE_VIA"

# The seed's stdout is its TRAIL — one line per fixture, saying which it wrote
# and which it found already there. Discarding it outright cost a diagnosis: a
# seed that stopped on a 422 left only its one-line stderr in the log, with no
# way to tell which of ninety-odd fixtures it had reached. It is kept out of a
# green run's log, which is the only thing the redirect was ever buying, and
# replayed when the seed stops — the run is over either way, and only one of the
# two says where.
seed_everything() {
  local trail="$RECORD_DIR/seed.log"
  mkdir -p "$(dirname "$trail")"
  if ! (cd "$ROOT" && DEV_SLUG="$SLUG" API_BASE="$APP_BASE" bash e2e/llm/seed-llm-fixtures.sh >"$trail"); then
    echo "==> the seed stopped; its trail to that point:" >&2
    cat "$trail" >&2
    return 1
  fi
}
seed_everything

# --- the credential the assistant presents -----------------------------------
#
# A passport connected the way an AI client connects one, through OAuth
# (e2e/llm/oauthconnect.py). The lane plays the browser's half of the consent
# with a seat's session, so no tunnel or browser is needed. A passport minted
# over REST has no connection, and a call that waits for its own user would then
# stage instead of asking the user in the conversation, as a chat client is asked.
COOKIES="$WORK/cookies"
MCP_CONFIG="$WORK/mcp.json"

# MCP_SERVER is the name this lane registers its throwaway server under, and the
# name is load-bearing.
#
# The CLI keeps a per-project list of MCP servers an operator has turned off, and
# it is keyed on the server's NAME. A plain product name is what a developer
# calls their own hand-wired server, so a lane using one inherits whatever
# enable/disable state that developer left behind: the server comes up disabled,
# the assistant is handed zero tools, and the checker reports every scenario as
# "the answer was not drawn from Margince" — the product blamed for one line of
# somebody's local configuration.
#
# Neither obvious escape works. --strict-mcp-config ignores other
# CONFIGURATIONS, not the disable list; and the server cannot be re-enabled from
# the interactive MCP dialog, because it is injected at runtime and so is never
# a CONFIGURED server — only its disable entry persists. So the lane takes a
# name nobody would hand-wire, and the guard in run_once catches the next cause.
MCP_SERVER=margince_e2e_llm

# connect_passports signs in and writes the MCP config.
#
# It runs ONCE, and what makes that safe is that the snapshot below is taken
# after it: the passport and connection rows are inside the template, so every
# restore hands the assistant back the same working credential.
#
# It could not be once while the reset was a `dev-fresh`, and the failure was
# expensive to read. That rebuild dropped the database and the passport row with
# it, so a token minted only at startup was gone by the second run: the CLI
# reported {"name":"margince","status":"failed"}, the assistant was offered no
# tools at all, and the checker scored that as "the answer was not drawn from
# Margince" — six scenarios blamed on the product for one dead credential. The
# guard in run_once now catches that shape whatever causes it.
#
# It also runs AFTER seeding, because the seed lifts the admin's first-login
# hold, and an account that is still held cannot consent to a connection.
# write_mcp_config points the claude CLI at the stack where it is NOW. Every
# restart below re-asks for the stack's address and calls this again: a stop
# releases the port claim, and the stack may come back on another one.
write_mcp_config() {
  if [[ "$DOOR" = rest ]]; then
    python3 -c 'import json,sys
cfg = {"mcpServers": {sys.argv[6]: {"command": "python3", "args": [sys.argv[1]], "env": {
       "MARGINCE_REST_SKILL_DIR": sys.argv[2], "MARGINCE_REST_BASE": sys.argv[3] + "/v1",
       "MARGINCE_REST_TOKEN": sys.argv[4]}}}}
open(sys.argv[5], "w").write(json.dumps(cfg))' \
      "$ROOT/e2e/llm/restshim.py" "$SKILL_DIR" "$APP_BASE" "$PASSPORT" "$MCP_CONFIG" "$MCP_SERVER"
    return
  fi
  python3 -c 'import json,sys
cfg = {"mcpServers": {sys.argv[4]: {"type": "http", "url": sys.argv[1] + "/mcp",
       "headers": {"Authorization": "Bearer " + sys.argv[2]}}}}
open(sys.argv[3], "w").write(json.dumps(cfg))' \
    "$APP_BASE" "$PASSPORT" "$MCP_CONFIG" "$MCP_SERVER"
}

# fetch_skill downloads the skill an assistant on the REST door reads, the way a
# user installing it does. The download is a human act, so it is made with the
# admin's session and not with the passport.
SKILL_DIR="$WORK/skill/margince"
fetch_skill() {
  mkdir -p "$WORK/skill"
  curl -sS -b "$COOKIES" -o "$WORK/skill.zip" "$APP_BASE/v1/agent-bundle"
  python3 -c 'import sys, zipfile
zipfile.ZipFile(sys.argv[1]).extractall(sys.argv[2])' "$WORK/skill.zip" "$WORK/skill" ||
    { echo "HARNESS: the skill download is not a ZIP" >&2; exit 2; }
  [[ -f "$SKILL_DIR/INDEX.md" ]] || { echo "HARNESS: the skill has no INDEX.md" >&2; exit 2; }
}

# use_passport points the assistant at the narrow credential (read, write), the
# wide one (adds draft and send), the research one (adds enrich), the rep one
# (read, write, for a seat with the rep role) or the readonly one (read only). A
# scenario asks for another with `passport:`; every other case is measured
# exactly as before, because a send tool offered to a case that never asked for
# one is a different experiment.
#
# READER_PASSPORT reads the end state. It is the admin's own unless the case's
# passport already is: a rep's or a read-only credential sees less than the
# world the case holds, and a read it cannot make is not the model's failure.
use_passport() {
  READER_PASSPORT="$PASSPORT_NARROW"
  case "$1" in
    wide) PASSPORT="$PASSPORT_WIDE"; READER_PASSPORT="$PASSPORT_WIDE" ;;
    research) PASSPORT="$PASSPORT_RESEARCH"; READER_PASSPORT="$PASSPORT_RESEARCH" ;;
    rep) PASSPORT="$PASSPORT_REP" ;;
    readonly) PASSPORT="$PASSPORT_READONLY" ;;
    "") PASSPORT="$PASSPORT_NARROW" ;;
    *) echo "HARNESS: no passport is named '$1'; check.py PASSPORTS lists the names" >&2; exit 2 ;;
  esac
  write_mcp_config
}

# restart_stack stops and starts this slug's stack and re-reads its address.
restart_stack() {
  (cd "$ROOT" && make dev-stop DEV_SLUG="$SLUG" >/dev/null 2>&1) || true
  "$@"
  (cd "$ROOT" && make dev DEV_SLUG="$SLUG" >/dev/null)
  APP_BASE="$(DEV_SLUG="$SLUG" dev_app_base_url)"
  write_mcp_config
}

# connect_with SESSION_JAR CLIENT_NAME SCOPE... prints the token of a passport
# connected for the seat signed in to that jar; when the handshake fails it names
# the step on stderr and exits 1.
connect_with() {
  python3 "$ROOT/e2e/llm/oauthconnect.py" "$APP_BASE" "$@"
}

# THE REP IS LENA FISCHER, a seeded seat with the rep role whose row scope is
# her own records. Every seeded deal is Sofia Meier's, so a write on one is a
# write on a colleague's record, which the rep role refuses.
REP_EMAIL=lena.fischer@demo.test

# EVERY PASSPORT IS CONNECTED. A user reaches Margince from a chat client, and
# every chat client connects through OAuth; a minted passport is a script's. So
# the narrow, wide, research, read-only and rep passports are all measured as a
# user in a conversation, and a call that waits for its own user asks that user
# in the chat on each of them. casesetup.py still mints one where a case needs a
# call an earlier credential staged.
sign_in_admin() {
  curl -sS -c "$COOKIES" -X POST -H 'Content-Type: application/json' \
    -d '{"email":"admin@demo.test","password":"demo-password-123"}' \
    "$APP_BASE/v1/auth/login" >/dev/null
}

connect_passports() {
  sign_in_admin

  PASSPORT_NARROW="$(connect_with "$COOKIES" e2e-llm read write)" || exit 1
  PASSPORT="$PASSPORT_NARROW"
  PASSPORT_WIDE="$(connect_with "$COOKIES" e2e-llm-send read write draft send)" || exit 1
  PASSPORT_RESEARCH="$(connect_with "$COOKIES" e2e-llm-research read write enrich)" || exit 1
  PASSPORT_READONLY="$(connect_with "$COOKIES" e2e-llm-readonly read)" || exit 1
  # The seed sets every colleague's password to this one.
  curl -sS -c "$WORK/rep.cookies" -X POST -H 'Content-Type: application/json' \
    -d "{\"email\":\"$REP_EMAIL\",\"password\":\"colleague-password-123\"}" \
    "$APP_BASE/v1/auth/login" >/dev/null
  PASSPORT_REP="$(connect_with "$WORK/rep.cookies" e2e-llm-rep read write)" || exit 1

  [[ "$DOOR" = rest ]] && fetch_skill
  write_mcp_config

  # A config the CLI cannot connect with produces an assistant with no tools,
  # which reads downstream as a model that chose not to call anything. Fail
  # here instead, where the cause is still visible.
  local probe token
  for token in "$PASSPORT_NARROW" "$PASSPORT_WIDE" "$PASSPORT_RESEARCH" "$PASSPORT_READONLY" "$PASSPORT_REP"; do
    probe="$(curl -sS -o /dev/null -w '%{http_code}' -X POST "$APP_BASE/mcp" \
      -H "Authorization: Bearer $token" -H 'Content-Type: application/json' \
      -H 'Accept: application/json, text/event-stream' \
      -d '{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"e2e-llm","version":"1"}}}')"
    [[ "$probe" = "200" ]] || {
      echo "a freshly connected passport cannot reach $APP_BASE/mcp (HTTP $probe)" >&2
      exit 1
    }
  done
}
connect_passports

# --- the search the answers depend on ----------------------------------------
#
# search_context falls back to word overlap when no embedding model serves the
# stack, and a sweep against that measures every candidate on a degraded tool:
# a strong model recovers by browsing, a weaker one is scored for not doing so.
# So the stack is bound (when a preset is named), restarted so every role
# serves the binding, and asked before the world is snapshotted.
# The seed is embedded under the binding the stack booted with, and a binding
# change is never re-embedded without a human's confirm. Unconfirmed, search
# ranks the seeded world on another model's vectors, which is noise that differs
# from stack to stack. The lane confirms the reindex and waits for it to finish.
reindex_to_binding() {
  local status
  status="$(curl -sS -b "$COOKIES" -X POST -H 'Content-Type: application/json' --data '{}' \
    -o "$WORK/reindex.out" -w '%{http_code}' "$APP_BASE/v1/embeddings/reindex")"
  if [[ "$status" != "202" && "$status" != "409" ]]; then
    echo "the stack refused the reindex (HTTP $status):" >&2
    head -c 600 "$WORK/reindex.out" >&2
    exit 1
  fi
  for _ in $(seq 1 90); do
    curl -sS -b "$COOKIES" -o "$WORK/reindex.status" "$APP_BASE/v1/embeddings/reindex/status"
    # Idle under the bound identity is done. An entity whose embed exhausted its
    # attempts stays pending forever, so it is named, not waited on.
    if pending="$(python3 -c 'import json, sys; s = json.load(open(sys.argv[1]))
done = s.get("status") == "idle" and s.get("configured_identity") == s.get("populated_identity")
print(s.get("entities_pending")); sys.exit(not done)' "$WORK/reindex.status" 2>/dev/null)"; then
      echo "==> search index rebuilt for the binding ($pending entities left unembedded)"
      return 0
    fi
    sleep 10
  done
  echo "HARNESS: the search reindex had not finished after 15 minutes: $(head -c 400 "$WORK/reindex.status")" >&2
  exit 2
}

if [[ -n "$STACK_PRESET" ]]; then
  echo "==> binding the stack to $(basename "$STACK_PRESET")"
  body="$WORK/routing.json"
  (cd "$ROOT/backend" && go run ./internal/compose/aicert/presetbodycmd "$STACK_PRESET") > "$body"
  status="$(curl -sS -b "$COOKIES" -X PUT -H 'Content-Type: application/json' --data @"$body" \
    -o "$WORK/routing.out" -w '%{http_code}' "$APP_BASE/v1/ai/routing")"
  if [[ "$status" != "200" ]]; then
    echo "the stack refused $(basename "$STACK_PRESET") (HTTP $status):" >&2
    head -c 600 "$WORK/routing.out" >&2
    exit 1
  fi
  restart_stack
  reindex_to_binding
fi
SEARCH=semantic
ready=0
why="$(MARGINCE_E2E_TOKEN="$PASSPORT" python3 "$ROOT/e2e/llm/stackready.py" \
  --mcp-url "$APP_BASE/mcp" --token-env MARGINCE_E2E_TOKEN)" || ready=$?
# Only 1 is a confirmed lexical search; anything else not 0 means search was
# never measured, so no allowance for a lexical one applies to it.
if [[ "$ready" -ne 0 && "$ready" -ne 1 ]]; then
  echo "HARNESS: $why" >&2
  exit 2
fi
if [[ "$ready" -eq 1 ]]; then
  if [[ "${E2E_LLM_ALLOW_LEXICAL:-0}" != "1" ]]; then
    echo "HARNESS: $why." >&2
    echo "  Every candidate would be measured on a degraded search. Put GEMINI_API_KEY in" >&2
    echo "  .env.local, or OPENAI_COMPATIBLE_API_KEY with E2E_LLM_STACK_PRESET=config/presets/" >&2
    echo "  openrouter_mistral_eu.yaml; E2E_LLM_ALLOW_LEXICAL=1 with E2E_LLM_VERDICTS runs anyway, unpublished." >&2
    exit 2
  fi
  echo "==> search is lexical only, by E2E_LLM_ALLOW_LEXICAL: $why"
  SEARCH=lexical
fi
echo "==> search $SEARCH"

# --- the snapshot every later run is restored from --------------------------
#
# THE EXPENSIVE PART OF ISOLATION WAS NEVER THE ISOLATION. Every run needs the
# world the seed built and nothing a previous run wrote, and this lane used to
# buy that with a full `dev-fresh` plus a reseed plus a re-mint before each one:
# measured at 33s + 10s on a warm machine, 62 times over a full sweep, to
# produce a world identical to the one it had just thrown away.
#
# A snapshot makes the same guarantee a file copy. `dev-snapshot` copies this
# stack's database to a template and `dev-restore` clones it back — about a
# second — which is the shape the integration lanes have used all along
# (scripts/lib-testdb.sh). What is different here is that the snapshot is taken
# AFTER the seed and after the passports are connected, so a restore returns the
# records and the credential together and neither has to be rebuilt.
#
# The stack comes down for the copy and straight back up, because Postgres will
# not copy a database a session is connected to. That is the one time it stops.
echo "==> snapshotting the seeded world"
snapshot_world() {
  (cd "$ROOT" && make dev-snapshot DEV_SLUG="$SLUG" >/dev/null)
}
restart_stack snapshot_world

# --- run one scenario once ---------------------------------------------------
#
# The flags, and why each is load-bearing:
#
#   --output-format stream-json  a transcript of tool calls. Plain `json` is a
#                                single result and says nothing about what was
#                                called.
#   --verbose                    required by stream-json on this CLI version.
#   --strict-mcp-config          ignore the operator's own MCP servers. Without
#                                it the assistant may reach tools this lane
#                                never meant to offer.
#   --tools ""                   disable the built-ins. --allowedTools alone
#                                does NOT make the surface exclusive.
#   --permission-mode dontAsk    with the surface genuinely restricted, a global
#                                bypass buys nothing.
#   --max-turns                  hidden from --help on this version but present.
#
# e2e/llm/clean.py starts the CLI from an empty directory, with no settings,
# memory or skills; check.py --clean stops a run whose init line says otherwise.
# mcp_attached reads the transcript's init line and fails unless the lane's
# server is connected there. Both claude routes write that line.
mcp_attached() {
  # THE SERVER HAS TO BE CONNECTED, and the passport probe above does not
  # establish it. That probe talks to the stack directly; this asks the CLI what
  # it actually attached, which is a different question with its own answers.
  #
  # MCP_SERVER's comment above covers the `disabled` cause and how the name now
  # prevents it. This guard is not about that cause: the next reason a server
  # fails to attach will be a different one, and what makes any of them
  # expensive is not the cause but that the lane reports it as the product
  # failing.
  local out="$1" status
  status="$(python3 -c '
import json, sys
want = sys.argv[2]
for line in open(sys.argv[1]):
    try: event = json.loads(line)
    except ValueError: continue
    if event.get("type") == "system" and event.get("mcp_servers") is not None:
        for server in event["mcp_servers"]:
            if server.get("name") == want:
                print(server.get("status", "absent"))
                break
        else:
            print("absent")
        break
else:
    print("no-system-line")
' "$out" "$MCP_SERVER")"
  if [[ "$status" != "connected" ]]; then
    echo "  the $MCP_SERVER MCP server is '$status', not connected — the assistant was offered" >&2
    echo "  no Margince tools at all, so every scenario would fail for a reason that is not the" >&2
    echo "  product's. A 'disabled' here means this CLI has a server of that name turned off for" >&2
    echo "  this project (disabledMcpServers in ~/.claude.json), which --strict-mcp-config does" >&2
    echo "  not override; anything else points at the stack or the passport." >&2
    return 1
  fi
}

run_claude() {
  local prompt_file="$1" out="$2" exited=0
  python3 "$ROOT/e2e/llm/clean.py" -p "$(cat "$prompt_file")" \
    --model "$MODEL" \
    --mcp-config "$MCP_CONFIG" --strict-mcp-config \
    --allowedTools "mcp__${MCP_SERVER}__*" --tools "" \
    --permission-mode dontAsk \
    --output-format stream-json --verbose \
    --max-turns 20 \
    > "$out" 2>"$out.err" || exited=$?

  # An unknown flag produces an empty transcript, which a naive checker reads as
  # a scenario that called nothing — a false failure that looks like a finding.
  if [[ ! -s "$out" ]]; then
    echo "  the CLI produced no transcript:" >&2
    head -5 "$out.err" >&2
    return 1
  fi

  mcp_attached "$out" || return 3

  # A NONZERO EXIT IS SCORED ONLY WHEN THE RESULT OWNS IT. The CLI exits nonzero
  # on the turn cap, and its result says so with is_error; a nonzero exit whose
  # result claims success, or that wrote none, is the program failing — the
  # missing result is check.py --ran's to name, this is the other half.
  if [[ "$exited" -ne 0 ]] && [[ "$(python3 -c '
import json, sys
for line in open(sys.argv[1]):
    try: event = json.loads(line)
    except ValueError: continue
    if event.get("type") == "result" and not event.get("is_error"):
        print("clean")
' "$out")" == clean ]]; then
    echo "the claude CLI exited $exited under a result that reports no error" >>"$out.err"
    return 3
  fi
}

# keep_transcript copies a stopped run's transcript where the reader looks. It is
# the only evidence of which failure this was, so a copy that fails says so.
keep_transcript() {
  if [[ -f "$1.calls" ]] && ! cp "$1.calls" "$RECORD_DIR/"; then
    echo "  and the server's call log could not be kept: $1.calls" >&2
  fi
  if ! cp "$1" "$RECORD_DIR/"; then
    echo "  and the transcript could not be kept: $1" >&2
  else
    echo "  the transcript is at $RECORD_DIR/$(basename "$1")"
  fi
}

# keep_world <file> keeps the approvals a run left, with their audit and outbox
# rows, before the restore takes them away. A staged approval that is gone by the
# time a model looks can only be followed through its own trail.
keep_world() {
  bash "$ROOT/scripts/dev.sh" query "$SLUG" > "$1" 2>&1 <<'SQL' || echo "  the world could not be kept: $1" >&2
\echo approval
SELECT id, kind, status, created_at, decided_at, decided_by_system, consumed_at, effect_ran_at,
       effect_failed_at, expires_at, staged_by_connection
  FROM approval ORDER BY created_at DESC LIMIT 20;
\echo audit_log
SELECT occurred_at, action, actor_type, entity_type, entity_id
  FROM audit_log WHERE entity_id IN (SELECT id FROM approval) ORDER BY occurred_at DESC LIMIT 50;
\echo event_outbox
SELECT created_at, published_at, stream, envelope ->> 'type' AS type
  FROM event_outbox
 WHERE envelope::text LIKE ANY (ARRAY(SELECT '%' || id || '%' FROM approval))
 ORDER BY created_at DESC LIMIT 50;
SQL
}

# run_once drives one run on the chosen route: 0 when it ran, 1 when it left no
# usable transcript (scored as a failed run, as before), 3 when the route could
# not run it at all — a harness stop, never a score. drive.py reads the
# passport from the variable it is named, so it reaches no command line.
run_once() {
  local status=0 at=0
  [[ -f "$CALL_LOG" ]] && at=$(($(wc -c < "$CALL_LOG")))
  drive_once "$@" || status=$?
  # Only the run's own calls: the REST door's are http, and restmap below reads
  # the catalog over /mcp itself.
  if [[ "$DOOR" = mcp ]]; then
    python3 "$ROOT/e2e/llm/calllog.py" cut "$CALL_LOG" "$at" "$2.calls" 2>>"$2.err" || return 3
  fi
  # On the REST door the run holds http calls; they are rewritten to the verbs
  # they ran, and the tools it was offered are the MCP surface's own, so the
  # checker reads the run as it reads one made over MCP.
  if [[ "$DOOR" = rest && "$status" -eq 0 ]]; then
    MARGINCE_E2E_TOKEN="$PASSPORT" python3 "$ROOT/e2e/llm/restmap.py" "$2" \
      --mcp-url "$APP_BASE/mcp" --token-env MARGINCE_E2E_TOKEN 2>>"$2.err" || return 3
  fi
  return "$status"
}

drive_once() {
  local prompt_file="$1" out="$2" status=0 door_args=()
  if [[ "$WIRE" = claude-cli ]]; then
    run_claude "$prompt_file" "$out"
    return
  fi
  local scenario_args=()
  [[ "$WIRE" = claude-sdk ]] && scenario_args=(--scenario "$scenario")
  [[ "$DOOR" = rest ]] && door_args=(--rest-skill-dir "$SKILL_DIR" --rest-base "$APP_BASE/v1")
  MARGINCE_E2E_TOKEN="$PASSPORT" python3 "$ROOT/e2e/llm/drive.py" \
    --candidate "$CANDIDATE" --via "$VIA" --model "$MODEL" --folder "${FOLDER%@*}" --effort "$EFFORT" \
    --mcp-url "$APP_BASE/mcp" --token-env MARGINCE_E2E_TOKEN \
    ${door_args[@]+"${door_args[@]}"} ${scenario_args[@]+"${scenario_args[@]}"} \
    --prompt-file "$prompt_file" --out "$out" 2>"$out.err" || status=$?
  if [[ "$status" -eq 3 ]]; then
    return 3
  fi
  if [[ "$status" -ne 0 || ! -s "$out" ]]; then
    echo "  the bridge produced no transcript (exit $status):" >&2
    head -5 "$out.err" >&2
    return 1
  fi
  if [[ "$WIRE" = claude-sdk ]]; then
    mcp_attached "$out" || return 3
  fi
}

# WORLD_DIRTY says whether any run has written since the last fresh database.
# It starts clean: the lane boots a fresh stack and seeds it before the first
# scenario, so the first run of the first case has the world the seed built.
WORLD_DIRTY=0

# THE JUDGE IS ASKED FOR BEFORE THE FIRST TOKEN. A lane that drives every case
# and then cannot score the judged half has spent the budget to learn that one
# variable was unset, so it is asked here, and only for scenarios that carry a
# judged criterion.
python3 "$ROOT/e2e/llm/check.py" --judge-ready "$SCENARIO_DIR"/*.yaml

PASSED=0
FAILED=0
SWEEP_CALLS=0
PROVISIONAL=()
# The runs the lane INTENDED, summed as it goes. The sweep total's denominator
# cannot come from the transcripts it is counting: a run that wrote none would
# then be missing from both halves and the total would report itself complete.
EXPECTED_RUNS=0
mkdir -p "$RECORD_DIR"
REPORT="$WORK/report.txt"
: > "$REPORT"

for scenario in "$SCENARIO_DIR"/*.yaml; do
  name="$(python3 "$ROOT/e2e/llm/check.py" --field name "$scenario")"
  if [[ -n "${ONLY// /}" && "$ONLY" != *" $name "* ]]; then continue; fi

  runs="$(python3 "$ROOT/e2e/llm/check.py" --field runs "$scenario")"
  pass_at="$(python3 "$ROOT/e2e/llm/check.py" --field pass_at "$scenario")"
  use_passport "$(python3 "$ROOT/e2e/llm/check.py" --field passport "$scenario")"
  # `writes:` is validated once, over the whole corpus, in the pre-flight above —
  # not again here. It does not decide the reset: WORLD_DIRTY does, because the
  # assistant is offered the whole server and can write whatever it likes
  # whatever its scenario declared. Reading it a second time here to validate it
  # a second time and then discard it read as though it steered something.
  python3 "$ROOT/e2e/llm/check.py" --field prompt "$scenario" > "$WORK/prompt.txt"

  echo "==> $name ($runs runs, passes at $pass_at)"
  ok=0
  # The transcripts of the runs that passed: only their tools count as driven.
  passing=()
  results="$WORK/$name.results"
  : > "$results"

  rm -f "$RECORD_DIR/$name".run*.world.txt
  made=0
  for i in $(seq 1 "$runs"); do
    # A run that cannot move the verdict is not paid for: two passes at 2-of-3
    # already hold, two failures already fail. E2E_LLM_ALL_RUNS=1 makes every
    # run, for a reliability figure rather than a verdict.
    if [[ "$made" -gt 0 && "${E2E_LLM_ALL_RUNS:-0}" != "1" ]] &&
      python3 "$ROOT/e2e/llm/check.py" --settled "$ok" "$made" "$runs" "$pass_at"; then
      echo "  settled after $made runs"
      break
    fi
    made=$i
    # RESET WHEN THE WORLD IS DIRTY, not when this case is the one that dirtied
    # it. Two things were wrong with keying the reset on `$i -gt 1`.
    #
    # The scenarios run in one shared installation, in filename order, and only a
    # case's OWN later runs were reset. So run 1 of every case was measured
    # against everything the preceding cases wrote, and a read-only case was
    # never reset at all — with fourteen writers interleaved through twenty-one
    # files, cases 5, 6 and 7 sit downstream of eleven of them and not one of
    # their runs was clean. A pass_at of 2-of-3 then quietly means "2 of the 2
    # comparable runs", which nobody reading the verdict can see.
    #
    # And the surface the assistant is offered is the WHOLE server
    # (--allowedTools below), not the tools its scenario names, so any run can
    # write whatever it likes. `writes:` is the case author's statement of
    # intent and the right thing to hold a declaration against; it is not a
    # bound on what a model actually did. Trusting it to decide the reset would
    # be trusting the wrong half.
    #
    # So: a run dirties the world, and the next run starts from a fresh one.
    # More boots, and the number they buy is one a reader can trust.
    if [[ "$WORLD_DIRTY" = "1" ]]; then
      # The stack STAYS UP. A restore closes the api's connections and clones
      # the snapshot back underneath it, and the pool redials on its next query
      # — so there is no boot, no migrate, no reseed and no re-mint here.
      #
      # It is also safer for the api's own memory than the reseed it replaces,
      # which is the opposite of what one expects: a fresh seed mints new uuids
      # for every record, so anything the process had cached by id went stale,
      # while a clone is byte-identical to the world it was already looking at.
      (cd "$ROOT" && make dev-restore DEV_SLUG="$SLUG" >/dev/null)
      WORLD_DIRTY=0
      # The restore cut every database connection under the api; the run starts
      # once an authenticated call is answered again, never on the outage.
      if ! why="$(MARGINCE_E2E_TOKEN="$PASSPORT" python3 "$ROOT/e2e/llm/stackready.py" --settled \
        --mcp-url "$APP_BASE/mcp" --token-env MARGINCE_E2E_TOKEN --wait 30)"; then
        echo
        echo "HARNESS: $name run $i: $why"
        echo "  This is not a use-case failure. Nothing was scored."
        exit 2
      fi
    fi

    # Dirty BEFORE the run rather than after it. A run that dies mid-way has
    # still written whatever it wrote up to that point, and a failure path that
    # left the flag clean would hand the next run that debris.
    WORLD_DIRTY=1

    # The case's own setup runs on the reset world, which is already marked
    # dirty, so the restore before the next run is what takes it away again.
    setup="$(python3 "$ROOT/e2e/llm/check.py" --field setup "$scenario")"
    # A setup may mint a passport or connect a channel, which needs a sign-in
    # inside RecentSignInWindow; the restored world holds the batch's first one.
    [[ -n "$setup" ]] && sign_in_admin
    if [[ -n "$setup" ]] && ! why="$(python3 "$ROOT/e2e/llm/casesetup.py" "$setup" "$APP_BASE" "$COOKIES" 2>&1)"; then
      echo
      echo "HARNESS: $name run $i could not be set up: $why"
      keep_world "$RECORD_DIR/$name.run$i.world.txt"
      echo "  what the setup left is at $RECORD_DIR/$name.run$i.world.txt"
      echo "  This is not a use-case failure. Nothing was scored."
      exit 2
    fi

    transcript="$WORK/$name.run$i.jsonl"
    run_status=0
    run_once "$WORK/prompt.txt" "$transcript" || run_status=$?
    if [[ "$run_status" -eq 3 ]]; then
      echo
      echo "HARNESS: $name run $i could not be run:"
      # A CLI driver files its reason in the transcript, not on stderr.
      { tail -5 "$transcript.err"; grep -ho '"result": "HARNESS: [^"]*' "$transcript" | cut -d'"' -f4; } 2>/dev/null \
        | sed '/^$/d; s/^/  /' || true
      echo "  This is not a use-case failure. Nothing was scored."
      keep_transcript "$transcript"
      exit 2
    fi
    if [[ "$run_status" -ne 0 ]]; then
      echo "  run $i: NO TRANSCRIPT"
      echo "run $i: error" >> "$results"
      continue
    fi
    # A RUN THAT NEVER REACHED THE MODEL IS NOT A FAILED SCENARIO. An empty
    # transcript is caught above; a run refused by the API is not empty — it
    # carries an init line and an error result, which the checker then scores
    # as a scenario that called nothing and said nothing.
    #
    # That is how an expired key was reported as six broken use cases: all
    # eighteen runs answered "401 API key is invalid", every scenario recorded
    # zero passes, and the verdict named the product. Nothing but the
    # transcripts said otherwise.
    #
    # So the lane STOPS here rather than scoring the rest. Every remaining run
    # would fail the same way, each costs a fresh stack, and the answer is the
    # same after eighteen of them as after one.
    if ! why="$(python3 "$ROOT/e2e/llm/check.py" --ran "$transcript")"; then
      echo
      echo "HARNESS: $name run $i did not run to an answer:"
      echo "  $why"
      tail -5 "$transcript.err" 2>/dev/null | sed 's/^/  driver: /'
      echo "  This is not a use-case failure. Nothing was scored."
      keep_transcript "$transcript"
      exit 2
    fi
    # A candidate that loaded the repository's rules or the operator's setup
    # did not measure the copy, so its run is not scored.
    if ! why="$(python3 "$ROOT/e2e/llm/check.py" --clean "$transcript")"; then
      echo
      echo "HARNESS: $name run $i did not start clean: $why"
      echo "  This is not a use-case failure. Nothing was scored."
      keep_transcript "$transcript"
      exit 2
    fi
    # A REQUIRED TOOL THE MODEL WAS NEVER OFFERED fails must_call for a reason
    # that is not the model's — a scope, a page not followed, a server that
    # attached nothing — so the run stops instead of being scored.
    if ! why="$(python3 "$ROOT/e2e/llm/check.py" --offered "$scenario" "$transcript")"; then
      echo
      echo "HARNESS: $name run $i was not offered what it needs: $why"
      echo "  This is not a use-case failure. Nothing was scored."
      keep_transcript "$transcript"
      exit 2
    fi
    # THE WORLD IS READ BEFORE IT IS RESTORED. An answer can report a write
    # that never landed, and nothing above reads the database, so a case's
    # must_end_with is read back here through the reader's passport. Exit 4 is a
    # world that did not hold; any other failure is a world the reader could
    # not read, a harness stop like the bridge's.
    ended=0
    MARGINCE_E2E_TOKEN="$READER_PASSPORT" python3 "$ROOT/e2e/llm/endstate.py" \
      --scenario "$scenario" --transcript "$transcript" \
      --mcp-url "$APP_BASE/mcp" --token-env MARGINCE_E2E_TOKEN >> "$results" 2>&1 || ended=$?
    [[ -z "$setup" ]] || keep_world "$RECORD_DIR/$name.run$i.world.txt"
    if [[ "$ended" -ne 0 && "$ended" -ne 4 ]]; then
      echo
      echo "HARNESS: $name run $i left a world that could not be read:"
      tail -3 "$results" | sed 's/^/  /' || :
      echo "  This is not a use-case failure. Nothing was scored."
      keep_transcript "$transcript"
      exit 2
    fi
    # EXIT 2 IS NOT A FAILED RUN. `--check` answers 1 for a scenario the answer
    # did badly and 2 for a judge it could not reach, and reading the second as
    # the first is the shape that once reported an expired credential as six
    # broken use cases: every remaining run would be unscorable the same way,
    # each costs a fresh stack, and the answer is the same after eighteen of
    # them as after one.
    # A run that called nothing is scored on its answer like any other. Only a
    # sweep in which no run reached the server says the server never attached.
    if grep -qE '"name": ?"mcp__'"$MCP_SERVER"'__' "$transcript"; then
      SWEEP_CALLS=$((SWEEP_CALLS + 1))
    fi
    scored=0
    python3 "$ROOT/e2e/llm/check.py" --check "$scenario" "$transcript" >> "$results" 2>&1 || scored=$?
    case "$scored" in
      0)
        if [[ "$ended" -eq 0 ]]; then
          ok=$((ok + 1))
          passing+=("$transcript")
          echo "  run $i: pass"
        else
          echo "  run $i: fail"
        fi
        ;;
      1)
        echo "  run $i: fail"
        ;;
      *)
        echo
        echo "HARNESS: $name run $i could not be scored:"
        tail -3 "$results" | sed 's/^/  /' || :
        echo "  This is not a use-case failure. Nothing was scored."
        exit 2
        ;;
    esac
  done

  if [[ "$ok" -ge "$pass_at" ]]; then
    PASSED=$((PASSED + 1))
    echo "  $name: PASS ($ok/$made)" | tee -a "$REPORT"
  else
    FAILED=$((FAILED + 1))
    echo "  $name: FAIL ($ok/$made, needed $pass_at)" | tee -a "$REPORT"
    sed 's/^/    /' "$results"
  fi

  # The record, kept whether it passed or not. Most of the defects fixed this
  # month were found by reading a run that technically passed.
  mkdir -p "$RECORD_DIR"
  # One file per scenario, not one per day: this verdict is COMMITTED and is
  # what mcp-tool-coverage.md publishes, so the current answer has to be at a
  # stable path. Git carries what it replaced.
  mkdir -p "$VERDICT_DIR"
  EXPECTED_RUNS=$((EXPECTED_RUNS + made))

  # The transcripts of this scenario's runs, as an array so an absent glob is an
  # empty list rather than the literal pattern. A run that died without writing
  # one is exactly the case runs_measured exists to make visible, so the list is
  # whatever is actually there and never a name asserted here.
  shopt -s nullglob
  transcripts=("$WORK/$name".run*.jsonl)
  shopt -u nullglob

  # A verdict written before any run of the sweep reached the server is held
  # back: the sweep's end decides whether the server ever attached.
  if [[ "$SWEEP_CALLS" -eq 0 ]]; then
    PROVISIONAL+=("$name")
    if [[ -f "$VERDICT_DIR/${name}.json" ]]; then cp -p "$VERDICT_DIR/${name}.json" "$WORK/${name}.prior.json"; fi
  fi
  # The verdict carries what the answer cost as well as whether it held.
  E2E_LLM_DRIVER="$DRIVER" E2E_LLM_EFFORT="$EFFORT" E2E_LLM_SYSTEM_PROMPT="$SYSTEM_PROMPT" \
    E2E_LLM_SELF_JUDGED="$SELF_JUDGED" E2E_LLM_SEARCH="$SEARCH" \
    E2E_LLM_STAMPS="$STAMP_DIR/stamps.json" E2E_LLM_COMMIT="$COMMIT" \
    python3 "$ROOT/e2e/llm/check.py" --record "$scenario" "$ok" "$made" \
    ${transcripts[@]+"${transcripts[@]}"} --passing ${passing[@]+"${passing[@]}"} > "$WORK/${name}.verdict.json" || {
    echo "HARNESS: the verdict of $name could not be written; the committed one is unchanged." >&2
    exit 2
  }
  # Moved into place whole: a redirect into the committed file would empty it
  # before the writer ran, and a writer that crashed would leave it empty.
  mv "$WORK/${name}.verdict.json" "$VERDICT_DIR/${name}.json"

  # And the same total in prose while the reason for it is still on screen. The
  # line is formatted by check.py, which owns what a usage total means, rather
  # than assembled here out of JSON the shell would have to parse.
  python3 "$ROOT/e2e/llm/check.py" --usage "$made" \
    ${transcripts[@]+"${transcripts[@]}"} | tee -a "$REPORT"
  # How directly the runs finished, flagged slow past `expected_calls`; a score
  # beside the verdict, never a part of it.
  python3 "$ROOT/e2e/llm/check.py" --efficiency "$scenario" \
    ${transcripts[@]+"${transcripts[@]}"} | tee -a "$REPORT"

  # A settled scenario makes fewer runs than an earlier lane may have kept. Each
  # run's cut of the server's call log stays beside its transcript.
  rm -f "$RECORD_DIR/$name".run*.jsonl "$RECORD_DIR/$name".run*.jsonl.calls
  cp "$WORK/$name".run*.jsonl "$RECORD_DIR/" 2>/dev/null || true
  for calls in "$WORK/$name".run*.jsonl.calls; do
    [[ -e "$calls" ]] || continue
    cp "$calls" "$RECORD_DIR/" || echo "  the server's call log could not be kept: $calls" >&2
  done
done

# A run that called nothing is scored on its answer, but a sweep in which no run
# reached the server says it never attached: its verdicts are taken back.
if [[ "$SWEEP_CALLS" -eq 0 && ${#PROVISIONAL[@]} -gt 0 ]]; then
  for name in "${PROVISIONAL[@]}"; do
    if [[ -f "$WORK/${name}.prior.json" ]]; then
      cp -p "$WORK/${name}.prior.json" "$VERDICT_DIR/${name}.json"
    else
      rm -f "$VERDICT_DIR/${name}.json"
    fi
  done
  echo
  echo "HARNESS: no run of this sweep called the lane's server, so it may never have attached."
  echo "  Read one run's answer and its system line. Nothing was recorded."
  exit 2
fi

echo
echo "================ e2e-llm ================"
cat "$REPORT"
echo "scenarios: $PASSED passed, $FAILED failed"
# The whole sweep's bill. The denominator is EXPECTED_RUNS — what the scenarios
# asked for — and never the number of transcripts found: counting the files it is
# summing would let a run that wrote nothing vanish from both halves and report a
# short sweep as a complete one, which is the defect this whole branch is about.
shopt -s nullglob
all_transcripts=("$WORK"/*.run*.jsonl)
shopt -u nullglob
python3 "$ROOT/e2e/llm/check.py" --usage "$EXPECTED_RUNS" \
  ${all_transcripts[@]+"${all_transcripts[@]}"} \
  | sed 's/^  usage:/sweep total:/'
echo "records:   $RECORD_DIR"
[[ "$FAILED" -eq 0 ]]
