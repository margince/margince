#!/usr/bin/env bash
# One-command local dev stack on the ONE shared infra: Postgres + Redis, the api
# (cmd/api), the background worker (cmd/worker — outbox relay + Surface-B runner),
# and the Vite dev server — so the SPA runs in a real browser against a live api.
# One stack per WORKTREE, so several agent sessions can run at once. The primary
# worktree serves the app on :8080 (the api behind it on :18080) against the
# shared `margince` database; every linked worktree derives its own slug from
# its directory name and claims its own database, Redis logical database, port
# pair and object bucket — no flag to remember. `DEV_SLUG=<slug>` overrides the
# derived name.
#
# MARGINCE_ENV=dev relaxes the production-only postures (an unlicensed install
# warns rather than refuses, the data reset is reachable). It does NOT switch on
# a workspace header: one installation serves one company (ADR-0061), the
# server resolves it itself, and no request selects a tenant. localhost is a
# browser secure-context, so the Secure session cookie survives over plain
# http — no TLS front door needed.
#
# BYOK: if .env.local sets a cloud key (GEMINI_API_KEY / OPENAI_API_KEY /
# ANTHROPIC_API_KEY / OPENAI_COMPATIBLE_API_KEY), the api and the worker read it
# through --env-file .env.local, so the cold-start read-back runs the real model;
# otherwise the offline fake (--ai-fake) drives it.
#
# Credentials are NOT hardcoded: the connection URLs derive from OWNER_DSN /
# APP_DSN, which fall back to the MARGINCE_OWNER_DSN / MARGINCE_DSN the binaries
# themselves read before reaching the compose defaults — so this script carries
# no secret literal beyond the shared dev defaults, and there is one set of names
# rather than two.
#
#   scripts/dev.sh up       [slug] [--fresh]  # spin infra + db + api + FE
#   scripts/dev.sh stop     [slug] [--drop]   # stop THIS stack; --drop also drops its db
#   scripts/dev.sh sweep          [--drop]    # stop EVERY stack on the machine
#   scripts/dev.sh snapshot [slug]            # copy this stack's db to its template
#   scripts/dev.sh restore  [slug]            # put the db back as the template holds it
set -euo pipefail

# Build with -trimpath so worktrees share one Go build cache; CI keeps the paths.
case " ${GOFLAGS:-} " in
	*" -trimpath "*) ;;
	*) [[ -n "${CI:-}" ]] || export GOFLAGS="${GOFLAGS:+$GOFLAGS }-trimpath" ;;
esac
# -trimpath leaves runtime.GOROOT empty in gen-composition, as the Makefiles say.
[[ -n "${CI:-}" ]] || [[ -n "${GOROOT:-}" ]] || export GOROOT="$(go env GOROOT)"
# Runtime state (logs, pids, claims) lives under dev_state_root below, one
# directory per machine rather than per worktree — keep everything this script
# writes owner-only.
umask 077

cmd="${1:-}"
slug="${2:-}"
drop=0
fresh=0
case "${3:-}" in
  --drop) drop=1 ;;
  --fresh) fresh=1 ;;
esac

cd "$(git rev-parse --show-toplevel)"

# shellcheck source=scripts/lib-diskspace.sh
source "$PWD/scripts/lib-diskspace.sh"

# The revision both halves of the stack are stamped with. It is the commit
# because that is what CI passes to both images, and a local stack should
# exercise the same comparison rather than a permanently-disabled one. Export it
# before `make dev` to force a mismatch on purpose — a matching pair proves only
# the quiet case, and the skew path is the one worth seeing work.
export MARGINCE_BUILD_REVISION="${MARGINCE_BUILD_REVISION:-$(bash scripts/build-revision.sh)}"
repo_root="$PWD"

# The compose stack's own roles, spelled once. Named because the --fresh
# interlock below compares the effective owner DSN against this exact value, and
# a default that drifted from the thing it is compared to would disable that
# check without anyone noticing it had stopped running.
COMPOSE_OWNER_DSN="postgres://margince_owner:dev@localhost:15432/margince"
COMPOSE_APP_DSN="postgres://margince_app:margince_app_dev@localhost:15432/margince"

# .env.local FIRST, before anything below resolves a default out of the
# environment. Seeded here too, on every invocation: the seed and the read are
# one step.
#
# Read into this shell and NOT exported. The api and the worker read the file
# themselves through --env-file, below the environment in their order, and say
# so as its source; an exported copy would rank as the environment instead.
# This script reads it only for its own decisions (the DSNs, which keys are
# set), and the environment wins here too: a name it already holds is skipped.
read_env_local() {
    if [[ ! -f .env.local && -f .env.example ]]; then
        cp .env.example .env.local
        echo "dev: seeded .env.local from .env.example — edit it to set keys (GEMINI_API_KEY, MARGINCE_GMAIL_*, …)"
    fi
    [[ -f .env.local ]] || return 0
    local assignments
    # A clean shell parses the file, so a name this script uses for itself is
    # never overwritten; only upper-case names come back.
    assignments="$(env -i "$BASH" -c '
        # source-ok: .env.local holds assignments, not a script
        set -a; . ./.env.local; set +a
        for name in $(compgen -e); do
            [[ "$name" =~ ^[A-Z][A-Z0-9_]*$ && "$name" != PWD && "$name" != OLDPWD && "$name" != SHLVL ]] || continue
            printf "[[ -n \"\${%s:-}\" ]] || %s=%q\n" "$name" "$name" "${!name}"
        done')"
    eval "$assignments"
}
read_env_local

# stack_default NAME VALUE exports VALUE only when neither the environment nor
# .env.local names NAME, so a value from the file still reaches the api through
# --env-file and is shown with the file as its source.
stack_default() {
    [[ -n "${!1:-}" ]] || export "$1=$2"
}

# This stack's connection surface, resolved the way the product resolves it:
# an explicit argument, else the environment the binaries themselves read, else
# the compose default. OWNER_DSN runs migrations; APP_DSN is the non-superuser
# role the api connects as (unprivileged: it cannot bypass a grant).
#
# MARGINCE_OWNER_DSN / MARGINCE_DSN are consulted because they are what cmd/api,
# cmd/worker and cmd/migrate read, and this script passes --dsn explicitly, which
# OUTRANKS that environment. A value set only in .env.local would otherwise be
# inert for the entire dev stack while looking like it meant something.
OWNER_DSN="${OWNER_DSN:-${MARGINCE_OWNER_DSN:-$COMPOSE_OWNER_DSN}}"
APP_DSN="${APP_DSN:-${MARGINCE_DSN:-$COMPOSE_APP_DSN}}"
REDIS_PORT="${REDIS_PORT:-16379}"
# The compose MinIO backs the blobstore seam (attachments); minioadmin is the
# well-known throwaway dev credential the compose stack already ships, never a
# production secret.
MINIO_PORT="${MINIO_PORT:-29000}"

# WHAT THIS STACK OWNS, AND WHAT IT MERELY DEFAULTS.
#
# `make dev` owns what makes this a per-worktree dev stack: MARGINCE_ENV, the
# database name, the Redis logical database and the port pair. Override those
# and you do not have this stack any more — you have a stack that looks like it
# and answers somebody else's rows.
#
# Everything else it sets is a DEFAULT. The blobstore four point at the MinIO
# the compose stack starts, and pointing them at a real object store instead is
# a thing an engineer legitimately wants, in the environment or in .env.local.
# Its own function so a test can call it rather than read it.
resolve_stack_environment() { # minio_port
    stack_default MARGINCE_BLOBSTORE_ENDPOINT "localhost:${1}"
    stack_default MARGINCE_BLOBSTORE_ACCESS_KEY minioadmin
    stack_default MARGINCE_BLOBSTORE_SECRET_KEY minioadmin
    stack_default MARGINCE_BLOBSTORE_REGION us-east-1

    # MARGINCE_ENV is this script's, and says so rather than winning silently.
    # A `make dev` that booted a production posture would refuse an unlicensed
    # install and hide the data reset. A non-empty one in .env.local fails the
    # api's boot instead: the programs take the posture only from the
    # environment.
    if [[ -n "${MARGINCE_ENV:-}" && "${MARGINCE_ENV}" != "dev" ]]; then
        echo "dev: MARGINCE_ENV=${MARGINCE_ENV} is set, and this stack runs as dev regardless — the dev postures are what \`make dev\` is. Run the binary yourself to serve another posture."
    fi
    export MARGINCE_ENV=dev
}
resolve_stack_environment "$MINIO_PORT"

if [[ "$cmd" == demo-finish ]]; then
  export REDIS_PORT MARGINCE_BLOBSTORE_ENDPOINT MARGINCE_BLOBSTORE_REGION
  export MARGINCE_BLOBSTORE_ACCESS_KEY MARGINCE_BLOBSTORE_SECRET_KEY
  DEMO_LOCAL_BASE="${COMPOSE_APP_DSN%/*}/" exec bash scripts/demo/finish.sh
fi

# Slug, state root and bucket come from the shared helper — three scripts need
# the same answers and dev.sh knowing them alone is how `make dev-logs` came to
# look for a file `make dev` no longer wrote.
# shellcheck source=scripts/lib-devstate.sh
. "${repo_root}/scripts/lib-devstate.sh"
# shellcheck source=scripts/lib-devready.sh
. "${repo_root}/scripts/lib-devready.sh"

# Process helpers, defined HERE rather than beside the sweep that used to be their
# only caller: the EXIT trap below names release_unconfirmed_stack, and a trap
# installed above the definition calls a function that does not exist yet. Any
# exit between the two — a DSN that will not resolve, for instance — printed
# `command not found` and left the claim behind.

# The wait between the TERM and the SIGKILL. The worker answers a TERM by letting
# running jobs finish for its drain window (20s), cancelling the rest and waiting
# for them to return, so a shorter wait kills a job mid-write and leaves its
# River row `running`. The window, five seconds to cancel and the teardown fit in
# thirty; backend/cmd/worker/devstopgrace_test.go fails if the drain window
# outgrows this number, or if the wait below stops reading it.
STOP_GRACE_SECONDS=30

