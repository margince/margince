include ../scripts/composition-profile.mk

# Golden path: `make dev` boots everything; `make check` is the merge gate.

GO        ?= go
PG_PORT   ?= 15432
# The integration lanes' Postgres: postgres-test in docker-compose.dev.yml, in RAM.
TEST_PG_PORT ?= 15433
# The integration lanes' Redis: redis-test in docker-compose.dev.yml.
TEST_REDIS_PORT ?= 16380
DB_NAME   ?= margince

# The database THIS worktree's stack runs against, resolved by the same code
# scripts/dev.sh uses. SEPARATE from DB_NAME on purpose: DB_NAME also feeds
# db-wait, which runs before dev.sh has created the per-stack database and must
# target one that already exists. db-init runs in `postgres` whatever DB_NAME is.
#
# Lazy (`?=` makes a recursively expanded variable), so the git calls only happen
# for a target that reads it. Through a script reached by a RELATIVE path, because
# make hands a `$(shell …)` string to /bin/sh and an absolute checkout path
# containing an apostrophe breaks that quoting before the shell reaches anything. NO fallback to margince on failure: a failed
# resolution means an invalid DEV_SLUG or a worktree identity git could not answer
# for, and defaulting to the shared database there would point a linked worktree's
# psql at the primary's data — silently, which is the failure this exists to
# prevent. An empty name makes psql fail loudly instead.
# $(DEV_SLUG) is passed as an ARGUMENT, because a make-level override does not
# otherwise reach the resolver: `make seed-dev DEV_SLUG=alpha` sets a make
# variable, and the $(shell …) here would answer for the worktree instead — seeding
# a different stack's database than the one just named on the command line.
# Empty expands to no argument, which leaves the script to derive it.
# QUOTED. Unquoted, make's shell parses whatever DEV_SLUG contains before the
# resolver validates it — a metacharacter would run, and a value with whitespace
# would split into arguments and select a different database. Quoted, the worst a
# hostile value does is break the shell parse loudly.
DEV_DB_NAME ?= $(shell bash ../scripts/dev-database-name.sh '$(DEV_SLUG)')
# An ambient MARGINCE_OWNER_DSN redirects every migrate target here, because it is
# the same variable cmd/migrate reads when no --dsn is given — the two can never
# name different databases. That also means a staging or production owner DSN
# exported in the invoking shell turns `make migrate-down` into remote destructive
# DDL, so both recipes announce their (credential-stripped) target before running.
# `.env.local` does NOT reach these targets: only the recipes carrying
# $(LOAD_ENV_LOCAL) source it. Override per invocation instead —
# `make migrate OWNER_DSN=…` — or export MARGINCE_OWNER_DSN in the shell.
OWNER_DSN ?= $(or $(MARGINCE_OWNER_DSN),postgres://margince_owner:dev@localhost:$(PG_PORT)/$(DB_NAME))
APP_DSN   ?= postgres://margince_app:margince_app_dev@localhost:$(PG_PORT)/$(DB_NAME)

# The owner DSN with its credential removed, for saying WHICH database a migrate
# target is about to touch without putting the password on the terminal or in a CI
# log. `make migrate-down` reverts schema; an operator has to be able to see where.
# Lazy (`=`, not `:=`) so the subshell runs only for the targets that reference
# it, and the sed delimiter is `|` because `#` would start a make comment and
# truncate the call.
REDACTED_OWNER_DSN = $(shell printf '%s' '$(OWNER_DSN)' | sed -E 's|//[^@/]*@|//***@|')

# The integration lane runs on servers of its own, so `make dev` and
# `make test-integration` never touch the same mutable state and can run
# concurrently. Postgres: a `margince_test` template on postgres-test, which the
# lanes clone per package. Redis: redis-test, where each test leases a logical
# database of its own (testdb.RedisDB).
TEST_DB_NAME ?= margince_test
export MARGINCE_TEST_DSN     ?= postgres://margince_owner:dev@localhost:$(TEST_PG_PORT)/$(TEST_DB_NAME)
# The benchmark targets' own database. NOT the lane's template: the bench suite
# drops the schema and seeds a quarter of a million rows, and every per-package
# clone is copied from that template — see bench_db in scripts/lib-testdb.sh.
BENCH_DB_NAME                ?= margince_bench
# Benchmarks measure on the durable dev server, where their records were taken,
# not on the in-RAM test server.
BENCH_DSNS = MARGINCE_TEST_DSN=postgres://margince_owner:dev@localhost:$(PG_PORT)/$(TEST_DB_NAME) MARGINCE_TEST_APP_DSN=postgres://margince_app:margince_app_dev@localhost:$(PG_PORT)/$(TEST_DB_NAME)
BENCH_DAILY_DB_NAME          ?= margince_bench_daily
BENCH_DAILY_TEST             ?= TestDailyUseBudgets
BENCH_BACKLOG_DB_NAME        ?= margince_bench_backlog
BENCH_HOME_DB_NAME           ?= margince_bench_home
BENCH_GROWTH_DB_NAME         ?= margince_bench_growth
BENCH_GROWTH_TIMEOUT         ?= 60m
BENCH_HOME_COST_DB_NAME      ?= margince_bench_home_cost
export MARGINCE_TEST_APP_DSN ?= postgres://margince_app:margince_app_dev@localhost:$(TEST_PG_PORT)/$(TEST_DB_NAME)
export MARGINCE_TEST_REDIS    ?= localhost:$(TEST_REDIS_PORT)
# Blobstore (MinIO) — the integration lane fails loudly without it, never
# skips, so the endpoint/creds/bucket are part of the compose + CI contract.
# The bucket is created by the store at first connect.
MINIO_PORT   ?= 29000
export MARGINCE_TEST_BLOBSTORE_ENDPOINT   ?= localhost:$(MINIO_PORT)
export MARGINCE_TEST_BLOBSTORE_ACCESS_KEY ?= minioadmin
export MARGINCE_TEST_BLOBSTORE_SECRET_KEY ?= minioadmin
export MARGINCE_TEST_BLOBSTORE_BUCKET     ?= margince-test
# Dev-only trust switches (the X-Workspace-Slug header, AGENTS.md): make
# is the dev/test entry point, so dev is the right default HERE — a
# production deployment sets its own environment and never runs make.
export MARGINCE_ENV          ?= dev

# The composed workspace (ADR-0120): every build/test lane runs against
# build/composition/go.work, so an enabled extension set under
# extensions/ is compiled in — vanilla composes empty and the output is
# unchanged (the generator's vanilla wiring is byte-identical to the
# committed composition/ stub bare go commands resolve). `make
# composition` materializes it on every lane run (fast), so a stale
# composition is never built; gen-composition itself runs under the ROOT
# workspace — it must work before the composition exists.
COMPOSITION_DIR := $(abspath ../build/composition)
GOWORK_COMPOSED := GOWORK=$(COMPOSITION_DIR)/go.work

# One digest variable per top-level entry, for the tests that read outside
# their module (gatekit.DeclareInputs): Go's test cache keys on a variable's
# value and never rechecks such a file. CI exports them through GITHUB_ENV; a
# local run goes through a wrapper that fails when it cannot compute them. A
# recipe prefix, so nothing is computed when make only parses this file.
TREE_DIGESTS = '$(abspath ../scripts/with-tree-digests.sh)'

# Local go commands build with -trimpath, so worktrees share one build cache
# instead of compiling the same package once per checkout path. CI and the
# release builds keep the paths in; the test cache stays safe because the tests
# that read outside their module declare it (make test-input-census). `override`
# keeps a GOFLAGS given on the make command line from dropping the flag.
ifeq ($(CI),)
ifeq (,$(findstring -trimpath,$(GOFLAGS)))
override GOFLAGS += -trimpath
export GOFLAGS
endif
# -p caps how many packages build, link or run their tests at once. Go's default,
# one per core, linked eight test binaries that import compose at once: 10.8 GiB.
GO_P ?= 4
ifeq (,$(filter -p=% --p=%,$(GOFLAGS)))
override GOFLAGS += -p=$(GO_P)
export GOFLAGS
endif
# -trimpath leaves runtime.GOROOT empty in a `go run` tool such as gen-composition,
# so the root of the same go is passed in the environment, as in ../Makefile.
ifeq ($(GOROOT),)
GOROOT := $(shell go env GOROOT)
export GOROOT
endif
endif
# The root workspace, which is what every backend/tools generator runs under:
# the tools are a separate module, and their resolution must not depend on
# what the caller exported.
GOWORK_ROOT := GOWORK=$(abspath ../go.work)

# The packages whose SUBJECTS live outside the package, so Go's test cache
# cannot key them: the fitness gates in gates/ walk internal/modules/, run git
# and introspect the schema. They must run uncached or a stale green replays;
# `test` below both excludes them from the cached wildcard and re-runs them,
# from this one list, so the two cannot drift apart. A package that only reads
# outside its module declares the tree instead (gatekit.DeclareInputs).
UNCACHED_TEST_PKGS := ./gates

# The packages that get a CI runner to themselves, through the test-solo leg.
# The compose tests run almost one at a time, about 50 s on a laptop. Beside
# every other package on one 4-core runner they took 87 to 185 s, and their
# budget cannot tell that spread from a slower change. Alone, the time is
# their own. test-cached leaves them out, from this one list.
SOLO_TEST_PKGS := ./internal/compose
GATES_GOMEMLIMIT ?= 3GiB
GATES_PARTS ?= heavy rest
LINT_GOMEMLIMIT ?= 3GiB

# TEST_EXEC=<wrapper> runs every cached test binary through a `go test -exec`
# wrapper, uncached. `make test-input-census` sets it to scripts/testlog-exec.sh, which logs
# what each package read, and backend/tools/check-test-inputs judges the logs:
# the census over the same packages the cached pass replays.
TEST_EXEC_FLAGS = $(if $(TEST_EXEC),-count=1 -exec $(TEST_EXEC))

# The flags of every instrumented `go test`: the integration lane's and
# UNIT_COVERDIR's. One spelling, because pods of two modes do not merge.
COVER_FLAGS := -cover -coverpkg=./... -covermode=atomic

# UNIT_COVERDIR=<dir> runs test-cached's ./... pass and test-solo with
# COVER_FLAGS and writes their binary coverage pods into <dir>, for Sonar to
# merge with the integration lane's. CI sets it only when that lane runs (ci.yml
# `integration_runs`). Unset, nothing changes: -test.gocoverdir defeats the test
# cache, which a local run replays from.
UNIT_COVER_FLAGS = $(if $(UNIT_COVERDIR),$(COVER_FLAGS))
UNIT_COVER_ARGS = $(if $(UNIT_COVERDIR),-args -test.gocoverdir=$(abspath $(UNIT_COVERDIR)))
UNIT_COVER_MKDIR = $(if $(UNIT_COVERDIR),mkdir -p "$(abspath $(UNIT_COVERDIR))",:)

# TEST_SHUFFLE_SEED=<n> runs the tests of every package in the order
# -shuffle=<n> gives, so a test that needs the state an earlier one left fails.
# CI passes its run number. Unset, the tests run in source order. Go caches no
# shuffled result, so a local run with a seed runs every package again.
TEST_SHUFFLE_FLAGS = $(if $(TEST_SHUFFLE_SEED),-shuffle=$(TEST_SHUFFLE_SEED))
TEST_SHUFFLE_NOTE = $(if $(TEST_SHUFFLE_SEED),@echo "$@: test order -shuffle=$(TEST_SHUFFLE_SEED); replay: make -C backend $@ TEST_SHUFFLE_SEED=$(TEST_SHUFFLE_SEED) or cd backend && $(GOWORK_COMPOSED) go test -shuffle=$(TEST_SHUFFLE_SEED) <package>")

.DEFAULT_GOAL := help

.PHONY: preflight-gates mcp-inaccessible perfdoc config-gen extdoc-gen extdoc-check messaging-rules-drift policy-refresh help check check-static build fetch-test-deps compile-integration test test-cached test-uncached test-v test-cover test-integration e2e-siteread e2e-ai e2e-ai-mail e2e-ai-report e2e-agent-loop e2e-ai-restamp ai-probe ai-eval home-compare test-db-up test-it test-select-map test-roles test-integration-serial lint lint-base lint-strict lint-untagged lint-modules lint-tool arch-lint vet gen gen-workflow mcp-apps-vocab drift generators-twice composition check-composition test-extensions db-up db-init db-wait seed-reset seed-dev-db migrate migrate-up migrate-down run psql redis-cli tidy dev infra-down infra-logs infra-reset clean vuln tools tools-go hooks

help: ## List targets with their descriptions (the default goal)
	@grep -hE '^[a-zA-Z][a-zA-Z0-9_-]*:.*## ' $(MAKEFILE_LIST) | awk -F':.*## ' '{printf "  %-18s %s\n", $$1, $$2}'

# `go build ./...` compiles the same tree on every leg, so it is a tree gate:
# CHECK_TREE_GATES=off leaves it out, and TestOneBackendLegRunsTheTreeGates
# fails if no CI leg keeps it. A leg without it compiles only what its own
# tests import.
#
# build runs ALONE first: it compiles the dependency graph into the build
# cache exactly once. Fanning it out with the others makes every pass
# compile that graph concurrently — the cache does not block a second
# compiler on an in-flight entry, so parallel-from-cold multiplies the
# work and LOSES to serial on a small runner (measured in CI). The
# analysis passes then fan out as pure readers of the warmed cache
# (test-extensions reads it too — its `composition` prerequisite runs
# once inside the fan-out sub-make before the goals split). drift and
# check-composition stay last and serial: gen REWRITES *_gen.go,
# internal/contracts/ and build/composition/ in place — a
# write-under-reader race for any pass still compiling them.
#
# CHECK_GENERATOR_GATES picks which of drift and generators-twice run here. CI
# gives each to one runner, and gates/checklegsplit_test.go fails if one runs on
# none or on two. Under CHECK_WRITERS_RAN, which the root `make check` sets for
# its lanes, neither runs here: that run does both elsewhere, and here they
# would rewrite files that the frontend lane reads at the same time.
#
# Each phase reports how long it took (scripts/phase-timer.sh). The ledger has
# ONE owner per run: the root `check-backend` or `check` exports
# PHASE_TIMER_OWNED and prints the table itself, covering its other phases and
# these together; run on its own
# (`make check-go`, or here directly) this target is the owner instead and prints
# its own. Without that, a standalone run
# would leave its rows to be counted inside somebody else's table, and a
# standalone run that FAILED would leave its open phase to abort the next one.
#
# A phase that fails is never closed, so a table only ever describes a run that
# got to the end.
#
# CHECK_LEGS are the passes the fan-out runs. CI splits them over two jobs, so
# lint and the unit tests each get a whole runner: `deterministic-gates` passes
# CHECK_LEGS="$(TEST_LEGS)", and `backend-lint` runs `check-static`.
# gates/checklegsplit_test.go fails if the two stop covering every leg.
TEST_LEGS   := test-uncached test-cached test-solo test-extensions
STATIC_LEGS := lint-base lint-strict lint-untagged lint-modules vet arch-lint
CHECK_LEGS  := $(TEST_LEGS) $(STATIC_LEGS)
GENERATOR_GATES := drift generators-twice
CHECK_GENERATOR_GATES ?= $(GENERATOR_GATES)
ifneq ($(filter-out $(GENERATOR_GATES),$(CHECK_GENERATOR_GATES)),)
$(error CHECK_GENERATOR_GATES names $(filter-out $(GENERATOR_GATES),$(CHECK_GENERATOR_GATES)); it takes only $(GENERATOR_GATES))
endif
# How many legs run at once. Each leg already uses every core, so a machine that
# runs them all, as cache-warm.yml's warm job does, runs fewer at once. A local
# run takes the width memory allows, as the root `make check` does for lanes.
ifeq ($(CI),)
# The fallback keeps a failed script from leaving a bare -j, which has no limit.
CHECK_LEG_JOBS ?= $(or $(shell bash ../scripts/check-width.sh 4),1)
else
CHECK_LEG_JOBS ?= 4
endif

check: ## The merge gate: everything a PR must pass
	@[ -n "$$PHASE_TIMER_OWNED" ] || bash ../scripts/phase-timer.sh reset
ifneq ($(CHECK_TREE_GATES),off)
	@bash ../scripts/phase-timer.sh start "backend: build"
	$(MAKE) build
	@bash ../scripts/phase-timer.sh stop
else
	@echo "backend: build skipped (CHECK_TREE_GATES=off): the leg that runs the tree gates builds ./..."
endif
	@bash ../scripts/phase-timer.sh start "backend: $(CHECK_LEGS) (-j$(CHECK_LEG_JOBS))"
	# -k: one red leg does not stop the others, so a run names every finding.
	$(MAKE) -k -j$(CHECK_LEG_JOBS) $(CHECK_LEGS)
	@bash ../scripts/phase-timer.sh stop
ifndef CHECK_WRITERS_RAN
ifneq ($(filter drift,$(CHECK_GENERATOR_GATES)),)
	@bash ../scripts/phase-timer.sh start "backend: contract drift"
	$(MAKE) drift
	@bash ../scripts/phase-timer.sh stop
endif
ifneq ($(filter generators-twice,$(CHECK_GENERATOR_GATES)),)
	@bash ../scripts/phase-timer.sh start "backend: generators run twice"
	$(MAKE) generators-twice
	@bash ../scripts/phase-timer.sh stop
endif
endif
ifneq ($(CHECK_TREE_GATES),off)
	@bash ../scripts/phase-timer.sh start "backend: composition reproducibility"
	$(MAKE) check-composition
	@bash ../scripts/phase-timer.sh stop
endif
	@[ -n "$$PHASE_TIMER_OWNED" ] || bash ../scripts/phase-timer.sh report

check-static: composition ## The static half of check (STATIC_LEGS), which CI runs as its own job
	$(MAKE) -j4 $(STATIC_LEGS)

# gen-composition runs pinned to the ROOT workspace: the tool lives in
# the separate backend/tools module, so a caller-exported GOWORK (off, or
# an unrelated workspace) would break resolution before anything builds.
#
# Under CHECK_WRITERS_RAN it writes nothing. gen-composition removes
# build/composition/ before it writes it again, so a run in one `make check`
# lane would take the tree away from the other lanes that read it.
# `make check` composes once, before the lanes start.
composition: ## Materialize build/composition/ from the extensions instance/go.mod requires (every build lane depends on this)
ifdef CHECK_WRITERS_RAN
	@echo "composition: written by make check's writers phase, so this lane only reads it"
else ifdef COMPOSITION_READY
	@echo "composition: written by the target that started this one, so it only reads it"
else
	@$(GOWORK_ROOT) $(GO) run ./tools/gen-composition $(COMPOSITION_FLAGS)
endif

check-composition: composition ## Reproducibility gate: a clean regeneration must reproduce composition.json byte-for-byte
	@$(GOWORK_ROOT) $(GO) run ./tools/gen-composition $(COMPOSITION_FLAGS) -verify
	@echo "OK: composition reproducible"

# EXT_COVER_OUT (optional): merge every unit's -coverprofile into ONE
# report — first-party extension coverage reaches the Sonar quality gate
# like core coverage does, instead of hiding behind an exclusion.
test-extensions: composition ## Every enabled extension's own test lane (each unit is its own module — ./... never reaches them), on the composed workspace [EXT_COVER_OUT=<file> merges a coverage profile]
	$(TEST_SHUFFLE_NOTE)
	@set -e; found=0; out="$(if $(EXT_COVER_OUT),$(abspath $(EXT_COVER_OUT)))"; \
	[ -z "$$out" ] || { rm -f "$$out"; tmp=$$(mktemp); trap 'rm -f "$$tmp"' EXIT; }; \
	members=../build/test-extensions.members; \
	work=$$($(GO) work edit -json ../build/composition/go.work); \
	printf '%s\n' "$$work" \
	  | sed -n 's/^[[:space:]]*"DiskPath": "\(.*\)",\{0,1\}$$/\1/p' \
	  | awk '$$0 !~ /^(\.\/backend|\.\.\/\.\.|\.\.\/\.\.\/backend(\/tools)?)$$/' > "$$members"; \
	while IFS= read -r member; do \
		dir="../build/composition/$$member"; \
		[ -e "$$dir/go.mod" ] || { echo "test-extensions: $$dir has no go.mod"; exit 1; }; found=1; \
		echo "== $$dir"; \
		if [ -n "$$out" ]; then \
			(cd "$$dir" && $(GOWORK_COMPOSED) $(TREE_DIGESTS) $(GO) test $(TEST_SHUFFLE_FLAGS) -coverprofile="$$tmp" -coverpkg=./... ./...); \
			if [ -s "$$out" ]; then tail -n +2 "$$tmp" >> "$$out"; else cp "$$tmp" "$$out"; fi; \
		else \
			(cd "$$dir" && $(GOWORK_COMPOSED) $(TREE_DIGESTS) $(GO) test $(TEST_EXEC_FLAGS) $(TEST_SHUFFLE_FLAGS) ./...); \
		fi; \
	done < "$$members"; \
	[ "$$found" = "1" ] || echo "test-extensions: no enabled Go extensions"

build: composition ## Compile every package (composed workspace)
	$(GOWORK_COMPOSED) $(GO) build ./...

# fetch-test-deps resolves what only a TAGGED TEST imports, which `build` never
# reaches: `go build ./...` reads no `_test.go`, so a module imported from one
# is still missing after it. `./...` stops at the tools module's boundary, so
# `./tools/...` names its packages (the code generators' test deps) as well.
#
# The clock-drift lane is why this is a target. It downloads at the real date
# because a runner 200 days ahead verifies no certificate, and a fetch there
# fails as `[setup failed]` on a package that reads as a test finding.
fetch-test-deps: composition ## Download what the tagged suites import, nothing else
	$(GOWORK_COMPOSED) $(GO) list -tags=integration -deps -test ./... ./tools/... > /dev/null

# The same two compiles scripts/test-integration-parallel.sh runs before its
# tests, with its flags, so a later lane finds every package in the build cache.
compile-integration: composition ## Compile the integration lane and its tests into the build cache, running nothing
	$(GOWORK_COMPOSED) $(GO) build -tags=integration ./...
	$(GOWORK_COMPOSED) $(GO) test -vet=off -exec=true -tags=integration ./... > /dev/null

vet: composition ## Run go vet over every package, untagged (composed workspace)
	# UNTAGGED, and only untagged. The tagged lanes are vetted by `make lint`:
	# .golangci.yml carries every build tag that gates a file in this tree and
	# enables govet, so it already runs these analyzers over a SUPERSET of what
	# a `-tags` pass here would reach. Both halves of that are held by
	# gates/lintbuildtagreach_test.go, because losing either is silent — the
	# lint pass still runs, still reports, and still passes.
	#
	# golangci runs WITH those tags, so a file guarded `//go:build !integration`
	# is excluded there. `lint-untagged` lints it; in backend/gates only this reads it.
	$(GOWORK_COMPOSED) $(GO) vet ./...

# The passes are separate targets so `-j4` runs them side by side: the
# uncached gates package is the longest single leg of the gate, and queued
# behind the cached pass it put that pass's whole wall time on the critical path.
test: test-uncached test-cached test-solo ## Unit tests — every package exactly once, UNCACHED_TEST_PKGS uncached

test-cached: composition
	$(TEST_SHUFFLE_NOTE)
	# ./... covers UNCACHED_TEST_PKGS too, and the result it computes for them
	# is thrown away by the uncached pass seconds later. That wasted pass was
	# the single biggest line in the gate: 316 s of a 648 s check-backend, all
	# of it the root fitness package. Excluding them here is what makes every
	# package run exactly once.
	#
	# The subtraction is asserted rather than assumed. A wildcard that stopped
	# containing one of these — a package renamed, a build tag hiding it —
	# would otherwise leave the exclusion silently matching nothing, which
	# reads identically to a correct run and costs the 316 s back. `go list`
	# on a name that no longer exists fails under `set -e` from the other side.
	@set -e; \
	  uncached="$$($(GOWORK_COMPOSED) $(GO) list $(UNCACHED_TEST_PKGS) $(SOLO_TEST_PKGS))"; \
	  every="$$($(GOWORK_COMPOSED) $(GO) list ./...)"; \
	  cached="$$(printf '%s\n' "$$every" | grep -Fxv "$$uncached")"; \
	  want=$$(printf '%s\n' "$$uncached" | wc -l | tr -d ' '); \
	  got=$$(( $$(printf '%s\n' "$$every" | wc -l) - $$(printf '%s\n' "$$cached" | wc -l) )); \
	  if [ "$$got" -ne "$$want" ]; then \
	    echo "test: excluding UNCACHED_TEST_PKGS and SOLO_TEST_PKGS dropped $$got of ./... but names $$want packages —" >&2; \
	    echo "      the exclusion no longer matches what the other passes run, so some package" >&2; \
	    echo "      is about to run twice or not at all. Reconcile both lists with ./...." >&2; \
	    exit 1; \
	  fi; \
	  echo "go test: $$(printf '%s\n' "$$cached" | wc -l | tr -d ' ') cached packages + $$want run by test-uncached and test-solo"; \
	  $(UNIT_COVER_MKDIR); \
	  $(GOWORK_COMPOSED) $(TREE_DIGESTS) $(GO) test $(TEST_EXEC_FLAGS) $(TEST_SHUFFLE_FLAGS) $(UNIT_COVER_FLAGS) $$cached $(UNIT_COVER_ARGS)
	# The tool chain is its own module, so ./... above never reaches it —
	# its tests (generator determinism, scaffold behavior) run here or
	# nowhere.
	$(GOWORK_COMPOSED) $(TREE_DIGESTS) $(GO) test $(TEST_EXEC_FLAGS) $(TEST_SHUFFLE_FLAGS) ./tools/...
	# COMPOSITION_READY: this target composed already, and a second gen-composition
	# would remove build/composition/ under the legs that read it beside this one.
	# Only under CHECK_FULL: the unit leg of a pull request into main runs the
	# whole census. One into develop runs none, so CHECK_FULL=1 is the check there.
	$(if $(CI)$(TEST_EXEC),,$(if $(CHECK_FULL),$(MAKE) test-input-census-changed COMPOSITION_READY=1))

# test-input-census-changed — the test-input census over every cached package
# whose test binary is built from a Go file that differs from the branch base,
# production files included, so a new read outside the module fails on the
# machine that added it. A local test-cached runs it under CHECK_FULL=1 only;
# CI runs the whole census itself.
# UNCACHED_TEST_PKGS never replay and need none; the solo packages do replay
# locally, so they are judged. A change to a widely imported package selects
# most of the tree, and the target says how many packages and seconds it took.
test-input-census-changed: composition
	@set -e; logs="$$(mktemp -d)"; trap 'rm -rf "$$logs"' EXIT; start=$$(date +%s); \
	skip="$$($(GOWORK_COMPOSED) $(GO) list $(UNCACHED_TEST_PKGS))"; \
	candidates="$$($(GOWORK_COMPOSED) ../scripts/census-changed-packages.sh $(CHECK_BASE_REF))"; \
	pkgs="$$(printf '%s\n' "$$candidates" | { grep -Fxv "$$skip" || true; })"; \
	[ -n "$$pkgs" ] || { echo "test-input-census-changed: no cached package depends on a changed Go file"; exit 0; }; \
	count=$$(printf '%s\n' "$$pkgs" | wc -l | tr -d ' '); echo "test-input-census-changed: $$count package(s) depend on a changed Go file"; \
	TESTLOG_DIR="$$logs" $(GOWORK_COMPOSED) $(TREE_DIGESTS) $(GO) test -count=1 -exec $(abspath ../scripts/testlog-exec.sh) $$pkgs \
	  || echo "test-input-census-changed: a test failed under the census; its inputs are judged all the same" >&2; \
	../scripts/ci-stable-mtimes.sh --names > "$$logs/names.tsv"; git -C .. -c core.quotepath=off ls-files > "$$logs/tracked.txt"; \
	$(GOWORK_ROOT) $(GO) run ./tools/check-test-inputs -logs "$$logs" -names "$$logs/names.tsv" -tracked "$$logs/tracked.txt" -minimum "$$count"; \
	echo "test-input-census-changed: $$count package(s) in $$(( $$(date +%s) - start )) s"

test-solo: composition
	$(TEST_SHUFFLE_NOTE)
	@$(UNIT_COVER_MKDIR)
	$(GOWORK_COMPOSED) $(TREE_DIGESTS) $(GO) test $(TEST_EXEC_FLAGS) $(TEST_SHUFFLE_FLAGS) $(UNIT_COVER_FLAGS) $(SOLO_TEST_PKGS) $(UNIT_COVER_ARGS)

test-uncached: composition
	$(TEST_SHUFFLE_NOTE)
	# Uncached, for the reason UNCACHED_TEST_PKGS is declared: their subjects
	# are files outside the package, so a green here can otherwise be replayed
	# over a tree that has since changed.
	# -timeout, because the default is ten minutes and nobody chose it. The
	# gates package reached that cold on CI and tipped over intermittently,
	# which fails a pull request for the lane's own size rather than for
	# anything in the diff. The perf lanes below name theirs for the same
	# reason.
	# GATES_PARTS runs the memory-heavy gates apart from the rest: in one run
	# both held a live heap near 4 GB. CI's runner has the memory, so it runs `all`.
	# GOMEMLIMIT, because the gates binary reaches about 10 GB with no limit and
	# check runs beside other legs. A CI job with a runner to itself passes 6GiB.
	# CHECK_BASE_REF, because the citation gate diffs against it and reads no
	# make variable: unset, it judges a develop branch against main.
	@test -n "$(strip $(GATES_PARTS))" || { echo "test-uncached: GATES_PARTS is empty; use heavy rest or all" >&2; exit 1; }
	@status=0; for part in $(GATES_PARTS); do \
	  echo "test-uncached: GATES_PART=$$part"; \
	  CHECK_BASE_REF="$(CHECK_BASE_REF)" GATES_PART=$$part GOMEMLIMIT=$(GATES_GOMEMLIMIT) $(GOWORK_COMPOSED) $(GO) test -count=1 -timeout 25m $(TEST_SHUFFLE_FLAGS) $(UNCACHED_TEST_PKGS) || status=1; \
	done; exit $$status

# The gates a few added lines turn red, asked alone: they answer in the time
# the gates package takes to link, where the full package takes minutes.
PREFLIGHT_GATE_TESTS := TestTheRootComposePackageDoesNotGrow
preflight-gates: composition ## The size gate a small diff trips, in seconds; `make check` still runs them
	GOMEMLIMIT=$(GATES_GOMEMLIMIT) $(GOWORK_COMPOSED) $(GO) test -count=1 -run '^($(PREFLIGHT_GATE_TESTS))$$' ./gates

# -v is load-bearing, not chattiness: `go test` only names skipped tests in
# verbose mode, and the zero-skip teeth below grep for them. A skip in this
# lane means a security gate (RLS, erasure) silently didn't run — that must
# read as red, never as green.
test-integration: composition ## Integration lane: real Postgres, fails loudly without it (never skips). Parallel — each package on its own throwaway clone db.
	@bash ../scripts/gate-slot.sh acquire $@
	@$(GOWORK_COMPOSED) LANE_COVER_FLAGS="$(COVER_FLAGS)" bash ../scripts/test-integration-parallel.sh

# The tool builds in the root workspace, which holds backend/tools, and reads
# the module's types in the composed one the lane's binaries come from.
TEST_SELECT_BIN := $(abspath ../build/test-select)
test-select-map: composition ## Join the per-test-file coverage in COVER=<dir> into the test-select map OUT=<file>
	@test -n "$(COVER)" -a -n "$(OUT)" || { echo "test-select-map: name the coverage COVER=<dir> and the map OUT=<file>"; exit 1; }
	$(GOWORK_ROOT) $(GO) build -o $(TEST_SELECT_BIN) ./tools/test-select
	$(GOWORK_COMPOSED) $(TEST_SELECT_BIN) map -root .. -cover "$(COVER)" -commit "$$(git rev-parse HEAD)" -out "$(OUT)"

# The paid BYOK e2e targets below (e2e-siteread, e2e-ai) call a real cloud model,
# so they need the provider key (GEMINI_API_KEY, ANTHROPIC_API_KEY, …). `make dev`
# gets it by sourcing repo-root .env.local (scripts/dev.sh); these targets do the
# same, so they run against the same local binding out of the box instead of
# failing with "provider … needs an api key". Absent file → no-op (the offline
# fake / MARGINCE_E2E_MODEL path still works); the file wins over an inline env
# var, matching dev.sh. cwd is backend/, so .env.local is one level up.
ENV_LOCAL      := $(CURDIR)/../.env.local
LOAD_ENV_LOCAL := set -a; [ -f $(ENV_LOCAL) ] && . $(ENV_LOCAL); set +a;

e2e-siteread: composition ## Deep-read quality floor vs the real gradion.com (paid: real model + network; opt-in). BYOK key auto-loaded from .env.local; judge a model with MARGINCE_E2E_MODEL=provider:model.
	$(LOAD_ENV_LOCAL) $(GOWORK_COMPOSED) $(GO) test -tags e2e_llm ./internal/compose/ -run TestSiteReadE2E -v -count=1 -timeout 20m

# The certification lane is TOLD what to certify: the binding is a stored
# setting now and this lane opens no database, so there is nothing local to
# default to. Nor should there be — a verdict recorded against whatever a file
# on one engineer's disk happened to bind was never comparable with anybody
# else's, and the record names the model it measured.
#
# JUDGE is a SECOND model on purpose: one grading itself is certified by
# construction. ONE judge grades every task of a run — a judge swap flips
# verdicts on the same candidate — and a task whose candidate is the judge is
# refused before the first paid call. The default is claude-sonnet-5-5 through
# `claude -p` on a Claude Code subscription (CLAUDE_CODE_OAUTH_TOKEN), which
# costs nothing per run; a run certifying a Claude candidate names another judge.
# The defaults sit on the exported names, so an operator's environment wins;
# JUDGE* default to those and override both, and `?=` keeps an explicit empty one
# empty. An openai_compatible judge fails closed without a broker host: it gets
# the OpenRouter host only when neither BASE_URL nor MARGINCE_AICERT_BASE_URL is
# set, and otherwise the lane hands it the candidate's broker. A native vendor
# judge, and a claude_cli one (the CLI dials its own host), leaves it empty.
AICERT_DEFAULT_JUDGE           := claude_cli:claude-sonnet-5-5
MARGINCE_AICERT_ROUTING        ?=
MARGINCE_AICERT_MODEL          ?=
MARGINCE_AICERT_BASE_URL       ?=
MARGINCE_AICERT_JUDGE_MODEL    ?= $(AICERT_DEFAULT_JUDGE)
MARGINCE_AICERT_JUDGE_BASE_URL ?= $(if $(filter openai_compatible:%,$(JUDGE)),$(if $(BASE_URL)$(MARGINCE_AICERT_BASE_URL),,https://openrouter.ai/api))
JUDGE                          ?= $(MARGINCE_AICERT_JUDGE_MODEL)
JUDGE_BASE_URL                 ?= $(MARGINCE_AICERT_JUDGE_BASE_URL)
MARGINCE_AICERT_PROFILE        ?= cloud_frontier
MARGINCE_AICERT_UPSTREAM       ?=
MARGINCE_AICERT_JUDGE_UPSTREAM ?=
JUDGE_UPSTREAM                 ?= $(MARGINCE_AICERT_JUDGE_UPSTREAM)

# TRACE names a directory for the payload trace — every candidate and judge
# call's post-stripper request+response (the ai_call_payload shape), dumped to
# a JSONL file whose path is printed to stdout for fast prompt tuning. ON by
# default (`TRACE=1`) because the corpus is a fixed hand-authored scenario set
# and the content is post-SecretStripper and written local-only (repo-root
# .tmp/aicert, gitignored) — no customer data, nothing to leak. `TRACE=<dir>`
# picks a directory; `TRACE=` (empty) turns it off.
TRACE ?= 1
ifeq ($(TRACE),1)
override TRACE := $(CURDIR)/../.tmp/aicert
endif

# RESUME names a directory for the resume journal — every scored run appended as
# it is scored, so a run cut short by a dropped connection is restarted without
# paying for the runs it already made. A journaled run is replayed only on the
# same bindings, profile, corpus and scenario stamp, and only within six hours.
# A replay keeps what the models said and grades it with the code that runs now,
# so a rebuild after an unrelated change still replays.
# ON by default for the same reasons TRACE is, plus one of its own: the run you
# most need it for is the long one nobody thought to enable it before.
# `RESUME=<dir>` picks a directory; `RESUME=` (empty) turns it off, which is how
# a run is forced to measure everything fresh.
RESUME ?= 1
# STALE_ONLY skips a model whose committed record is already current for this
# build, so a sweep pays only for what changed. `STALE_ONLY=0` re-measures it.
STALE_ONLY ?= 1
# PARALLEL is how many runs of one task are in flight at once, each a candidate
# call, its grading and its judge calls. The record is the one a sequential run
# builds; PARALLEL=1 runs them one after another.
PARALLEL ?= 4
# SITE= and SCENARIO= (a Go regular expression on the scenario name) measure part
# of each task. The rows they measure replace their own in the committed record
# and the verdict is recomputed from every row; a task with no committed record
# is refused rather than written from the part.
SITE ?=
SCENARIO ?=
# THINKING=minimal|low|medium|high sends each task at that level, as an admin's
# per-task override (ai.task_overrides) does. No binding names it, so its records
# go to .tmp/aicert/thinking-<level>, never to records/. Needs RESUME= STALE_ONLY=0.
THINKING ?=
ifeq ($(RESUME),1)
override RESUME := $(CURDIR)/../.tmp/aicert/resume
endif

# AICERT_TIMEOUT is the whole-run backstop, not the per-call guard — a single
# call is already bounded by ai.requestTimeout (300s). It has to hold the FULL
# corpus (216 calls over 14 tasks) at the pace of the slowest binding an
# operator may certify: a measured EU/Mistral pass averages 2.4s/call (~9 min),
# a z-ai/glm-5.2 premium rung averages 9.7s with a 127s worst case and needs
# ~35 min. 30m cut that run off mid-corpus at 185 calls — and the failure is a
# panic, so every task after the cut loses its record. 90m carries a 25s/call
# mean; a run that overruns THAT is hung, not slow. Override for one run with
# AICERT_TIMEOUT=<dur>.
AICERT_TIMEOUT ?= 90m

# ROUTING= certifies a DEPLOYMENT rather than a model: it reads that config's
# `seeds.ai_routing` and certifies each task against every distinct model its
# ladder binds — the rung that answers, then each fallback a failed call falls
# to. One run therefore writes records across several models.
#
# It is mutually exclusive with MODEL=, and the run refuses both: one names a
# deployment, the other one candidate to A/B a prompt fix against. Under ROUTING=
# the profile is the FILE's own and PROFILE= is ignored, because the profile is
# part of a record's identity and is enforced against the provider.
#
# JUDGE= is NEVER resolved from the routing. cert_judge is
# itself a task and leads at premium, so a config binding claude-haiku-4.5 there
# makes the grader collide with every premium-led candidate — the run checks that
# for every resolved task up front rather than failing mid-corpus after paying.
#
# Cost ceiling: the judge grades a run once, again within 10 points of a band or
# anywhere below the floor plus 10, and a third time when those two differ by more
# than 5 — about 1.4 calls a run, more on a model that scores low. A
# borderline scenario extends from 3 runs to at most 12, so one scenario costs at
# most 12 candidate and 36 judge calls; a settled one 3 runs and about 4.
e2e-ai: composition ## Certify AI tasks (paid: real model + network; opt-in). ROUTING=config/margince.dev.yaml certifies what a deployment binds, per task; or MODEL=prov:model for one candidate. One judge grades the run: JUDGE=claude_cli:claude-sonnet-5-5 by default, through `claude -p` on CLAUDE_CODE_OAUTH_TOKEN (refuses Claude candidates; MAX_THINKING_TOKENS=<n> caps its thinking); JUDGE=openai_compatible:anthropic/claude-sonnet-4.6 JUDGE_UPSTREAM='{}' pays OpenRouter for the same model, JUDGE=gemini:gemini-3.1-flash-lite where the run certifies no Gemini model. BYOK key auto-loaded from .env.local. TASK=x RUNS=<n> BASE_URL=... UPSTREAM='{"quantizations":["bf16"]}' JUDGE_UPSTREAM='{}' (the broker's own routing for the judge) PROFILE=cloud_frontier (ignored under ROUTING) AICERT_TIMEOUT=90m RESUME= to re-pay for every run. PARALLEL=4 runs of a task in flight at once (1 = one after another). SITE=<variant> and SCENARIO=<regexp> measure part of a task and merge its rows into the committed record. THINKING=<level> sends each task at an admin's per-task thinking level, its records to .tmp/aicert/thinking-<level> (needs RESUME= STALE_ONLY=0). Under ROUTING= every distinct rung of a task's ladder is certified, fallback included; STALE_ONLY=0 re-measures records already current
	$(LOAD_ENV_LOCAL) MARGINCE_AICERT=1 MARGINCE_AICERT_TASK=$(TASK) \
	  MARGINCE_AICERT_ROUTING=$(if $(ROUTING),$(CURDIR)/../$(ROUTING),$(MARGINCE_AICERT_ROUTING)) \
	  MARGINCE_AICERT_MODEL=$(if $(MODEL),$(MODEL),$(MARGINCE_AICERT_MODEL)) \
	  MARGINCE_AICERT_BASE_URL=$(if $(BASE_URL),$(BASE_URL),$(MARGINCE_AICERT_BASE_URL)) \
	  MARGINCE_AICERT_JUDGE_MODEL=$(JUDGE) MARGINCE_AICERT_JUDGE_BASE_URL=$(JUDGE_BASE_URL) \
	  MARGINCE_AICERT_PROFILE=$(if $(PROFILE),$(PROFILE),$(MARGINCE_AICERT_PROFILE)) \
	  MARGINCE_AICERT_UPSTREAM='$(if $(UPSTREAM),$(UPSTREAM),$(MARGINCE_AICERT_UPSTREAM))' \
	  MARGINCE_AICERT_JUDGE_UPSTREAM='$(JUDGE_UPSTREAM)' \
	  MARGINCE_AICERT_RUNS=$(RUNS) MARGINCE_AICERT_TRACE="$(TRACE)" MARGINCE_AICERT_RESUME="$(RESUME)" MARGINCE_AICERT_STALE_ONLY=$(STALE_ONLY) \
	  MARGINCE_AICERT_PARALLEL=$(PARALLEL) MARGINCE_AICERT_SITE='$(SITE)' MARGINCE_AICERT_SCENARIO='$(SCENARIO)' \
	  MARGINCE_AICERT_THINKING=$(THINKING) MARGINCE_AICERT_RECORD_DIR=$(if $(THINKING),$(CURDIR)/../.tmp/aicert/thinking-$(THINKING)) \
	  $(GOWORK_COMPOSED) $(GO) test -tags e2e_llm ./internal/compose/aicert/ -run TestE2ECertify -v -count=1 -timeout $(AICERT_TIMEOUT)

e2e-ai-mail: ## Certify mail assessment as production runs it (paid, opt-in): the review model alone, each decision site, and each site's chain end to end. ROUTING= names a config that binds premium_decisions (no shipped preset does); every e2e-ai option passes through.
	@test -n "$(ROUTING)" || { echo "e2e-ai-mail: set ROUTING= to a config that binds premium_decisions; see docs/how-to/certify-the-mail-route.md" >&2; exit 2; }
	$(MAKE) e2e-ai TASK=mail_assessment ROUTING=$(ROUTING)

e2e-ai-report: ## Print the certification readiness report — every shipped site, its band, and whether its record is current, stale or absent — from internal/compose/aicert/{corpus,records}/.
	$(GO) run ./internal/compose/aicert/reportcmd

# The live agent_loop lane: the two scheduled agents run on a seeded Postgres
# through the worker's own Tick path, on the real model route, and a judge reads
# what they wrote. It is PAID, manual and sequential, and it needs `make db-up`.
# The -timeout allows every case its full per-case deadline (15 minutes) for every
# run, so a stuck model costs the deadline and never the whole pass.
#
# TIER= picks the model a deployment binds at that tier of PRESET= (premium by
# default; cheap_cloud is the lower tier); MODEL=provider:model names one outright.
# PRESET= (a path from the repository root) names another preset than gemini_cloud.
# The judge is e2e/llm/judge.py: E2E_LLM_JUDGE defaults to `live`.
AGENT_LOOP_CASES = $(words $(wildcard internal/compose/agentloope2e/scenarios/*.yaml))
e2e-agent-loop: composition ## The live agent_loop lane (paid: real model + judge; opt-in; needs db-up): TIER=premium|cheap_cloud or MODEL=prov:model, RUNS=3, SCENARIO=<regexp>, STALE_ONLY=0 to re-measure a current verdict, TRACE= to turn the trace off. Verdicts go to internal/compose/aicert/records/agent_loop_e2e/. Keys auto-loaded from .env.local; the judge needs E2E_LLM_JUDGE_VIA and its key or the claude CLI
	@$(LOAD_ENV_LOCAL) E2E_AGENT_LOOP=1 \
	  E2E_AGENT_LOOP_RUNS=$(or $(RUNS),3) E2E_AGENT_LOOP_SCENARIO='$(SCENARIO)' \
	  E2E_AGENT_LOOP_TIER=$(TIER) E2E_AGENT_LOOP_MODEL=$(MODEL) E2E_AGENT_LOOP_BASE_URL=$(BASE_URL) \
	  E2E_AGENT_LOOP_STALE_ONLY=$(STALE_ONLY) E2E_AGENT_LOOP_PRESET=$(if $(PRESET),$(CURDIR)/../$(PRESET)) \
	  E2E_AGENT_LOOP_TRACE=$(if $(TRACE),$(CURDIR)/../.tmp/agentloop) \
	  E2E_LLM_JUDGE=live IT_TAGS=integration,e2e_agent_loop \
	  INTEGRATION_TIMEOUT=$$(( $(AGENT_LOOP_CASES) * $(or $(RUNS),3) * 900 + 600 ))s \
	  $(GOWORK_COMPOSED) bash ../scripts/test-integration-one.sh backend/internal/compose/integration/jobfanout '^TestE2EAgentLoopLive$$'

e2e-ai-restamp: ## Grade stored certification records again after a grading-rule bump or a site-check hash change that moved no prompt, with no new runs. FROM=<old rule> or SITE_CHECKS_FROM=<old site_checks.golden>; WRITE=1 writes, otherwise it only reports.
	$(GO) run ./internal/compose/aicert/restampcmd $(if $(FROM),-from '$(FROM)') $(if $(SITE_CHECKS_FROM),-site-checks-from '$(SITE_CHECKS_FROM)') $(if $(WRITE),-write)

# ai-probe drives ONE invocation site against input an operator supplies, through
# the same certification case `make e2e-ai` drives. It answers a different
# question: e2e-ai asks whether a model is good enough for a prompt, this asks
# whether a site survives THIS input — which is how a site can be certified and
# still fail in the field.
#
# The paths are absolute because ARGS is the operator's and cwd is backend/,
# while the corpus is under it and .tmp/ is above it. list/scaffold/fetch cost
# nothing; only `run` calls a model, and --ai-fake makes even that free.
# Artifacts land in the gitignored .tmp/aitask — a fetched page carries whatever
# the source carried.
ai-probe: composition ## Probe one AI task site against real input (free except `run`, which calls a model). BYOK key auto-loaded from .env.local. ARGS='list' | ARGS='scaffold <task>/<variant>' | ARGS='fetch <url>' | ARGS='run --site <task>/<variant> --fixture f.json --model provider:model'
	$(LOAD_ENV_LOCAL) $(GOWORK_COMPOSED) $(GO) run ./cmd/worker aitask $(ARGS) \
	  --corpus $(CURDIR)/internal/compose/aicert/corpus --work-dir $(CURDIR)/../.tmp/aitask

# ai-eval answers the question ai-probe cannot: not "how does the model handle
# these passages" but "which passages does retrieval hand it in the first place".
# It ranks the handbook this binary ships — the production chunker at its real
# width, a real embed lane, and the same floor and limit the SQL path uses — and
# writes the fixture `ai-probe ARGS='run …'` then grades. That pairing is the
# point: a scenario whose passages were typed by hand grades the model on input
# production never sends.
#
# It needs a model because ranking a question against a corpus embedded by a
# different binding measures nothing; it needs no database, because the corpus is
# in the binary. Vectors are cached under .tmp/aitask by content hash, so the
# second run over an unchanged handbook embeds the question and nothing else.
# $$AIEVAL_Q rather than $(Q). make substitutes its own variables into the recipe
# before any shell sees it, so a question carrying an apostrophe — "what's a won
# deal", which is how anyone asks it — would close the quote and leave the shell
# parsing the rest of the sentence as a command. migrate-create takes this route
# for the same reason.
ai-eval: export AIEVAL_Q := $(Q)
ai-eval: export AIEVAL_MODEL := $(MODEL)
ai-eval: export AIEVAL_PAGE := $(PAGE)
ai-eval: composition ## Rank the shipped handbook for one question and capture what a corpus_ask run would be handed (embeds; cached after the first run). Q='how can I create a project' MODEL=provider:model PAGE=records.md ARGS='--floor 0.3'
	$(LOAD_ENV_LOCAL) $(GOWORK_COMPOSED) $(GO) run ./cmd/worker aitask retrieve \
	  --question "$$AIEVAL_Q" --model "$$AIEVAL_MODEL" \
	  $(if $(PAGE),--page "$$AIEVAL_PAGE",) $(ARGS) \
	  --work-dir $(CURDIR)/../.tmp/aitask

# home-compare confirms made-up records for you, so run it only on the dev database `make seed-dev` fills.
# ROUTING= is a path from the repository root; the run writes into the gitignored .tmp/homecompare.
home-compare: export HOMECOMPARE_ROUTING := $(ROUTING)
home-compare: export HOMECOMPARE_READER := $(READER)
home-compare: export HOMECOMPARE_REVIEWER := $(REVIEWER)
home-compare: composition ## Compare the Home review with a second model for one reader on the dev database seeded by `make seed-dev` (paid: calls both models). ROUTING=config/presets/openrouter_gemma4.yaml READER=rep@demo.test REVIEWER=admin@demo.test ARGS='--at 2026-06-17T09:00:00+02:00'
	@[ -n "$$HOMECOMPARE_ROUTING" ] && [ -n "$$HOMECOMPARE_READER" ] && [ -n "$$HOMECOMPARE_REVIEWER" ] || { echo "home-compare: set ROUTING=, READER= and REVIEWER=; see docs/how-to/compare-two-home-answers.md" >&2; exit 2; }
	$(LOAD_ENV_LOCAL) $(GOWORK_COMPOSED) $(GO) run ./cmd/worker homecompare \
	  --dsn 'postgres://margince_app:margince_app_dev@localhost:$(PG_PORT)/$(DEV_DB_NAME)' \
	  --routing "$(CURDIR)/../$$HOMECOMPARE_ROUTING" --reader "$$HOMECOMPARE_READER" --reviewer "$$HOMECOMPARE_REVIEWER" \
	  --dir $(CURDIR)/../.tmp/homecompare --made-up-records $(ARGS)

# Composed for the same reason as migrate: build_template shells out to
# cmd/migrate, and a template built from the vanilla stub carries no
# extension tables — every clone taken from it would then fail (or, worse,
# skip) the extension half of the integration lane.
test-db-up: composition ## (Re)build the migrated margince_test template the parallel lane clones from
	@$(GOWORK_COMPOSED) bash -c 'cd .. && source scripts/lib-testdb.sh && parse_test_dsn && build_template && echo "test-db-up: template $$TEMPLATE_NAME migrated to head"'

## mcp-inaccessible — print each declared MCP tool no client lists, no router
## reaches and no internal AI task runs, from the list a compose test holds. A
## warning: it never fails the build, and it runs nothing.
mcp-inaccessible:
	@sed '/^$$/d; s/^/WARN mcp: declared, but no tools\/list, router or internal AI task reaches: /' internal/compose/testdata/inaccessible-tools.txt

# Export the literal filter so make cannot consume its regex anchors.
test-it: export TEST_RUN_PATTERN := $(value RUN)
test-it: composition ## Run ONE integration package (optionally RUN=Regex) on a throwaway clone: make test-it DIR=backend/internal/modules/contacts [RUN=TestName]
	@$(GOWORK_COMPOSED) bash ../scripts/test-integration-one.sh "$(DIR)" "$$TEST_RUN_PATTERN"

# The MCP role sweep: every tool and action as every seeded role. Its test
# carries `integration && rolesweep`, so no merge gate runs it; scheduled.yml
# runs it weekly. The extension verbs are measured first, because the sweep
# reads their measured.json. UPDATE_MCP_TOOL_ROLES=1 writes all three files.
test-roles: composition ## The MCP role sweep, weekly in CI: make test-roles [UPDATE_MCP_TOOL_ROLES=1] (needs db-up)
	@$(GOWORK_COMPOSED) bash ../scripts/test-integration-one.sh backend/internal/compose/integration/extensionrole
	@$(GOWORK_COMPOSED) IT_TAGS=integration,rolesweep INTEGRATION_TIMEOUT=$(ROLE_SWEEP_TIMEOUT) \
	  bash ../scripts/test-integration-one.sh backend/internal/compose/integration/toolrole

# A whole sweep takes minutes on a laptop and several times that on a runner.
ROLE_SWEEP_TIMEOUT ?= 2700s

# The lane's connection ceiling and budget, for a lane that runs ONE package at a
# time. Declared in scripts/lib-testdb.sh like every other lane's, and evaluated
# lazily (`=`, not `:=`) so a make invocation that never runs the serial lane
# does not pay for a shell. The harness asserts both rather than skipping: this
# target fails on any SKIP, so a capacity check that quietly opted out would take
# the whole lane red for a reason that has nothing to do with the tests.
LANE_BUDGET_ENV = $(shell bash -c 'cd .. && source scripts/lib-testdb.sh && declare_lane_budget 1 && echo LANE_CONN_BUDGET=$$LANE_CONN_BUDGET MARGINCE_TEST_POOL_MAX_CONNS=$$MARGINCE_TEST_POOL_MAX_CONNS MARGINCE_TEST_ADMIN_CONNS=$$MARGINCE_TEST_ADMIN_CONNS')
LANE_TEST_PARALLEL = $(shell bash -c 'cd .. && source scripts/lib-testdb.sh && declare_lane_budget 1 && echo $$LANE_TEST_PARALLEL')

test-integration-serial: composition ## Escape hatch: the old sequential lane, all packages on the shared margince_test DB (debugging a parallel-isolation issue).
	@$(GOWORK_COMPOSED) bash -c 'cd .. && source scripts/lib-testdb.sh && parse_test_dsn && ensure_template'
	@log=$$(mktemp); st=$$(mktemp); manifest=$$(mktemp); \
	trap 'rm -f "$$manifest"' EXIT; \
	template=$$(cd .. && bash -c 'source scripts/lib-testdb.sh && echo "$$TEMPLATE_NAME"') || exit $$?; \
	$(GOWORK_COMPOSED) $(GO) run ./cmd/migrate extension-manifest >"$$manifest" || exit $$?; \
	{ $(GOWORK_COMPOSED) env MARGINCE_TEST_EXTENSION_MANIFEST="$$manifest" MARGINCE_TEST_TEMPLATE="$$template" $(LANE_BUDGET_ENV) $(GO) test -tags integration -p 1 -parallel $(LANE_TEST_PARALLEL) -v ./... 2>&1; echo $$? >"$$st"; } | tee "$$log"; \
	code=$$(cat "$$st"); rm -f "$$st"; \
	if [ "$$code" -ne 0 ]; then rm -f "$$log"; exit "$$code"; fi; \
	if grep -q -- '--- SKIP' "$$log"; then \
		echo "FAIL: the integration lane must not skip — provision the dependency, never skip:"; \
		grep -- '--- SKIP' "$$log"; rm -f "$$log"; exit 1; \
	fi; \
	rm -f "$$log"; echo "OK: integration passed with 0 skips"

# PERF-3/PERF-7, and the only target that WRITES its record. A run by hand gets the
# tier the SLO binds at. The weekly scheduled job records the SMB tier through
# this same target and proposes the record as a pull request, so a number
# reaches the tree only when a human merges it.
BENCH_PERF_TIER    ?= mid_market
BENCH_PERF_TIMEOUT ?= 30m
# Empty skips the page render, for a caller that renders once after collecting
# records: a render failure must not read as the measurement failing.
BENCH_RENDER       ?= 1
bench-perf: composition ## PERF-3/PERF-7 benchmark harness, writing a record; mid-market unless BENCH_PERF_TIER=smb (needs db-up; seeds 250k contacts)
	@$(GOWORK_COMPOSED) bash -c 'cd .. && source scripts/lib-testdb.sh && $(BENCH_DSNS) parse_test_dsn && bench_db $(BENCH_DB_NAME) \
	  && cd backend && MARGINCE_BENCH_TIER=$(BENCH_PERF_TIER) MARGINCE_BENCH_RECORD=1 \
	     MARGINCE_TEST_IN_PLACE=1 MARGINCE_TEST_DSN="$$BENCH_OWNER_DSN" MARGINCE_TEST_APP_DSN="$$BENCH_APP_DSN" \
	     $(GO) test -tags "integration bench" -run TestPerfBudgetsHoldOnSeededVolumeTier -count=1 -v -timeout $(BENCH_PERF_TIMEOUT) ./internal/compose/integration'
	@if [ -n "$(BENCH_RENDER)" ]; then $(MAKE) --no-print-directory perfdoc; fi

# The budgets of one tier, recording NOTHING: a drift check that leaves the
# published page alone. BENCH_PERF_CHECK_TIER picks the tier (smb by default;
# the weekly workflow also runs mid_market, where the PERF-7 SLO binds).
#
# BENCH_PERF_GATE=0 measures without failing on a breach: the harness still
# prints every p50/p95/p99 and says which budget it would have failed. The
# scheduled workflow's measure-only dispatch uses it to read the spread between
# runners. The weekly run keeps the gate on.
#
# MARGINCE_BENCH_RECORD is cleared rather than merely left unset: "writes
# nothing" must be a property of the target, not of whatever the caller's shell
# happened to export. A developer with it set from an earlier `bench-perf` would
# otherwise have this target rewrite the published record.
BENCH_PERF_CHECK_TIER    ?= smb
BENCH_PERF_GATE          ?= 1
BENCH_PERF_CHECK_TIMEOUT ?= 20m
bench-perf-check: composition ## PERF-3/PERF-7 on one tier (BENCH_PERF_CHECK_TIER, smb by default), no record written; BENCH_PERF_GATE=0 reports without failing (needs db-up)
	@$(GOWORK_COMPOSED) bash -c 'cd .. && source scripts/lib-testdb.sh && $(BENCH_DSNS) parse_test_dsn && bench_db $(BENCH_DB_NAME) \
	  && cd backend && MARGINCE_BENCH_TIER=$(BENCH_PERF_CHECK_TIER) \
	     MARGINCE_BENCH_GATE=$(BENCH_PERF_GATE) MARGINCE_BENCH_RECORD= \
	     MARGINCE_TEST_IN_PLACE=1 MARGINCE_TEST_DSN="$$BENCH_OWNER_DSN" MARGINCE_TEST_APP_DSN="$$BENCH_APP_DSN" \
	     $(GO) test -tags "integration bench" -run TestPerfBudgetsHoldOnSeededVolumeTier -count=1 -v -timeout $(BENCH_PERF_CHECK_TIMEOUT) ./internal/compose/integration'

# The `bench` lane: measurements run BY HAND, never by a merge gate.
#
# Every suite reached from here carries `integration && bench`, which means it
# needs a seeded benchmark database, so no MERGE gate runs any of them. The
# tests that only judge a result (no seeding, no timing) have no `bench` tag and
# run in the integration lane. `make vet` and both golangci passes still TYPE-CHECK them,
# which is the only thing standing between a by-hand lane and rot.
#
# bench-perf above and bench-perf-check are the exceptions to "by hand": the
# scheduled workflow runs them weekly, because PERF-3/PERF-7 lost its standing
# merge-gate canary and drift nobody looks for is drift nobody finds.
#
# Separate targets rather than one, because they measure unrelated promises and
# cost unrelated amounts of time: a reader chasing a slow save should not have
# to seed a mailbox to find out.
#
# `-count=1` on all three is load-bearing, not habit. Go caches a passing test
# result keyed on the binary and its inputs, and a cached PASS replays the
# ORIGINAL run's log — so a second `make bench-record` printed p50=3.276875ms a
# second time, to the nanosecond, having measured nothing. A benchmark that can
# answer from cache reports the past as the present, which is worse than not
# running: the number looks fresh and is not.
# A private database like bench-perf's: the harness resets whatever it is given,
# and the default DSN is the template every integration clone is copied from.
bench-record: composition ## PERF-1/PERF-4 record open + save budgets, measured over HTTP (needs db-up)
	@$(GOWORK_COMPOSED) bash -c 'cd .. && source scripts/lib-testdb.sh && $(BENCH_DSNS) parse_test_dsn && bench_db $(BENCH_DB_NAME) \
	  && cd backend && MARGINCE_TEST_IN_PLACE=1 MARGINCE_TEST_DSN="$$BENCH_OWNER_DSN" MARGINCE_TEST_APP_DSN="$$BENCH_APP_DSN" \
	     $(GO) test -tags "integration bench" -run TestRecordOpenAndSaveBudgets -count=1 -v -timeout 15m ./internal/compose/integration'
	@$(MAKE) --no-print-directory perfdoc

bench-ai: composition ## PERF-5 AI baseline action: a contact draft with an offline model, 1.5s p95 (needs db-up)
	@$(GOWORK_COMPOSED) bash -c 'cd .. && source scripts/lib-testdb.sh && $(BENCH_DSNS) parse_test_dsn && bench_db $(BENCH_DB_NAME) \
	  && cd backend && MARGINCE_TEST_IN_PLACE=1 MARGINCE_TEST_DSN="$$BENCH_OWNER_DSN" MARGINCE_TEST_APP_DSN="$$BENCH_APP_DSN" \
	     $(GO) test -tags "integration bench" -run "^TestAIDraftBudget$$" -count=1 -v -timeout 15m ./internal/compose/integration'
	@$(MAKE) --no-print-directory perfdoc

# The binary boots against a database it must find migrated, so the target
# migrates the private database first; the harness builds cmd/api itself.
bench-coldstart: composition ## PERF-6 cold start: the built API binary to /readyz 200, 2s p95 (needs db-up)
	@$(GOWORK_COMPOSED) bash -c 'cd .. && source scripts/lib-testdb.sh && $(BENCH_DSNS) parse_test_dsn && resolve_test_redis && bench_db $(BENCH_DB_NAME) \
	  && cd backend && MARGINCE_OWNER_DSN="$$BENCH_OWNER_DSN" $(GO) run ./cmd/migrate up >/dev/null \
	  && MARGINCE_TEST_IN_PLACE=1 MARGINCE_TEST_DSN="$$BENCH_OWNER_DSN" MARGINCE_TEST_APP_DSN="$$BENCH_APP_DSN" \
	     $(GO) test -tags "integration bench" -run "^TestColdStartBudget$$" -count=1 -v -timeout 15m ./cmd/api'
	@$(MAKE) --no-print-directory perfdoc

bench-capture: composition ## CAP-PARAM-1 capture-to-timeline latency, 60s p95 (needs db-up)
	@$(GOWORK_COMPOSED) bash -c 'cd .. && source scripts/lib-testdb.sh && $(BENCH_DSNS) parse_test_dsn && bench_db $(BENCH_DB_NAME) \
	  && cd backend && MARGINCE_TEST_IN_PLACE=1 MARGINCE_TEST_DSN="$$BENCH_OWNER_DSN" MARGINCE_TEST_APP_DSN="$$BENCH_APP_DSN" \
	     $(GO) test -tags "integration bench" -run TestCaptureToTimelineLatencyBudget -count=1 -v -timeout 15m ./internal/compose/integration/capture'
	@$(MAKE) --no-print-directory perfdoc

# AC-W2, and the newest arrival in this lane. It gated the standing integration
# lane until a health check read p50=13ms against a p95 of 201.6ms and filed
# main as broken over the 1.6ms: six shards share one Postgres there, and what a
# contended runner measures is the runner. The regression it existed to catch is
# held in the lane deterministically now, by the sequential-scan count in
# workflow_dispatch_integration_test.go.
#
# It writes no record and so does not re-render the page: AC-W2 is not a
# published budget row, and a target that renders nothing new should not claim a
# measurement the page never shows.
bench-dispatch: composition ## AC-W2 workflow trigger->dispatch p95, 200ms over the seeded dataset (needs db-up)
	@$(GOWORK_COMPOSED) bash -c 'cd .. && source scripts/lib-testdb.sh && $(BENCH_DSNS) parse_test_dsn && bench_db $(BENCH_DB_NAME) \
	  && cd backend && MARGINCE_TEST_IN_PLACE=1 MARGINCE_TEST_DSN="$$BENCH_OWNER_DSN" MARGINCE_TEST_APP_DSN="$$BENCH_APP_DSN" \
	     $(GO) test -tags "integration bench" -run TestWorkflowTriggerToDispatchP95HoldsOnTheSeededDataset -count=1 -v -timeout 15m ./internal/compose/integration'

# The test DSNs for a database bench_db made, as variable assignments that go in
# front of `go test`. cache_statement is pgx's default, which the API and test
# pools both keep; named because without it no generic plan can appear.
BENCH_DSN_ENV = sep="?"; case "$$BENCH_APP_DSN" in *\?*) sep="&";; esac; \
  MARGINCE_TEST_IN_PLACE=1 MARGINCE_TEST_DSN="$$BENCH_OWNER_DSN" MARGINCE_TEST_APP_DSN="$${BENCH_APP_DSN}$${sep}default_query_exec_mode=cache_statement"

# Leaves its database behind: the corpus and its plans are what you debug a slow
# row with, and bench-daily-clean is the only thing that drops it. A failed run
# has still written its record but stops before perfdoc; `make perfdoc` renders it.
# `|| exit` stops a failed bench_db.
bench-daily: composition ## Daily-use screens for a rep and a manager over HTTP, mid-market tier; records and re-renders the budget pages (needs db-up; leaves margince_bench_daily, see bench-daily-clean; after a failed run, make perfdoc)
	@$(GOWORK_COMPOSED) bash -c '$(GO) test -tags "integration bench" -list "^$(BENCH_DAILY_TEST)$$" ./internal/compose/integration | grep -Fx "$(BENCH_DAILY_TEST)" >/dev/null || { echo "Unknown benchmark test: $(BENCH_DAILY_TEST)" >&2; exit 1; }; cd .. && source scripts/lib-testdb.sh && $(BENCH_DSNS) parse_test_dsn && bench_db $(BENCH_DAILY_DB_NAME) && cd backend || exit; \
	  $(BENCH_DSN_ENV) \
	  $(GO) test -tags "integration bench" -run "^$(BENCH_DAILY_TEST)$$" -count=1 -v -timeout 120m ./internal/compose/integration'
	@$(MAKE) --no-print-directory perfdoc

# Home's API budget on its own small corpus. It records nothing and drops its
# database at the end, so a run leaves no state behind.
home-budget-api: composition ## Home's reads for the heaviest owner, cold and warm, against fixed p95 budgets (needs db-up; make home-budget runs it)
	@$(GOWORK_COMPOSED) bash -c 'cd .. && source scripts/lib-testdb.sh && $(BENCH_DSNS) parse_test_dsn && bench_db $(BENCH_HOME_DB_NAME) && cd backend || exit; \
	  $(BENCH_DSN_ENV) \
	  $(GO) test -tags "integration bench" -run "^TestHomeBudget$$" -count=1 -v -timeout 20m ./internal/compose/integration; st=$$?; \
	  cd .. && db_admin drop-db --name $(BENCH_HOME_DB_NAME) >/dev/null || st=1; exit $$st'

# Home's reads as the bench mail grows by a year per step, on its own database,
# dropped at the end. The MARGINCE_BENCH_GROWTH_* settings size the run.
bench-growth: composition ## Home's reads as the mail grows a year per step, with a delay per round trip; fails when a read is predicted to reach 10 s soon (needs db-up)
	@$(GOWORK_COMPOSED) bash -c 'cd .. && source scripts/lib-testdb.sh && $(BENCH_DSNS) parse_test_dsn && bench_db $(BENCH_GROWTH_DB_NAME) && cd backend || exit; \
	  $(BENCH_DSN_ENV) \
	  $(GO) test -tags "integration bench" -run "^TestHomeGrowth$$" -count=1 -v -timeout $(BENCH_GROWTH_TIMEOUT) ./internal/compose/integration; st=$$?; \
	  cd .. && db_admin drop-db --name $(BENCH_GROWTH_DB_NAME) >/dev/null || st=1; exit $$st'

# The parts of the planned Home read, timed without the kept Home answer for
# three sellers on the mid-market daily corpus. It records nothing and gates
# nothing, and leaves its database behind: drop it with `db_admin drop-db`.
# MARGINCE_BENCH_DAILY_SCALE sizes the corpus, 1 being the published tier.
home-read-cost: composition ## Cost of the planned Home read's parts for sellers with 2, 30 and 300 deals on the mid-market corpus; no gate (needs db-up; leaves margince_bench_home_cost)
	@$(GOWORK_COMPOSED) bash -c 'cd .. && source scripts/lib-testdb.sh && $(BENCH_DSNS) parse_test_dsn && bench_db $(BENCH_HOME_COST_DB_NAME) && cd backend || exit; \
	  $(BENCH_DSN_ENV) \
	  $(GO) test -tags "integration bench" -run "^TestHomeReadCost$$" -count=1 -v -timeout 180m ./internal/compose/integration'

# The read plans Postgres picks only at volume. Each test has a twin in the
# integration lane that holds the same bounds on a small seed with scans turned
# off. Each package runs on a throwaway clone, as test-it does.
bench-plans: composition ## Bounded reads at the volume where Postgres picks a real installation's plan; their small twins gate every PR (needs db-up)
	@$(GOWORK_COMPOSED) IT_TAGS=integration,bench bash ../scripts/test-integration-one.sh backend/internal/modules/contacts \
	  '^TestHistoryReadsSeekPastAnUnrelatedInstallation$$'
	@$(GOWORK_COMPOSED) IT_TAGS=integration,bench bash ../scripts/test-integration-one.sh backend/internal/modules/activities \
	  '^(TestABusyAccountsDocumentsListStartsFromTheAccount|TestTheAccountReachWalkNeverScansEveryActivity|TestCollapsedCompanyHistoryDoesNotRescanTheActivityTableForEachGroup)$$'

# The Worklist over a synthetic backlog past every lane bound, on a small daily
# corpus: the stage 0 measurement of the Worklist redesign. It records nothing.
# MARGINCE_BENCH_BACKLOG_SIZES picks the candidate counts (default 100,1000,10000).
bench-worklist-backlog: composition ## Worklist first page, walk and whole-source enumeration over a growing synthetic backlog (needs db-up; leaves margince_bench_backlog)
	@$(GOWORK_COMPOSED) bash -c 'cd .. && source scripts/lib-testdb.sh && $(BENCH_DSNS) parse_test_dsn && bench_db $(BENCH_BACKLOG_DB_NAME) && cd backend || exit; \
	  $(BENCH_DSN_ENV) \
	  $(GO) test -tags "integration bench" -run "^TestDailyWorklistBacklog$$" -count=1 -v -timeout 180m ./internal/compose/integration'
	@$(GO) test -run '^$$' -bench '^BenchmarkRankingAWholeBacklog$$' -benchmem ./internal/compose/attention

bench-daily-clean: ## Drop margince_bench_daily, the database bench-daily leaves behind
	@bash -c 'cd .. && source scripts/lib-testdb.sh && $(BENCH_DSNS) parse_test_dsn && db_admin drop-db --name $(BENCH_DAILY_DB_NAME)'

# The published page is re-rendered from EVERY record, not only the one the run
# just wrote, so a partial run still produces a complete and current page: the
# rows it did not measure keep their own stamps and their own dates.
#
# Its own target as well as a step, because a reader who edits the budget table
# in gen-perfdoc needs to re-render without paying for a measurement.
perfdoc: ## Re-render docs/reference/performance-budgets.md and benchmark.md from the committed benchmark records
	@$(GOWORK_ROOT) $(GO) run ./tools/gen-perfdoc

# golangci-lint is the one gate tool this Makefile installs rather than
# runs via pinned `go run` (arch-lint/vuln/oasdiff do): `go run` would
# rebuild a ~60MB binary on every gate run. Resolving it is therefore
# this Makefile's job, not the engineer's shell config — `make tools`
# drops it in GOPATH/bin, which is on nobody's PATH by default, so a bare
# `golangci-lint` made `make check` fail after a clean `make install`
# with a confusing "No such file or directory".
#
# The pinned install wins over PATH deliberately: a golangci-lint from
# Homebrew (or any other version parked earlier in PATH) would otherwise
# silently lint at a version CI does not run, which is exactly what the
# GOLANGCI_LINT_VERSION pin exists to prevent. PATH is the fallback, so a
# deployment that resolves the pinned binary some other way still works.
GOLANGCI_LINT_BIN := $(shell $(GO) env GOPATH)/bin/golangci-lint
GOLANGCI_LINT ?= $(shell test -x $(GOLANGCI_LINT_BIN) && echo $(GOLANGCI_LINT_BIN) || command -v golangci-lint 2>/dev/null)

# Two passes, two scopes: .golangci.yml is the repo-wide
# baseline (the depguard DAG lives there, and CI lints it over the whole tree);
# .golangci.strict.yml holds the linters old code still has findings under,
# gated to new code via new-from-merge-base.
# CI sets CHECK_BASE_REF to the branch a pull request merges into, so a pull
# request into develop is judged on its own lines, not on all of develop's.
#
# Both go through ../scripts/run-golangci.sh, the wrapper `make lint-modules`
# also uses: golangci's analysis cache is machine-wide and content-keyed, so in
# a tree worked in several worktrees at once it re-reports another checkout's
# issues — with that checkout's path, and therefore without the //nolint: and
# path-anchored waivers that path carried. This lane is exposed to it exactly
# as the module lane is, so it is guarded in the same place rather than twice.
CHECK_BASE_REF ?= $(shell ../scripts/check-base-ref.sh)

# Off CI and without CHECK_FULL both passes skip _test.go files. A change in
# compose then lints in about 1 minute, not 7, and peaks 1.5 GB lower.
# unused and unparam need the tests as callers, so they stay CI's.
LOCAL_LINT_FLAGS := $(if $(CI)$(CHECK_FULL),,--tests=false --disable=unused,unparam)

lint: lint-base lint-strict lint-untagged ## golangci-lint: repo-wide baseline, new-code strict set, and the files only the untagged build reads

# Two targets so CI can run the passes on two runners.
#
# golangci keys a package's cached result on every package it imports, so a
# change low in the tree sends most of the baseline back to analysis. CI splits
# it over runners: LINT_BASE_PART=<k>/<n> lints part k of n (tools/lint-parts),
# and gates/checklegsplit_test.go fails unless the runners take each part once.
#
# Off CI and without CHECK_FULL it lints the changed packages under a memory cap.
# After a change low in the tree the whole tree peaked at 13 GB, and this at 3.5 GB.
lint-base: composition lint-tool
ifdef LINT_BASE_PART
	@patterns="$$($(GOWORK_ROOT) $(GO) run ./tools/lint-parts -part $(LINT_BASE_PART))" && \
		echo "lint-base: part $(LINT_BASE_PART):" $$patterns && \
		$(GOWORK_COMPOSED) GOLANGCI_LINT="$(GOLANGCI_LINT)" ../scripts/run-golangci.sh run $(LOCAL_LINT_FLAGS) $$patterns
else ifneq ($(CI)$(CHECK_FULL),)
	$(GOWORK_COMPOSED) GOLANGCI_LINT="$(GOLANGCI_LINT)" ../scripts/run-golangci.sh run ./...
else
	@if ! git rev-parse --verify -q "$(CHECK_BASE_REF)" >/dev/null; then \
		echo "lint-base: CHECK_BASE_REF=$(CHECK_BASE_REF) does not resolve, so the whole tree is linted"; \
		$(GOWORK_COMPOSED) GOLANGCI_LINT="$(GOLANGCI_LINT)" ../scripts/run-golangci.sh run $(LOCAL_LINT_FLAGS) ./...; \
	else \
		pkgs="$$(../scripts/strict-lint-packages.sh "$(CHECK_BASE_REF)")" || exit 1; \
		if [ -z "$$pkgs" ]; then \
			echo "SKIP lint-base: no Go package under backend/ changed since the merge base with $(CHECK_BASE_REF) (CHECK_FULL=1 lints the tree)"; \
		else \
			echo "lint-base: $$(echo "$$pkgs" | wc -l | tr -d ' ') changed package(s); CI and CHECK_FULL=1 lint the whole tree"; \
			GOMEMLIMIT=$(LINT_GOMEMLIMIT) $(GOWORK_COMPOSED) GOLANGCI_LINT="$(GOLANGCI_LINT)" ../scripts/run-golangci.sh run $(LOCAL_LINT_FLAGS) $$pkgs; \
		fi; \
	fi
endif

# One golangci pass peaks near 10 GB on a cold cache, so when one make runs
# both, the strict pass waits for the baseline. CI's strict leg runs it alone.
#
# The pass reports only lines changed since the merge base, so it loads only
# the packages holding them (scripts/strict-lint-packages.sh). Loading every
# package that imports compose cost minutes and found nothing more.
lint-strict: composition lint-tool $(if $(filter lint lint-base,$(MAKECMDGOALS)),lint-base)
	@if git rev-parse --verify -q "$(CHECK_BASE_REF)" >/dev/null; then \
		pkgs="$$(../scripts/strict-lint-packages.sh "$(CHECK_BASE_REF)")" || exit 1; \
		if [ -z "$$pkgs" ]; then \
			echo "SKIP strict lint: no Go package under backend/ changed since the merge base with $(CHECK_BASE_REF)"; \
		else \
			echo "lint-strict: $$(echo "$$pkgs" | wc -l | tr -d ' ') changed package(s)"; \
			$(GOWORK_COMPOSED) GOLANGCI_LINT="$(GOLANGCI_LINT)" GOLANGCI_CACHE_PASS=strict ../scripts/run-golangci.sh run --config .golangci.strict.yml --new-from-merge-base="$(CHECK_BASE_REF)" $(LOCAL_LINT_FLAGS) $$pkgs; \
		fi; \
	elif [ "$(origin CHECK_BASE_REF)" = "file" ]; then \
		echo "SKIP strict lint: $(CHECK_BASE_REF) not found — fetch it to arm the new-code gate"; \
	else \
		echo "lint-strict: CHECK_BASE_REF=$(CHECK_BASE_REF) does not resolve — fetch it" >&2; exit 1; \
	fi

# The baseline config's tags drop every `//go:build !integration` file, and such
# a file ships in every binary. This pass reads them with no tags, in only the
# packages that hold one (scripts/untagged-lint-packages.sh), so the rest of the
# tree is not linted twice.
lint-untagged: composition lint-tool
	$(GOWORK_COMPOSED) GOLANGCI_LINT="$(GOLANGCI_LINT)" ../scripts/run-golangci-untagged.sh

# The modules `./...` cannot reach, through the same wrapper and config.
lint-modules: composition lint-tool
	@GOLANGCI_LINT="$(GOLANGCI_LINT)" ../scripts/check-lint-modules.sh

lint-tool:
	@test -n "$(GOLANGCI_LINT)" || { \
		echo "lint: golangci-lint not found — run 'make tools' (installs $(GOLANGCI_LINT_VERSION) to $$($(GO) env GOPATH)/bin)"; \
		exit 1; \
	}

# Gate-tool resolution: prefer the install from `make tools` (CI restores
# it from cache), but only when its embedded module version (`go version
# -m`) matches the pin — a stale local install must never gate at a
# version CI does not run. Anything else falls back to a pinned `go run`,
# which re-downloads and recompiles the tool on every invocation: correct
# on a fresh machine, waste everywhere else.
#   $(call resolve-gate-tool,<binary>,<module regex>,<version>,<install path>)
# The binary branch is emitted pre-quoted: the value lands unquoted in a
# recipe line, and a GOBIN/GOPATH with spaces must not word-split there.
# The go run fallback stays bare — it is deliberately multi-word.
GATE_BIN_DIR := $(or $(shell $(GO) env GOBIN),$(shell $(GO) env GOPATH)/bin)
resolve-gate-tool = $(shell $(GO) version -m '$(GATE_BIN_DIR)/$(1)' 2>/dev/null \
	| grep -qE '[[:space:]]mod[[:space:]]+$(2)[[:space:]]+$(3)([[:space:]]|$$)' \
	&& echo '"$(GATE_BIN_DIR)/$(1)"' || echo "$(GO) run $(4)@$(3)")

# Layer C of the boundary stack — a HARD gate: a forbidden import edge
# fails `make check`, it is never advisory.
GO_ARCH_LINT_VERSION ?= v1.12.0
GO_ARCH_LINT ?= $(call resolve-gate-tool,go-arch-lint,github\.com/fe3dback/go-arch-lint,$(GO_ARCH_LINT_VERSION),github.com/fe3dback/go-arch-lint)
arch-lint: ## Import-boundary lint (go-arch-lint over .go-arch-lint.yml)
	$(GO_ARCH_LINT) check

# The stub and agent-policy generators run here explicitly (not via
# `go generate ./...`): internal/compose is generated INTO, and its own
# generate directives would need the tools resolvable from that package.
#
# EVERY line below runs pinned to the ROOT workspace, for the reason
# gen-composition already did: the generators live in the separate
# backend/tools module — including the two the contracts package's own
# directives shell out to — so what a caller happens to export as GOWORK (off,
# or the composed workspace, or an unrelated one) decides which module graph
# resolves their dependencies. Generated files are committed and drift-gated,
# so a generator whose own build inputs move with the caller's environment
# turns a clean checkout into a red gate on somebody else's machine.
#
# gen is two-phase, and the ORDER is the contract between them.
#
# Phase 1 is gen-composition. It merges every enabled unit's api/ fragments
# into build/composition/api/ — the EFFECTIVE contracts for this
# installation. It used to run last, which was safe only while nothing read
# its output; the composed contracts are inputs now, so a generator that ran
# before them would compile the vanilla surface into a composed build and
# look correct, because a stale build/composition/ from the previous run is
# already on disk. Running it first is what makes that impossible.
#
# gen-composition itself reads only committed files (the base contracts, the
# unit trees, go.work, the composition stub), so it has no dependency back on
# phase 2 and works from a deleted build/composition/.
#
# Phase 2 are the committed, drift-gated generators. They read the BASE
# contracts on purpose: their outputs are checked in and must be identical on
# every installation. The composed lane's own artifacts are emitted into
# build/composition/ beside the merged contracts (frontend/extensions.gen.ts
# today, the composed client types and docs as their slices land) — the same
# split Task 11's tsconfig alias makes for TypeScript.
gen: mcp-apps-vocab handbook-embed ## Regenerate everything derived from the contract
	@# The approval reading catalog needs the frontend toolchain. A checkout
	@# without it skips the write; fe-drift checks the committed copy.
	@if command -v pnpm >/dev/null 2>&1 && [ -d ../frontend/node_modules ]; then \
		cd ../frontend && pnpm gen:approval-reading; \
	else \
		echo "gen: approval reading catalog not regenerated (no frontend toolchain); fe-drift checks it"; \
	fi
	$(GOWORK_ROOT) $(GO) generate ./internal/contracts
	# A spec change can move a model to another package; callers follow it.
	# Before gen-composition, which compiles those callers.
	$(GOWORK_ROOT) $(GO) run ./tools/contract-imports . ../extensions
	$(GOWORK_ROOT) $(GO) run ./tools/gen-composition $(COMPOSITION_FLAGS)
	$(GOWORK_ROOT) $(GO) run ./tools/gen-aitasks -validate -contract ../build/composition/api/ai-tasks.yaml
	$(GOWORK_ROOT) $(GO) generate ./pkg/extension/crm
	$(GOWORK_ROOT) $(GO) run ./tools/gen-stubs
	$(GOWORK_ROOT) $(GO) run ./tools/gen-agentpolicy -in api/crm.yaml -out internal/compose/agentpolicy_gen.go -agents internal/modules/agents
	$(GOWORK_ROOT) $(GO) run ./tools/gen-queryenums -in api/crm.yaml -out internal/compose/queryenums_gen.go -params-out internal/compose/queryguard/declared_gen.go
	$(GOWORK_ROOT) $(GO) run ./tools/gen-agentcontract -in api/crm.yaml -catalog migrations/testdata/head_catalog.txt \
		-out internal/compose/agentbundle/agentcontract_gen.yaml -index internal/compose/agentbundle/agentindex_gen.txt
	$(GOWORK_ROOT) $(GO) run ./tools/gen-recordfields -in api/crm.yaml -out internal/modules/agents/recordshapes_gen.go
	$(GOWORK_ROOT) $(GO) run ./tools/gen-aitasks -contract api/ai-tasks.yaml -out-go internal/modules/ai/tasks_gen.go
	$(GOWORK_ROOT) $(GO) run ./tools/gen-textbounds
	$(GOWORK_ROOT) $(GO) run ./tools/gen-config
	$(GOWORK_ROOT) $(GO) run ./tools/gen-jobs -contract api/jobs.yaml \
		-out-specs internal/platform/jobs/specs_gen.go \
		-out-kinds internal/compose/jobkinds_gen.go
	$(GOWORK_ROOT) $(GO) run ./tools/gen-worklist -contract api/worklist-kinds.yaml \
		-out-go internal/compose/attention/kinds_gen.go -out-frontend ../frontend/src/lib/worklistkinds.gen.ts
	$(GOWORK_ROOT) $(GO) run ./internal/compose/aicert/decisioncertcmd -out internal/modules/ai/decisioncert_gen.go
	$(GOWORK_ROOT) $(GO) run ./internal/compose/aicert/attemptlimitcmd -out internal/modules/ai/attemptlimits_gen.go
	$(GOWORK_ROOT) $(GO) run ./internal/compose/aicert/taskgradecmd -out internal/modules/ai/taskgrades_gen.go
	$(GOWORK_ROOT) $(GO) run ./tools/gen-modelsetups -out ../frontend/src/lib/modelsetups.gen.ts -out-go internal/modules/ai/stockpresets_gen.go
	$(GOWORK_ROOT) $(GO) run ./tools/gen-messaging-rules -root ..

# Every file the settings registry is the source of: the settings tables in
# docs/reference/configuration.md, config/margince.example.yaml,
# config/margince.defaults.yaml, .env.example, config/margince.schema.json and the routing $defs the ai module serves.
# gates/configgenerated_test.go fails a stale one, and drift diffs them below.
config-gen: ## Regenerate the configuration docs, templates and schema from the settings registry
	$(GOWORK_ROOT) $(GO) run ./tools/gen-config

# The tables of docs/explanation/extensions-at-a-glance.md, written from the
# source of pkg/extension. Nothing in `check`, `gen` or CI runs it: run it when
# the extension surface changes.
extdoc-gen: ## Regenerate the extensions page tables from the extension package
	$(GOWORK_ROOT) $(GO) run ./tools/gen-extdoc

extdoc-check: ## Fail when the extensions page tables differ from the extension package
	$(GOWORK_ROOT) $(GO) run ./tools/gen-extdoc -check

# Each pack's messaging rules, compiled from its policy/ folder. -check writes
# nothing: it fails a policy that does not compile or whose generated file is stale.
messaging-rules-drift: ## Fail when a pack's policy does not compile or its messagingrules_gen.go is stale
	$(GOWORK_ROOT) $(GO) run ./tools/gen-messaging-rules -root .. -check

# Compares each pack with its official sources, stamps what it read, and
# regenerates the rules. It fetches from the publishers, so no lane runs it.
policy-refresh: ## Compare each messaging policy pack with its official sources and stamp its layers (REPORT=1 writes nothing)
	$(GOWORK_ROOT) $(GO) run ./tools/policy-refresh -root .. $(if $(REPORT),-report)
	$(if $(REPORT),,$(GOWORK_ROOT) $(GO) run ./tools/gen-messaging-rules -root ..)

drift: messaging-rules-drift ## Fail when a committed generated file drifted from what its generator produces
	@# The generators rewrite every output, and Go replays a cached test result
	@# only while the files it read keep their mtime; an unchanged output keeps it.
	@../scripts/keep-unchanged-mtimes.sh save ../.tmp/drift-mtimes
	$(MAKE) gen perfdoc
	@../scripts/keep-unchanged-mtimes.sh restore ../.tmp/drift-mtimes
	# gen regenerates the committed per-unit manifests too (via composition);
	# without them here a stale or hand-edited extensions/<name>/manifest.generated.json
	# would be silently healed by the mutating gen step instead of failing.
	# The performance page is rendered from the committed records and belongs
	# here for the reason the others do: it is generated, and a hand-edit or a
	# skipped re-render survives review looking exactly like a measurement. It
	# drifted that way — a record updated without perfdoc run after it, and the
	# page went on publishing an older machine's numbers under a date no record
	# held. A page that is merely stale says so; one that disagrees with its own
	# source reads as current and is believed.
	git diff --exit-code -- '*_gen.go' '*_gen.json' internal/compose/agentbundle/agentcontract_gen.yaml internal/compose/agentbundle/agentindex_gen.txt internal/contracts/ ../config/margince.schema.json ../config/margince.example.yaml ../config/margince.defaults.yaml ../.env.example ../docs/reference/configuration.md '../extensions/*/manifest.generated.json' internal/modules/agents/apps/forbidden.json internal/modules/agents/apps/actions.json 'internal/modules/knowledge/handbook/*.md' ../docs/reference/performance-budgets.md ../docs/reference/benchmark.md ../docs/reference/ai-provider-outages.md ../frontend/src/lib/worklistkinds.gen.ts ../frontend/src/lib/modelsetups.gen.ts '../extensions/*/messagingrules_gen.go'
	# Untracked generated outputs are absent from git diff, including files a
	# generator recreates after a committed deletion.
	@u="$$(git ls-files --others --exclude-standard -- '../extensions/*/manifest.generated.json' '../extensions/*/messagingrules_gen.go' '*_gen.json' 'internal/contracts/*/api_gen.go')"; \
		[ -z "$$u" ] || { echo "drift: uncommitted generated artifact(s):" >&2; echo "$$u" >&2; exit 1; }
	# Same blind spot, same guard: a handbook page copied in by handbook-embed
	# and never `git add`ed is untracked, so the diff above sees nothing while
	# the binary would ship a page no reviewer read.
	@u="$$(git ls-files --others --exclude-standard -- 'internal/modules/knowledge/handbook/*.md' internal/compose/agentbundle/agentcontract_gen.yaml internal/compose/agentbundle/agentindex_gen.txt ../docs/reference/ai-provider-outages.md ../docs/reference/benchmark.md internal/modules/agents/apps/actions.json)"; \
		[ -z "$$u" ] || { echo "drift: uncommitted generated page(s):" >&2; echo "$$u" >&2; exit 1; }

# drift compares one run with the committed file, so a generator whose output
# depends on map order passes it until a later run disagrees. This runs each
# generator it finds and can run twice and fails on any byte the two runs
# disagree on; tools/check-generators-twice says how it finds them and which it
# skips. It puts the work tree back, so it judges determinism and leaves
# currency to drift. GENERATORS_IN_COPY=1 runs the generators in a copy of the
# tree, so `make check` can run this beside the lanes that read the tree.
generators-twice: ## Fail when two runs of the generators found in the tree disagree in any byte [GENERATORS_IN_COPY=1 runs them in a copy of the tree]
ifdef GENERATORS_IN_COPY
	$(GOWORK_ROOT) $(GO) run ./tools/check-generators-twice -root .. -copy
else
	@../scripts/keep-unchanged-mtimes.sh save ../.tmp/generators-twice-mtimes
	$(GOWORK_ROOT) $(GO) run ./tools/check-generators-twice -root ..
	@../scripts/keep-unchanged-mtimes.sh restore ../.tmp/generators-twice-mtimes
endif

# The MCP App admission vocabulary and the per-view action lists are AUTHORED in frontend/src/mcp-apps, where
# the build-time validator imports it, and copied here because go:embed cannot
# reach outside its own package directory. Two validators in two languages are a
# defect unless they cannot disagree: a document that passes the build check and
# is refused in production is an outage no CI lane can see. The copy is
# committed; TestTheAdmissionVocabularyMatchesTheFrontend is what stops it
# drifting, and `drift` fails a stale one.
mcp-apps-vocab: ## Copy the MCP App admission vocabulary in from the frontend
	cp ../frontend/src/mcp-apps/forbidden.json internal/modules/agents/apps/forbidden.json
	cp ../frontend/src/mcp-apps/actions.json internal/modules/agents/apps/actions.json

# The operator handbook is AUTHORED in docs/handbook and copied here for the
# same reason as the vocabulary above: go:embed cannot reach outside its own
# package directory. The copy is committed and shipped inside the binary,
# because this is the corpus every installation has and object storage is
# optional — a handbook that arrived by upload would be missing from exactly the
# installations with nothing else to ask.
#
# rsync --delete, not cp: a page RENAMED or removed in docs/ must disappear
# here too. A plain copy leaves the old page embedded, and an installation would
# keep answering out of a page the handbook no longer has.
# TestTheEmbeddedHandbookMatchesTheDocs fails in both directions.
handbook-embed: ## Copy the operator handbook in from docs/handbook
	rsync -ac --delete --include='*.md' --exclude='*' ../docs/handbook/ internal/modules/knowledge/handbook/

# Scaffolding, not generation: gen-workflow writes a write-once handler +
# test stub for a developer to fill in (AC-W1) and is never part of
# `gen`/`drift` — nothing regenerates or drifts here, it just seeds one
# new pair of files per invocation.
gen-workflow: ## Scaffold a new workflow.Handler: make gen-workflow NAME=flag_idle_deals
	@test -n "$(NAME)" || { echo "gen-workflow: usage: make gen-workflow NAME=<snake_case_handler_name>"; exit 1; }
	$(GOWORK_ROOT) $(GO) run ./tools/gen-workflow $(NAME)

# The scan runs in CI (.github/workflows/ci.yml), not in the local
# `make check`, so a missing network never blocks a local build. The
# version is PINNED — `@latest` makes the scan non-reproducible (a tool
# upgrade could change findings between two runs of the same commit).
# govulncheck's module is golang.org/x/vuln; the binary installs from the
# cmd/ subpath — resolve-gate-tool takes both.
#
# The pin also tracks the TOOLCHAIN, not only the tool: govulncheck builds SSA
# over the standard library it scans against, so a release whose x/tools
# predates a language change panics on the stdlib source rather than reporting
# anything. v1.1.4 did exactly that on go1.27 — `unexpected expr:
# *ast.KeyValueExpr`, and only on linux, because the file carrying the new
# syntax is linux-only and a darwin run never parsed it. A toolchain bump has to
# re-check this pin.
GOVULNCHECK_VERSION ?= v1.7.0
GOVULNCHECK ?= $(call resolve-gate-tool,govulncheck,golang\.org/x/vuln,$(GOVULNCHECK_VERSION),golang.org/x/vuln/cmd/govulncheck)
vuln: ## Scan dependencies for known vulnerabilities (govulncheck)
	$(GOVULNCHECK) ./...

# Fresh-machine bootstrap. golangci-lint is the one gate binary `make check`
# runs from an install rather than a pinned `go run`; the lint target
# resolves it out of GOPATH/bin itself (see GOLANGCI_LINT above), so no
# PATH entry is required. This version must stay identical to the pin in
# .tool-versions; bump both together. Bump them with the Go toolchain too:
# a golangci-lint older than the toolchain cannot read its export data.
# arch-lint and vuln already run their tools via pinned
# `go run`, so those installs just pre-warm the module cache (and give the
# binaries a PATH home for direct use). Installs are unconditional: a cached
# binary at a different version must be overwritten, or the pin doesn't bind.
GOLANGCI_LINT_VERSION ?= v2.14.0
# The contract-breaking gate (scripts/check-contract-breaking.sh) runs oasdiff
# via pinned `go run`, so this install is a convenience binary for direct use —
# keep the version identical to the pin in that script; bump both together.
OASDIFF_VERSION ?= v1.22.0
tools: ## Install every gate binary at its pinned version (fresh-machine bootstrap)
	@# Built into a staging directory BESIDE the destination, then moved into
	@# place. `go install` writes the binary at its final path directly, so two
	@# worktrees bootstrapping at once race on the same four files — the loser
	@# sees a half-written or busy binary. rename(2) replaces atomically, and
	@# only within one filesystem, which is why the staging directory sits in
	@# GOPATH/bin rather than under $$TMPDIR.
	@set -e; bin="$$($(GO) env GOPATH)/bin"; mkdir -p "$$bin"; \
	stage="$$(mktemp -d "$$bin/.tools-stage.XXXXXX")"; \
	trap 'rm -rf "$$stage"' EXIT; \
	GOBIN="$$stage" $(GO) install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(GOLANGCI_LINT_VERSION); \
	GOBIN="$$stage" $(GO) install github.com/fe3dback/go-arch-lint@$(GO_ARCH_LINT_VERSION); \
	GOBIN="$$stage" $(GO) install golang.org/x/vuln/cmd/govulncheck@$(GOVULNCHECK_VERSION); \
	GOBIN="$$stage" $(GO) install github.com/oasdiff/oasdiff@$(OASDIFF_VERSION); \
	for tool in "$$stage"/*; do mv -f "$$tool" "$$bin/$$(basename "$$tool")"; done
	@echo "gate binaries ready in $$($(GO) env GOPATH)/bin — 'make check' finds them there; add it to PATH only for direct use"

# `git rev-parse --git-path hooks` honors core.hooksPath, so this works
# both on a plain clone (.git/hooks) and after the root `make hooks`
# switched the repo to .githooks/.
hooks: ## Install the repo pre-commit hook (gofmt + license-header gate)
	install -m 0755 ../scripts/pre-commit "$$(git rev-parse --git-path hooks)/pre-commit"

# The ONE path to dev infrastructure: the compose stack. Pre-compose
# sessions hand-ran `fable-pg16`/`fable-redis` containers on the same host
# ports; db-up removes those legacy names so the stack can bind (their data
# is throwaway — migrate + seed-dev rebuild it).
COMPOSE ?= docker compose -f ../docker-compose.dev.yml

db-up: ## Start the dev stack (docker-compose.dev.yml) and create the app role on both Postgres servers
	@docker rm -f fable-pg16 fable-redis 2>/dev/null || true
	@bash ../scripts/compose-recreate-guard.sh $(COMPOSE)
	$(COMPOSE) up -d --wait
	$(MAKE) db-init
	$(MAKE) db-init PG_PORT=$(TEST_PG_PORT) PG_SERVICE=postgres-test
# Every ad-hoc statement goes through PSQL, which resolves the container from
# PG_PORT — the port the DSNs above name — rather than from the compose project.
# docker-compose.dev.yml pins `name: margince`, so every checkout on this
# machine resolves to the same project and `$(COMPOSE) exec` lands in whichever
# one brought the stack up first, while the api and the migrator connect through
# the port. Two ways to name one database: a seed run from a second checkout
# went into the first checkout's postgres, and nothing said so.
PG_SERVICE ?= postgres
PSQL = PG_SERVICE=$(PG_SERVICE) bash ../scripts/dev-psql.sh $(PG_PORT)

db-init: ## (Re)apply scripts/db-init.sql to the running Postgres
	$(PSQL) postgres -v ON_ERROR_STOP=1 < ../scripts/db-init.sql

seed-reset: ## Clear the demo RECORDS, keeping the installation and its config (scripts/seed-reset.sql); make seed-dev refills it, no restart needed
	$(PSQL) $(DEV_DB_NAME) -v ON_ERROR_STOP=1 < ../scripts/seed-reset.sql

seed-dev-db: ## Apply the dev DB seed for API-less demo data (scripts/seed-dev.sql); run after seed-dev
	$(PSQL) $(DEV_DB_NAME) -v ON_ERROR_STOP=1 < ../scripts/seed-dev.sql


# The COMPOSED workspace is load-bearing here, not tidiness: cmd/migrate
# applies the enabled units' migrations from the composed extension set, and
# a bare `go run` resolves the committed vanilla stub instead — which returns
# no extensions, applies zero extension migrations, exits 0 and prints
# "schema is at head". Every extension lane would then be green over a
# database that has none of their tables.
migrate migrate-down: export MARGINCE_OWNER_DSN := $(OWNER_DSN)

migrate: composition ## Apply core + custom + composed extension migrations (owner DSN)
	@echo "migrate: applying to $(REDACTED_OWNER_DSN)"
	$(GOWORK_COMPOSED) $(GO) run ./cmd/migrate up

infra-down: ## Stop the dev stack but KEEP the data volumes (clean also drops them)
	$(COMPOSE) down --remove-orphans

clean: ## Tear down the dev stack, containers and data volumes
	$(COMPOSE) down --volumes --remove-orphans
	@docker rm -f fable-pg16 fable-redis 2>/dev/null || true

migrate-up: migrate ## Alias for migrate — apply all pending migrations (owner DSN)

# The version is the current unix second, not the next number in a sequence:
# two branches numbering against the same main claim one number and main stops
# loading. scripts/new-migration.sh carries the full reasoning.
#
# NAME reaches the script through the ENVIRONMENT, and the recipe expands
# $$MIGRATION_NAME rather than $(NAME). make substitutes its own variables into
# the recipe text before any shell sees it, so a quoted $(NAME) is not quoting
# at all — a name carrying a backquote or a quote of its own closes the string
# and the rest runs as shell, well before the script's validation could refuse
# it. Passing the value in the environment leaves the shell nothing to reparse.
migrate-create: export MIGRATION_NAME := $(NAME)
migrate-create: ## Scaffold a core migration pair: make migrate-create NAME=add_renewal_risk
	@bash ../scripts/new-migration.sh "$$MIGRATION_NAME"

migrate-down: composition ## Roll back the last migration(s): make migrate-down [STEPS=n]
	@echo "migrate-down: reverting $(or $(STEPS),1) on $(REDACTED_OWNER_DSN)"
	$(GOWORK_COMPOSED) $(GO) run ./cmd/migrate down --steps $(or $(STEPS),1)

run: composition ## Run the api on :8080 (no db-up/migrate) — go run ./cmd/api
	$(GOWORK_COMPOSED) $(GO) run ./cmd/api --dsn "$(APP_DSN)"

psql: ## Open a psql shell on the dev database (owner role)
	$(COMPOSE) exec postgres psql -U margince_owner -d $(DEV_DB_NAME)

redis-cli: ## Open a redis-cli shell on the dev Redis
	$(COMPOSE) exec redis redis-cli

tidy: ## Sync module deps (go mod tidy)
	$(GO) mod tidy

test-v: composition ## go test -v across the module
	$(GOWORK_COMPOSED) $(GO) test -v ./...

test-cover: composition ## Go unit tests with coverage summary
	$(GOWORK_COMPOSED) $(GO) test -cover ./...

# The container is resolved ONCE, before the loop, and its refusal is not
# swallowed: an empty id inside the loop would make `docker exec` fail every
# time and this target wait forever for a container that is not there.
db-wait: ## Block until Postgres answers pg_isready
	@pg="$$(bash ../scripts/dev-postgres-container.sh $(PG_PORT))" && { \
	  until docker exec -i "$$pg" pg_isready -U margince_owner -d $(DB_NAME) >/dev/null 2>&1; \
	  do sleep 1; done; echo "postgres ready"; }

infra-logs: ## Tail the dev stack logs
	$(COMPOSE) logs -f

infra-reset: ## Stop + wipe volumes, then bring the stack back up (clean + db-up)
	$(MAKE) clean && $(MAKE) db-up

tools-go: tools ## Alias for tools — install the Go gate binaries