kill_pids() { # pid… — TERM, then KILL whatever is still standing
  #
  # SIGNED FIRST, and re-checked before the KILL. There are STOP_GRACE_SECONDS
  # between the TERM and the SIGKILL, and a process that honours the TERM frees its pid
  # inside them: the kernel reissues numbers, and the SIGKILL then lands on
  # whatever took it — somebody's editor, their own shell. A pid is not an
  # identity, and the wait is exactly where it stops being one.
  #
  # The signature is the command line as it was when the TERM was sent. What it
  # proves is not what the process IS but that it is still the same one.
  local pids=("$@") alive=() p signature
  [[ ${#pids[@]} -gt 0 ]] || return 0
  local -a signed=()
  for p in "${pids[@]}"; do
    # `|| true` because `set -o pipefail` is in force and ps exits non-zero for
    # a pid it cannot see — a recorded process that has already gone, which is
    # the ordinary case during a failed boot. Without it the pipeline aborts
    # kill_pids under `set -e`, and the EXIT trap that called it leaves the api,
    # the vite and the claim standing: the cleanup fails on the one path it
    # exists for.
    signature=$({ ps -o command= -p "$p" 2>/dev/null || true; } | tr -d ' \t\n')
    # A pid with no signature is one nothing can identify. It is not killed —
    # an empty signature matches every command line, which would licence the
    # SIGKILL below against whatever holds that number now.
    [[ -n "$signature" ]] && signed+=("$p:$signature")
  done
  [[ ${#signed[@]} -gt 0 ]] || return 0
  kill "${pids[@]}" 2>/dev/null || true
  for _ in $(seq 1 $((STOP_GRACE_SECONDS * 2))); do
    alive=()
    for entry in "${signed[@]}"; do
      p="${entry%%:*}"
      signature="${entry#*:}"
      case "$(ps -o command= -p "$p" 2>/dev/null | tr -d ' \t\n')" in
        *"$signature"*) alive+=("$p") ;;
      esac
    done
    [[ ${#alive[@]} -eq 0 ]] && return 0
    sleep 0.5
  done
  kill -9 "${alive[@]}" 2>/dev/null || true
}
# still_ours answers whether a pid recorded in an old state file is still a
# process of ours. PIDs are recycled: a stack killed by a crash or a machine
# sleep leaves its file behind, and by the time the next `make dev` reads it
# that number can belong to anything. The pgrep paths already re-check the
# live command line before killing — a recorded pid gets the same proof.
still_ours() { # pid [database]
  local cmd stack_db="${2:-${db:-}}"
  cmd=$(ps -o command= -p "$1" 2>/dev/null || true)
  [[ -n "$cmd" ]] || return 1
  # The repo root as a PATH COMPONENT, not a prefix: a sibling checkout at
  # /…/margince-old starts with /…/margince, and a substring match would read
  # that stack's processes as this one's.
  #
  # And THIS STACK'S DATABASE, not the repository's name. The api and the worker
  # carry no repository path in their argv, so they are recognised by the `--dsn`
  # they were launched with — but `*margince*` matched the word anywhere, which
  # every sibling checkout's path also contains. That alternative was answered
  # first, so the two path components below decided nothing at all and the
  # narrowing they exist for was dead code.
  #
  # The database name ends the DSN's path, so it is matched at its end: followed
  # by nothing, by the query string, or by the next argument. A prefix match
  # would read margince_dev_wt10's stack as margince_dev_wt1's.
  # The stack's database name is not optional here: without it this reads only
  # the path arms, and the api and the worker — which carry no path — become
  # invisible to every caller. Refusing is the safe direction (nothing is killed
  # or claimed on a "no"), and it says so rather than answering quietly.
  if [[ -z "$stack_db" ]]; then
    echo "dev.sh: still_ours was asked about pid $1 before a stack's database name was resolved" >&2
    return 1
  fi
  local dsn_db="/${stack_db}"
  [[ "$cmd" == *"$dsn_db" || "$cmd" == *"$dsn_db"' '* || "$cmd" == *"$dsn_db"'?'* \
    || "$cmd" == *"$repo_root"/* || "$cmd" == *"$repo_root" ]]
}
# is_dev_launcher reports whether a pid is a live run of THIS script. The starter
# recorded in a reservation is a shell running dev.sh, so that is what to look for
# — checking liveness alone confuses a recycled pid for a peer.
is_dev_launcher() { # pid
  local cmd
  cmd=$(ps -o command= -p "$1" 2>/dev/null || true)
  [[ -n "$cmd" ]] || return 1
  [[ "$cmd" == *dev.sh* ]]
}

# stack_already_up answers whether a previous run's processes for THIS stack are
# still standing, read from the state file it left behind.
#
# A recorded pid is not enough on its own — pids are recycled — so the command
# line is checked too, through the same still_ours the sweep uses.
#
# NOT narrowed to this worktree's path, though the question is about this
# worktree's stack: the api and the worker are launched as `./bin/api` and
# `./bin/worker` and carry no repository path in their argv at all. They are
# recognised by the other half of still_ours instead, the database name their
# DSN carries. Requiring the path answered "nothing here" for a live api whose
# vite had exited — and the release then deletes the record naming it.
#
# ANY of the three, not the api alone. An api that crashed while its vite is
# still serving is a stack that is still up as far as :8080 is concerned, and
# answering "no" for it would let a second run delete the record — leaving vite
# holding the port with nothing able to name it. The question this answers is
# "is there anything here I did not start", and one surviving process is enough
# to mean yes.
#
# Both `up` paths ask it, and for the same reason: what a run did not start, it
# must not tear down. The claimed path asks BEFORE claim_stack rewrites the file
# it reads; the primary path has nothing to rewrite and asks where it arms.
stack_already_up() {
  local recorded pid
  recorded=$(
    BACKEND_PID=''
    FE_PID=''
    WORKER_PID=''
    # source-ok: a recorded stack state file, assignments only
    # shellcheck disable=SC1090
    [[ -f "$(dev_state_dir "$slug")/env" ]] && . "$(dev_state_dir "$slug")/env"
    printf '%s %s %s' "${BACKEND_PID:-}" "${FE_PID:-}" "${WORKER_PID:-}"
  )
  for pid in $recorded; do
    still_ours "$pid" && return 0
  done
  return 1
}

# stack_victims prints every pid belonging to THIS slug's stack, from the three
# places one can be hiding: the record it left, the ports it holds, and its own
# command lines.
#
# All three, because each misses something the others catch. The RECORD holds one
# pid per role and every `make dev` overwrites it, so an earlier run's processes
# are reachable by nothing else. The PORTS reap what a pid does not name — vite
# runs under pnpm, and the pid recorded is the parent's. And the COMMAND LINES
# are the only way to reach the worker: it binds no port, so the port backstop
# misses it, which is exactly how a worker came to outlive the `make dev` that
# started it and go on draining a queue nobody could name.
#
# Read in a SUBSHELL: the state file sets BACKEND_PID, API_PORT, DB and the rest,
# and a caller that is about to boot must not have them landed on it.
stack_victims() {
  (
    BACKEND_PID=''
    FE_PID=''
    WORKER_PID=''
    API_PORT=''
    FE_PORT=''
    REDIS_DB=''
    # source-ok: a recorded stack state file, assignments only
    # shellcheck disable=SC1090
    [[ -f "$state" ]] && . "$state"
    local p q
    for p in "${BACKEND_PID:-}" "${FE_PID:-}" "${WORKER_PID:-}"; do
      [[ -n "$p" ]] && echo "$p"
    done
    for p in "${API_PORT:-}" "${FE_PORT:-}"; do
      [[ -n "$p" ]] || continue
      for q in $(port_listeners "$p"); do echo "$q"; done
    done
    stack_server_pids "$(with_database "$APP_DSN" "${DB:-$db}")" \
                      "localhost:${REDIS_PORT}/${REDIS_DB:-0}"
  ) | grep -E '^[0-9]+$' | sort -u || true
}

# take_down_running_stack stops what is already up under this slug, on the way
# to booting over it.
#
# `make dev` on a live stack used to boot BESIDE it: the new processes wrote
# their pids into the same record, and the old api, vite and worker became
# nameless — `make dev-stop` would then stop the new stack and leave the old one
# running against a database the next run is about to migrate.
#
# Restart rather than refuse, because the reflex of re-running `make dev` after a
# change is worth keeping and because the orphan is the failure that actually
# costs somebody an afternoon. It SAYS SO on the way past: a command that
# silently kills a worker whose logs somebody is watching is a surprise even when
# it is the right behaviour.
#
# The RECORD is left alone. This run is taking the claim over, not releasing it —
# the ports and the Redis database stay reserved to this slug, and claim_stack
# rewrites the file a moment later.
take_down_running_stack() {
  local victims
  victims=$(stack_victims)
  [[ -n "$victims" ]] || return 0
  echo "restarting $label — stopping $(printf '%s\n' $victims | wc -l | tr -d ' ') process(es) already running under this slug"
  # shellcheck disable=SC2086
  kill_pids $victims
}

# release_unconfirmed_stack — take down whatever this run started, and give back
# the record it was going to be found by. Called from the EXIT trap while
# stack_recorded is 0, which is every path that does not reach a stack answering
# its own readiness probe.
#
# The primary stack claims no port and no Redis database, so for it "release" is
# the processes and the state file and nothing else. It arms this all the same:
# an api or a vite that outlives a failed boot holds :8080 against the next
# `make dev`, which then reports the port as already in use — a different fault
# entirely, and the one this used to be read as.
release_unconfirmed_stack() {
  [[ "${stack_recorded:-1}" == "0" ]] || return 0
  # WHAT THIS RUN STARTED COMES DOWN FIRST, whatever the record turns out to
  # belong to.
  #
  # The two questions are separate and were answered as one: whose RECORD this
  # is decides whether the file may be deleted, and it says nothing about the
  # processes in front of it. A second `make dev` that found a stack already up,
  # started its own api and vite, and then failed its readiness probe used to
  # return here before the kill — leaving exactly the orphan holding a port that
  # this whole cleanup exists to prevent, and doing it on the path where a
  # colleague's stack is already running.
  #
  # TERM then KILL, through the helper the sweep uses: a bare TERM can leave a
  # server standing after its claim is gone.
  local pids=()
  local p
  for p in "${be_pid:-}" "${fe_pid:-}" "${worker_pid:-}"; do
    [[ -n "$p" ]] && pids+=("$p")
  done
  [[ ${#pids[@]} -gt 0 ]] && kill_pids "${pids[@]}"
  # Never release a claim this run did not create: it belongs to a stack that was
  # already up, and taking its record away would leave it running with nothing
  # able to stop it.
  [[ "${STACK_CLAIM_PREEXISTING:-0}" == "1" ]] && return 0
  # Nor one another `make dev` is mid-way through starting. Two runs for the same
  # slug both see a pid-less reservation, and without this the one that loses the
  # port race deletes the claim the winner is still booting against.
  local owner=''
  # shellcheck disable=SC1090
  [[ -f "$(dev_state_dir "$slug")/env" ]] && owner=$(
    STARTER_PID=''
    . "$(dev_state_dir "$slug")/env" # source-ok: a recorded stack state file, assignments only
    printf '%s' "${STARTER_PID:-}"
  )
  [[ -n "$owner" && "$owner" != "$$" ]] && return 0
  # The record goes only if it is THIS RUN'S. Two `make dev` calls for one slug
  # race: the second reads the state file before the first has finished writing
  # it, sees no live pid, and claims — and claim_stack stamps its own starter
  # into the file, so the owner guard above then reads this run as the owner of
  # a record the first run is still booting against. Comparing the recorded pids
  # against the ones this run started answers that without a lock: a record
  # naming somebody else's processes is somebody else's.
  local recorded
  recorded=$(
    BACKEND_PID=''
    FE_PID=''
    WORKER_PID=''
    # source-ok: a recorded stack state file, assignments only
    # shellcheck disable=SC1090
    [[ -f "$(dev_state_dir "$slug")/env" ]] && . "$(dev_state_dir "$slug")/env"
    printf '%s %s %s' "${BACKEND_PID:-}" "${FE_PID:-}" "${WORKER_PID:-}"
  )
  for p in $recorded; do
    case " ${be_pid:-} ${fe_pid:-} ${worker_pid:-} " in
      *" $p "*) ;;
      *)
        [[ -n "$p" ]] && still_ours "$p" && return 0
        ;;
    esac
  done
  # The CLAIM goes; the LOG stays. Removing the directory took the log with it,
  # so a failed boot deleted the one file that said why it failed — which cost a
  # debugging cycle here before it could cost anyone else one.
  rm -f "$(dev_state_dir "$slug")/env"
}

slug="$(dev_resolve_slug "$slug")" || exit 1
if [[ -z "$slug" ]]; then
  label="dev"
  db="margince"
else
  label="dev '$slug'"
  db="margince_dev_${slug}"
fi

# Under the machine-global root, not the worktree's own .tmp/ — the same reason
# the claim registry moved there. The pids land in the SAME file claim_stack
# reserved, so a sweep from any worktree can see this stack; while these were two
# different files the reservation carried ports and no pids, and the sweep read a
# directory only this worktree could see.
rundir="$(dev_state_dir "$slug")"
log="${rundir}/dev.log"
state="${rundir}/env"

# Set HERE, above every reader, rather than beside the boot that uses `log`: the
# takedown paths run first and stack_victims reads `state`. Left with the boot,
# that read was unbound — under `set -u` the subshell died, the collector printed
# nothing, and the takedown reported success having killed nothing. The boot then
# failed on a port its own restart was supposed to have freed.

# The bucket is a DEFAULT like the other three: the per-worktree name keeps two
# stacks off each other's objects, and an engineer pointing the endpoint at a
# real store names the bucket there too. Nothing here has to create it —
# blobstore.New makes a missing bucket — so an override costs no setup step.
stack_default MARGINCE_BLOBSTORE_BUCKET "$(dev_bucket_for_slug "$slug")"
# :8080 is THE port — the app, the thing a human opens, always and only. The api
# sits behind it at fe+10000 and the app's dev server proxies /v1 and the probes
# through, so `curl localhost:8080/v1/...` still answers and nobody has to
# remember which of two ports serves what.
#
# The primary worktree's stack is FIXED at 8080/18080 rather than claimed, and
# the claim range starts above it, so :8080 always means the same thing.
DEV_FE_PORT_MIN=8081
DEV_FE_PORT_MAX=8179
DEV_API_PORT_OFFSET=10000

# port_listeners names only the processes SERVING a port. Plain
# `lsof -ti tcp:8080` also lists everything CONNECTED to it — the
# developer's browser among them — and this sweep kills what it is given.
port_listeners() { # port
  lsof -tiTCP:"$1" -sTCP:LISTEN 2>/dev/null || true
}

# with_database and stack_server_pids sit HERE, above the takedown that calls
# them through stack_victims, and not beside the boot code that also uses them.
# Below it they were simply not defined yet when a restart ran: bash reported
# "command not found", the collector lost both its DSN arm and its command-line
# arm, and the takedown killed only what a port could name. The worker binds no
# port — which is the survivor this whole path exists for.

# with_database DSN NAME — the same connection, pointed at a different database.
#
# The database segment is REPLACED, never inherited. DEV_SLUG owns the name
# ($db above), and a stack that took the name from a supplied DSN would sit on
# slug-derived ports in front of the BASE database — two stacks that look
# isolated quietly sharing one.
#
# A query string is carried over rather than dropped with the rest of the
# suffix. That was harmless while these were dev-only variables nobody wrote
# that way; MARGINCE_DSN is what a DEPLOYMENT fills in, where `?sslmode=require`
# is ordinary, and silently dropping it would quietly downgrade the connection.
#
# A DSN that is not a URL is refused rather than rewritten. libpq also accepts
# `host=… dbname=…`, and there is no correct way to swap a database segment that
# is not there — building something malformed from it would fail later, further
# from the cause. Nothing here echoes the DSN: it carries a password.
with_database() { # dsn name
  local dsn="$1" name="$2" query="" scheme rest
  case "$dsn" in
    *\?*) query="?${dsn#*\?}"; dsn="${dsn%%\?*}" ;;
  esac
  # Both spellings libpq itself accepts, and only those. A `mysql://` DSN would
  # otherwise be rewritten to point at this stack's database and then fail at the
  # client, which is the same "fails later, further from the cause" this function
  # refuses the key/value form to avoid.
  case "$dsn" in
    postgres://*|postgresql://*) scheme="${dsn%%://*}://"; rest="${dsn#*://}" ;;
    *)
      echo "FAIL: the DSN must be a postgres:// or postgresql:// URL so this stack can point it at ${name}; neither another scheme nor libpq's 'host=… dbname=…' form can be redirected here. Set OWNER_DSN/APP_DSN (or MARGINCE_OWNER_DSN/MARGINCE_DSN) to one." >&2
      return 1 ;;
  esac
  # Everything from the first slash on is whatever database that DSN named; the
  # authority (credentials, host, port) is the part this stack reuses.
  rest="${rest%%/*}"
  printf '%s%s/%s%s' "$scheme" "$rest" "$name" "$query"
}

# stack_server_pids names THIS stack's api and worker wherever they came from —
# including a run whose pid the state file no longer holds.
#
# The state file records one BACKEND_PID/WORKER_PID and every `make dev`
# overwrites it, so a worker that outlived its own start is invisible to the
# only thing that would kill it. The api is caught anyway, by its port; a worker
# binds none, so nothing looked for it and they accumulated — four against one
# database, three of them stale builds. They share a River leader election, and
# the leader is what inserts the periodic jobs: an old leader renewing its lease
# schedules only the job kinds ITS binary knows, so a job kind added since is
# never enqueued at all. Every other lane keeps running, which is what makes a
# stale worker read as a broken feature rather than as a process nobody stopped.
#
# Matched on the DSN, and on the Redis address when the caller knows it. The
# database name is already one-to-one with the slug — `margince` for the primary
# worktree, `margince_dev_<slug>` for a linked one — so the DSN alone names a
# stack. The Redis address narrows it further and is passed whenever a record
# supplies it.
#
# It is OMITTED rather than guessed when there is no record. A stack whose state
# file is gone has no claim to read, and the registry's fallback for "no claim"
# is logical database 0 — the PRIMARY stack's. Passing that would ask for a
# linked worktree's database on the primary's Redis database, match nothing, and
# clean up nothing, silently: the same shape of miss this function exists to
# close.
# The DSN match ends at a WORD BOUNDARY, never mid-value. `margince` is a prefix
# of every `margince_dev_<slug>`, so a substring test run from the primary
# worktree matches every linked worktree's servers — and the primary is the one
# whose cleanup would then kill all of them at once.
stack_server_pids() { # dsn [redis_addr]
  local pid cmd
  for pid in $(pgrep -f 'bin/(api|worker)|exe/(api|worker)' 2>/dev/null || true); do
    [[ "$pid" == "$$" ]] && continue
    cmd=$(ps -o command= -p "$pid" 2>/dev/null || true)
    [[ "$cmd" == *"--dsn $1 "* || "$cmd" == *"--dsn $1" ]] || continue
    [[ -n "${2:-}" && "$cmd" != *"--redis $2 "* && "$cmd" != *"--redis $2" ]] && continue
    echo "$pid"
  done
}

# The dev Redis serves 81 logical databases (docker-compose.dev.yml): 0 is the
# primary worktree's stack and 65..80 are these per-worktree stacks. The
# integration lane leases its databases on its own server, redis-test.
DEV_REDIS_DB_MIN=65
DEV_REDIS_DB_MAX=80

# read_registry SLUG — what every OTHER recorded stack holds, and what this slug
# already holds itself. Sets TAKEN_DBS / TAKEN_PORTS (space-separated) and
# MINE_DB / MINE_PORT.
#
# Globals rather than stdout because there are four answers, and a caller that
# had to parse one string is the place the four would drift apart.
read_registry() { # slug
  local want="$1" root state_file other REDIS_DB FE_PORT
  root="$(dev_state_root)"
  TAKEN_DBS=''; TAKEN_PORTS=''; MINE_DB=''; MINE_PORT=''
  for state_file in "$root"/*/env; do
    [[ -f "$state_file" ]] || continue
    other="$(basename "$(dirname "$state_file")")"
    REDIS_DB=''; FE_PORT=''
    # source-ok: a recorded stack state file, assignments only
    # shellcheck disable=SC1090
    . "$state_file"
    if [[ "$other" == "$want" ]]; then
      # A database recorded outside the block is not ours to reclaim: a stack
      # takes its database from the block and from nowhere else.
      if [[ -n "$REDIS_DB" ]] \
        && (( REDIS_DB >= DEV_REDIS_DB_MIN && REDIS_DB <= DEV_REDIS_DB_MAX )); then
        MINE_DB="$REDIS_DB"
      fi
      MINE_PORT="$FE_PORT"
      continue
    fi
    [[ -n "$REDIS_DB" ]] && TAKEN_DBS="${TAKEN_DBS}${TAKEN_DBS:+ }${REDIS_DB}"
    [[ -n "$FE_PORT" ]] && TAKEN_PORTS="${TAKEN_PORTS}${TAKEN_PORTS:+ }${FE_PORT}"
  done
  return 0
}

# The lowest Redis database no recorded stack holds. Refuses rather than
# wrapping: a 17th concurrent stack is a situation to notice, not to paper over,
# and doubling up is the silent failure this mechanism exists to prevent.
pick_free_db() { # → a free Redis logical database, or non-zero
  local db t used
  for (( db = DEV_REDIS_DB_MIN; db <= DEV_REDIS_DB_MAX; db++ )); do
    used=0
    for t in $TAKEN_DBS; do [[ "$t" == "$db" ]] && { used=1; break; }; done
    (( used )) || { printf '%s' "$db"; return 0; }
  done
  return 1
}

# A port is free when no recorded stack claims it AND nothing is listening on
# either half of the pair. The listener check is not redundant: the registry
# knows only about OUR stacks, so a foreign process on a port would otherwise be
# handed out, bind would fail, and wait_ready would then poll that foreign
# server and report this stack ready.
pick_free_port() { # → a free frontend port, or non-zero
  local port t used
  for (( port = DEV_FE_PORT_MIN; port <= DEV_FE_PORT_MAX; port++ )); do
    used=0
    for t in $TAKEN_PORTS; do [[ "$t" == "$port" ]] && { used=1; break; }; done
    (( used )) && continue
    [[ -n "$(port_listeners "$port")" ]] && continue
    [[ -n "$(port_listeners "$(( port + DEV_API_PORT_OFFSET ))")" ]] && continue
    printf '%s' "$port"
    return 0
  done
  return 1
}

# claim_stack SLUG — reserve this slug's Redis database and port pair, and
# RECORD the reservation before anything binds.
#
# Recording inside the lock is the load-bearing part. The old code wrote its
# state file only once the servers were up, so two `make dev` runs a second
# apart both read "nothing is taken" and both picked the same database. A claim
# that is invisible until the stack is running is not a claim.
claim_stack() { # slug → "<redis_db> <fe_port>"
  local want="$1" root lock waited=0 db port
  root="$(dev_state_root)"
  lock="${root}/.claim.lock"
  mkdir -p "$root"
  # mkdir is the atomic primitive here. A stale lock from a killed run would
  # wedge every later start, so the wait is bounded and then breaks it.
  until mkdir "$lock" 2>/dev/null; do
    (( waited++ >= 50 )) && { rm -rf "$lock"; continue; }
    sleep 0.1
  done
  trap 'rm -rf "'"$lock"'"' RETURN

  read_registry "$want"
  db="$MINE_DB"; port="$MINE_PORT"
  if [[ -z "$db" ]]; then
    db="$(pick_free_db)" || {
      echo "FAIL: every Redis database ${DEV_REDIS_DB_MIN}..${DEV_REDIS_DB_MAX} is claimed by another dev stack." >&2
      echo "  Stop one (make dev-stop DEV_SLUG=<slug>), or clear them all with 'make dev-sweep'." >&2
      return 1
    }
  fi
  if [[ -z "$port" ]]; then
    port="$(pick_free_port)" || {
      echo "FAIL: no free port pair in ${DEV_FE_PORT_MIN}..${DEV_FE_PORT_MAX}." >&2
      echo "  Stop a stack (make dev-stop DEV_SLUG=<slug>), or clear them all with 'make dev-sweep'." >&2
      return 1
    }
  fi
  # Whether this slug ALREADY had a started stack recorded. `make dev` run again
  # in a worktree whose stack is up reaches here, reclaims its own numbers, and
  # then fails the port check further down — at which point the release must not
  # delete the entry, because those pids are a live stack that dev-stop still has
  # to find. Reclaiming must also not overwrite the record with a pid-less one.
  # An entry that already describes a started stack is returned as-is: rewriting
  # it would replace live pids with a pid-less reservation, and dev-stop would
  # then have nothing to kill.
  if grep -q '^BACKEND_PID=[0-9]' "${root}/${want}/env" 2>/dev/null; then
    # A started stack whose database left the block cannot be handed a new one
    # here: this path returns without writing, so the number would be recorded
    # nowhere and the next overlapping start would pick it again.
    if [[ -z "$MINE_DB" ]]; then
      echo "FAIL: this worktree's stack is on a Redis database outside ${DEV_REDIS_DB_MIN}..${DEV_REDIS_DB_MAX}," >&2
      echo "  the block dev stacks take their databases from." >&2
      echo "  Stop it and start it again: make dev-stop && make dev" >&2
      return 1
    fi
    printf '%s %s' "$db" "$port"
    return 0
  fi
  # Nor one another `make dev` is still starting. Two runs that overlap before
  # either writes its pids would otherwise both rewrite this file, and whichever
  # wrote last would own it — so the one that then failed its port check released
  # the claim the other was booting against.
  local holder=''
  if [[ -f "${root}/${want}/env" ]]; then
    holder=$(
      STARTER_PID=''
      # source-ok: a recorded stack state file, assignments only
      # shellcheck disable=SC1090
      . "${root}/${want}/env"
      printf '%s' "${STARTER_PID:-}"
    )
  fi
  # A live process that is actually one of THESE. still_ours identifies a running
  # SERVER, by the margince connection string on its command line, and a starter
  # is a shell running this script — it carries neither, so still_ours rejected
  # the very launcher this guard exists to notice. A bare `kill -0` is the other
  # wrong answer: pids are recycled, and it would refuse every later `make dev`
  # for this slug once an unrelated process inherited the number.
  if [[ -n "$holder" && "$holder" != "$STACK_STARTER_PID" ]] && is_dev_launcher "$holder"; then
    echo "FAIL: another 'make dev' (pid ${holder}) is already starting the '${want}' stack. Wait for it, or stop it with 'make dev-stop'." >&2
    return 1
  fi

  mkdir -p "${root}/${want}"
  # STARTER_PID is who is booting this stack. release_unconfirmed_stack reads it
  # so a run that loses the port race cannot delete a claim another run is still
  # starting against. It is overwritten by the final state write.
  printf 'SLUG=%s\nFE_PORT=%s\nAPI_PORT=%s\nREDIS_DB=%s\nSTARTER_PID=%s\n' \
    "$want" "$port" "$(( port + DEV_API_PORT_OFFSET ))" "$db" "$STACK_STARTER_PID" \
    >"${root}/${want}/env"
  printf '%s %s' "$db" "$port"
}

if [[ -z "$slug" ]]; then
  # Fixed, not claimed: :8080 and Redis db 0 belong to the primary worktree by
  # construction, and both claim ranges start above them.
  fe_port=8080
  api_port=18080
  redis_db=0
  # Nothing was claimed, but something may already be RUNNING — and a second
  # `make dev` that fails its port check must leave the first one's state file
  # alone, or `make dev-stop` has nothing left to stop it by.
  STACK_CLAIM_PREEXISTING=0
  if [[ "$cmd" == "up" ]] && stack_already_up; then
    take_down_running_stack
    # ASKED AGAIN, because the answer changed: what the takedown removed is no
    # longer a stack this run did not start, and the record is now this run's to
    # release if the boot fails. Anything that SURVIVED it still is, and the flag
    # keeps its own job for exactly that residue — a process wedged past TERM and
    # KILL is rare and is precisely when the failed-boot cleanup must not delete
    # the record naming it.
    if stack_already_up; then
      STACK_CLAIM_PREEXISTING=1
    fi
  fi
elif [[ "$cmd" == "up" ]]; then
  # Assign first, THEN read: `read … <<<"$(claim_stack)"` reports read's status,
  # not the claim's, so a refused claim printed its FAIL and the stack carried on
  # with an empty port and an api listening on :10000.
  #
  # ALIVE, not merely recorded. A crashed stack leaves its pids in the file, and
  # treating that as a live claim would disable the release for every later failed
  # boot — the stale reservation then holds a port and a Redis database forever.
  #
  # Asked in THIS shell, not inside claim_stack: that runs in a command
  # substitution, which is a subshell, so a variable it sets never reaches here.
  # The first version set it in there and the release read the default — deleting
  # the pids of a stack that was still running.
  STACK_CLAIM_PREEXISTING=0
  if stack_already_up; then
    take_down_running_stack
    # The same second ask as the primary path above, for the same residue.
    if stack_already_up; then
      STACK_CLAIM_PREEXISTING=1
    fi
  fi
  export STACK_STARTER_PID=$$
  claimed="$(claim_stack "$slug")" || exit 1
  read -r redis_db fe_port <<<"$claimed"
  api_port=$(( fe_port + DEV_API_PORT_OFFSET ))
else
  # stop and sweep READ; only `up` claims. Claiming here would mint a reservation
  # for a stack nobody asked to start, and then the caller would tear it down
  # again — a write on the path whose whole job is to clean up.
  read_registry "$slug"
  redis_db="${MINE_DB:-0}"
  fe_port="${MINE_PORT:-0}"
  api_port=$(( fe_port == 0 ? 0 : fe_port + DEV_API_PORT_OFFSET ))
fi

# EVERY `up` arms the same cleanup, claimed or not. A reservation that outlives a
# failed boot holds its port and Redis database against every later stack until
# somebody sweeps by hand, and nothing says so — the next `make dev` in a fresh
# worktree just gets a higher number, and the block runs out sixteen stacks
# early. The primary stack reserves neither and still leaves an api or a vite
# holding :8080 the same way, which is why it is armed here rather than in the
# branch that claims.
#
# Disarmed only when the stack is CONFIRMED up, which is after its own readiness
# probe rather than at the state write before it. Below that point every exit —
# a readiness failure, a bad DSN, a Ctrl-C — goes through the release, so no
# failure path spells a kill of its own: one cleanup, and it is the one that
# follows TERM with KILL.
if [[ "$cmd" == "up" ]]; then
  stack_recorded=0
  trap 'release_unconfirmed_stack' EXIT
fi
REDIS_ADDR="localhost:${REDIS_PORT}/${redis_db}"

dev_owner_url="$(with_database "$OWNER_DSN" "$db")"
dev_app_url="$(with_database "$APP_DSN" "$db")"

# The owner DSN reaches cmd/migrate through the environment rather than argv (it
# carries a password, and argv is world-readable), but it is assigned PER COMMAND
# below — never exported here. Only migrations and the api's separate
# custom-field schema pool need it; the worker and frontend do not. The api's
# ordinary pool still connects as margince_app: runtime DDL belongs to the
# governed custom-field engine, not to ordinary record writes.

# psql is NOT a host requirement (hosts need Go + Docker only): every ad-hoc
# SQL statement runs inside the compose postgres container, the same way
# `make db-init` applies scripts/db-init.sql.
#
# WHICH container is resolved from the DSN's own port, not from the compose
# project. docker-compose.dev.yml pins `name: margince`, so every checkout
# on one machine resolves to the same project and `compose exec` lands in
# whichever brought the stack up first — while the api, the worker and the
# migrator connect through this DSN. Two ways to name one database, and when
# they diverged nothing said so: a seed ran against another checkout's postgres.
psql_owner() { # db [psql args…] — SQL via args or stdin
  local db="$1"; shift
  scripts/dev-psql.sh "$(dsn_port "$OWNER_DSN")" "$db" "$@"
}

# dsn_port is the host port a postgres URL names, or 5432 when it names none —
# the port postgres itself defaults to, so a DSN written without one resolves
# the container it would actually reach.
#
# A BRACKETED IPv6 authority is taken apart first. `postgres://u:p@[::1]/db`
# has colons inside the host, so the generic "text after the last colon" read
# answers `1]` — a port nothing publishes, and a resolution failure for a DSN
# that is perfectly well formed.
dsn_port() { # dsn
  local hostport="${1#*@}"
  # Everything after the authority, in the three ways a URL can start it: a
  # path, a query, or a fragment. A DSN with no database but with parameters —
  # postgres://u:p@host:5432?sslmode=disable — would otherwise read its port as
  # `5432?sslmode=disable`, which nothing publishes.
  hostport="${hostport%%/*}"
  hostport="${hostport%%\?*}"
  hostport="${hostport%%#*}"
  case "$hostport" in
  \[*\]:*) printf '%s\n' "${hostport##*:}" ;;
  \[*\]) printf '5432\n' ;;
  *:*) printf '%s\n' "${hostport##*:}" ;;
  *) printf '5432\n' ;;
  esac
}

# Tag every line with the process that wrote it. api, worker and Vite all append
# to one log, and once their output interleaves there is no way to recover which
# one said what — a worker sync failure reads exactly like an api request error.
#
# At debug level the tag and the severity are ALSO coloured in the file itself,
# so a plain `tail -f` on it is readable without going through `make dev-logs`.
# That is deliberately limited to debug: colour in a file is escape codes in
# `grep` output, and a normal info-level run keeps the file clean. Debug is
# already the "I am staring at this log" mode, and it is where the job queue's
# heartbeat makes an uncoloured tail hardest to read.
#
# Callers pipe through this with process substitution — `cmd > >(log_as api)`,
# never `cmd | log_as api` — because a pipeline makes $! the LAST command in it,
# and this script's $! must stay the server's own pid or dev-stop kills an awk
# instead of the api.
log_colour=0
[[ "${MARGINCE_LOG_LEVEL:-info}" == "debug" ]] && log_colour=1

# effective_flag KEY — what the api will see for a boolean key, printed as
# "true", "false", or "" when neither file names it (the compiled default).
#
# The dev file is consulted first because it is the --config-file, the winning
# layer, and a key it names decides even when it names `false`. Both files are
# grepped rather than parsed: this is a status line, and a shell YAML parser
# would be a second implementation of the loader that could disagree with it.
# seeded_ai_routing — print a config file's `seeds.ai_routing` subtree, comments
# stripped, or nothing if the file does not declare one.
#
# Scoped by INDENTATION rather than grepped whole-file: `provider:` appears under
# other sections too (a connector names one), and a flat grep would report a
# provider this stack never binds and then demand a key for it. A missing file is
# not an error — most of the callers' inputs are optional by design.
seeded_ai_routing() { # path
  [[ -f "$1" ]] || return 0
  sed 's/#.*//' "$1" | awk '
    /^[[:space:]]*ai_routing:[[:space:]]*$/ && !inblk { inblk = 1; base = match($0, /[^[:space:]]/); next }
    inblk {
      if ($0 ~ /^[[:space:]]*$/) { next }
      if (match($0, /[^[:space:]]/) <= base) { inblk = 0; next }
      print
    }
  '
}

effective_flag() { # key
  local key=$1 f value
  for f in "$dev_cfg" "$deploy_cfg"; do
    [[ -f "$f" ]] || continue
    value=$(grep -E "^[[:space:]]+${key}:[[:space:]]*(true|false)[[:space:]]*$" "$f" \
      | tail -1 | sed -E 's/.*:[[:space:]]*//; s/[[:space:]]*$//')
    if [[ -n "$value" ]]; then
      printf '%s' "$value"
      return
    fi
  done
}

log_as() { # role — tag each line of stdin and append to $log
  devlog_awk -v mode=tag -v role="$1" -v colour="$log_colour" \
    -f "${repo_root}/scripts/lib/devlog.awk" >>"$log"
}

# fail_exited_during_boot role pid consequence — say that role died, show the
# last lines it wrote, and exit. A boot refusal is the process's final output,
# so the tail of its own lines is where the reason is.
fail_exited_during_boot() {
  local role="$1" pid="$2" consequence="$3" status=0
  wait "$pid" 2>/dev/null || status=$?
  # The log is written by a separate awk that drains the dead process's pipe;
  # reading the file the instant the process is reaped can miss its last line.
  sleep 1
  echo "FAIL: $label $role exited during boot (status $status) — $consequence" >&2
  echo "  The last lines it wrote:" >&2
  awk -v mode=view -v role="$role" -v colour=0 -f "${repo_root}/scripts/lib/devlog.awk" "$log" \
    | tail -n 15 | sed 's/^/    /' >&2
  echo "  All of it: make dev-logs${slug:+ DEV_SLUG=$slug} ROLE=$role" >&2
  echo "    ${log}" >&2
  exit 1
}

# still_running pid grace_s — the readiness check for a process that serves no
# port. The api and the FE are probed over HTTP; the worker answers nothing, so
# the only thing that can be asked about it is whether it is still there.
#
# It is asked because the worker's failure mode is exiting DURING boot — a
# config it refuses, a provider key it needs, a bus it cannot reach — and the
# grace period is what separates that from a process that is simply slow to
# settle.
#
# One sample proves only that the process existed at that instant, so the caller
# asks TWICE: once with a grace period right after launch, and once with
# grace_s 0 after the FE readiness probe has spent real time, immediately before
# the banner claims the worker is running. grace_s 0 skips the loop and takes
# the single sample below.
#
# A worker that dies after that last sample is a different problem, and not one
# a start-up script can watch for.
still_running() {
  local pid="$1" grace="$2"
  for _ in $(seq 1 "$grace"); do
    kill -0 "$pid" 2>/dev/null || return 1
    sleep 1
  done
  kill -0 "$pid" 2>/dev/null
}

# A stack that outlives the shell that started it is the worst failure mode this
# script has: an api from an earlier branch keeps answering while Vite serves the
# code you just wrote, and the app breaks in ways that look exactly like your bug.
# So a bare `make dev` does not merely check its own two ports — it claims the
# machine: every margince server process, every recorded stack, and every
# leftover per-slug database goes, and the one stack that remains is this one on
# :8080 against `margince`. `DEV_SLUG` keeps its escape hatch (it sweeps
# nothing, so an isolated env survives until the next bare `make dev`).


# Margince server processes anywhere on this machine, not just this checkout: a
# second worktree's api on :8081 owns a different database and is exactly the
# ghost this sweep exists to remove. Matched on the binary name AND a margince
# connection string, so an unrelated program called `api` is never touched.
margince_server_pids() {
  local pid cmd
  for pid in $(pgrep -f 'bin/(api|worker)|exe/(api|worker)' 2>/dev/null || true); do
    [[ "$pid" == "$$" ]] && continue
    cmd=$(ps -o command= -p "$pid" 2>/dev/null || true)
    [[ "$cmd" == *margince* ]] && echo "$pid"
  done
}

# Vite resolves out of <repo>/frontend/node_modules, so its command line carries
# the worktree path — that is what distinguishes our dev server from any other
# Vite project the developer happens to be running.
vite_pids() {
  local pid cmd root roots=()
  # EVERY worktree of this repository, enumerated. Each resolves vite out of its
  # own node_modules, so its command line carries its own path — matching on this
  # checkout's root found only our own, and `make dev-sweep` promises to clear the
  # machine. Deriving a parent directory from the git common dir was no better: a
  # linked worktree can live anywhere, not only beside its siblings.
  while IFS= read -r root; do
    [[ -n "$root" ]] && roots+=("$root")
  done < <(git worktree list --porcelain | awk '/^worktree /{print substr($0, 10)}')
  for pid in $(pgrep -f 'vite' 2>/dev/null || true); do
    [[ "$pid" == "$$" ]] && continue
    cmd=$(ps -o command= -p "$pid" 2>/dev/null || true)
    for root in "${roots[@]}"; do
      # "$root/" — with the separator. A bare substring match sweeps an unrelated
      # project living at <root>-scratch, whose path merely starts with ours.
      if [[ "$cmd" == *"$root/"* ]]; then
        echo "$pid"
        break
      fi
    done
  done
}



sweep_stacks() { # kill every margince dev stack: recorded, orphaned, or foreign
  local victims=() pids p port state_file entry_db
  local SLUG BACKEND_PID FE_PID WORKER_PID API_PORT FE_PORT
  # 1. Every stack this script ever recorded — its own pids and its own ports.
  #    The locals above shadow what the state file sets, so sourcing one cannot
  #    leak a stale pid into the rest of the run.
  for state_file in "$(dev_state_root)"/*/env; do
    [[ -f "$state_file" ]] || continue
    SLUG=''; BACKEND_PID=''; FE_PID=''; WORKER_PID=''; API_PORT=''; FE_PORT=''
    # source-ok: a recorded stack state file, assignments only
    # shellcheck disable=SC1090
    . "$state_file"
    # THIS ENTRY'S database, not the invocation's. Every recorded stack has its
    # own — that is what the slug names — and asking still_ours with the sweeping
    # run's `db` answers about a stack nobody is sweeping: every other slug's
    # processes read as not-ours and survive a sweep that promises to clear the
    # machine.
    entry_db="margince"
    [[ -n "$SLUG" ]] && entry_db="margince_dev_${SLUG}"
    for p in "$BACKEND_PID" "$FE_PID" "$WORKER_PID"; do
      [[ -n "$p" ]] && still_ours "$p" "$entry_db" && victims+=("$p")
    done
    for port in "$API_PORT" "$FE_PORT"; do
      [[ -n "$port" ]] || continue
      for p in $(port_listeners "$port"); do victims+=("$p"); done
    done
  done
  # 2. Orphans whose state file is gone, and stacks from other checkouts.
  for p in $(margince_server_pids) $(vite_pids); do victims+=("$p"); done
  # 3. Anything at all holding the ports this stack is about to bind — a foreign
  #    process on :8080 loses the port rather than silently shadowing the api.
  for port in "$api_port" "$fe_port"; do
    for p in $(port_listeners "$port"); do victims+=("$p"); done
  done

  # Deduplicate: the same pid legitimately arrives from several sources.
  pids=$(printf '%s\n' "${victims[@]+"${victims[@]}"}" | grep -E '^[0-9]+$' | sort -u || true)
  if [[ -n "$pids" ]]; then
    # shellcheck disable=SC2086
    kill_pids $pids
    echo "dev: swept $(printf '%s\n' $pids | wc -l | tr -d ' ') stray process(es) from earlier stacks"
  fi
  rm -rf "$(dev_state_root)"/*
}

# ensure_infra brings the containers up QUIETLY, and says everything if it fails.
#
# `make db-up >/dev/null` is not quiet: compose writes its per-container progress
# to stderr, so a lane that calls this between runs prints nine lines of
# "Container margince-redis-1 Healthy" around every one of them and buries its
# own output. Redirecting stderr as well would be the other mistake — an
# infrastructure failure here is the reason every statement after it fails, and
# swallowing it leaves a caller reading a psql error about a database that was
# never reachable.
#
# A Postgres still recovering after a restart fails compose's --wait as
# "unhealthy" and is healthy again within a minute, so only that answer is
# tried again, for that minute, before it is reported.
infra_retry_count=6 infra_retry_pause=10
# How long the boot waits for the api through Vite's proxy once Vite serves its
# page. The api itself is already ready by then, so this covers Vite alone.
fe_proxy_wait=30
ensure_infra() {
  local out tries=0
  require_docker_compose || exit 1
  until out="$(make db-up 2>&1)"; do
    if grep -q 'is unhealthy' <<<"$out" && ((tries < infra_retry_count)); then
      ((tries > 0)) || echo "dev: a container is not healthy yet; trying again for up to $((infra_retry_count * infra_retry_pause))s" >&2
      tries=$((tries + 1))
      sleep "$infra_retry_pause"
      continue
    fi
    printf '%s\n' "$out" | tail -n 15 >&2
    echo "FAIL: the dev infrastructure could not be brought up" >&2
    if grep -q 'is unhealthy' <<<"$out"; then
      echo "  A container stayed unhealthy. Its own log says why: docker ps -a, then docker logs <container>" >&2
    fi
    exit 1
  done
}

# flush_slug_redis DB — empty a slug's own Redis database when --fresh rebuilds
# its Postgres one. What the old database left there is stale, and the auth
# limiters' counts are the part that bites: they key on the client IP, every
# boot's seed redeems two set-password links from ::1, and the limit is 30 an
# hour, so a lane that boots once per scenario was refused on the sixteenth.
# Only a claimed database: db 0 is the primary stack's, and nothing outside the
# claimed block belongs to a slug.
flush_slug_redis() { # redis_db
  local redis_db="$1" container
  if (( redis_db < DEV_REDIS_DB_MIN || redis_db > DEV_REDIS_DB_MAX )); then
    echo "FAIL: --fresh will not flush Redis database ${redis_db}: it is outside the dev block ${DEV_REDIS_DB_MIN}..${DEV_REDIS_DB_MAX}" >&2
    return 1
  fi
  container="$(dev_redis_container "$REDIS_PORT")" || return 1
  docker exec "$container" redis-cli -n "$redis_db" FLUSHDB >/dev/null
}

drop_stray_dev_dbs() { # every margince_dev_<slug> database an isolated env left behind
  local strays
  strays=$(psql_owner postgres -tAc \
    "SELECT datname FROM pg_database WHERE datname LIKE 'margince\\_dev\\_%'" 2>/dev/null | tr -d '\r' || true)
  [[ -n "$strays" ]] || return 0
  while read -r stray; do
    [[ -n "$stray" ]] || continue
    # WITH (FORCE) terminates a connection the just-killed process has not
    # finished closing; the shared `margince` and the test lane's
    # margince_test* / margince_it_* namespaces never match this pattern.
    # </dev/null is load-bearing: psql_owner runs `docker compose exec -T`,
    # which would otherwise swallow the rest of this loop's input and drop
    # exactly one database however many are stray.
    psql_owner postgres -c "DROP DATABASE IF EXISTS \"${stray}\" WITH (FORCE)" >/dev/null 2>&1 </dev/null || true
    echo "dev: dropped stray database ${stray}"
  done <<<"$strays"
}

case "$cmd" in
up)
  if [[ "$slug" =~ ^fictional-demo-(en|de|vi)- && ( "$MARGINCE_BLOBSTORE_BUCKET" != "$(dev_bucket_for_slug "$slug")" || "$MARGINCE_BLOBSTORE_ENDPOINT" != localhost:29000 ) ]]; then
    echo "A fictional edition needs its own local bucket. Remove the storage overrides before starting it." >&2
    exit 1
  fi
  # `make dev` starts THIS worktree's stack and touches nobody else's. It used
  # to sweep the machine first — every margince process, every recorded stack,
  # every per-slug database — which made one engineer's routine command destroy
  # every parallel session's stack, including the one another agent was
  # mid-test against. The sweep is now `dev-sweep`, asked for by name.
  #
  # A bound port must still stop the boot: binding would fail silently and
  # wait_ready would then read "ready" off the OLD server. (Vite without
  # --strictPort would not even fail — it would walk to a port we never poll.)
  # A stack that boots onto a full disk fails as Postgres being unreachable,
  # which reads as the database being broken rather than the machine being out
  # of room (lib-diskspace.sh).
  require_disk_headroom "a dev stack" || exit 1
  for _p in "$api_port" "$fe_port"; do
    if [[ -n "$(port_listeners "$_p")" ]]; then
      echo "FAIL: port :${_p} already in use — is $label already running?" >&2
      echo "  Stop it:                      make dev-stop${slug:+ DEV_SLUG=$slug}" >&2
      echo "  Or clear every stack here:    make dev-sweep" >&2
      exit 1
    fi
  done
  # The FE runs via `pnpm exec vite`, which needs node_modules.
  if [[ ! -d frontend/node_modules ]]; then
    echo "FAIL: frontend/node_modules missing — run 'make install' (or 'cd frontend && pnpm install') before 'make dev'." >&2
    exit 1
  fi
  mkdir -p "$rundir"
  : > "$log"
  echo "$label → db=$db api=:$api_port fe=:$fe_port (logs: $log)"
  echo "Development extensions enabled; checks and generation keep the same selection."
  warn_wsl_mounted_checkout "$PWD"
  # On the console, not in the log: a failure here leaves nothing to tail.
  ensure_infra
  {
    echo "=== db ==="
    # --fresh means "the install a first customer gets": drop the database
    # and let the migrations and the bootstrap rebuild it. Deliberately not
    # the default — a restart to pick up a backend change must not cost the
    # records you were half-way through creating.
    if [[ "$fresh" == "1" ]]; then
      # psql_owner always talks to the COMPOSE Postgres, while the migration
      # below connects through OWNER_DSN. Point that elsewhere and --fresh
      # would erase one database and migrate another; refuse rather than
      # rebuild something the caller never named.
      if [[ "$OWNER_DSN" != "$COMPOSE_OWNER_DSN" ]]; then
        # The DSN itself is never echoed: it carries a password, and this
        # branch exists precisely because the caller supplied a real one.
        echo "FAIL: --fresh rebuilds the compose Postgres, but OWNER_DSN points somewhere else — drop that database yourself, then run make dev" >&2
        exit 1
      fi
      psql_owner postgres -c "DROP DATABASE IF EXISTS \"${db}\" WITH (FORCE)" </dev/null
      psql_owner postgres -c "CREATE DATABASE \"${db}\"" </dev/null
      psql_owner postgres -v ON_ERROR_STOP=1 <scripts/db-init.sql
      [[ -z "$slug" ]] || flush_slug_redis "$redis_db"
    fi
    # The base `margince` db already exists (db-up + db-init); only a slugged
    # env needs its own database created.
    [[ -n "$slug" ]] && psql_owner postgres -c "CREATE DATABASE \"${db}\"" 2>&1 || true
    # The composed workspace (ADR-0120): materialize build/composition/
    # and build the role binaries against it, so an enabled extension set
    # under extensions/ reaches the dev stack; vanilla composes empty.
    #
    # gen-composition runs BEFORE the migration, not after it as it used to.
    # cmd/migrate applies each enabled unit's migrations from the composed
    # set, so it needs the same workspace cmd/api is built against — and it
    # needs it to be current. Migrating first and composing after would
    # migrate from a stale composition, or from none at all on a fresh
    # checkout; migrating under the ROOT workspace (which is what a bare
    # `go run` does) resolves the vanilla stub and applies zero extension
    # migrations, leaving a composed api booting over a database with none
    # of its extensions' tables.
    ( cd backend && GOWORK="$PWD/../go.work" go run ./tools/gen-composition -include-development )
    ( cd backend && MARGINCE_OWNER_DSN="$dev_owner_url" \
      GOWORK="$PWD/../build/composition/go.work" go run ./cmd/migrate up )
    echo "=== build api (once, before the readiness poll) ==="
    # ONE revision for both halves of the stack, so the api and the documents it
    # fetches can be compared exactly as they are in a deployed installation.
    # Overridable: setting MARGINCE_BUILD_REVISION before `make dev` is how the
    # skew path is exercised deliberately, since a matching pair proves only the
    # quiet case.
    ( cd backend && GOWORK="$PWD/../build/composition/go.work" \
        go build -ldflags "-X github.com/margince/margince/backend/internal/shared/buildinfo.Revision=${MARGINCE_BUILD_REVISION}" \
        -o ../bin/api ./cmd/api )
    echo "=== servers ==="
  } > >(log_as boot) 2>&1

  # The model binding is a stored setting, planted at bootstrap from
  # `seeds.ai_routing`; there is no routing file to seed any more. Which file
  # declares it decides which providers this stack binds, and the layering picks
  # the winner: the --config-file is read AFTER the base, so if
  # config/margince.dev.yaml declares the key it wins over the engineer's own
  # config/margince.yaml.
  #
  # Scanned only to choose between a real model and the offline fake below. The
  # binding itself is never read from a file by the api or the worker.
  routing_src="config/margince.yaml"
  dev_routing="$(seeded_ai_routing config/margince.dev.yaml)"
  if [[ -n "$dev_routing" ]]; then
    routing_src="config/margince.dev.yaml"
  fi

  # BYOK: the real model powers the /coldstart read-back when a cloud key is set,
  # the offline fake otherwise. The api resolves each provider's key from its
  # conventional variable (GEMINI_API_KEY / GEMINI_VERTEX_SA_JSON /
  # OPENAI_API_KEY / ANTHROPIC_API_KEY / OPENAI_COMPATIBLE_API_KEY /
  # TYPESAFE_API_KEY), in the environment or in .env.local through --env-file;
  # no key ever lands in a config file. read_env_local, at the top of this
  # file, has already given this shell the keys the scan below looks for.
  ai_fake=true
  # Real routing needs the key for EVERY cloud provider the routing file
  # actually binds — SelectBrain fails closed at boot on the first bound
  # provider whose env key is missing, so "any key present" is not enough
  # (e.g. an anthropic-only .env.local against the gemini-bound template
  # would refuse to start). Comments are stripped before scanning so the
  # template's commented alternatives don't count as bindings.
  # Quotes stripped before matching: `provider: "gemini"` is valid YAML, and a
  # pattern anchored on a bare word skipped it — which left bound_providers
  # empty, missing_keys empty, and real mode selected with no key at all.
  bound_providers=$(seeded_ai_routing "$routing_src" \
    | tr -d "\"'" \
    | grep -Eo 'provider:[[:space:]]*[a-z_]+' \
    | awk -F': *' '{print $2}' | sort -u || true)
  missing_keys=""
  for _p in $bound_providers; do
    _env=""
    case "$_p" in
      anthropic)         _env="ANTHROPIC_API_KEY" ;;
      openai)            _env="OPENAI_API_KEY" ;;
      gemini)            _env="GEMINI_API_KEY" ;;
      gemini_vertex)     _env="GEMINI_VERTEX_SA_JSON" ;;
      openai_compatible) _env="OPENAI_COMPATIBLE_API_KEY" ;;
      jev)               _env="TYPESAFE_API_KEY" ;;
    esac
    if [[ -n "$_env" && -z "${!_env:-}" ]]; then
      missing_keys="$missing_keys $_env"
    fi
  done
  # THREE outcomes, and collapsing the first two is how this lied: "no binding
  # declared" is not "every bound provider is satisfied", but both leave
  # missing_keys empty.
  #
  # The fake is kept in the first two cases rather than dropped. It is inert
  # against a servable stored binding — the api prefers what the database holds
  # — so passing it costs a bound installation nothing, and it is what makes the
  # AI surfaces answer at all when the binding is absent or unbuildable.
  if [[ -z "$bound_providers" ]]; then
    echo "dev: $routing_src declares no model binding, so the AI lanes answer from the offline fake. Declare one under seeds.ai_routing and \`make dev-fresh\`, or bind models under Settings -> AI on the running stack"
  elif [[ -n "$missing_keys" ]]; then
    echo "dev: $routing_src binds provider(s) whose key is not set (${missing_keys# }) — the AI lanes answer from the offline fake; set the key(s) in .env.local or rebind the provider in $routing_src"
  else
    # Every bound provider is satisfied, so the stored binding serves and the
    # fake never comes into play. It was planted from $routing_src at
    # BOOTSTRAP, so a database created before that file declared a binding still
    # has none — `make dev-fresh` re-runs the bootstrap, and Settings -> AI binds
    # a running stack without one.
    ai_fake=false
    echo "dev: the stored model binding serves the cold-start read-back (providers bound by $routing_src: $(echo $bound_providers | tr '\n' ' '))"
  fi
  # A default, never a flag: a flag outranks .env.local, and the Configuration
  # page would then name the command line for a choice the engineer made.
  if [[ -n "${MARGINCE_AI_FAKE:-}" ]]; then
    echo "dev: MARGINCE_AI_FAKE=${MARGINCE_AI_FAKE} is set, so it decides whether the offline fake stands in"
  fi
  [[ "$ai_fake" == false ]] || stack_default MARGINCE_AI_FAKE true

  # The dev keyvault seals connector credentials (IMAP app passwords, OAuth
  # refresh tokens). Export it unconditionally so `make dev` can connect an IMAP
  # mailbox with no Google OAuth app configured — the gmail branch below adds
  # only the OAuth-specific state key and base URLs.
  stack_default MARGINCE_KEYVAULT_ROOT_KEY "bWFyZ2luY2UtZGV2LW9ubHkta2V5dmF1bHQtcm9vdGs="

  # The SPA's own origin (:fe_port) is where a browser lands — the same origin
  # Gmail consent redirects to and, per DESIGN §5.1, the same origin an MCP
  # client is told to use (http://localhost:${fe_port}/mcp). Set
  # unconditionally, not just when Gmail is configured: cmd/api refuses to
  # boot with mcp.connector_enabled=true and no public base URL (the OAuth
  # audience and the advertised MCP resource must never come from the Host
  # header), so an engineer who flips that gate needs it with no Gmail env
  # vars in sight.
  # A tunnelled host (cloudflared quick tunnel) needs this to be the public
  # URL, not localhost, or the advertised MCP resource mismatches and OAuth
  # token exchange fails. A default, never a flag: a flag outranks .env.local,
  # so the tunnel URL set there would lose, or win with the page naming the
  # command line as its source.
  #
  # BOTH ROLES take it. The worker refuses to boot without a usable origin once
  # email or a Gmail app is wired (requireUsablePublicOrigin), and it is the
  # role that renders the links a recipient clicks — so a stack where only the
  # api carried this died at worker start, with `make dev` failing for anyone
  # whose .env.local configures Gmail and leaves MARGINCE_PUBLIC_BASE_URL at
  # its shipped empty default.
  stack_default MARGINCE_PUBLIC_BASE_URL "http://localhost:${fe_port}"

  # The OAuth connect transport, which mounts on the state key and the public
  # base URL ALONE — no vendor app in the environment. That is the whole point
  # of it: an installation registers its Google or Microsoft app through the
  # first-run platform step or Settings, and the transport is what lets a
  # mailbox then be connected against it.
  #
  # Exported unconditionally, and it used to be exported only inside the branch
  # below. A dev stack with no Gmail app in .env.local therefore mounted no
  # transport, so a stored app could never run its consent flow — and the
  # connect step reported "your company has not registered its Google app
  # yet" to somebody who had just registered one, because the roster could not
  # tell an unregistered app from an unusable deployment. Not a secret: a fixed
  # dev constant, overridden by .env.local where one is set.
  stack_default MARGINCE_CONNECTOR_STATE_KEY margince-dev-connector-state-key-0001

  # Gmail capture connector: when .env.local supplies a Google OAuth app, the
  # api serves its callback and the worker syncs. Absent it, `make dev` is
  # unchanged and the /connectors/gmail/* surface stays its declared 501.
  gmail_enabled=0
  if [[ -n "${MARGINCE_GMAIL_CLIENT_ID:-}" && -n "${MARGINCE_GMAIL_CLIENT_SECRET:-}" ]]; then
    gmail_enabled=1
    # The api (:api_port) is where the callback redirect_uri resolves. The
    # client id and secret reach both roles from .env.local through --env-file.
    stack_default MARGINCE_API_BASE_URL "http://localhost:${api_port}"
    echo "dev: gmail capture connector enabled (callback ${MARGINCE_API_BASE_URL}/v1/connectors/gmail/callback)"
  fi

  # The deployment configuration (A107/ADR-0061): the api bootstraps the demo
  # company itself at boot — no public provisioning endpoint exists. Seeded
  # ONCE into a gitignored config/margince.yaml from config/margince.example.yaml,
  # which holds only the workspace and the first admin, and then LEFT ALONE (create-if-missing / leave-if-exists) — so an engineer
  # can edit company details or runtime
  # posture (e.g. ai.capture_payloads for Layer-3 capture) and it persists across
  # restarts (it lives in config/, not the scratch rundir dev-stop clears).
  deploy_cfg="config/margince.yaml"
  dev_cfg="config/margince.dev.yaml"
  # The api and the worker read .env.local themselves; read_env_local seeded it.
  env_file_flag=()
  [[ -f .env.local ]] && env_file_flag=(--env-file .env.local)
  admin_pw_file="config/margince-admin-password"
  # The OPERATOR's password, which is deliberately not the one anybody signs in
  # with. A configured bootstrap requires the admin to replace it before the
  # account works at all, so this value's whole life is the first login;
  # `make seed-dev` performs that replacement and lands on the documented
  # demo-password-123. Making them the same string would hide the step that
  # every real configured installation has to take.
  if [[ ! -f "$admin_pw_file" ]]; then
    printf '%s' "${BOOTSTRAP_PASSWORD:-operator-supplied-first-password}" >"$admin_pw_file"
    chmod 600 "$admin_pw_file"
  fi
  if [[ ! -f "$deploy_cfg" ]]; then
    cp config/margince.example.yaml "$deploy_cfg"
    echo "dev: seeded $deploy_cfg from config/margince.example.yaml — edit it to change company/admin; copy a setting from config/margince.defaults.yaml to change it"
  fi
  # The dev posture's own differences — the Reset data button among them — live
  # in the TRACKED config/margince.dev.yaml, which the api and the worker read
  # as --config-file on top of the file above. They used to be appended here, which meant the most
  # destructive capability a dev stack has was armed by a heredoc no review ever
  # saw as a diff, in a file git does not track.
  # Report which deployment config the api + worker are using, and its AI
  # posture — mirrors the ai-routing line above so both configs are visible.
  #
  # Both keys are read the way the api reads them: the dev file first,
  # because it wins, and the base only for a key the dev file is silent about. A
  # status line that reported the base alone would contradict the running
  # process the moment anyone used the dev file for what it is for.
  if [[ "$(effective_flag capture_payloads)" == "true" ]]; then
    capture_note="ai.capture_payloads ON"
  else
    capture_note="ai.capture_payloads off"
  fi
  echo "dev: using $deploy_cfg (+ $dev_cfg) for the deployment config ($capture_note)"
  # An operator flipping mcp.connector_enabled needs to see that it took
  # effect — the gate is otherwise silent until a client actually tries it.
  if [[ "$(effective_flag connector_enabled)" == "true" ]]; then
    echo "dev: mcp.connector_enabled ON — connect a client at http://localhost:${fe_port}/mcp"
  else
    echo "dev: mcp.connector_enabled off"
  fi

  # THE FE STARTS FIRST, and the order is load-bearing rather than incidental.
  # The api reads its MCP App view documents from this origin at boot; started
  # after the api, it could never answer that read, and the advertised set is
  # frozen once the api gives up — so both views were permanently unadvertised
  # in every dev stack. Measured on a live run, not predicted.
  #
  # Nothing about vite needs the api first: the /v1 proxy resolves per request
  # (BACKEND_PORT is configuration, not a live dependency), so a request that
  # arrives before the api is up simply fails and is retried by the browser.
  #
  # `pnpm --dir frontend` keeps the cwd at the repo root, so $! is vite itself
  # (a `(cd … & )` subshell would capture the subshell, not the server).
  #
  # MARGINCE_COMPOSITION_FRONTEND is the runtime half of the composition alias,
  # and `make dev` must set it for the same reason it builds the api under the
  # composed GOWORK above: this stack IS the composed installation. Without it
  # the api served an enabled unit's routes while the SPA resolved the
  # empty-tree registry, so #/ext/<unit> answered "no extension named …" on the
  # one command the docs tell a developer to run — the whole frontend surface of
  # the tier was unreachable locally, and only the web image build set the variable.
  # Found by Task 14's UAT (F3).
  #
  # The directory is always present here: gen-composition runs in the boot
  # block above, and vanilla composes an empty registry rather than no file.
  # A rehearsal stays open for hours. Keep an independent bundle per edition
  # so the next build cannot replace the files that a presenter is using.
  vite_args=(--port "$fe_port" --strictPort)
  if [[ "$slug" =~ ^fictional-demo-(en|de|vi)-[a-z0-9-]+$ ]]; then
    MARGINCE_COMPOSITION_FRONTEND="$PWD/build/composition/frontend" \
      pnpm --dir frontend run build:bundle > >(log_as fe) 2>&1
    mkdir -p "$rundir/web"
    cp -R frontend/dist/. "$rundir/web/"
    vite_args=(preview --outDir "$rundir/web" "${vite_args[@]}")
  fi
  BACKEND_PORT="${api_port}" MARGINCE_BUILD_REVISION="${MARGINCE_BUILD_REVISION}" \
  MARGINCE_COMPOSITION_FRONTEND="$PWD/build/composition/frontend" \
    pnpm --dir frontend exec vite "${vite_args[@]}" > >(log_as fe) 2>&1 &
  fe_pid=$!
  if [[ "${vite_args[0]}" == preview ]]; then
    # The API reads the view documents only at startup.
    if ! wait_ready "http://localhost:${fe_port}/mcp-apps/digests.json" 30 "$fe_pid"; then
      echo "FAIL: the preview did not serve the MCP app documents" >&2
      exit 1
    fi
  fi

  # Run the compiled binary directly (not `go run`): it starts in <1s so the
  # poll window is real, and $be_pid is the actual server process for a clean
  # kill. Redis is the ONE shared instance. The api keeps its default inline
  # relay: it coexists with the worker's standalone relay (started below) —
  # outbox rows are claimed FOR UPDATE SKIP LOCKED, so two relays never
  # double-ship.
  MARGINCE_SCHEMA_DSN="$dev_owner_url" \
    ./bin/api --addr ":${api_port}" --dsn "$dev_app_url" --config "$deploy_cfg" --config-file "$dev_cfg" \
    "${env_file_flag[@]+"${env_file_flag[@]}"}" \
    --redis "${REDIS_ADDR}" > >(log_as api) 2>&1 &
  be_pid=$!

  # Vite comes down too on either failure, through the EXIT trap: it is started
  # BEFORE the api (the api reads its view documents from it), so it must not
  # be left holding the port for the next `make dev` to report as in use.
  ready=0
  wait_ready "http://localhost:${api_port}/readyz" 90 "$be_pid" || ready=$?
  if [[ "$ready" == 2 ]]; then
    fail_exited_during_boot api "$be_pid" "nothing is serving the app"
  elif [[ "$ready" != 0 ]]; then
    echo "FAIL: $label api did not become ready — see ${log}" >&2
    exit 1
  fi
  # No demo records: `make dev` brings up a COLD START — the installation the
  # api bootstrapped from the deployment config (one company, one admin
  # seat) and nothing else, so onboarding, empty states, and first-run flows are
  # what a developer sees by default. Demo data is an explicit opt-in step:
  # `make seed-dev` (API records + the FX/RBAC fixture) jumps over the cold
  # start on a stack that is already up.

  # The background process role (cmd/worker) always runs alongside the api in
  # dev: the standalone outbox relay (coexists with the api's inline relay —
  # rows are claimed FOR UPDATE SKIP LOCKED, so two relays never double-ship),
  # the Surface-B runner scheduler, and the retention / close-date / reconcile
  # sweeps AND the automation time-scan (the ONLY cg:workflows consumer + the
  # clock-trigger scheduler — without the worker, `make dev` fires no
  # automations at all, event- or clock-triggered). It gets the SAME config
  # surface as the api — the same MARGINCE_AI_FAKE (real cloud model when
  # .env.local set a BYOK key, else the offline fake, so its runner
  # matches the api), the same blobstore endpoint, and the same --env-file
  # (vault + Gmail secrets travel via the environment or that file, never CLI
  # flags). How often each pass runs and how often a
  # mailbox syncs are admin settings (Settings -> System health, Capture), so
  # a demo that wants a quicker mail poll sets it there.
  ( cd backend && GOWORK="$PWD/../build/composition/go.work" go build -o ../bin/worker ./cmd/worker ) > >(log_as boot) 2>&1
  ./bin/worker --dsn "$dev_app_url" --redis "${REDIS_ADDR}" \
    --config "$deploy_cfg" --config-file "$dev_cfg" \
    "${env_file_flag[@]+"${env_file_flag[@]}"}" > >(log_as worker) 2>&1 &
  worker_pid=$!
  # A dead worker is indistinguishable from a broken feature, which is what
  # makes it expensive: every queue-backed lane still ACCEPTS work, durably and
  # with no error, and simply never runs it. A record arrives, the row says
  # waiting, the timeline stays empty, and the obvious readings — a bad
  # signature, a broken drain, a bug in the pipeline — are all wrong and each
  # costs an afternoon to rule out. The stack has to say so itself, because the
  # only visible evidence is a process that is not in the list.
  if ! still_running "$worker_pid" 3; then
    fail_exited_during_boot worker "$worker_pid" "no queued job will ever run"
  fi
  if [[ "$gmail_enabled" == "1" ]]; then
    echo "  worker   background relay + Surface-B runner + time-scan + Gmail sync"
  else
    echo "  worker   background relay + Surface-B runner + automation time-scan running"
  fi

  # REDIS_DB is recorded because claim_redis_db reads it back: it is how this
  # slug reclaims its own index on a restart, and how the next slug knows the
  # index is spoken for.
  printf 'SLUG=%s\nAPI_PORT=%s\nFE_PORT=%s\nDB=%s\nREDIS_DB=%s\nBACKEND_PID=%s\nFE_PID=%s\nWORKER_PID=%s\nLOG=%s\n' \
    "$slug" "$api_port" "$fe_port" "$db" "$redis_db" "$be_pid" "$fe_pid" "$worker_pid" "$log" >"$state"
  ready=0
  wait_ready "http://localhost:${fe_port}/" 90 "$fe_pid" || ready=$?
  [[ "$ready" != 2 ]] || fail_exited_during_boot fe "$fe_pid" "the app has no dev server"
  # Vite serving its page does not prove its proxy to the api works, and
  # `make seed-dev` and `make verify-boot` reach the api only through that proxy.
  if [[ "$ready" == 0 ]]; then
    wait_ready "http://localhost:${fe_port}/readyz" "$fe_proxy_wait" "$fe_pid" || ready=$?
    [[ "$ready" != 2 ]] || fail_exited_during_boot fe "$fe_pid" "the app has no dev server"
    if [[ "$ready" != 0 ]]; then
      echo "FAIL: $label FE serves its page, but :${fe_port}/readyz does not answer through its proxy, which make seed-dev and make verify-boot use" >&2
      dev_explain_unready "$fe_port" "$api_port" "$slug" >&2
      exit 1
    fi
  fi
  if [[ "$ready" == 0 ]]; then
    # Asked AGAIN, because the first check only proved the worker was alive
    # three seconds in. The FE probe above has since spent real time, and a
    # worker whose boot fails later — a slow connection, a migration it waits
    # on — would otherwise be announced as running. This is the last moment
    # before the banner claims it, so it is the last chance to be honest about
    # it. A worker that dies after this point is a different problem and not
    # one a start-up script can watch for.
    if ! still_running "$worker_pid" 0; then
      fail_exited_during_boot worker "$worker_pid" "no queued job will ever run"
    fi
    # CONFIRMED up, and only here. This used to be set at the state write above,
    # which is before this probe — so an FE that never came ready left a claim
    # behind holding a port and a Redis database, while the script killed the
    # processes and exited 1.
    stack_recorded=1
    echo "$label ready"
    echo ""
    echo "  OPEN     http://localhost:${fe_port}"
    echo ""
    echo "  api      http://localhost:${api_port}  (also proxied at :${fe_port}/v1)"
    # Printed for a slugged stack only, and printed at all because a shared bus
    # is invisible until something goes missing: a reader debugging a consumer
    # needs to know which index to point redis-cli at.
    if [[ -n "$slug" ]]; then
      echo "  bus      redis db ${redis_db} on :${REDIS_PORT}  (this slug's own — events are not shared with other stacks)"
    fi
    # The only seat on a cold start is the bootstrap admin, and the deployment
    # config is where it is defined — read the address back from that file
    # rather than restating it, so an edited config prints the truth.
    admin_email="$(sed -n 's/^[[:space:]]*email:[[:space:]]*\(.*\)$/\1/p' "$deploy_cfg" | sed -n 1p)"
    echo "  login    ${admin_email} / $(cat "$admin_pw_file")  (bootstrap admin — cold start, no other data)"
    echo "  demo     make seed-dev  — adds the demo records + rep seats on top"
    # Name the reading tool, not just the file: the raw log interleaves three
    # processes, and `make dev-logs` is what makes that legible.
    echo "  logs     make dev-logs${slug:+ DEV_SLUG=$slug}  — coloured per process (ROLE=/LEVEL=/ALL=1 to filter)"
    echo "           ${log}"
    echo "  stop     make dev-stop${slug:+ DEV_SLUG=$slug}"
    echo "  mode     dev: no trial, fewer checks, for working on the code. As a customer runs it: make prod"
  else
    echo "FAIL: $label FE did not become ready in time — see ${log}" >&2
    # The api, vite and the worker all come down through the EXIT trap.
    exit 1
  fi
  ;;

stop)
  # This worktree's stack, and only it. `dev-sweep` is what clears the machine.
  if [[ -f "$state" ]]; then
    # source-ok: a recorded stack state file, assignments only
    # shellcheck disable=SC1090
    . "$state"
    # The same three places a restart looks in — stack_victims says why each one
    # is needed. One collector for both, so a hiding place found on one path is
    # never missing from the other.
    #
    # kill_pids, not a bare `kill`: TERM alone leaves a server that ignores it
    # standing after its record is gone, which is the orphan this is for.
    stopped=$(stack_victims)
    # shellcheck disable=SC2086
    [[ -n "$stopped" ]] && kill_pids $stopped
    rm -rf "$rundir"
    echo "stopped $label (freed :${API_PORT:-?} :${FE_PORT:-?})"
  else
    # No claim, which does not mean no processes: the record is what a crash or
    # an interrupted boot loses first, and its servers keep running against this
    # database with nothing left pointing at them. Ports are CLAIMED now rather
    # than derived from the slug, so there is nothing to guess at there — but the
    # DATABASE is the slug's, so the servers can still be named.
    # No Redis address: see stack_server_pids. Without a claim, REDIS_ADDR here
    # names logical database 0 whatever the slug, which is the primary stack's.
    orphans=$(stack_server_pids "$(with_database "$APP_DSN" "$db")" | sort -u || true)
    if [[ -n "$orphans" ]]; then
      # shellcheck disable=SC2086
      kill_pids $orphans
      echo "stopped $label ($(printf '%s\n' $orphans | wc -l | tr -d ' ') process(es) whose claim was gone)"
    else
      echo "no recorded stack for $label — nothing to stop"
    fi
  fi
  if [[ "$drop" == "1" ]]; then
    if [[ -z "$slug" ]]; then
      echo "refusing to drop the shared 'margince' database — pass DEV_SLUG=<slug> to drop an isolated env" >&2
    else
      # WITH (FORCE) (PG13+) terminates any lingering connection so the drop
      # doesn't fail on a slow-to-close api/vite child.
      psql_owner postgres -c "DROP DATABASE IF EXISTS \"${db}\" WITH (FORCE)" >/dev/null 2>&1 || true
      # And the snapshot beside it, if this stack ever took one. It is a copy of
      # the same stack's database and outlives it for no reason; left behind it
      # is a whole database's worth of disk that nothing will ever read, since
      # the next `snapshot` overwrites it anyway. `sweep --drop` already reaps it
      # through the margince_dev_% scan — this is the same rule for the stack
      # somebody drops by name.
      psql_owner postgres -c "DROP DATABASE IF EXISTS \"${db}_tmpl\" WITH (FORCE)" >/dev/null 2>&1 || true
      echo "dropped ${db}"
    fi
  fi
  ;;

sweep)
  # The machine-wide clear, now something you ask for by name. This used to be
  # what a bare `make dev` did on the way up, so the routine command was also
  # the destructive one.
  sweep_stacks
  echo "swept every dev stack on this machine"
  if [[ "$drop" == "1" ]]; then
    # db-up first: drop_stray_dev_dbs issues every statement through the compose
    # Postgres, so on a stopped stack it would connect to nothing, fail
    # silently, and leave the databases to reappear the moment infra started.
    ensure_infra
    drop_stray_dev_dbs
    echo "note: the shared 'margince' database is kept — DROP=1 removes only the per-slug ones" >&2
  fi
  ;;

snapshot)
  # Copy this stack's database to `<db>_tmpl`, so a caller that dirties the
  # world can put it back in about a second (the `restore` verb below) instead
  # of paying a migrate and a reseed for it.
  #
  # This is the shape the integration lanes already use — a migrated template
  # and CREATE DATABASE ... TEMPLATE, which is a file copy (scripts/lib-testdb.sh).
  # What is new here is snapshotting a SEEDED and signed-in world rather than a
  # migrated empty one, so a restore returns the records AND the credentials
  # minted against them.
  #
  # THE STACK MUST BE DOWN. Postgres refuses to copy a database that any session
  # is connected to, and the api's pool reconnects the instant it is terminated —
  # so a snapshot attempted against a running stack fails on a race rather than
  # on a rule, which is the confusing way to learn this.
  #
  # SESSIONS, not ports. This asked `port_listeners` about the api and the fe,
  # and the WORKER binds no port at all while connecting to the same database —
  # so a stack whose worker outlived a partial stop passed the check and then
  # failed inside CREATE DATABASE, which is precisely the confusing failure the
  # check exists to prevent. The precondition is "nothing is connected", so that
  # is what is asked, of the one authority on it.
  #
  # An autovacuum worker does not count: CREATE DATABASE ends one by itself. Not
  # client backends only: a WAL sender still makes the copy fail.
  ensure_infra
  sessions="$(psql_owner postgres -tAc \
    "SELECT count(*) FROM pg_stat_activity WHERE datname = '${db}' AND pid <> pg_backend_pid() AND backend_type <> 'autovacuum worker'" \
    </dev/null | tr -d '[:space:]')"
  if [[ "${sessions:-0}" != "0" ]]; then
    echo "FAIL: ${sessions} session(s) are still connected to ${db}, and Postgres cannot copy a" >&2
    echo "database a session is connected to. The worker holds one without binding a port, so a" >&2
    echo "stack can look stopped and not be." >&2
    echo "  Stop it first:  make dev-stop${slug:+ DEV_SLUG=$slug}" >&2
    exit 1
  fi
  psql_owner postgres -c "DROP DATABASE IF EXISTS \"${db}_tmpl\" WITH (FORCE)" </dev/null
  psql_owner postgres -c "CREATE DATABASE \"${db}_tmpl\" TEMPLATE \"${db}\"" </dev/null
  echo "dev: snapshotted ${db} → ${db}_tmpl"
  ;;

restore)
  # Put the database back exactly as the snapshot holds it, with the stack left
  # RUNNING: WITH (FORCE) closes the api's connections, the clone lands, and the
  # pool redials on its next query.
  #
  # A restore is safer for the api's in-memory state than the reseed it replaces,
  # which is the opposite of what one expects. A fresh seed mints new uuids for
  # every record, so anything the process had cached by id went stale; a clone is
  # byte-identical to the world the process was already looking at.
  ensure_infra
  if [[ -z "$(psql_owner postgres -tAc "SELECT 1 FROM pg_database WHERE datname = '${db}_tmpl'" </dev/null)" ]]; then
    echo "FAIL: no snapshot to restore — ${db}_tmpl does not exist." >&2
    echo "  Take one:  make dev-snapshot${slug:+ DEV_SLUG=$slug}   (with the stack stopped)" >&2
    exit 1
  fi
  psql_owner postgres -c "DROP DATABASE IF EXISTS \"${db}\" WITH (FORCE)" </dev/null
  psql_owner postgres -c "CREATE DATABASE \"${db}\" TEMPLATE \"${db}_tmpl\"" </dev/null
  ;;

query)
  # SQL from stdin against this stack's database, as its owner, tab-separated.
  # The e2e lane reads what a run left before the next restore takes it away.
  ensure_infra
  psql_owner "$db" -X -q -A -F $'\t' -P footer=off -v ON_ERROR_STOP=1
  ;;

*)
  echo "usage: dev.sh {up|stop|sweep|snapshot|restore|query} [slug] [--drop]" >&2
  exit 2
  ;;
esac
