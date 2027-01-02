include scripts/composition-profile.mk

# Thin delegator: the real Makefile lives in backend/ (the Go module root).
# `make check` is the merge gate; `make dev` boots everything.
# The frontend lane is separate (`make frontend-check`) — it needs node+pnpm,
# which not every backend machine has; CI runs both. Since ADR-0120's composed
# SPA lane the dependency runs BOTH ways: `make check-fe` also needs a Go
# toolchain, because the composed registry the frontend typechecks against is
# produced by gen-composition and nothing else can produce it. A machine that
# runs the full gate needs both toolchains; `make frontend-check` alone is still
# the node-only lane.

# Overridable exactly as in backend/Makefile, so a pinned toolchain reaches the
# one target here that invokes the compiler directly instead of delegating.
GO ?= go

# Local go commands build with -trimpath so worktrees share one build cache; see
# the same lines in backend/Makefile. CI and release builds keep the paths.
ifeq ($(CI),)
ifeq (,$(findstring -trimpath,$(GOFLAGS)))
override GOFLAGS += -trimpath
export GOFLAGS
endif
# -trimpath leaves runtime.GOROOT empty in a `go run` tool such as gen-composition,
# so the root of the same go is passed in the environment.
ifeq ($(GOROOT),)
GOROOT := $(shell $(GO) env GOROOT)
export GOROOT
endif
endif

# The deterministic script gates `check-root-gates` fans out. One list, one
# consumer — see the comment on check-root-gates for why they are not that
# target's prerequisites.
ROOT_SCRIPT_GATES := demo-check check-craft-doc test-dev-isolation test-dev-dsn test-dev-env-local test-dev-tunnel test-api-entrypoint \
  test-dev-cleanup test-disk-headroom test-dev-ready test-composed-units test-compose-recreate-guard \
  test-golangci-guard test-scheduled-report test-clock-drift-host test-renovate-liveness test-pace-workflow test-ci-verdict test-ci-integration-proven test-ci-gates-passed-before test-ci-test-budget test-ci-scope-touched test-merge-verdict \
  test-review-coverage test-home-budget-compare test-repeat-changed-tests \
  test-laneorder test-fetch-integration-timing test-shardqueue test-lane-binaries test-integration-artifacts test-merge-go-coverage check-image-pins check-early-pipe-readers check-host-ports ci-doc-parity \
  make-target-parity test-make-target-parity contract-breaking-check \
  test-contract-frontend-drift test-api-notice migration-versions test-migration-versions \
  test-lanes test-census-changed-packages env-reads gofmt go-file-length test-go-file-length fe-file-length test-fe-file-length sh-file-length test-sh-file-length test-test-budget rls-store-path \
  comment-budget test-comment-budget comment-density test-keep-unchanged-mtimes test-phase-timer test-check-lane-end test-slow-statements \
  check-extension-modules go-work-sum \
  no-jurisdiction test-no-jurisdiction \
  pkg-freeze test-pkg-freeze \
  test-dev-postgres-container test-e2e-llm-check test-gate-slot test-check-width \
  test-closing-declaration test-docs-describing test-craft-review test-build-revision \
  test-backend-notices embedded-binary-licenses third-party-files test-third-party-files \
  test-strict-lint-packages test-ci-change-base test-require-check-base

# The release scripts' own tests, which `check-release` fans out. Only the
# release workflows run these scripts, so `make check` leaves them out; the
# release workflows run the lane before they build, and CI runs it on a change
# to a release script or workflow.
RELEASE_SCRIPT_GATES := test-release-version-stamped test-release-patch-base test-release-changelog \
  test-release-tag-version test-release-dist-version test-release-license-stamped \
  test-release-policy-sources-fresh test-release-version-file test-release-tag-on-main \
  test-release-tag-go-proxy test-release-notes test-release-bundle test-release-compose

# How wide the gate fan-out runs: the machine's online core count, so a 4-core
# CI runner and an 18-core laptop each get the width they have without anybody
# setting a flag. `getconf _NPROCESSORS_ONLN` answers on both macOS and Linux;
# the fallback covers a platform where it does not, at the width the CI runner
# has. Override per run (`GATE_JOBS=2 make check-backend`) to leave cores free
# for other sessions checking at the same time.
#
# Four gates writing at once interleaves their output, which make 4.0's
# --output-sync would fix and the 3.81 macOS ships would not. The flag is left
# off rather than probed for: it is not free — it holds a target's output back
# until that target ENDS, so the same switch applied to the long lanes would
# turn a streaming test run into five silent minutes — and every gate here
# already names itself in its own OK:/FAIL: line, with make naming the target
# again on the way out. Set it by hand (`make check-backend MAKEFLAGS=…`) on a
# run whose interleaving you need untangled.
GATE_JOBS ?= $(shell getconf _NPROCESSORS_ONLN 2>/dev/null || echo 4)

# The dev stack's MinIO port. Same default scripts/dev.sh uses.
MINIO_PORT ?= 29000

# The stack THIS worktree runs, in the three places a seed reaches it: the API
# base its records go through, the database its SQL half writes, and the bucket
# its logos and documents land in. `make dev` claims all three per worktree, and
# a seed that resolved only some of them split one seed across two stacks. From
# a linked worktree it resolved NONE of them, so both halves went to the primary
# worktree's stack — silently, because :8080, `margince` and `margince-dev`
# answer whoever asks.
#
# A shell prelude rather than $(shell …): the helpers REFUSE when this worktree
# has no recorded stack, and $(shell) discards an exit status, which would turn
# that refusal into an empty database name and seed the wrong place anyway. Each
# answer lands in its own assignment so `set -e` sees the refusal — a helper
# called inside another command's argument would fail unnoticed.

.PHONY: gate-timings preflight
.PHONY: repeat-changed-tests test-repeat-changed-tests
.PHONY: test-ci-scope-touched
.PHONY: help help-all install dev-fresh prod prod-stop check check-config check-all check-backend check-root-gates check-release check-lane-craft check-lane-gates check-lane-backend check-lane-fe check-lane-generators check-q check-go check-gates check-fe test-gate-slot test-check-width dev dev-stop dev-sweep dev-snapshot dev-restore dev-logs dev-tunnel test-dev-tunnel infra-up seed-dev seed-analytics verify-boot frontend-check frontend-e2e test-offer-browser bench-mobile bench-mobile-check bench-home home-budget test-home-budget-compare e2e-company e2e-brief e2e-llm e2e-llm-guards e2e-llm-report fe-install fe-typecheck fe-typecheck-composed fe-lint fe-compiler-lint fe-build fe-preview fe-format fe-test fe-test-ext fe-ds-gates fe-drift fe-unit fe-unit-ci fe-census fe-unit-merge fe-clock-drift backend-clock-drift fe-edge-padding fe-quality fe-bundle fe-storybook ds-purity font-lock icon-lint ds-spacing ds-spacing-roles space-tokens native-controls ext-imports action-rows storybook fe-uat fe-plays craft-static craft-review test-craft-review craft-residue craft-prose check-craft-doc test-craft-pin test-golangci-guard test-scheduled-report test-clock-drift-host test-renovate-liveness test-pace-workflow test-ci-verdict test-ci-integration-proven test-ci-gates-passed-before test-ci-test-budget test-merge-verdict test-review-coverage test-laneorder test-fetch-integration-timing test-shardqueue test-lane-binaries test-integration-artifacts test-merge-go-coverage secret-scan test-secret-scan test-sbom-sign release-sign test-sbom-census embedded-binary-licenses test-embedded-binary-licenses test-dev-dsn test-dev-env-local test-testdb-redis test-lane-timeout-report test-dev-isolation test-dev-cleanup test-disk-headroom test-dev-ready test-composed-units test-compose-recreate-guard test-api-entrypoint check-image-pins check-early-pipe-readers check-host-ports ci-doc-parity make-target-parity test-make-target-parity check-ext-migrations check-extension-modules go-work-sum contract-breaking-check messaging-rules-drift policy-refresh contract-frontend-drift test-contract-frontend-drift migration-versions test-migration-versions test-lanes env-reads gofmt lint-modules go-file-length test-go-file-length fe-file-length test-fe-file-length sh-file-length test-sh-file-length test-budget test-input-census test-input-census-judge test-strict-lint-packages test-test-budget comment-budget test-comment-budget comment-density test-keep-unchanged-mtimes test-check-lane-end test-slow-statements test-phase-timer comment-stats comment-stats-pin slop-trend rls-store-path no-jurisdiction test-no-jurisdiction pkg-freeze test-pkg-freeze test-release-tag-version test-release-dist-version test-release-license-stamped test-release-policy-sources-fresh test-release-version-file test-build-revision test-release-tag-on-main test-release-tag-go-proxy test-release-notes api-deprecations api-notice test-api-notice test-release-bundle test-release-compose test-release-version-stamped test-closing-declaration test-ci-change-base test-require-check-base test-release-patch-base test-release-changelog docs-describing test-docs-describing test-dev-postgres-container test-e2e-llm-check hooks sbom sbom-normalize sbom-supplement sbom-parity sbom-census sbom-validate sbom-sign release-sign sbom-check sbom-gate e2e-secondary
# Bare `make` lists every command instead of running the first target.
.DEFAULT_GOAL := help

## help — the everyday commands in groups (the default goal); the groups are
## in scripts/make-help.sh.
help:
	@bash scripts/make-help.sh

## help-all — every command: the root targets below, then the backend targets
## `make <name>` delegates into.
help-all:
	@echo "Margince — every make command"
	@echo ""
	@echo "Root:"
	@grep -hE '^## [A-Za-z0-9_-]+ —' $(MAKEFILE_LIST) | sed -E 's/^## /  /'
	@echo ""
	@echo "Backend (each also runnable as \`make <name>\` from the repo root):"
	@$(MAKE) -s -C backend help

## install — one-shot fresh-worktree setup (the factory's worktree-init runs
## this by name): frontend deps + the Go gate binaries + the repo git hooks.
## Idempotent; extend here as new setup steps are needed. A fresh worktree can
## run `make check` / `make dev` immediately after.
install: fe-install tools hooks
	@# Fill the machine-wide Go module cache now, while nothing else needs it.
	@# Every `go` command that still has something to download takes the single
	@# flock at $$GOMODCACHE/cache/lock, so the first gate run in a fresh
	@# worktree can sit silently behind a parallel session's download with
	@# nothing on screen saying why. Downloading per module at setup time makes
	@# the gate runs lock-free. fixtures/ is excluded for the reason
	@# scripts/check-lint-modules.sh states: those units resolve only inside a
	@# test-composed workspace, so `go mod download` cannot run there.
	@set -e; for mod in $$(git ls-files '*go.mod' \
	  | sed -e 's#/go\.mod$$##' -e 's#^go\.mod$$#.#' \
	  | grep -v '^fixtures/'); do \
	  echo "install: go mod download ($$mod)"; \
	  (cd "$$mod" && go mod download); \
	done
	@echo "install: worktree ready (frontend deps + gate tools + hooks + module cache)"

## check-backend — the backend half of the gate: the root deterministic script
## gates plus the backend gate (build, vet, lint, arch-lint, unit + fitness
## tests, contract drift). This is what the CI deterministic-gates job runs.
##
## It still needs no frontend toolchain: contract-frontend-drift is the one leg
## that would, and it skips LOUDLY when pnpm is absent — which is what CI's
## deterministic-gates job does, since it installs Go and nothing else. With pnpm
## present (any `make install` checkout) the leg runs, and that is the case
## #1639 is about: a backend-only author never runs the lane that would
## otherwise catch a stranded frontend schema. On a pull request CI covers the
## same ground from the other side, through fe-quality's fe-drift.
##
## contract-frontend-drift runs first and alone, because it rewrites
## frontend/src/api/schema.d.ts and public-events.ts, and the gates in the
## fan-out read the frontend tree.
##
## Each phase is bracketed by scripts/phase-timer.sh, so a green run ends with a
## table of where its time went. The backend gate is NOT bracketed here. It
## times its own phases, and a phase around them would be their sum counted
## twice. PHASE_TIMER_OWNED tells it this target owns the ledger, so it adds its
## rows to this table instead of resetting and printing one of its own — which
## is what it does when somebody runs it directly (`make check-go`).
##
## CHECK_TREE_GATES=off leaves out every gate that reads the tree the same way
## whatever CHECK_LEGS holds: the contract types, the root script gates, the
## `go build ./...`, drift and composition reproducibility. CI splits CHECK_LEGS
## over several runners, and one of them running these is enough.
CHECK_TREE_GATES ?= on
check-backend:
	@bash scripts/gate-slot.sh acquire $@
	@bash scripts/phase-timer.sh reset
ifneq ($(CHECK_TREE_GATES),off)
	@bash scripts/phase-timer.sh start "frontend contract types (gen:api)"
	$(MAKE) contract-frontend-drift
	@bash scripts/phase-timer.sh stop
	PHASE_TIMER_OWNED=1 $(MAKE) check-root-gates
endif
	PHASE_TIMER_OWNED=1 $(MAKE) -C backend check
	@bash scripts/phase-timer.sh report

## preflight — the gates a few added lines turn red, in seconds: the file-length
## caps, the comment budget and density, and the root compose file ledger.
## Optional, before a gate run; `make check` runs every one of them again.
preflight:
	$(MAKE) -k go-file-length fe-file-length sh-file-length comment-budget comment-density preflight-gates

## check-root-gates — the root deterministic script gates, side by side.
##
## The gates run as a FAN-OUT rather than as a prerequisite list. Every one of
## them is a reader — each either walks the tree and judges what it finds, or
## builds its fixtures under mktemp — so nothing but the list itself ever
## ordered them, and serially they were 191 s of this target (measured, 8-core
## darwin, warm caches).
##
## Named in ROOT_SCRIPT_GATES rather than left as prerequisites here, because a
## prerequisite list AND a sub-make over the same names would run each gate
## twice — the fan-out has to be the only place they are asked for. The fan-out
## line stays a bare `$(MAKE)` line, because
## backend/gates/frontendlaneparity_test.go reads those lines to find the legs,
## and a wrapper would hide all of them.
##
## Run alone, it owns the timing ledger; under check-backend or a `make check`
## lane, PHASE_TIMER_OWNED leaves the ledger to the caller.
check-root-gates:
	@[ -n "$$PHASE_TIMER_OWNED" ] || bash scripts/phase-timer.sh reset
	@bash scripts/phase-timer.sh start "root script gates (x$(words $(ROOT_SCRIPT_GATES)), -j$(GATE_JOBS))"
	$(MAKE) -k -j$(GATE_JOBS) $(ROOT_SCRIPT_GATES)
	@bash scripts/phase-timer.sh stop
	@[ -n "$$PHASE_TIMER_OWNED" ] || bash scripts/phase-timer.sh report

## check-release — the release scripts' own tests, side by side. Not part of
## `make check`: run it after a change to a release script or workflow.
check-release:
	$(MAKE) -k -j$(GATE_JOBS) $(RELEASE_SCRIPT_GATES)

# The steps of `make check` that rewrite files another step reads, measured
# step by step: the frontend install (frontend/node_modules), composition
# (build/composition/), drift (the generated Go, config and docs files) and
# contract-frontend-drift (frontend/src/api/). They run first, one at a time.
CHECK_WRITERS := fe-install composition drift contract-frontend-drift

# The lanes `make check` runs side by side once the writers are done. Under
# CHECK_WRITERS_RAN no lane reaches a writer: composition and fe-drift print a
# line and do nothing, and the backend gate leaves out drift and
# generators-twice. The generators lane runs generators-twice in a copy of the
# tree, so it writes nothing the other lanes read.
CHECK_LANES := check-lane-craft check-lane-gates check-lane-backend check-lane-fe
# Off CI the check is scoped to the change: vitest runs the files the diff
# reaches, generators-twice is left to main-health, as on a pull request, and
# the frontend lane runs only when the `frontend` filter in ci.yml would run it.
# The test-input census is left to the unit leg of a pull request into main;
# one into develop runs no census, so run CHECK_FULL=1 there. fe-census is left
# to the pull request's frontend job: its one type-checked program of the whole
# frontend holds about 10 GB. CHECK_FULL=1 runs all of them, and CI runs the
# lanes in full and the census in its own step.
FE_CHECK_CENSUS = fe-census
ifneq ($(CI)$(CHECK_FULL),)
CHECK_LANES += check-lane-generators
else
FE_UNIT_SCOPE = --changed $(CHECK_BASE_REF) --passWithNoTests
FE_CHECK_CENSUS =
endif

# How many lanes run at once. CI runs all of them. A local run takes the width
# memory allows (scripts/check-width.sh): lanes that do not fit swap each other
# out until tests hit their timeouts. `CHECK_LANE_JOBS=1 make check` runs the
# lanes one after the other and keeps the writers first.
ifeq ($(CI),)
# The fallback keeps a failed script from leaving a bare -j, which has no limit.
CHECK_LANE_JOBS ?= $(or $(shell bash scripts/check-width.sh $(words $(CHECK_LANES))),1)
else
CHECK_LANE_JOBS ?= $(words $(CHECK_LANES))
endif

# Make 3.81, which macOS ships, has no --output-sync, so each lane writes its
# own log. scripts/check-lane-end.sh prints the log of a lane that failed. A
# dry run of `make check` from inside a lane (make-target-parity) points this
# folder somewhere else, so it does not write over the logs of the real run.
CHECK_LANE_LOGS ?= .tmp/check-lanes

.PHONY: demo-check demo-seed demo-guide demo-verify
demo-check:
	@python3 -B scripts/demo/test_edition.py
	@python3 -B scripts/demo/impact.py
	@node --test scripts/demo/reindex.test.mjs

demo-seed:
	@bash scripts/seed-dev.sh --edition

demo-guide: demo-check
	@python3 -B scripts/demo/export.py "$$(date +%F)"
	@for lang in en de vi; do (cd .tmp/demo/$$lang && node "$(CURDIR)/scripts/demo/assets.mjs") || exit 1; done

demo-verify:
	@bash scripts/demo/verify.sh

## check — the full merge gate: both halves, plus the craft bar CI's
## craftsmanship job holds. The writers run first, then five lanes, as many at
## once as CHECK_LANE_JOBS allows: craft static, the root script gates, the
## backend gate, check-fe and generators-twice in a copy of the tree.
## Spelled as recipe lines rather than prerequisites because it owns the timing
## ledger, and a prerequisite would record a phase before the reset. check-fe
## needs `make install` first.
check:
	@bash scripts/require-check-base.sh "$(CHECK_BASE_REF)"
	@bash scripts/gate-slot.sh acquire $@
	@[ -n "$$PHASE_TIMER_OWNED" ] || bash scripts/phase-timer.sh reset
	@bash scripts/phase-timer.sh start "writers ($(CHECK_WRITERS))"
	$(MAKE) -j1 $(CHECK_WRITERS)
	@bash scripts/phase-timer.sh stop
	@rm -rf "$(CHECK_LANE_LOGS)"
	@echo "check: $(words $(CHECK_LANES)) lanes, $(CHECK_LANE_JOBS) at a time, each logs to $(CHECK_LANE_LOGS)/<lane>.log"
	@# -k: with lanes run one after the other, a red lane must not skip the rest.
	@CHECK_WRITERS_RAN=1 PHASE_TIMER_OWNED=1 $(MAKE) -k -j$(CHECK_LANE_JOBS) $(CHECK_LANES)
	@$(MAKE) -s -C backend mcp-inaccessible
	@[ -n "$$PHASE_TIMER_OWNED" ] || bash scripts/phase-timer.sh report

# One lane each. PHASE_LANE puts the lane's phases in a lane of their own in
# the timing table, because they overlap the other lanes' phases. The log
# folder is made on the same line as the sub-make, because `make -n` runs a
# line that holds $(MAKE) and only prints the others.
check-lane-craft:
	@PHASE_LANE=craft bash scripts/phase-timer.sh start "craft static (strict)"
	@mkdir -p "$(CHECK_LANE_LOGS)" && PHASE_LANE=craft $(MAKE) craft-static >"$(CHECK_LANE_LOGS)/craft.log" 2>&1; bash scripts/check-lane-end.sh craft $$? "$(CHECK_LANE_LOGS)/craft.log"
	@PHASE_LANE=craft bash scripts/phase-timer.sh stop

check-lane-gates:
	@mkdir -p "$(CHECK_LANE_LOGS)" && PHASE_LANE=gates $(MAKE) check-root-gates >"$(CHECK_LANE_LOGS)/gates.log" 2>&1; bash scripts/check-lane-end.sh gates $$? "$(CHECK_LANE_LOGS)/gates.log"

check-lane-backend:
	@mkdir -p "$(CHECK_LANE_LOGS)" && PHASE_LANE=backend $(MAKE) -C backend check >"$(CHECK_LANE_LOGS)/backend.log" 2>&1; bash scripts/check-lane-end.sh backend $$? "$(CHECK_LANE_LOGS)/backend.log"

check-lane-fe:
	@if [ -z "$(CI)$(CHECK_FULL)" ] && [ "$$(./scripts/ci-scope-touched.sh frontend "$(CHECK_BASE_REF)")" = no ]; then \
		echo "check: the frontend lane is left out, since no path the frontend filter in ci.yml lists has changed since $(CHECK_BASE_REF) (CHECK_FULL=1 runs it)"; \
		exit 0; \
	fi; \
	$(if $(FE_CHECK_CENSUS),,echo "check: fe-census is left out of the frontend lane (CHECK_FULL=1 or make fe-census runs it)";) \
	mkdir -p "$(CHECK_LANE_LOGS)" && PHASE_LANE=fe $(MAKE) check-fe >"$(CHECK_LANE_LOGS)/fe.log" 2>&1; bash scripts/check-lane-end.sh fe $$? "$(CHECK_LANE_LOGS)/fe.log"

check-lane-generators:
	@PHASE_LANE=generators bash scripts/phase-timer.sh start "generators run twice (in a copy)"
	@mkdir -p "$(CHECK_LANE_LOGS)" && $(MAKE) -C backend generators-twice GENERATORS_IN_COPY=1 >"$(CHECK_LANE_LOGS)/generators.log" 2>&1; bash scripts/check-lane-end.sh generators $$? "$(CHECK_LANE_LOGS)/generators.log"
	@PHASE_LANE=generators bash scripts/phase-timer.sh stop

## check-all — `check` plus the integration lane. `check` reaches that lane
## NOT AT ALL: its `test` target is `go test ./...`, and every integration file
## carries `//go:build integration`, so the lane's packages compile into nothing.
##
## Optional, not the shipping loop: CI runs the whole lane, sharded, on every
## non-draft backend PR, and a contributor runs `make test-it DIR=<pkg>` for the
## packages a change touches. This target is for wanting the whole lane locally.
check-all:
	@bash scripts/phase-timer.sh reset
	@PHASE_TIMER_OWNED=1 $(MAKE) check
	@bash scripts/phase-timer.sh start "backend: integration lane (real Postgres)"
	@PHASE_TIMER_OWNED=1 $(MAKE) -C backend test-integration
	@bash scripts/phase-timer.sh stop
	@bash scripts/phase-timer.sh report

## check-q — quiet `make check`: the full log lands in .tmp/check.log and only an
## excerpt prints on failure (keeps a green run's output to one line).
check-q:
	@mkdir -p .tmp
	@if $(MAKE) check > .tmp/check.log 2>&1; then \
		echo "OK: check-q passed"; \
	else \
		echo "FAIL: check-q (last 40 lines of .tmp/check.log):"; \
		tail -n 40 .tmp/check.log; exit 1; \
	fi

## check-go — the Go half of the gate (backend build, vet, lint, arch-lint, unit
## + fitness tests, contract drift). A scope-aware per-task gate for backend-only
## work; the full `make check` adds the deterministic script gates.
check-go:
	@bash scripts/gate-slot.sh acquire $@
	$(MAKE) -C backend check

## check-gates — the meta-gate lane: the waiver census, the obligations derived
## from the migrations and the contract, and the walk-scope proofs. A dev-loop
## convenience for iterating on those gates, and NEVER a prerequisite of
## check-backend: every test named below lives in `package gates`, which
## `make -C backend check` already runs uncached, so `make check` covers them
## and a prerequisite here would only run them twice.
check-gates:
	@cd backend && $(GO) test -count=1 -run 'TestEveryPackageLevelReasonMapIsAWaiverOrADeclaredFixture|TestEveryWaiversDeclarationIsSweptForStalenessExactlyOnce|TestGatekitServesTestsOnly|TestEveryVersionPinnedTableBumpsItsVersion|TestEveryToolRegistrarIsInvokedByEveryFullRegistry|TestAPublishedFieldNameIsAFieldNameNotProse|TestEveryValidationFieldLiteralNamesAContractField|TestSeamReachableModulesCarryTheirOwnFieldVerdict|TestEveryStoreEntryPointIsAuthGated' ./gates

## gate-timings — where the gates lane spent its time, gate by gate. The lane
## already runs its gates in parallel, so what a run costs is the sum of their
## work over the cores it is given: this prints both, and the costliest gates,
## so an optimization starts from a reading rather than from a guess.
gate-timings:
	@mkdir -p backend/.tmp
	@cd backend && CHECK_BASE_REF="$(CHECK_BASE_REF)" $(GO) test ./gates/ -count=1 -v > .tmp/gate-timings.log 2>&1 || true
	@GATE_TIMING_CORES="$$(getconf _NPROCESSORS_ONLN 2>/dev/null || echo 1)" \
		bash scripts/gate-timings.sh backend/.tmp/gate-timings.log

## infra-up — `db-up` under the name some deploy tooling and UAT guides call
## (infra-down is backend's own). The root's only alias.
infra-up: db-up

## dev — the full local COLD-START stack in a real browser: Postgres + Redis, the api, the
## background worker (cmd/worker — outbox relay + Surface-B runner, always on),
## and the Vite dev server, so the SPA runs against a live api on http://localhost:8080
## (the app on :8080, api behind it on :18080). Starts THIS worktree's stack and
## touches nobody else's: a linked worktree claims its own database, Redis
## logical database, port pair and object bucket, while the primary worktree
## keeps the shared `margince` database on :8080. `DEV_SLUG=<slug>` overrides
## the derived slug for a second stack inside one worktree. A bound port stops
## the boot loudly rather than letting you poll a server from an older branch;
## `make dev-sweep` is the machine-wide clear. Boots COLD: the
## company + admin the api bootstraps from config/margince.yaml and no
## other data, so onboarding and empty states are the default view — run
## `make seed-dev` on top when you want the demo records. Reads an optional
## Anthropic BYOK key from .env.local for the live cold-start read-back. Logs +
## stop handle under .tmp/dev/<slug>/.
dev:
	@bash scripts/dev.sh up "$(DEV_SLUG)"

## dev-fresh — `make dev` onto a REBUILT database: drops it, re-migrates,
## and boots the installation a first customer gets (company + admin,
## no records). Use it when the last session left data behind; plain
## `make dev` keeps whatever is there.
##
## Also the cure for a migration-ledger desync: a boot failing with
## `river migrate up: relation "river_migration" already exists` is the shared
## dev database's ledger disagreeing with its schema, not anything the branch
## did. Rebuild it rather than hand-repairing the ledger — the same rule the
## integration lane states for the test database, for the same reason.
dev-fresh:
	@bash scripts/dev.sh up "$(DEV_SLUG)" --fresh

## dev-stop — stop THIS worktree's dev stack and free its ports, the mirror of
## `make dev`. DEV_SLUG=<slug> names another stack in this worktree; DROP=1 also
## drops its per-slug database (never the shared `margince`). To clear every
## stack on the machine, including other worktrees', use `make dev-sweep`.
dev-stop:
	@bash scripts/dev.sh stop "$(DEV_SLUG)" $(if $(filter 1,$(DROP)),--drop,)

## prod — run this checkout as a customer runs a release: production mode
## and the 14-day trial, through the release's Compose folder with images built
## here. Not for working on the code; that is `make dev`. scripts/prod.sh
## has the details.
prod:
	@bash scripts/prod.sh up

## prod-stop — stop the `make prod` stack. DROP=1 also deletes its
## data and the settings under .tmp/production/.
prod-stop:
	@bash scripts/prod.sh stop $(if $(filter 1,$(DROP)),--drop,)

## dev-snapshot — copy THIS stack's database to `<db>_tmpl`, so `dev-restore`
## can put the world back in about a second instead of a migrate and a reseed.
## The stack must be STOPPED: Postgres will not copy a database a session is
## connected to, and the api's pool redials the moment it is terminated.
## DEV_SLUG=<slug> names another stack in this worktree.
dev-snapshot:
	@bash scripts/dev.sh snapshot "$(DEV_SLUG)"

## dev-restore — put THIS stack's database back exactly as `dev-snapshot` left
## it, with the stack still RUNNING: the clone closes the api's connections and
## its pool redials on the next query. Cheaper AND safer for a long-lived api
## than a reseed, which mints new ids for every record.
dev-restore:
	@bash scripts/dev.sh restore "$(DEV_SLUG)"

## dev-sweep — clear EVERY margince dev stack on this machine: kill every
## api/worker/vite (recorded, orphaned, or belonging to another worktree) and
## forget their claims. `DROP=1` also drops every per-slug margince_dev_*
## database. This is the old bare-`make dev` behaviour, now explicit: `make dev`
## starts your worktree's stack and leaves everyone else's alone.
dev-sweep:
	@bash scripts/dev.sh sweep "" $(if $(filter 1,$(DROP)),--drop,)

## dev-logs — follow the dev stack's log, coloured per process (api/worker/fe)
## and per severity, with the job-queue heartbeat hidden. ROLE=<api|worker|fe|boot>
## narrows to one process, LEVEL=<debug|info|warn|error> sets a severity floor,
## ALL=1 keeps the heartbeat, FOLLOW=0 N=<n> prints the last n lines and exits.
## A dev view only — the servers' own output stays plain text for a collector.
dev-logs:
	@bash scripts/dev-logs.sh

## dev-tunnel — a public https address for THIS worktree's stack, so Meta and
## Zalo can call its webhooks. It starts a proxy on 127.0.0.1 that passes on only
## /v1/channel-events/ and Zalo's domain file, opens a Cloudflare quick tunnel to
## it, writes the address to .env.local as MARGINCE_API_BASE_URL and restarts the
## stack. It stays in the foreground; Ctrl-C closes it and takes the line back out.
## Needs cloudflared. docs/how-to/reach-a-dev-stack-from-meta-and-zalo.md has the rest.
dev-tunnel:
	@bash scripts/dev-tunnel.sh "$(DEV_SLUG)"

## test-ci-scope-touched — prove scripts/ci-scope-touched.sh, which `make check`
## asks whether the frontend filter in ci.yml reaches the change, on planted changes.
test-ci-scope-touched:
	bash scripts/test-ci-scope-touched.sh

## test-dev-tunnel — prove the dev tunnel's proxy passes on only the webhooks and
## Zalo's domain file, and that it edits only its own line of .env.local.
test-dev-tunnel:
	node --test scripts/dev-tunnel.test.mjs

# Every name this file does not define runs in backend/, so a target added
# there is reachable from here with no edit, and a typo fails with backend's own
# "No rule to make target". FORCE makes the rule run even where a root folder
# shares the name (tools/, composition/). A forwarded name must stay out of
# .PHONY: make looks for no pattern rule for a phony target, so it would do
# nothing and exit 0.
%: FORCE
	$(MAKE) -C backend $@

.PHONY: FORCE
FORCE:

# The match-anything rule above would otherwise try to remake this file.
Makefile: ;
scripts/composition-profile.mk: ;

## check-fe — the frontend half of the gate (part of `make check`). Its first
## leg, fe-typecheck-composed, installs the frontend deps, and the check below
## fails loudly if they are still missing after that. The CI frontend job runs
## this too.
check-fe: fe-typecheck-composed
	@bash scripts/gate-slot.sh acquire $@
	@[ -d frontend/node_modules ] || { echo "check-fe: frontend/node_modules missing — run 'make install' (or 'make fe-install') first" >&2; exit 1; }
	@bash scripts/phase-timer.sh start "frontend: core suite (ds-gates, drift, lint, unit, build)"
	$(MAKE) frontend-check
	@bash scripts/phase-timer.sh stop
	# The unit screens' own suites. Ordered AFTER frontend-check on purpose: it
	# is the composed lane, so it costs a composition, and there is no point
	# paying for it when the core suite is already red.
	@bash scripts/phase-timer.sh start "frontend: unit screens (composed workspace)"
	$(MAKE) fe-test-ext
	@bash scripts/phase-timer.sh stop
	@[ -n "$$PHASE_TIMER_OWNED" ] || bash scripts/phase-timer.sh report

## The app's type-checked program outgrows the 4 GB heap Node gives by default.
FE_HEAP = NODE_OPTIONS="$${NODE_OPTIONS:-} --max-old-space-size=6144"

## fe-lint — Biome lint the frontend.
fe-lint:
	cd frontend && pnpm install --frozen-lockfile && pnpm lint
## fe-compiler-lint — the React Compiler's rules (eslint-plugin-react-hooks);
## any finding fails.
fe-compiler-lint:
	cd frontend && pnpm install --frozen-lockfile && pnpm lint:compiler
## fe-build — production build of the web app.
fe-build:
	cd frontend && pnpm install --frozen-lockfile && $(FE_HEAP) pnpm build
## fe-preview — preview the production build.
fe-preview:
	cd frontend && pnpm preview
## fe-format — Biome format --write the frontend source.
fe-format:
	cd frontend && pnpm exec biome format --write src
## fe-test — frontend unit tests (vitest).
fe-test:
	cd frontend && pnpm install --frozen-lockfile && pnpm test

## fe-test-ext — the UNIT SCREENS' own vitest suites
## (extensions/*/frontend/**/*.test.tsx), which `make check-fe` runs.
##
## A second lane rather than files added to `make fe-test`, for the reason
## fe-typecheck-composed is a second lane: a unit screen reads its copy through
## "@composition/copy" and calls routes that exist only in the merged contract,
## so its suite passes only against a COMPOSED tree. Hence the dependency on
## `composition` and the MARGINCE_COMPOSITION_FRONTEND export — the same switch
## the composed typecheck and the composed build use.
##
## Until this target existed these suites ran in no lane at all: vitest's root is
## frontend/, so its default include never reached extensions/, and 2230 tests
## ran with none of them from a unit. They were typechecked and never executed.
fe-test-ext: composition
	$(FE_SHUFFLE_NOTE)
	@[ -f build/composition/frontend/extlocales.gen.ts ] || { echo "fe-test-ext: build/composition/frontend/extlocales.gen.ts is missing after 'make composition' — a unit screen's suite would resolve the empty-tree copy registry and fail on every string" >&2; exit 1; }
	@# The ROOT install first, and the order is load-bearing: the composed
	@# workspace links react, react-dom, @tanstack/react-query and @types/react
	@# out of frontend/node_modules so a unit cannot get a second copy of what
	@# the host owns, and those link targets have to exist.
	cd frontend && pnpm install --frozen-lockfile
	@# Then the composed workspace, which is what resolves a unit's OWN
	@# dependencies — its dev deps and its peers — from inside the unit's
	@# directory. The root workspace no longer holds unit layers as members
	@# (pnpm-workspace.yaml says why), so without this a unit's screen resolves
	@# neither its test renderer nor its peers at all.
	@#
	@# --no-frozen-lockfile, and EXPLICITLY: this lockfile is GENERATED, under
	@# ignored build output, and regenerating it is the point. Omitting the flag
	@# relies on pnpm's default, which flips to frozen when CI=true — so a fresh
	@# checkout passed while any environment that REUSES build/ failed with
	@# ERR_PNPM_OUTDATED_LOCKFILE the moment the member set changed. That is a
	@# persistent runner, or a laptop with CI set. The root install above keeps
	@# --frozen-lockfile, which is the property this whole change buys.
	cd build/composition-frontend/workspace && pnpm install --no-frozen-lockfile
	cd frontend && MARGINCE_COMPOSITION_FRONTEND=../build/composition/frontend pnpm test:ext \
		$(if $(FE_COVERAGE),--coverage.enabled)
	@# The same acceptance test the core report gets, on the report that is
	@# about to be uploaded beside it. An lcov whose records name paths the
	@# scanner cannot resolve is dropped SILENTLY — the scan succeeds and the
	@# tier reads as untested, which is the failure this lane was added to stop.
	$(if $(FE_COVERAGE),frontend/scripts/check-lcov-paths.sh frontend/coverage-ext/lcov.info)

## ds-purity — design-system token purity (no raw hex/rgb outside tokens.css).
ds-purity:
	frontend/scripts/check-ds-purity.sh
## font-lock — font-family lock lint (the sanctioned families only, and the mono
## face on code, pre, samp and .code-block alone). Its test runs beside it: every
## mono arm is planted in a fixture tree, because an arm that stopped firing would
## read exactly like a clean tree.
font-lock:
	frontend/scripts/check-font-lock.sh
	bash frontend/scripts/check-font-lock.test.sh
## icon-lint — icon-glyph lock lint (UI chrome draws icon components only).
icon-lint:
	frontend/scripts/check-icon-glyph.sh
## ds-spacing — spacing gate: no NEW raw-px margin/padding/gap, in inline styles
## (*.tsx) or in stylesheets (*.css outside the design-system tier, which defines
## the scale). Diff-scoped vs origin/main; use the --space-* scale or a layout class.
## check-ds-spacing.test.sh runs beside it because the gate reports success both
## when it inspected everything and when its pathspecs reached nothing: the census
## is the only thing that can tell those two apart.
ds-spacing:
	frontend/scripts/check-ds-spacing.sh
	bash frontend/scripts/check-ds-spacing.test.sh

## ds-spacing-roles — the other half of the spacing rule: a screen may not
## re-space a design-system primitive, and where the design language has a role
## for a context it spells the role rather than the rung it equals today
## (var(--gapActions) between two buttons, var(--padCard)/var(--padPanel) inside
## a surface, var(--gapCards) between siblings). ds-spacing holds the vocabulary
## — a token, never a raw px — and passes `gap: var(--space-5)` between two
## buttons, which is how one relationship came to be spelled 8, 12 and 20.
##
## WHOLE-TREE, unlike its diff-scoped sibling: the tree was cleared to zero
## before this bar was armed. It also has to be, to hold what a diff cannot see
## — promoting a class INTO the design system turns every untouched screen rule
## about it into a second opinion, and no line of that diff is in a screen.
## Its test runs beside it: this gate's verdict is testable against fixture
## trees, and an arm that stopped firing would read exactly like a clean tree.
ds-spacing-roles:
	frontend/scripts/check-ds-spacing-roles.sh
	bash frontend/scripts/check-ds-spacing-roles.test.sh

## space-tokens — every --space-* token a stylesheet USES is DEFINED. An
## undefined custom property resolves to nothing rather than to a smaller
## value, so the declaration is dropped silently and the element renders with
## none: `--space-5` was missing while six rules spelled it, and the composer
## drawer clipped its own heading against the viewport edge.
space-tokens:
	frontend/scripts/check-space-tokens.sh
## native-controls — no browser-drawn control: `<select>`, `<option>`,
## `<optgroup>` or a native date input (`type="date"` on `input` or
## `TextInput`) anywhere under frontend/src or extensions/*/frontend. It is a
## census rule over the TypeScript AST — see
## frontend/census/rules/native-controls.census.ts — so it runs in `fe-census`
## with the other rules. This target runs that rule alone.
native-controls:
	cd frontend && pnpm install --frozen-lockfile && pnpm exec vitest run \
		-c vitest.census.config.ts -t native-controls
## action-rows — two buttons side by side sit in a row that says so: a container
## whose element children are two or more buttons takes `gap: var(--gapActions)`,
## from a class it names or from its own inline style. The only gate that reads
## BOTH sides of the class name, which is what it takes to see the failure a
## stylesheet cannot: a row with no rule at all. `.modal-actions`, `.pn-actions`
## and `.worklist-manager-control` were spelled in ten places in the markup and
## in no stylesheet, so ten rows of buttons rendered with no gap, no alignment
## and no margin, and every gate in the tree passed them. The rule is
## frontend/census/rules/actionrow.census.ts, so it runs in `fe-census`; this
## target runs it alone.
action-rows:
	cd frontend && pnpm install --frozen-lockfile && pnpm exec vitest run \
		-c vitest.census.config.ts -t actionrow
## ext-imports — a unit screen reaches the core only through the published
## surface (frontend/package.json's exports map) and npm only through what its
## own package declares. The frontend has no module boundary of its own, so
## this gate IS the boundary. The rule is
## frontend/census/rules/ext-imports.census.ts, so it runs in `fe-census`;
## frontend/scripts/ext-imports.test.ts keeps the detector's planted cases.
## This target keeps its name for anyone who runs the gate on its own.
ext-imports:
	cd frontend && pnpm install --frozen-lockfile && pnpm exec vitest run \
		-c vitest.census.config.ts -t ext-imports

## seed-dev — create/refresh the demo installation (admin@demo.test /
## demo-password-123) through the public API, then seed
## demo FX rates (SQL — fx_rate has no API). Stack must be running
## (make dev). Idempotent; re-runs log in instead of re-bootstrapping. Last, it
## queues the first finance sync for the customers the SQL linked.
seed-dev:
	./scripts/seed-dev.sh
	$(MAKE) -C backend seed-dev-db
	./scripts/seed-dev.sh --queue-finance-sync

## seed-analytics — invented records for every Analytics Overview state,
## through the public API, on a stack that `make seed-dev` already seeded.
## Variants by ANALYTICS_WORKFLOW, ANALYTICS_TARGET, ANALYTICS_INDIVIDUAL and
## ANALYTICS_FISCAL_START_MONTH (see the script's header). Idempotent.
seed-analytics:
	./scripts/seed-analytics.sh

## check-config — run --check-config for the api and the worker on the dev
## files (or CONFIG=, CONFIG_FILE=, ENV_FILE=), and fail when either refuses
## them. Each program checks only the settings it reads. Opens no database.
check-config:
	@./scripts/check-config.sh

## verify-boot — prove a running, seeded stack end to end: seeded-admin
## login, seeded contacts visible over /v1, frontend production build.
## Pure client (make dev, then make seed-dev — dev boots cold); fails loudly,
## never skips.
verify-boot:
	./scripts/verify-boot.sh


## frontend-check — the frontend merge lane. The design-system gates
## run first: cheap fail-closed greps
## on top of the vitest conformance suite, so the discipline holds even if
## the test tree regresses. The gen:api + diff pair is the
## TS type-drift gate: src/api/schema.d.ts is generated from crm.yaml, and a
## contract change that skips regeneration would silently strand the frontend
## types, so regenerate and commit them together.
##
## It is spelled as the four legs below rather than inline, because CI runs
## those legs as separate jobs in PARALLEL and both callers have to mean the
## same thing. A leg added here reaches CI through the `fe-quality` /
## `fe-unit` / `fe-bundle` aggregates; a leg added only to a CI job would run
## in no local gate at all.
##
## One sub-make under -k, so a red leg does not hide the legs after it: a run
## names every finding. -j1 keeps the legs one at a time under a parallel
## caller, because several of them install into one frontend/node_modules.
frontend-check:
	$(MAKE) -k -j1 fe-ds-gates fe-drift fe-file-length fe-lint fe-compiler-lint fe-unit $(FE_CHECK_CENSUS) fe-build

## fe-ds-gates — the frontend's cheap grep gates on their own, so the CI job that
## wants only them does not also pull a vitest run behind them. Most are
## design-system rules; check-contract-fetch.sh is a contract-transport one, and
## it lives here because what makes a gate belong is being a grep over both
## frontend trees, not which rule it holds.
##
## This recipe is also the list check-ext-frontend-walk.test.sh reads: it holds
## that every gate here reads extensions/*/frontend and not frontend/src alone,
## because a gate scanning a smaller tree than it claims reports PASS and
## nothing notices. A gate added below is measured by that test or named in it.
fe-ds-gates:
	frontend/scripts/check-ds-purity.sh
	frontend/scripts/check-font-lock.sh
	bash frontend/scripts/check-font-lock.test.sh
	frontend/scripts/check-icon-glyph.sh
	frontend/scripts/check-ds-spacing.sh
	bash frontend/scripts/check-ds-spacing.test.sh
	frontend/scripts/check-ds-spacing-roles.sh
	bash frontend/scripts/check-ds-spacing-roles.test.sh
	frontend/scripts/check-space-tokens.sh
	bash frontend/scripts/check-space-tokens.test.sh
	frontend/scripts/check-contract-fetch.sh
	bash frontend/scripts/check-contract-fetch.test.sh
	bash frontend/scripts/check-ext-frontend-walk.test.sh

## fe-drift — the TS type-drift gate on its own: regenerate from the contract
## and fail if the committed types moved.
##
## One spelling, shared with check-backend's contract-frontend-drift leg: the
## artifact list and the "did the generator actually rewrite it" census live in
## the script, so the two lanes cannot come to disagree about what a contract
## change owes. The script skips only when pnpm is absent, which cannot happen
## on this lane — check-fe fails first if the frontend deps are missing.
##
## Under CHECK_WRITERS_RAN the script does not run: `make check` ran it before
## its lanes, and a second run here would rewrite the types while the other
## lanes read them.
fe-drift:
ifdef CHECK_WRITERS_RAN
	@echo "fe-drift: make check's writers phase ran check-contract-frontend-drift.sh before this lane"
else
	cd frontend && pnpm install --frozen-lockfile
	@./scripts/check-contract-frontend-drift.sh
	cd frontend && pnpm gen:approval-reading --check
endif
	cd frontend && pnpm gen:essential-copy --check

## fe-unit — the vitest suite. FE_COVERAGE=1 instruments the run so it also
## writes frontend/coverage/lcov.info for the `sonarcloud` job — ONE execution
## producing both the verdict and the report, because running the suite a second
## time to collect coverage doubles the lane for a file the first run could have
## written. Off by default: nobody reads an lcov file locally and instrumenting
## for one costs about a third of the run, so a developer does not pay it.
##
## The provider and the reporter live in frontend/vite.config.ts rather than on
## this command line, because the reporter carries an option (`projectRoot`) and
## a CLI `--coverage.reporter` REPLACES the configured entry, option and all.
## check-lcov-paths.sh is the report's acceptance test: an lcov naming files the
## scanner cannot resolve is indistinguishable, everywhere downstream, from a
## suite that covers nothing. Both it and the shard-union gate have their own
## tests run on EVERY invocation of this target rather than beside the gates
## themselves, because neither gate runs outside CI — one wants FE_COVERAGE, the
## other wants four blobs — while an edit to either lands on a bare
## `make fe-unit`.
##
## FE_SHARD=k/N runs slice k of N instead of the whole suite, and writes a BLOB
## The shard run carries a SECOND reporter, `default`, and it is the only thing
## that says which test failed. `blob` writes its report to a file and prints
## nothing, and the upload step that would have carried that file is skipped
## when the test step fails — so a red shard produced a log with no test name in
## it anywhere, and the merge job that would have printed one never ran. Two
## reporters cost a few hundred lines of passing output and are the difference
## between a finding and a bisect.
##
## report rather than an lcov: one slice's coverage is not a measurement of
## anything until every slice is added to it, so the shard runs hand their blobs
## to `fe-unit-merge` and the lcov and its gates live there. Unset — the local
## default, and the only way to reach a verdict in one command — runs everything
## and writes the report directly.
FE_COVERAGE ?=
FE_SHARD ?=
FE_UNIT_ENV =
## Named on both sides because vitest's own default for --merge-reports moved
## between majors (.vitest-reports → .vitest/blob); the upload step reads it too.
FE_BLOB_DIR := .vitest-reports
## TEST_SHUFFLE_SEED=<n> shuffles the tests inside each vitest file with that
## seed (frontend/scripts/vitest-shards.ts); CI passes its run number. Unset,
## they run in source order.
FE_SHUFFLE_NOTE = $(if $(TEST_SHUFFLE_SEED),@echo "$@: test order seed $(TEST_SHUFFLE_SEED); replay: make $(if $(FE_UNIT_ENV),fe-unit-ci,$@) TEST_SHUFFLE_SEED=$(TEST_SHUFFLE_SEED) or cd frontend && $(if $(FE_UNIT_ENV),$(FE_UNIT_ENV) )TEST_SHUFFLE_SEED=$(TEST_SHUFFLE_SEED) $(if $(filter fe-test-ext,$@),MARGINCE_COMPOSITION_FRONTEND=../build/composition/frontend pnpm test:ext,pnpm exec vitest run) <file>")
fe-unit:
	$(FE_SHUFFLE_NOTE)
	node --test scripts/ensure-pnpm.test.mjs
	bash frontend/scripts/check-lcov-paths.test.sh
	bash frontend/scripts/check-shard-union.test.sh
	cd frontend && pnpm install --frozen-lockfile && $(FE_UNIT_ENV) pnpm exec vitest run $(FE_UNIT_SCOPE) \
		$(if $(FE_SHARD),--shard=$(FE_SHARD) --reporter=blob --outputFile=$(FE_BLOB_DIR)/blob-$(subst /,-,$(FE_SHARD)).json --reporter=default) \
		$(if $(FE_COVERAGE),--coverage.enabled)
	$(if $(FE_SHARD),,$(if $(FE_COVERAGE),frontend/scripts/check-lcov-paths.sh frontend/coverage/lcov.info))

## fe-unit-ci — fe-unit in the vitest pool CI uses, over the files fe-unit would run here.
# Not `--pool`: it overrides the pool of every project, and two keep threads in CI.
fe-unit-ci:
	$(MAKE) fe-unit FE_UNIT_ENV="CI=true"

## fe-census — the whole-tree censuses: frontend/census/census.test.ts walks
## and parses frontend/src, frontend/scripts and every extension frontend layer
## once, then runs each rule in frontend/census/rules/ as its own named case.
## fe-unit excludes census/, so each census runs once, on one parse.
## The shared type-checked program outgrows the 4 GB heap Node gives a thread by
## default. A thread past its heap dies as "Worker exited unexpectedly", naming no rule.
fe-census:
	cd frontend && pnpm install --frozen-lockfile && \
		$(FE_HEAP) pnpm exec vitest run \
		-c vitest.census.config.ts

## fe-unit-merge — one measurement out of the shards' blob reports. CI only:
## nothing produces a blob unless FE_SHARD asked for one.
##
## Both of its own outputs land in .vitest-merge/ rather than beside the blobs:
## `--merge-reports` parses EVERY file in .vitest-reports/, so a discovery list
## written there stops the merge with a JSON syntax error on its own input.
##
## `vitest --merge-reports` runs no test. It reads the blobs, replays their
## results into one verdict and hands the merged coverage to the reporter
## configured in vite.config.ts, so the lcov the scanner reads is built the same
## way whether the suite ran in one job or in several.
##
## Then both gates, in the order their failures are worth reading: the union
## check first, because a report describing two thirds of the suite makes every
## number after it answer the wrong question, and the path check second, on the
## file that is about to be uploaded.
fe-unit-merge:
	cd frontend && pnpm install --frozen-lockfile && mkdir -p .vitest-merge && \
		pnpm exec vitest list --filesOnly >.vitest-merge/discovered.txt && \
		pnpm exec vitest --merge-reports=$(FE_BLOB_DIR) --coverage.enabled \
			--reporter=default --reporter=json --outputFile.json=.vitest-merge/merged.json
	frontend/scripts/check-shard-union.sh frontend/.vitest-merge/merged.json frontend/.vitest-merge/discovered.txt
	frontend/scripts/check-lcov-paths.sh frontend/coverage/lcov.info

## fe-clock-drift — the same vitest suite, run as if it were FE_CLOCK_SKEW_DAYS
## from now, and required to reach the same verdict. A test whose result depends
## on the calendar fails here whatever shape its fixture takes.
##
## Not part of `frontend-check` and not a pull-request gate: what breaks these
## tests is time passing rather than a diff, so it runs daily on `main` from
## scheduled.yml. docs/reference/make-targets.md carries the rest of the why.
##
## The skew is 200 days: past every quarter boundary, renewal window and expiry
## this product's fixtures carry, and short of the ten-year dates a fixture uses
## to mean "effectively never". An unparsable value FAILS rather than shifting
## nothing, and the setup asserts the shift took.
FE_CLOCK_SKEW_DAYS ?= 200
fe-clock-drift:
	cd frontend && pnpm install --frozen-lockfile && \
		FE_CLOCK_SKEW_DAYS=$(FE_CLOCK_SKEW_DAYS) pnpm exec vitest run

## backend-clock-drift — the same suites at a moved clock, required to reach the
## same verdict. BACKEND_CLOCK_SKEW names the applier beside the amount
## (`machine:200` in CI, `database:200` or `fixture:200` locally) and has no
## default, because the three do not compose; internal/shared/clockskew says
## what each reaches. Not in `make check`: time passing breaks these, not a diff.
backend-clock-drift:
	@BACKEND_CLOCK_SKEW=$(BACKEND_CLOCK_SKEW) ./scripts/backend-clock-drift.sh

## test-clock-drift-host — prove shifted-clock orchestration restores before
## returning, including failed suites, timeout, interruption and retryable recovery.
test-clock-drift-host:
	@bash scripts/test-clock-drift-host.sh

## repeat-changed-tests — every Go and vitest test the branch adds or changes
## against REPEAT_BASE, run many times on a loaded machine. An integration test
## in the plan needs `make db-up` and `make test-db-up`. Not in `make check`:
## the `repeat-changed-tests` job of ci.yml runs it on a pull request.
REPEAT_BASE ?= origin/main
repeat-changed-tests:
	@plan="$$(mktemp)"; trap 'rm -f "$$plan"' EXIT; \
	./scripts/repeat-changed-tests.sh plan "$(REPEAT_BASE)" "$$plan" && ./scripts/repeat-changed-tests.sh run "$$plan" "$(REPEAT_BASE)"

## test-repeat-changed-tests — prove the repeat job's scope sees every test
## file, and that its log reader names the attempt of each failure.
test-repeat-changed-tests:
	@bash scripts/repeat-changed-tests.test.sh

## fe-quality — every leg of the frontend gate EXCEPT the unit suite and the
## bundle, which CI runs beside this one. Needs Go: the composed lane composes.
fe-quality: fe-typecheck-composed
	$(MAKE) fe-ds-gates
	$(MAKE) fe-drift
	$(MAKE) fe-file-length
	$(MAKE) fe-lint
	$(MAKE) fe-compiler-lint
	$(MAKE) fe-test-ext

## fe-bundle — the production bundle plus the Storybook catalog, the two legs
## that only compile. Storybook is CI-only (it is not in `frontend-check`): a
## story that fails to compile or register must not reach main, but it is not
## something a developer needs to rebuild on every local gate run.
fe-bundle:
	$(MAKE) fe-build
	$(MAKE) fe-storybook

## fe-storybook — build the Storybook catalog in test mode: stories must compile and
## register; source maps, docgen and tree-shaking are off. `pnpm build-storybook` stays full.
fe-storybook:
	cd frontend && pnpm install --frozen-lockfile && pnpm build-storybook --test

## fe-install — install the frontend deps (pnpm, frozen lockfile). The FE half
## of `make install`; also what `fe-uat` / `dev` assume has run.
fe-install:
	node scripts/ensure-pnpm.mjs
	cd frontend && pnpm install --frozen-lockfile

## fe-typecheck — TypeScript typecheck of the frontend (tsc project build, no
## app build). A scope-aware per-task gate for FE-only work.
fe-typecheck:
	cd frontend && pnpm install --frozen-lockfile && $(FE_HEAP) pnpm exec tsc -b

## fe-typecheck-composed — the COMPOSED frontend lane (ADR-0120): typecheck the
## same sources against the generated registry under build/composition/frontend/
## instead of the committed empty-tree stub. The TypeScript mirror of building
## the backend under GOWORK=build/composition/go.work — one program, two
## registries, both proven to compile.
##
## It composes FIRST rather than assuming a composition is on disk, and then
## refuses to run if the generated file is still absent. A lane that skipped
## the generation step and fell back to the vanilla alias would typecheck a
## registry nobody composed and report it as the composed one — the same
## "gate that quietly checks nothing" the CI workflow's own comments warn
## about. Part of `make check-fe`, so the merge gate covers both lanes.
fe-typecheck-composed: composition
	@# The frontend half's ledger is reset HERE rather than in check-fe, because
	@# this is check-fe's prerequisite: it records its phase before check-fe's
	@# recipe runs at all, so a reset there deleted the seconds just measured and
	@# printed a table one row short.
	@[ -n "$$PHASE_TIMER_OWNED" ] || bash scripts/phase-timer.sh reset
	@bash scripts/phase-timer.sh start "frontend: composed typecheck"
	@[ -f build/composition/frontend/extensions.gen.ts ] || { echo "fe-typecheck-composed: build/composition/frontend/extensions.gen.ts is missing after 'make composition' — the composed frontend lane has nothing to typecheck against" >&2; exit 1; }
	@# The ROOT install first, and the order is load-bearing: the composed
	@# workspace links react, react-dom, @tanstack/react-query and @types/react
	@# out of frontend/node_modules so a unit cannot get a second copy of what
	@# the host owns, and those link targets have to exist.
	cd frontend && pnpm install --frozen-lockfile
	@# Then the composed workspace, which is what resolves a unit's OWN
	@# dependencies — its dev deps and its peers — from inside the unit's
	@# directory. The root workspace no longer holds unit layers as members
	@# (pnpm-workspace.yaml says why), so without this a unit's screen resolves
	@# neither its test renderer nor its peers at all.
	@#
	@# --no-frozen-lockfile, and EXPLICITLY: this lockfile is GENERATED, under
	@# ignored build output, and regenerating it is the point. Omitting the flag
	@# relies on pnpm's default, which flips to frozen when CI=true — so a fresh
	@# checkout passed while any environment that REUSES build/ failed with
	@# ERR_PNPM_OUTDATED_LOCKFILE the moment the member set changed. That is a
	@# persistent runner, or a laptop with CI set. The root install above keeps
	@# --frozen-lockfile, which is the property this whole change buys.
	cd build/composition-frontend/workspace && pnpm install --no-frozen-lockfile
	@[ -f build/composition/api/crm.yaml ] || { echo "fe-typecheck-composed: build/composition/api/crm.yaml is missing after 'make composition' — the composed lane has no merged contract to type the client against" >&2; exit 1; }
	cd frontend && pnpm gen:composed-types
	@[ -f build/composition-frontend/schema.d.ts ] || { echo "fe-typecheck-composed: pnpm gen:composed-types produced no schema.d.ts — the composed lane would silently typecheck against the committed contract" >&2; exit 1; }
	cd frontend && pnpm exec tsc -p tsconfig.composed.json
	# And the composed lane's TESTS, which no other project compiles: the app
	# and node projects do not include extensions/ (it cannot typecheck there),
	# and tsconfig.composed.json excludes *.test.*. Without this line a unit
	# screen's test fixtures are checked by nothing, since vitest transpiles
	# without typechecking.
	cd frontend && pnpm exec tsc -p tsconfig.composed-tests.json
	@bash scripts/phase-timer.sh stop

## frontend-e2e — the screen acceptance (mocked API) harness (AC-<screen>-N + axe WCAG AA
## + PERF-1's held-read claim) against the built app over the seed mock.
## Set BASE_URL to point the same suite at a live backend.
##
## `pnpm e2e` builds the BUNDLE and not the typecheck in front of it. That
## typecheck is `pnpm build`'s first half and it dominates the build — vite
## emits in seconds and `tsc -b` takes over a minute of them. This
## lane is about what the built app renders; whether the sources typecheck is
## fe-bundle's question, it runs the same `tsc -b` on every change that reaches
## here (both jobs sit behind the same frontend classifier and both are in the
## `ci` aggregate), and a type error therefore still fails the merge. What the
## two share is `build:bundle`, so the app this suite exercises cannot quietly
## become a different artefact from the one that ships.
## E2E_ARGS reaches `playwright test`; CI passes `--shard=i/n` there.
frontend-e2e:
	cd frontend && pnpm install --frozen-lockfile && pnpm e2e $(E2E_ARGS)

## test-offer-browser — follow a proposal from the overnight job into the composer.
test-offer-browser: fe-build
	IT_TAGS=integration,browser $(MAKE) test-it DIR=backend/internal/compose/integration RUN=TestBrowserFollowsTheReconciledProposal

## e2e-secondary — the `@smoke` end-to-end tests in WebKit and Firefox, on
## Playwright's own engine builds. The daily `fe-secondary-browsers` job in
## scheduled.yml runs it; pull requests stay on Chromium. Needs the engines
## installed once: `cd frontend && pnpm exec playwright install webkit firefox`.
## MARGINCE_E2E_SECONDARY=1 swaps the config's projects, so `pnpm e2e` never
## collects a second engine.
e2e-secondary:
	cd frontend && pnpm install --frozen-lockfile && MARGINCE_E2E_SECONDARY=1 pnpm e2e $(E2E_ARGS)

## bench-mobile — MOBILE-AC-2: record open p95 under the 300ms PERCEIVED budget
## on a throttled Fast-3G profile at 390px (MOBILE-PARAM-2). Run by hand and by
## the weekly scheduled job, which proposes the record as a pull request:
## `pnpm e2e` does not collect this spec and this target collects nothing else.
## It is the ONLY place that budget is asserted: throttled p95 is the harder of
## the two conditions, so a budget that holds here holds unthrottled by
## construction.
BENCH_RENDER ?= 1
bench-mobile:
	cd frontend && pnpm install --frozen-lockfile && $(FE_HEAP) pnpm build && \
		MARGINCE_BENCH_MOBILE=1 MARGINCE_BENCH_RECORD=1 pnpm exec playwright test
	@if [ -n "$(BENCH_RENDER)" ]; then $(MAKE) --no-print-directory perfdoc; fi

## bench-home — R01 and R07: a full load of Home, a return to it and a
## refresh of it, on a production build against a running stack's api, timed
## by the app's own journey marks and judged by the answers the page received.
## BENCH_API_PORT is the api port that stack's banner prints.
## It records nothing and `pnpm e2e` does not collect its spec. BASE_URL and
## the mobile switch are cleared, so it always measures the build it made.
bench-home:
	@test -n "$(BENCH_API_PORT)" || { echo "bench-home: set BENCH_API_PORT to the api port of a running stack"; exit 2; }
	cd frontend && pnpm install --frozen-lockfile && $(FE_HEAP) pnpm build && \
		env -u BASE_URL -u MARGINCE_BENCH_MOBILE MARGINCE_BENCH_HOME=1 BACKEND_PORT=$(BENCH_API_PORT) \
		pnpm exec playwright test

## home-budget — Home's per-PR budget: the API check on its own corpus (needs
## db-up), then the day paint and CLS of a production bundle against the
## running api on BENCH_API_PORT, which holds the seed-dev data. The advisory
## CI job home-budget runs it; scripts/home-budget.sh has the details.
home-budget:
	@test -n "$(BENCH_API_PORT)" || { echo "home-budget: set BENCH_API_PORT to the api port of a running stack"; exit 2; }
	BENCH_API_PORT=$(BENCH_API_PORT) bash scripts/home-budget.sh

## test-home-budget-compare — prove the comparison home-budget makes against
## the merge base still reads the check's lines. A parser that stopped reading
## them finds no metric and reports no slowdown.
test-home-budget-compare:
	@python3 -B scripts/home_baseline_test.py
	@bash scripts/home-budget-compare.test.sh

## bench-mobile-check — the same measurement, writing NOTHING: a check run by
## hand without touching the published page, as bench-perf-check is beside
## bench-perf.
##
## MARGINCE_BENCH_RECORD is CLEARED rather than left unset, for the reason
## spelled out on bench-perf-check: "writes nothing" must be a property of the
## target and not of whatever the caller's shell happened to export, or a
## developer with it set from an earlier `make bench-mobile` has this target
## rewrite the published record from a runner's numbers.
##
## perfdoc is not run here either. It re-renders the published page from the
## COMMITTED records, so a run that recorded nothing has nothing to re-render.
bench-mobile-check:
	cd frontend && pnpm install --frozen-lockfile && $(FE_HEAP) pnpm build && \
		MARGINCE_BENCH_MOBILE=1 MARGINCE_BENCH_RECORD= pnpm exec playwright test

## e2e-company — the company record page against the V2 mockups in
## docs/explanation/assets/company-record-page-v2/. Region ORDER and PRESENCE,
## never pixels: it runs on the LIVE stack (make dev, then make seed-dev),
## because the two states that must look right — a populated account and a
## freshly imported one — are data states rather than fixtures.
## Screenshots land OUTSIDE the repo for eyeball comparison against the PNGs.
## Override E2E_COMPANY_POPULATED / E2E_COMPANY_SPARSE to aim it at other companies.
E2E_SHOT_DIR ?= /tmp/e2e-company
# scripts/lib-devstate.sh is bash (`local`, `[[ ]]`), and make's default shell
# is /bin/sh — dash on most Linux images, where sourcing it fails before the
# stack is resolved.
## e2e-llm — every scenario in e2e/llm/scenarios driven by a REAL assistant, against a dedicated
## stack. This is the half the Go suite cannot answer: those tests pin the
## payloads, the refusals and the legibility fields; this asks whether a model
## can actually drive the surface and say something true.
##
## COSTS MONEY and is opt-in: MARGINCE_E2E_LLM=1 make e2e-llm. Not
## deterministic — each scenario runs three times and passes at two, because one
## bad run is the weather and two is a defect. Never touches :8080; it boots,
## seeds and tears down its own DEV_SLUG stack.
## A scenario stops once its verdict is settled; E2E_LLM_ALL_RUNS=1 makes every run.
## SCENARIO=<name> runs one, or several names in quotes. E2E_LLM_KEEP=1 leaves the stack up.
##
## THE CANDIDATE IS CHOSEN: E2E_LLM_CANDIDATE=claude|gpt|gemini|mistral, each pinned
## to the model its consumer app defaults to (e2e/llm/candidates.json), and
## E2E_LLM_VIA=api|openrouter|cli. api and openrouter run e2e/llm/drive.py, the
## neutral bridge that offers every vendor the same tools under the server's own
## instructions — the comparable route. cli runs `claude -p`, `codex exec` or `agy -p`,
## each with its own system prompt, filed apart under <model>@<cli>. The judge
## is reached by E2E_LLM_JUDGE_VIA=cli|api|openrouter. Codex reports no list of
## the tools it offered, so its run is held against the lane's own tools/list;
## a codex release that renames a switched-off feature key fails every run with
## exit 2, a harness stop, until e2e/llm/drive.py's list follows it.
## Before the world is snapshotted, search_context must rank by meaning
## (e2e/llm/stackready.py), or the lane stops: every candidate would be measured
## on a degraded tool. E2E_LLM_STACK_PRESET=config/presets/<name>.yaml binds the
## stack to a committed preset first (its key in .env.local);
## E2E_LLM_ALLOW_LEXICAL=1 runs anyway and files the verdict as lexical.
## E2E_LLM_VERDICTS=<dir> writes the verdicts there instead of the committed
## records tree, so the run publishes nothing.
##
## HALF THE JUDGING IS A MODEL. A scenario's mechanical assertions are regexes —
## does the answer carry this name, this date, this count; its `judge:` criteria
## are sentences a human can read, decided per run by a pinned model, because
## the regexes that used to carry them scored 15% and 20% of CORRECT answers as
## failures on two paid sweeps. That costs a few extra calls per run, and a lane
## whose judge cannot be reached STOPS rather than scoring: E2E_LLM_JUDGE
## defaults to `live` here and has no default anywhere else.
e2e-llm: SHELL := /bin/bash
e2e-llm:
	@bash scripts/e2e-llm.sh

## e2e-llm-report — which committed MCP use-case verdicts still describe the
## product: each verdict's stamp held against the scenario, tool copy, server
## instructions, judge and harness of this tree. Free, and always exits 0.
e2e-llm-report:
	@cd backend && go run ./internal/compose/mcpe2e/mcpe2ecmd report

## e2e-llm-guards — put the SCENARIOS' regex guards on trial rather than the
## product. A real model writes answers a good assistant would give and answers
## carrying the defect the scenario forbids, and e2e/llm/probe.py judges every
## one of them through check.check itself — so a pattern that reds a correct
## answer, or misses the defect it exists for, is named instead of waiting for
## the next reviewer to construct the sentence by hand.
##
## COSTS MONEY and is opt-in: MARGINCE_E2E_LLM_GUARDS=1 make e2e-llm-guards.
## Needs no stack. SCENARIO=<name> audits one, E2E_LLM_GUARDS_COUNT=<n> asks for
## more answers, E2E_LLM_GUARDS_OUT=<dir> keeps the candidates.
## The findings are for a HUMAN to judge: a model asked for a correct answer can
## write an incorrect one, so nothing here ever rewrites a pattern.
## To judge sentences you wrote yourself, no model and no opt-in are needed:
##   python3 e2e/llm/probe.py <scenario.yaml> --expect correct "<answer>"
## A scenario's judged criteria are audited too, at one model call each per
## candidate; E2E_LLM_JUDGE=replay:<dir> audits only the patterns.
e2e-llm-guards: SHELL := /bin/bash
e2e-llm-guards:
	@bash scripts/e2e-llm-guards.sh

e2e-company: SHELL := /bin/bash
e2e-company:
	@mkdir -p "$(E2E_SHOT_DIR)"
	@set -e; . scripts/lib-devstate.sh; \
	app="$${BASE_URL:-}"; [ -n "$$app" ] || app="$$(dev_app_base_url)"; \
	cd frontend && BASE_URL="$$app" \
		E2E_SHOT_DIR="$(E2E_SHOT_DIR)" \
		E2E_COMPANY_POPULATED="$(E2E_COMPANY_POPULATED)" \
		E2E_COMPANY_SPARSE="$(E2E_COMPANY_SPARSE)" \
		pnpm exec playwright test company-record.spec.ts
	@echo "screenshots: $(E2E_SHOT_DIR)"

## e2e-brief — the Brief (Home) page's LAYOUT: which regions exist, in what
## order, and that nothing pans at desktop, phone or 200% zoom, in both
## palettes. The vitest suites already prove the data flow; none of them can
## see a rail that reflowed under the work column or a panel that spilled
## sideways under a long German label.
## Runs on the LIVE stack (make dev, then make seed-dev) and skips loudly
## without one. Its screenshot lands OUTSIDE the repo, for a human to compare.
E2E_BRIEF_SHOT_DIR ?= /tmp/e2e-brief
# The spec is named by PATH, not by basename: playwright's filter is a
# substring match, and `brief.spec.ts` also selects e2e/meeting-brief.spec.ts —
# a mocked spec that has no business on a live stack and fails eighteen cases
# there. The `e2e/` in front is what tells the two apart.
e2e-brief: SHELL := /bin/bash
e2e-brief:
	@mkdir -p "$(E2E_BRIEF_SHOT_DIR)"
	@set -e; . scripts/lib-devstate.sh; \
	app="$${BASE_URL:-}"; [ -n "$$app" ] || app="$$(dev_app_base_url)"; \
	cd frontend && BASE_URL="$$app" \
		E2E_BRIEF_SHOT_DIR="$(E2E_BRIEF_SHOT_DIR)" \
		pnpm exec playwright test e2e/brief.spec.ts
	@echo "screenshots: $(E2E_BRIEF_SHOT_DIR)"

## storybook — the component workbench on :6006 (the design-system catalog +
## the story surface fe-uat renders). Stories live beside their component as
## <name>.stories.tsx.
storybook:
	cd frontend && pnpm install && pnpm storybook

## fe-uat — the story render gate: change-scoped Storybook render and capture for frontend-only diffs:
## renders THIS branch's changed component's stories in headless Chromium and
## screenshots them on parallel pages (FE_UAT_WORKERS, default half the cores,
## max 4) — no live stack, no DB. Fails on an unclean render, on a
## changed story the build didn't register, or on a changed component with no
## story. Artifact: .tmp/fe-uat/manifest.json. Deliberately NOT in `make check`
## — it is the render gate for frontend-only changes a coordinator runs instead of the full stack.
## FE_UAT_BASE_REF chooses the PR base (origin/main by default).
## Optional: ARGS="--allow-missing"; ARGS="--all-stories" renders every story
## the build registers instead of the diff's; ARGS="--all-stories --shard i/n"
## renders only the i-th of n slices (scheduled.yml runs a matrix of them daily).
## Like fe-plays it builds only what a story reads (the MCP App documents), not the app.
fe-uat:
	cd frontend && pnpm install --frozen-lockfile && node scripts/build-mcp-apps.mjs && \
		pnpm exec playwright install chromium >/dev/null 2>&1 && \
		node scripts/fe-uat.mjs $(ARGS)

## fe-plays — the `story-plays` CI job's run of fe-uat: the stories the diff
## reaches, each with its play. Beside them it builds every MCP App document,
## which some stories read, and not the SPA bundle: fe-quality and fe-bundle
## hold the type check and the bundle.
## A missing story fails, as in fe-uat: a fan-out that lost a story file would
## show only as one. Shared Storybook configuration does not widen the run to
## every story: the daily job renders those. Needs
## `make fe-install` and Playwright's Chromium first.
fe-plays:
	cd frontend && node scripts/build-mcp-apps.mjs && \
		node scripts/fe-uat.mjs --diff-only $(ARGS)

## test-craft-pin — prove the pinned craftsmanship gate is actually pinned: four
## real digests, a resolver that yields the gate and nothing else, and a cached
## binary still matching its digest. A resolver that quietly fell back to PATH
## would turn every craft lane green against an unknown rubric, and nothing
## downstream could tell.
##
## A prerequisite of craft-static rather than a member of ROOT_SCRIPT_GATES, so
## it runs wherever the gate runs and nowhere it does not: enrolling it in the
## root gates would put a network fetch inside `make check-backend`, whose CI job
## has no other reason to reach the network and should not start failing on a
## download flake.
test-craft-pin:
	@./scripts/test-craft-pin.sh

## fe-edge-padding — no text printed against the edge of the box holding it.
## Renders the WHOLE story catalog in headless Chromium at 1280px and 420px and
## fails on a box that draws a visible edge with no inline padding between that
## edge and its text — the defect `.card` + a caller class that re-declares
## `padding` with a zero inline half produces, which no stylesheet reader can
## see because the two rules are correct apart and wrong together. A browser is
## the only instrument that answers it: jsdom does not resolve var(), so the
## fixed rule reads back identical to the broken one. A story it could not read
## fails the run rather than passing quietly. WHOLE-TREE and minutes long, so
## like fe-clock-drift it is not in `make check`. Optional: ARGS="--filter <id>".
fe-edge-padding:
	cd frontend && pnpm install --frozen-lockfile && \
		pnpm exec playwright install chromium >/dev/null 2>&1 && \
		node scripts/check-edge-padding.mjs $(ARGS)

## craft-static — the deterministic code-craftsmanship gate (ADR-0045), strict:
## BLOCKER and MAJOR findings both fail it. The code checks judge every
## hand-written Go file, and they are green because the backlog was cleared to
## arm them. The comment checks read Go and TypeScript and judge only the lines
## added since CHECK_BASE_REF (the branch this one was cut from, unless set), so old comments improve as
## files are touched; with no such ref the gate fails instead of judging nothing. `make check` runs
## it locally.
##
## extensions/ and fixtures/ are their own Go modules, so `./...` never reaches
## them and the bar has to name them: a first-party unit ships the same product,
## and the fixture is the worked example a unit author copies. The gate is a
## pinned binary (scripts/craft-pin.sh), and the paths are written from the
## repository root, where it runs.
craft-static: test-craft-pin
	@"$$(./scripts/craft-pin.sh)" static --strict --diff-base "$(CHECK_BASE_REF)" \
		backend extensions fixtures frontend tools

## craft-review — the OPT-IN model-driven arm of the craftsmanship gate: send
## this branch's diff to an external model API and get a reading of what a
## syntax tree cannot see. It calls a paid API, so nothing calls it for you —
## no hook, no CI job, no prerequisite. `make craft-static` is the arm that is
## enforced, by `make check` and CI's craftsmanship job.
##
##   ANTHROPIC_API_KEY=... make craft-review              # vs origin/main
##   ANTHROPIC_API_KEY=... BASE=<ref> make craft-review
##
## It refuses rather than reporting a pass it did not earn: with no key, and
## again when the reviewer comes back having skipped, because that answer is
## `verdict: PASS` with no findings and is otherwise indistinguishable from a
## clean diff. test-craft-review holds both refusals.
craft-review: test-craft-pin
	@./scripts/craft-review.sh

## test-craft-review — prove craft-review refuses a reading that did not happen:
## no key, a result the reviewer skipped, and a blocking verdict it must not
## swallow, against a real reading it must not refuse. The reviewer is stubbed —
## it is an external HTTP boundary, and a test that called it would spend a paid
## request to assert on a refusal that never gets that far.
test-craft-review:
	@./scripts/test-craft-review.sh

## craft-residue — fail if any unresolved CRAFT-FIX/CRAFT-DISPUTE marker was
## left in the backend tree (the review-loop residue check, ADR-0045). The CI
## `craft-residue` job runs this so a marker can never ride to main.
craft-residue:
	@"$$(./scripts/craft-pin.sh)" residue --root backend

## craft-prose — the rulebook's ## Craftsmanship section agrees with the standard
## the gate applies: every T- or P-id the prose names is a real rule, and the
## range it advertises reaches the highest rule there is.
##
## Both directions, because they fail differently. Prose naming a rule that does
## not exist is survivable — a reader looks for it and finds nothing. A range
## that falls SHORT is not: the reader is told the standard is smaller than it
## is, has no reason to look further, and nothing else in the tree corrects them.
## The prose once advertised "T1-P3" over a rubric of T1-T10 plus P1-P5.
##
## The check lives in the gate rather than here because both directions need its
## section scanner, which survives a fenced example and a fence opener behind a
## list marker. A second copy of that scanner in this tree would be the untested
## one. check-craft-doc stays beside this as the cheap floor: the section exists.
craft-prose:
	@"$$(./scripts/craft-pin.sh)" prose --rulebook AGENTS.md

## check-craft-doc — assert AGENTS.md still carries the `## Craftsmanship`
## section (the craft gate's operating contract, ADR-0045). A cheap doc floor
## so the gate's rules can't be silently unpinned from the repo's rulebook.
check-craft-doc:
	@grep -q '^## Craftsmanship' AGENTS.md || { echo "FAIL: AGENTS.md is missing the '## Craftsmanship' section"; exit 1; }
	@echo "OK: AGENTS.md ## Craftsmanship present"

## secret-scan — no hardcoded credential reaches main: gitleaks over a clean
## `git archive HEAD` export, policy in .gitleaks.toml. Scans the COMMITTED
## tree, not the working tree, so a sibling worktree or a local .env.local
## cannot change the verdict (gitleaks does not honour .gitignore).
## Needs nothing installed: scripts/gitleaks-pin.sh fetches and checksum-verifies
## the one pinned binary, so CI's secret-scan job and a laptop run the same
## scanner and therefore reach the same verdict.
secret-scan:
	@./scripts/secret-scan.sh

## test-secret-scan — prove the secret gate still catches. The plants are
## DERIVED from .gitleaks.toml: every allowlist owes one token of each rule it
## targets, in a file its own paths cover, plus one of a rule it does not — so
## it proves the exemption covers the line it names rather than the file, and
## an allowlist added tomorrow is gated without anyone remembering to add a
## case. An over-broad allowlist reports "no leaks found" exactly like a clean
## tree, so the policy is only trustworthy with this beside it.
test-secret-scan:
	@./scripts/test-secret-scan.sh

## test-sbom-sign — prove `sbom-sign` signs what is unsigned and skips what
## already carries a current bundle. A Rekor entry is permanent, so a second one
## for the same bytes leaves the first corroborating nothing — and a run that
## signs everything again looks exactly like a clean one. cosign is stubbed:
## what is under test is which files reach it.
test-sbom-sign:
	@./scripts/test-sbom-sign.sh

## test-sbom-census — prove `sbom-census` refuses an SBOM that lists fewer npm
## packages than the lockfiles resolve: one with only the first YAML document,
## one without it, one that swaps a package or a version for another, and one
## that misses a second lockfile. It also refuses a document that resolves
## nothing or declares another lockfileVersion, and a lockfile that is empty or
## does not parse. The YAML reader is the real pinned one, because reading every
## document is what is under test, so this needs Docker and network; the
## license-gate job runs it.
test-sbom-census:
	@./scripts/test-sbom-census.sh

## test-sbom-license-parity — prove the licence comparison inside
## `sbom-parity` fails on each way the three signed documents can disagree,
## and passes on the ways they differ harmlessly. Planted documents, and the
## real script: a comparison nothing tests is one that can quietly compare
## the intersection and report a pass.
test-sbom-license-parity:
	@./scripts/test-sbom-license-parity.sh

## embedded-binary-licenses — refuse an embedded binary whose source license
## nothing declares. The license gate reads each dependency's own license, which
## says nothing about compiled code it carries: a `.wasm` is a build output, so
## the SBOM sees the Go module and never what the wasm was built from. The
## corpus is the packages `go list -json -deps ./cmd/...` reports, so a new
## dependency is covered the day it is added. It is a root script gate as well:
## the license gate runs only on a manifest change, and a file embedded under
## backend/ changes no manifest.
embedded-binary-licenses:
	@./scripts/embedded-binary-licenses.sh

## test-embedded-binary-licenses — prove `embedded-binary-licenses` refuses an
## undeclared binary, a license the allow list does not carry, a declaration
## with no license, an entry the build no longer carries, and an allow list it
## cannot read. Planted declarations against the live scan.
test-embedded-binary-licenses:
	@./scripts/test-embedded-binary-licenses.sh

## test-api-entrypoint — prove the container entrypoint writes the bootstrap
## credential ONLY onto an unprovisioned installation, retires a spent one, and
## refuses to start when it cannot tell which it is. Every failure on that path
## is silent in a container nobody watches, so the behaviour needs a test rather
## than a reading.
test-api-entrypoint:
	@./scripts/test-api-entrypoint.sh
## test-dev-env-local — prove that what an engineer sets in .env.local reaches
## the stack `make dev` boots, and that what `make dev` owns outright says so
## rather than winning in silence.
##
## The failure it replaces: the blobstore vars were exported from .env.local and
## then discarded by a command-prefix assignment on the launch line, so the
## stack booted on the default and looked like a bug in whatever was being
## tested.
test-dev-env-local:
	@./scripts/test-dev-env-local.sh

## test-dev-dsn — prove the dev stack resolves its DSNs through the same names
## the binaries read (MARGINCE_OWNER_DSN / MARGINCE_DSN), still owns the
## database name itself so a DEV_SLUG stack cannot land on the base database,
## keeps a query string like ?sslmode=require, and never echoes a DSN.
test-dev-dsn:
	@./scripts/test-dev-dsn.sh

## test-testdb-redis — prove `make test-it` and scripts/test-integration-one.sh
## settle on ONE Redis address, the port compose publishes redis-test on, and
## on the Makefile's MinIO settings, and that TEST_REDIS_PORT and MINIO_PORT
## reach both.
##
## The failure it replaces: the script route left MARGINCE_TEST_REDIS unset, so
## every Redis-using test in the package failed naming Redis and telling the
## reader to run `make db-up` — on a machine where Redis was already up.
test-testdb-redis:
	@./scripts/test-testdb-redis.sh

## test-lane-timeout-report — prove a package killed for exceeding its budget is
## reported as a TIMEOUT rather than as hundreds of "assigned but not run" lines,
## and that it does not bury a divergence it did not cause.
test-lane-timeout-report:
	@./scripts/test-lane-timeout-report.sh

## test-dev-isolation — prove two worktrees get two stacks: the slug comes from
## the worktree, the Redis database and the port pair are CLAIMED from one
## machine-global registry rather than hashed, and the object bucket is
## per-stack. The failure it replaces was silent — two stacks sharing one Redis
## consumer group, each acking events the other never saw.
test-dev-isolation:
	@./scripts/test-dev-isolation.sh

## test-disk-headroom — prove the disk check refuses below its floor, warns
## above it and exempts CI. The lane and `make dev` both call it before doing
## any work, so a check that quietly stopped recognising a full disk would put
## the failure back where it was: hours later, as Postgres being unreachable.
test-disk-headroom:
	@bash scripts/lib-diskspace.test.sh

## test-dev-ready — prove `make dev` refuses a machine without Docker or its
## Compose plugin by name, and that a stack is called ready, seeded and verified
## only once its app port reaches the api, naming the api or the frontend proxy
## when it does not.
test-dev-ready:
	@bash scripts/lib-devready.test.sh

## test-composed-units — prove verify-boot reads the transports of the units the
## composer selected: a development unit on disk is not expected, and a missing
## unit list or listed manifest fails instead of expecting nothing.
test-composed-units:
	@bash scripts/lib-composedunits.test.sh

## test-compose-recreate-guard — prove `make db-up` refuses to recreate a running
## shared dev container whose config differs from this checkout's, and lets
## DB_RECREATE=1, a stopped container or a first start through.
test-compose-recreate-guard:
	@bash scripts/compose-recreate-guard.test.sh

## test-dev-cleanup — prove a failed `make dev` leaves nothing running: the EXIT
## trap is armed for every `up` rather than only for a stack that claims a port,
## it follows TERM with KILL, and it spares a stack that was already up. The
## failure it replaces was an api or a Vite outliving the run on the PRIMARY
## stack, which the next `make dev` reported as a port already in use. It also
## proves a process that dies during boot ends the readiness wait at once and
## is reported with its own last log lines.
test-dev-cleanup:
	@./scripts/test-dev-cleanup.sh

## test-scheduled-report — prove the scheduled lane still files ONE issue per
## failing check: stub the tracker, and require the reporter to find an already
## open issue however far down the list it sits. A dedupe that misses reads
## exactly like a first report, so the reporter is only trustworthy with this
## beside it. Gated here rather than in the scheduled lane itself, because that
## lane runs the reporter only on a red day — an edit to it lands on a green one.
test-scheduled-report:
	@./scripts/test-scheduled-report.sh

## test-renovate-liveness — prove the liveness check still refuses to read a
## dead Renovate as a live one. Every case turns on that one direction: a bot
## that has stopped looks exactly like a healthy quiet week from the tree, so
## the check is only worth its lane with the counterfeits pinned — a human
## comment moving the dashboard's updated_at, an absent dashboard, a signal one
## day past the budget. Gated here rather than in the scheduled lane, because
## that lane exercises the check against the real tracker on a green day and
## would never reach the cases that matter.
test-renovate-liveness:
	@./scripts/check-renovate-liveness.test.sh

## test-pace-workflow — prove the pacer starts a workflow when a run is due and
## holds off when one is not. On main it answers only for the pushes that happen,
## so a pacer that never starts looks the same as a quiet day.
test-pace-workflow:
	@./scripts/pace-workflow.test.sh

## test-ci-verdict — prove the single required check still refuses to read a
## skipped job as a passing one on the merge queue. GitHub counts a skipped
## required check as passing, so that rule is the only reason nine required
## contexts could safely collapse into one; a regression in it would show up as
## a green `ci` over a lane that ran nothing, which is indistinguishable from
## the real thing on every dashboard.
test-ci-verdict:
	@./scripts/test-ci-verdict.sh

## test-ci-integration-proven — prove the merge queue skips the integration lane
## only on a tree that a run of the entry's own pull request passed.
test-ci-integration-proven:
	@./scripts/test-ci-integration-proven.sh

## test-ci-gates-passed-before — prove a pull request run starts the integration
## shards early only after its last gate verdict was a pass.
test-ci-gates-passed-before:
	@./scripts/test-ci-gates-passed-before.sh

## test-merge-verdict — prove the push-time alarm still tells an ABSENT verdict
## from a green one. The alarm is silent when it is working, so "it did not go
## off" is precisely the signal that was already untrustworthy; and the case it
## exists for is a required check that never reported, which anything asking
## "was it green?" reads the same as a pass.
test-merge-verdict:
	@./scripts/test-check-merge-verdict.sh

## test-review-coverage — prove the review-coverage report still tells a review
## of the tip from a review of something older. It is quiet when it is working,
## so "no complaint" is the signal that cannot be trusted on its own; and the
## arm with no natural symptom is a force-push, where the approval goes on
## standing against a tree nobody compared it to.
test-review-coverage:
	@./scripts/test-check-review-coverage.sh

## test-laneorder — prove the integration lane still dispatches its long pole
## first. The order is only a scheduling hint, so a regression here never turns
## a lane red: it makes the run longer and says nothing, which is why it needs a
## test of its own rather than the lane's own verdict. Also pins the committed
## baseline a fresh clone orders by, which has no measurements to fall back on.
test-laneorder:
	@./scripts/test-laneorder.sh

## test-fetch-integration-timing — prove the integration build weighs its shards
## by this repository's newest timing artifacts, and keeps the committed file
## when it cannot read them. A wrong weight never fails a run; it only lets a
## shard part outgrow its timeout, so the fetch needs a test of its own.
test-fetch-integration-timing:
	@./scripts/test-fetch-integration-test-timing.sh

## test-shardqueue — prove the CI integration shards that share one queue claim
## every group of parts exactly once, a fast shard takes more, and a later
## attempt skips what passed. A lost or doubled group fails only the fan-in,
## after the whole lane has run, so the protocol gets a test of its own.
test-shardqueue:
	@./scripts/test-shardqueue.sh

## test-lane-binaries — prove the integration build empties only a directory it
## made, and that a shard refuses binaries compiled from other source than its
## checkout. Neither fails on its own: one deletes files, the other tests old
## code and reports green. Also that a shard waits for its own attempt's
## binaries and stops when the build failed.
test-lane-binaries:
	@./scripts/test-lane-binaries.sh

## test-integration-artifacts — prove a red shard keeps each failing part's log
## under its own name, and lists every test still owed. A lost log fails nothing
## on its own: the shard is red either way, and only the evidence is gone.
test-integration-artifacts:
	@./scripts/test-integration-artifacts.sh

## test-merge-go-coverage — prove the Sonar job's merge holds every shard's and
## unit leg's coverage pods, and refuses a set that is missing one.
test-merge-go-coverage:
	@./scripts/test-merge-go-coverage.sh

## check-image-pins — every `uses:` in .github/workflows/, every container
## `image:` (workflow service containers + docker-compose.dev.yml) AND every
## Dockerfile base `FROM` is pinned to an immutable ref (supply-chain: a
## floating vN/main tag or image tag lets a compromised artifact ride into CI
## — or into a release image — unreviewed). Lives at the root because the
## workflows and the Dockerfile do; also a CI step, so a pin can't regress.
check-image-pins:
	@./scripts/check-image-pins.sh
## check-image-pins.test.sh runs beside it because the newest half of the gate
## reads Dockerfiles, and a scan that stopped recognising a `FROM` line reports
## the same "image pins OK" as a fully pinned tree.
	@bash ./scripts/check-image-pins.test.sh

## check-early-pipe-readers — no tracked pipefail script pipes into a reader that
## stops early (`grep -q`, `grep -m`, `head`, an awk or sed that exits, `tar -x`).
## The writer then dies of SIGPIPE and the pipeline reads as failed, which an `if`
## takes as the answer. The test plants a good and a bad case of each form.
check-early-pipe-readers:
	@./scripts/check-early-pipe-readers.sh
	@bash ./scripts/check-early-pipe-readers.test.sh

## check-host-ports — every host port published by docker-compose.dev.yml
## sits BELOW the ephemeral floor (32768). A published port inside the kernel's
## ephemeral range can be transiently held as some unrelated process's client
## port, and `make db-up` then loses the bind and fails the job it was setting
## up for — a race that reads as a flake in whatever step called it. Enforced
## rather than commented because the constraint is invisible in the number.
check-host-ports:
	@./scripts/check-host-ports.sh

## ci-doc-parity — every path a workflow filters on is named in the document that
## documents it. The lists live in two places and nothing held them together;
## both directions of drift have already happened. Catches the direction with
## teeth (in the filter, absent from the prose) and says in-source that it does
## not catch the reverse — see the script for why that trade is deliberate.
ci-doc-parity:
	@./scripts/check-ci-doc-parity.sh

## make-target-parity — every backend target `make help-all` advertises runs
## from the repo root, a typo fails there, and `make help` prints. The root
## forwards through one pattern rule, and a forwarded name added to the root
## .PHONY list turns into a silent no-op that exits 0.
make-target-parity:
	@./scripts/check-make-target-parity.sh

## test-make-target-parity — the gate's own test: the shipped Makefiles pass and
## each planted forwarding mistake fails.
test-make-target-parity:
	@bash scripts/test-composition-profile.sh
	@./scripts/check-make-target-parity.test.sh

## contract-breaking-check — strict compatibility against CHECK_BASE_REF
## (the branch this one was cut from, by default: scripts/check-base-ref.sh).
## A deliberate spec resync uses CONTRACT_STABILITY=pre-live.
CHECK_BASE_REF ?= $(shell ./scripts/check-base-ref.sh)
contract-breaking-check:
	@bash scripts/check-contract-breaking.test.sh
	@CONTRACT_BREAKING_REQUIRE_BASE="$(if $(filter file,$(origin CHECK_BASE_REF)),$(CONTRACT_BREAKING_REQUIRE_BASE),1)" ./scripts/check-contract-breaking.sh "$(CHECK_BASE_REF)"

## messaging-rules-drift — every pack's policy/ folder compiles, and its
## messagingrules_gen.go is what the folder compiles to. backend drift runs it.
messaging-rules-drift:
	$(MAKE) -C backend messaging-rules-drift

## policy-refresh — compare each messaging policy pack with its official
## sources, stamp the layers it read, and regenerate the rules. A release step:
## it fetches from the publishers, so no lane runs it. REPORT=1 writes nothing.
policy-refresh:
	$(MAKE) -C backend policy-refresh REPORT=$(REPORT)

## contract-frontend-drift — the THIRD regeneration a crm.yaml change owes.
## `make gen` covers the Go artifacts and a unit test covers the MCP surface
## docs; frontend/src/api/schema.d.ts was enforced only by the frontend lane, so
## a backend-only author could go green through this whole gate and strand the
## frontend types (#1573, #1639). Skips LOUDLY without pnpm and never in CI.
contract-frontend-drift:
	@./scripts/check-contract-frontend-drift.sh

## test-contract-frontend-drift — the gate's own test. A gate that may skip is a
## gate that can skip silently, which is the defect it was written for one level
## up, so the skip path's rules are asserted rather than trusted.
test-contract-frontend-drift:
	@./scripts/check-contract-frontend-drift.test.sh

## migration-versions — a migration this branch adds claims a version no
## migration on CHECK_BASE_REF (the branch this one was cut from) already claims, and sorts
## after all of them. Two
## PRs numbering against the same main is how core 0240 (and then 0248) ended
## up claimed twice, which the per-tree loader test cannot see.
migration-versions:
	@MIGRATION_VERSIONS_REQUIRE_BASE="$(if $(filter file,$(origin CHECK_BASE_REF)),$(MIGRATION_VERSIONS_REQUIRE_BASE),1)" ./scripts/check-migration-versions.sh "$(CHECK_BASE_REF)"

## test-migration-versions — prove the version gate fires on each defect it
## names and, above all, that a DECLARED baseline reset is admitted only when the
## namespace really is one: reset_admitted decides whether that gate enforces or
## merely reports, and the declaration lives permanently in ci.yml.
test-migration-versions:
	@./scripts/test-migration-versions.sh

## test-keep-unchanged-mtimes — keep-unchanged-mtimes.sh's own test: a file
## rewritten with its own bytes keeps its mtime, and a changed or hand-edited
## one does not, so Go's test cache never replays a stale result.
test-keep-unchanged-mtimes:
	@bash scripts/keep-unchanged-mtimes.test.sh

## gate-slot.sh gives check, check-backend, check-go, check-fe and (in backend/)
## test-integration one of the machine's gate slots for the whole run: one per
## 8 GiB of memory by default (scripts/mem-gib.sh), GATE_SLOTS=N to change, 0 to
## switch off, never taken when CI is set.
## The make running the recipe is the holder, so the slot frees itself when that
## make ends, and a sub-make under it takes none.
##
## test-gate-slot — gate-slot.sh's own test: a run past the last slot waits, a
## dead holder's slot is reclaimed, and CI, GATE_SLOTS=0 and a nested call take none.
test-gate-slot:
	@bash scripts/gate-slot.test.sh

## test-check-width — check-width.sh's own test: memory sets how many lanes and
## legs a local check runs at once, within 1 and the most the caller allows.
test-check-width:
	@bash scripts/check-width.test.sh

## test-phase-timer — phase-timer.sh's own test: phases in one lane do not
## nest, lanes overlap, and the report gives the wall time next to the sum.
test-phase-timer:
	@bash scripts/phase-timer.test.sh

## test-check-lane-end — check-lane-end.sh's own test: a failed `make check`
## lane is named, the end of its log is printed, and make check fails.
test-check-lane-end:
	@bash scripts/check-lane-end.test.sh

## test-slow-statements — print-slow-statements.sh's own test: a failed
## integration shard prints each slow plan and each statement the statement
## timeout cancelled, with its parameters, and nothing else from the log.
test-slow-statements:
	@bash scripts/print-slow-statements.test.sh

## test-lanes — hermetic-unit-lane enforcement: no untagged test may open a
## real Postgres/Redis; real-infra suites carry //go:build integration.
test-lanes:
	@./scripts/check-test-lanes.sh
## check-test-lanes.test.sh runs beside it because the gate reports OK both when
## it read every file and when its comment stripper read none of them — an awk
## program that failed to load printed exactly the same line as a clean tree.
	@bash ./scripts/check-test-lanes.test.sh
	@bash ./scripts/test-memory.test.sh

.PHONY: test-census-changed-packages
test-census-changed-packages:
	@bash scripts/census-changed-packages.test.sh

## env-reads — OPS-CFG-2: configuration is read once at the composition root,
## never by a package below it. Any such read fails.
env-reads:
	@./scripts/check-env-reads.sh

## gofmt — formatting floor under EVERY Go module, including the ones golangci
## cannot type-check (fixtures/), so `lint-modules` does not subsume it. Derives
## the file list from git, so a new module is covered the day it is committed.
gofmt:
	@./scripts/check-gofmt.sh

## lint-modules — golangci-lint over the Go modules `./...` from backend/ cannot
## reach: backend/tools, composition and the units under extensions/
## are each their own module, so the backend lint lane never saw them. Same
## config as the product module; the list derives from tracked go.mod files.
## A static leg of the backend gate, so it runs where the golangci cache is.
lint-modules:
	$(MAKE) -C backend lint-modules

## test-strict-lint-packages — prove the strict lint pass loads every package
## a change touched, and only what `./...` from backend/ reaches.
test-strict-lint-packages:
	@./scripts/test-strict-lint-packages.sh

## test-golangci-guard — prove scripts/run-golangci.sh still tells a finding in
## this checkout from one golangci's machine-wide cache remembers from another
## worktree. A guard that flagged every run, or none, reads exactly like a
## working one from the passing side, so both directions are asserted.
test-golangci-guard:
	@./scripts/test-run-golangci.sh

## go-file-length — hard 500-LOC cap on hand-written Go files. A file over 450
## lines that this change touches gets a warning.
go-file-length:
	@CHECK_BASE_REF="$(CHECK_BASE_REF)" ./scripts/check-go-file-length.sh

## test-go-file-length — the Go length gate's own test, over planted trees.
test-go-file-length:
	@./scripts/check-go-file-length.test.sh

## sh-file-length — every tracked .sh file stays within 500 LOC (1000 for a
## test). A script over it may not pass its count in
## scripts/sh-file-length-baseline.txt, and a change that cuts it lowers that count.
sh-file-length:
	@CHECK_BASE_REF="$(CHECK_BASE_REF)" ./scripts/check-sh-file-length.sh

## test-sh-file-length — the shell length gate's own test, over planted trees.
test-sh-file-length:
	@./scripts/check-sh-file-length.test.sh

## fe-file-length — the same cap on frontend sources (1000 for a test or a
## story). Its counterpart
## above held one half of the product while the other could grow without limit.
fe-file-length:
	@./scripts/check-fe-file-length.sh

## test-budget — no unit-test package takes over 120 s, read from a `go test`
## log; slower packages keep a ceiling in scripts/test-budget-waivers.txt that
## may shrink, never grow. CI-only: it needs a CI runner's timings, so it is not
## in check-backend. Usage: make test-budget LOG=<file>
test-budget:
	@./scripts/check-test-budget.sh $(LOG)

## test-input-census — every cached unit-test package that reads a file outside
## its module also reads that file's tree digest, or a replayed pass outlives an
## edit to it. Judged on a real run, since such paths are mostly built at run
## time; a failing test does not decide it. cache-warm runs it. The solo
## packages log apart and are judged against their own floor, which the tree's
## logs cannot make up for.
test-input-census:
	@set -e; logs="$$(mktemp -d)"; trap 'rm -rf "$$logs"' EXIT; mkdir "$$logs/tree" "$$logs/solo"; \
	if ! TESTLOG_DIR="$$logs/tree" $(MAKE) -C backend -k test-cached test-extensions TEST_EXEC="$(CURDIR)/scripts/testlog-exec.sh"; then \
	  echo "test-input-census: a test failed under the census; its inputs are judged all the same" >&2; \
	fi; \
	if ! TESTLOG_DIR="$$logs/solo" $(MAKE) -C backend test-solo TEST_EXEC="$(CURDIR)/scripts/testlog-exec.sh"; then \
	  echo "test-input-census: a solo test failed under the census; its inputs are judged all the same" >&2; \
	fi; \
	TESTLOG_DIR="$$logs/tree" TESTLOG_MINIMUM=100 $(MAKE) --no-print-directory test-input-census-judge; \
	TESTLOG_DIR="$$logs/solo" TESTLOG_MINIMUM=1 $(MAKE) --no-print-directory test-input-census-judge

## test-input-census-judge — the judging half of test-input-census, over logs a
## pass run with TEST_EXEC=scripts/testlog-exec.sh left in TESTLOG_DIR. CI's
## deterministic-gates legs log their own test pass and judge it here, so the
## census costs no second run of the tests. TESTLOG_MINIMUM is the fewest logs
## that pass can leave: 100 for a leg over the tree, the count for a named few.
TESTLOG_MINIMUM ?= 100
test-input-census-judge:
	@set -e; logs="$(TESTLOG_DIR)"; \
	[ -d "$$logs" ] || { echo "test-input-census-judge: TESTLOG_DIR must name the logs a testlog-exec.sh pass wrote" >&2; exit 2; }; \
	./scripts/ci-stable-mtimes.sh --names > "$$logs/names.tsv"; \
	git -c core.quotepath=off ls-files > "$$logs/tracked.txt"; \
	cd backend && GOWORK="$(CURDIR)/go.work" go run ./tools/check-test-inputs -logs "$$logs" -names "$$logs/names.tsv" -tracked "$$logs/tracked.txt" -minimum "$(TESTLOG_MINIMUM)"

## test-test-budget — the budget gate's own test, run by check-backend because
## the gate itself runs only on CI, where a refusal that stopped firing reads green.
test-test-budget:
	@bash ./scripts/check-test-budget.test.sh

## test-ci-test-budget — prove the `ci` job fetches earlier runs' logs only for a
## stale verdict, and counts only this repository's other runs.
test-ci-test-budget:
	@./scripts/test-ci-test-budget.sh

## test-fe-file-length — the length gate's own test, a separate target like
## every other gate-plus-test pair here. No refusal can be exercised against the
## real tree, where each would be a real failure.
test-fe-file-length:
	@./scripts/check-fe-file-length.test.sh

## comment-budget — a change may not add more comment lines than the code they
## explain. Diff-scoped against CHECK_BASE_REF, Go and TypeScript; `doc.go` and generated
## files are exempt. The counterweight to the function ceiling, which does not
## count comment lines at all.
comment-budget:
	@CHECK_BASE_REF="$(CHECK_BASE_REF)" ./scripts/check-comment-budget.sh

## comment-density — backend's comment-to-code ratio may fall and never rise,
## pinned in scripts/comment-density-baseline.txt. The aggregate counterpart to
## comment-budget, which judges one diff and cannot see the tree.
comment-density:
	@./scripts/check-comment-density.sh

## comment-stats — the shape of the tree's comments may get better and never
## worse: words per sentence, long sentences, lines in long blocks, tone words
## and comment-heavy Go functions, pinned in scripts/comment-stats-baseline.json.
## The comment checks judge only added lines, so this is what shows the old
## comments improving. A run that measures under 10,000 files fails, because a
## wrong path would otherwise report a pass. Re-pin with `make comment-stats-pin`
## in the change that lowers a number.
COMMENT_STATS_PATHS := backend extensions fixtures frontend tools
comment-stats: test-craft-pin
	@"$$(./scripts/craft-pin.sh)" stats --min-files 10000 \
		--baseline scripts/comment-stats-baseline.json $(COMMENT_STATS_PATHS)
## comment-stats-pin — write the current comment numbers to the baseline.
comment-stats-pin: test-craft-pin
	@"$$(./scripts/craft-pin.sh)" stats --min-files 10000 --write-baseline \
		--baseline scripts/comment-stats-baseline.json $(COMMENT_STATS_PATHS)

## slop-trend — record the tree's slop scores (`craft slop`) and comment
## numbers (`craft stats`) in .tmp/slop-trend, as JSON and as a Markdown table.
## With PREV=<dir> holding an earlier run's JSON, the table shows the change. A
## report for trends: it fails only when it cannot measure. Needs the frontend
## packages, because TypeScript is scored with the frontend's compiler.
slop-trend: test-craft-pin
	@./scripts/slop-trend.sh $(PREV)

## test-comment-budget — prove the budget gate fails an over-budget change.
## A budget nothing can trip reads exactly like a change within budget.
test-comment-budget:
	@./scripts/test-check-comment-budget.sh

## rls-store-path — DB-free floor under the write shape: no internal/modules or
## internal/compose statement may address a pool directly, because it would commit
## outside the transaction that holds the audit and outbox rows. That work runs
## inside database.WithTx, which is what bounds it.
## A statement that must run on the pool carries a `// pool-exempt: <reason>` line.
rls-store-path:
	@./scripts/check-rls-store-path.sh

## test-e2e-llm-check — prove the e2e-llm checker tells a failed use case apart
## from a run that never reached the model: a refused credential is named as
## one, and a genuinely bad answer is still a finding. It also holds the judged
## half offline, against verdicts a real judge gave the committed fixtures: a
## judge that agreed with everything fails every defect fixture, and a judge that
## cannot be reached is a stop rather than a pass. The aicert sweep wrapper
## waits out a judge limit or an outage and stops on any other failure.
test-e2e-llm-check:
	@./scripts/test-e2e-llm-sweep.sh
	@./scripts/test-aicert-sweep.sh
	@./scripts/test-e2e-llm-check.sh

## test-dev-postgres-container — prove the dev tooling names ONE database: the
## resolver returns the single publisher of the DSN's port, and refuses when
## none or several do rather than falling back to the compose project.
test-dev-postgres-container:
	@./scripts/test-dev-postgres-container.sh

## test-release-version-stamped — prove the release bake refuses to publish a set
## that carries no release version. An empty or "dev" VERSION builds and pushes
## perfectly well and ships a fleet whose mixed-release guard is inert, which
## nothing downstream can tell from a working one — so the one path that must
## always stamp proves it, and this proves the proof still refuses.
test-release-version-stamped:
	@./scripts/release-version-stamped.test.sh

## test-closing-declaration — prove the closing-declaration report still refuses
## a pull request that declares nothing, and still accepts one that declares
## either way. The case that matters is the prose one: the check exists because
## "Closes the residual half of #548" reads as a declaration and closes nothing,
## so a version reading the BODY would pass the exact pull request it was written
## for and report the defect as absent.
test-closing-declaration:
	@./scripts/check-closing-declaration.test.sh

## test-ci-change-base — prove scripts/ci-change-base.sh prints the base each CI
## event is judged against, fetches it when the clone lacks it, and ends a run
## with no base the way its caller asked.
test-ci-change-base:
	@bash scripts/ci-change-base.test.sh

## test-require-check-base — prove scripts/require-check-base.sh passes a clone
## with a merge base, refuses one without, and runs first in `make check`.
test-require-check-base:
	@bash scripts/require-check-base.test.sh

## docs-describing — list the explanation and handbook pages whose describes
## line names code this branch changes. Each one goes in the pull request body
## as `- <page>: still true` or `- <page>: updated`; docs-describing.yml asks.
docs-describing:
	@base="$$(git merge-base origin/main HEAD)" && \
	DOCS_DESCRIBING_CHANGED="$$( { git diff --name-only "$$base"; git ls-files --others --exclude-standard; } | sort -u)" \
	./scripts/check-docs-describing.sh

## test-docs-describing — prove the docs-describing check asks about a page whose
## code changed, and accepts only an answer it can read.
test-docs-describing:
	@./scripts/check-docs-describing.test.sh

## test-release-patch-base — prove the patch base reader the release workflow
## calls accepts only a checked record from the release CLI: a base, or the
## first-release mark. Every other record fails before a patch is cut. It feeds
## the reader fixed records; it runs neither the workflow nor the CLI.
test-release-patch-base:
	@./scripts/release-patch-base.test.sh

## test-release-changelog — the dist changelog builder's own test: the sections
## and the compare line from the commit subjects since the patch base, the room
## it passes on, an invalid UTF-8 byte dropped, the one sentence of a first
## release, and the calls it refuses (no subject since the base, missing or
## empty arguments, breaking changes over the room).
## Its one caller is the release workflow.
test-release-changelog:
	@./scripts/release-changelog.test.sh

## test-release-tag-version — the release tag reader's own test: what the
## grammar accepts, and what shelf each accepted tag lands on. The reader has
## exactly one caller, a tag push, so without this the grammar's only test is a
## release named `v0.1` that orders against nothing.
test-release-tag-version:
	@./scripts/release-tag-version.test.sh

## test-release-dist-version — the dist version rule's own test: a plain tag
## loses its v, a pre-release tag drafts nothing, and a typed x.y.z needs main.
test-release-dist-version:
	@./scripts/release-dist-version.test.sh

## test-release-license-stamped — the LICENSE release check's own test: the
## Change Date and Licensed Work line each release must carry, and what it
## refuses. Its one caller is a tag push, like the tag reader's.
test-release-license-stamped:
	@./scripts/release-license-stamped.test.sh

## test-release-policy-sources-fresh — the policy source check's own test:
## how old a layer's source-checked may be at a plain tag, and what is no layer.
test-release-policy-sources-fresh:
	@./scripts/release-policy-sources-fresh.test.sh

## test-release-version-file — the VERSION release check's own test: the one
## spelling of the tag's version it accepts, and the near misses it refuses.
test-release-version-file:
	@./scripts/release-version-file.test.sh

## test-release-tag-on-main — the on-main check both release lanes run: a commit
## on main passes, a commit off main and a checkout without origin/main are
## refused, each with its own message.
test-release-tag-on-main:
	@./scripts/release-tag-on-main.test.sh

## test-release-tag-go-proxy — the Go proxy check both release lanes run: a
## version Go has not recorded, or recorded at the tagged commit, passes; a
## version recorded at another commit, or with no commit, is refused.
test-release-tag-go-proxy:
	@./scripts/release-tag-go-proxy.test.sh

## test-build-revision — the build revision reader's own test: a checkout, a
## source download and a tree that knows neither each name the right commit.
test-build-revision:
	@./scripts/build-revision.test.sh

## test-release-notes — the release notes builder's own test: which merge
## subjects a release lists, in which section, and what the size budget cuts.
## Its one caller is a tag push, like the tag reader's.
test-release-notes:
	@./scripts/release-notes.test.sh

## api-deprecations — list the deprecated API operations that no release has
## announced.
api-deprecations:
	@./scripts/api-notice.sh list

## api-notice — after the release RELEASE is published, write its date on those
## operations in backend/api/crm.yaml: make api-notice RELEASE=<tag>
api-notice:
	@./scripts/api-notice.sh record "$(RELEASE)"

## test-api-notice — the own test of the deprecation notice script.
test-api-notice:
	@./scripts/api-notice.test.sh

## test-release-bundle — the server bundle packer's own test: what each Linux
## tarball holds (programs, VERSION, a web.conf off the api's port), and the
## missing platform or program it refuses. Its one caller is a tag push.
test-release-bundle:
	@./scripts/release-bundle.test.sh

## test-release-compose — the compose packer's own test: every image pinned to
## its digest, the bundle's routes pointed at the stack's services, and the
## image it refuses to pack without. Its one caller is a tag push.
test-release-compose:
	@./scripts/release-compose.test.sh

## test-backend-notices — the Go notice generator's own test: it writes every
## linked module's licence text, the toolchain's and the embedded-binary
## declarations, and fails on a linked module with no licence text.
test-backend-notices:
	@./scripts/backend-notices.test.sh

## no-jurisdiction — pack-boundary fitness gate: no country-specific
## regulatory identifier (XRechnung/ZUGFeRD/DATEV/…) or ISO-3166 code appears
## in core CODE — Go AND SQL — only in the jurisdiction seam
## (internal/shared/ports/jurisdiction). Comments citing a statute are allowed
## in both languages. check-no-jurisdiction.test.sh runs beside it because the
## gate read only *.go while claiming to guard core, so a leak in a migration
## reported OK: under-recognition leaves no failing assertion to notice, and the
## reach is now asserted rather than trusted.
no-jurisdiction:
	@./scripts/check-no-jurisdiction.sh

## test-no-jurisdiction — the jurisdiction gate's own test. It is a SEPARATE
## target like every other gate-plus-test pair here (migration-versions)
## so the fan-out runs them side by side and a reader can
## see from the list that this gate is tested.
test-no-jurisdiction:
	@./scripts/check-no-jurisdiction.test.sh

## check-ext-migrations — the extension migration gate (ADR-0120): apply every
## enabled unit's migrations as its restricted ext_<name> role against a
## throwaway clone and assert the resulting catalog against the allowlist. The
## one gate in the tier that is the DATABASE refusing rather than a scanner
## reading. No-ops (and touches no database) while no unit ships a
## migrations/ layer.
##
## NOT part of check-backend, deliberately. It needs a Postgres cluster from the
## first unit that ships a migrations/ layer, and check-backend is the fastest
## merge gate and container-free: arming it there would put a compose-stack
## start on every backend PR forever, to buy locality once. It runs on the
## INTEGRATION lane instead (.github/workflows/ci.yml, the `integration` job),
## which is already the slow, cluster-bearing path. Run it by name locally —
## `make check-ext-migrations` — after `make db-up`.
check-ext-migrations:
	@./scripts/check-ext-migrations.sh

## check-extension-modules — prove a dependency bump can reach an extension
## module unattended: `go mod tidy` runs there, and it changes nothing.
##
## Without a local replace for the backend, tidy does not fail — it resolves
## pkg/extension from the NETWORK and pins a pseudo-version of whatever commit
## was pushed, so the unit compiles against a different backend than it ships
## with. That is how a Renovate bump left one module's go.sum on the old version
## with nothing in the tree noticing (#2003).
check-extension-modules:
	@./scripts/check-extension-modules.sh

## go-work-sum — go.work.sum is what `make install` leaves behind. A stale one is
## rewritten on a fresh checkout's first install, which dirties every submodule
## consumer that requires this tree to stay unmodified.
go-work-sum:
	@./scripts/check-go-work-sum.sh

## pkg-freeze — published-surface freeze gate (ADR-0120 §3, EXT-P3): apidiff
## on every backend/pkg package vs the merge target (origin/$GITHUB_BASE_REF
## on a pull request, else origin/main). ADVISORY before the first v1+
## release tag (the surface is design-fluid: incompatible changes print,
## never block); ENFORCING from v1.0.0 — then a ratified change is a
## `<package>: <finding> # <reason citing #issue>` line in
## scripts/pkg-freeze-allowlist.txt, and package removals are never
## allowlistable.
pkg-freeze:
	@./scripts/check-pkg-freeze.sh

## test-pkg-freeze — the freeze gate's own test: a ratified entry passes the
## pull request and the merge queue, and excuses only its exact finding.
test-pkg-freeze:
	@./scripts/check-pkg-freeze.test.sh

## hooks — install the repo's git hooks (the pre-commit gofmt + license gate).
## Run once after cloning.
hooks:
	git config core.hooksPath .githooks
	@echo "installed: core.hooksPath=.githooks (pre-commit runs gofmt + the license-header gate)"

# --- SBOM (software bill of materials, issue #331) ---
# Repo-wide (backend + frontend + extensions), so it lives at the root, not
# delegated to backend/. syft / grant / cosign run through digest-pinned Docker
# images so the toolchain has zero host dependencies and a registry tag re-push
# cannot swap the tools that read the repo and hold a signing identity. Tags are
# comments — bump tag and digest together. Override SYFT/GRANT/COSIGN to use
# host binaries (e.g. `make sbom SYFT=syft GRANT=grant`).
SBOM_DIR     := sboms
SYFT_IMAGE   ?= anchore/syft@sha256:1be4f32a53fdf0e20751603b88a26853044648089a017cc5cad7f5778a9fda03 # v1.58.0
GRANT_IMAGE  ?= anchore/grant@sha256:8d6f61ec8223d65864e5933f73ed46abbe88845463beed01c86f042ad4a9f174 # v0.8.1
COSIGN_IMAGE ?= gcr.io/projectsigstore/cosign@sha256:c77247c92f4dfea851c70555738226498393e34e2f9ca83cb959e51c230e4ad7 # v2.4.3
# Per-format validators (sbom-validate). No single tool covers all three, so:
# cyclonedx-cli is the first-party CycloneDX validator and bundles its own spec
# schemas (1.7 support landed in v0.30.0, so the pin must stay >= that). SPDX 2.x
# uses pyspdxtools (the canonical spdx/tools-python validator, structural AND
# semantic) from the pinned Python image + the hash-pinned deps in
# $(SBOM_SCHEMA_DIR); no maintained SPDX validator image exists to digest-pin
# directly. SPDX 3.0 has no usable semantic validator (see that dir's README) and
# validates structurally against the pinned schema with a generic JSON-schema CLI.
# Bump tag and digest together, same as above.
CYCLONEDX_IMAGE   ?= cyclonedx/cyclonedx-cli@sha256:252c2e26f468c25fea1e63ecde1bc3198ad6e9dbb57f5ed3236bddcb2281b3a7 # v0.33.1
JSONSCHEMA_IMAGE  ?= ghcr.io/sourcemeta/jsonschema@sha256:a8931de12c23cb07a40318a9549beecf9ace73ac1af219ab61123ab46d3f1284 # v16.5.0
SBOM_PYTHON_IMAGE ?= python@sha256:5b5fe805d367f8f5a359ded6ab2652b7f9a206453ee6ee789c0045ba6ec15016 # 3.12-slim
DOCKER_SBOM  := docker run --rm -v "$(CURDIR)":/src -w /src
# The validators only read; mount the tree read-only so a swapped image cannot
# touch the working copy it validates — the same "the tools that read the repo
# are pinned" posture this section already takes, one step further. pyspdxtools
# installs into the container's own layer, not /src, so read-only holds there too.
# linux/amd64 matches CI and fixes which wheel hashes the pinned deps resolve to.
DOCKER_SBOM_RO := docker run --rm -v "$(CURDIR)":/src:ro -w /src
SYFT         ?= $(DOCKER_SBOM) $(SYFT_IMAGE)
GRANT        ?= $(DOCKER_SBOM) $(GRANT_IMAGE)
CYCLONEDX    ?= $(DOCKER_SBOM_RO) $(CYCLONEDX_IMAGE)
JSONSCHEMA   ?= $(DOCKER_SBOM_RO) $(JSONSCHEMA_IMAGE)
PYSPDX       ?= $(DOCKER_SBOM_RO) --platform=linux/amd64 $(SBOM_PYTHON_IMAGE)
# cosign's image defaults to uid 65532, which owns neither the bind-mounted
# sboms/ dir nor a writable HOME — run it as the invoking user so the *.cosign.bundle
# files it writes (mode 0600) are owned by that user and stay readable to whatever
# consumes them next (CI's upload-artifact runs as the same non-root runner). HOME
# points at the gitignored .tmp so cosign's sigstore/TUF cache has somewhere to land.
# The OIDC env vars are ambient in CI (id-token: write).
COSIGN_HOME  := .tmp/cosign-home
COSIGN       ?= $(DOCKER_SBOM) -u $(shell id -u):$(shell id -g) -e HOME=/src/$(COSIGN_HOME) -e SIGSTORE_ID_TOKEN -e ACTIONS_ID_TOKEN_REQUEST_URL -e ACTIONS_ID_TOKEN_REQUEST_TOKEN $(COSIGN_IMAGE)
# Scan a clean export of committed HEAD, so host state (node_modules, .env, IDE
# files) never leaks into the SBOM and the committed content of HEAD is the
# single authority on what is scanned. Not .gitignore: it does not remove a file
# already tracked in HEAD, and `git add -f` can commit an ignored one.
SBOM_SRC     := .tmp/sbom-src
# A release build (HEAD exactly on a tag) reads as the tag alone — the tag maps
# to one commit, so the revision is implicit. An unreleased build pins the full
# git revision as dev-<revision> so a published pre-release SBOM is traceable to
# its exact commit. --exact-match avoids git describe's nearest-tag "-N-g<sha>"
# form leaking a non-release tag (e.g. archive/*) into a release version. The
# revision travels inside each SBOM, so cosign's signature covers it.
SBOM_VERSION ?= $(shell git describe --tags --exact-match 2>/dev/null || echo "dev-$$(git rev-parse HEAD 2>/dev/null || echo unknown)")
SBOM_FILES   := $(SBOM_DIR)/margince.cdx.json $(SBOM_DIR)/margince.spdx221.json $(SBOM_DIR)/margince.spdx300.json
# Pinned validation inputs the SPDX validators consume: the SPDX 3.0 JSON schema
# and the hash-pinned pyspdxtools dependency set (see the directory README).
# Committed, so validation is reproducible and the inputs cannot move under the gate.
SBOM_SCHEMA_DIR := sbom-schemas

## sbom — generate the source-tree SBOMs (CycloneDX + SPDX 2.2.1 + SPDX 3.0)
## from a clean export of HEAD, license-enriched. Signing is separate: make sbom-sign (CI).
sbom:
	@mkdir -p $(SBOM_DIR)
	@set -e; src=$(SBOM_SRC); \
	  rm -rf "$$src"; mkdir -p "$$src"; \
	  trap 'rm -rf "$$src"' EXIT; \
	  git archive HEAD | tar -x -C "$$src"; \
	  $(SYFT) scan dir:"$$src" -c .syft.yaml --source-version "$(SBOM_VERSION)" \
	    -o cyclonedx-json=$(SBOM_DIR)/margince.cdx.json \
	    -o spdx-json@2.2=$(SBOM_DIR)/margince.spdx221.json \
	    -o spdx-json@3.0=$(SBOM_DIR)/margince.spdx300.json
	@$(MAKE) sbom-normalize
	@$(MAKE) sbom-supplement
	@$(MAKE) sbom-parity
	@$(MAKE) sbom-census
	@$(MAKE) sbom-validate
	@echo "wrote $(SBOM_FILES)"

## sbom-supplement — fill in licenses syft cannot resolve. syft leaves GitHub
## Actions unlicensed (anchore/syft#4209) and passes PyPI's ambiguous "BSD"
## through for a couple of build-tooling deps, so the license gate would deny
## them though their real licenses are permissive. The curated purl->SPDX map
## lives in sbom-schemas/license-supplement.json (key = purl without version,
## so every pinned action version matches — and that directory is in the
## license gate's classifier scope, so editing the map re-runs the gate); it
## sets the license in all three documents. SonarSource's action is left
## unset on purpose — it is LGPL-3.0-only and ignored in .grant.yaml, not shipped.
## Idempotent; keep the map in step with the workflows and the SPDX-tools deps.
sbom-supplement:
	@test -f $(SBOM_DIR)/margince.cdx.json || { echo "FAIL: no SBOM found — run 'make sbom' first"; exit 1; }
	@set -e; cdx=$(SBOM_DIR)/margince.cdx.json; s22=$(SBOM_DIR)/margince.spdx221.json; \
	  s30=$(SBOM_DIR)/margince.spdx300.json; \
	  jq --slurpfile m sbom-schemas/license-supplement.json '$$m[0] as $$map | .components |= map(((.purl // "") | sub("@[^@]*$$"; "")) as $$k | if $$map[$$k] != null then .licenses = [{"license": {"id": $$map[$$k]}}] else . end)' "$$cdx" > "$$cdx.tmp" && mv "$$cdx.tmp" "$$cdx"; \
	  jq --slurpfile m sbom-schemas/license-supplement.json '$$m[0] as $$map | .packages |= map((([.externalRefs[]? | select(.referenceType == "purl") | .referenceLocator] | (.[0] // "")) | sub("@[^@]*$$"; "")) as $$k | if $$map[$$k] != null then (.licenseConcluded = $$map[$$k] | .licenseDeclared = $$map[$$k]) else . end)' "$$s22" > "$$s22.tmp" && mv "$$s22.tmp" "$$s22" ; \
	  jq --slurpfile m sbom-schemas/license-supplement.json -f sbom-schemas/spdx30-licenses.jq "$$s30" > "$$s30.tmp" && mv "$$s30.tmp" "$$s30"
	@python3 scripts/third_party_files.py supplement $(SBOM_DIR) third-party-files.txt

## sbom-normalize — keep the three SBOMs' file names relative to the repository.
## CycloneDX uses the scan-root prefix or a virtual root slash; SPDX uses relative
## names. Strip those prefixes before copied-file licences are matched or signed.
## Module-cache links use the versioned archive: cache placeholders cannot be fetched.
## SPDX directory entries carry only a zero SHA1. Regular files have a nonzero hash,
## so removing empty names and entries with no real hash keeps the file sets equal.
## Remove references to those entries with them; unknown references still reach validation.
sbom-normalize:
	@test -f $(SBOM_DIR)/margince.cdx.json || { echo "FAIL: no SBOM found — run 'make sbom' first"; exit 1; }
	@set -e; prefix="/src/$(SBOM_SRC)/"; zero=0000000000000000000000000000000000000000; \
	  for format in cdx spdx221 spdx300; do \
	    file="$(SBOM_DIR)/margince.$$format.json"; \
	    jq --arg format "$$format" --arg scan_root "$$prefix" --arg zero "$$zero" \
	      -f sbom-schemas/normalize.jq "$$file" > "$$file.tmp"; \
	    mv "$$file.tmp" "$$file"; \
	  done

## sbom-parity — the dist gate's own comparison, run locally: the three SBOMs must
## enumerate the identical set of repo-relative files. Fails the build on any diff, so
## a future syft upgrade that reintroduces the scan-root prefix or directory entries
## breaks here rather than silently at release validation. `make sbom` runs it after
## normalization; CI runs `make sbom`, so this guards every SBOM CI run too.
sbom-parity:
	@test -f $(SBOM_DIR)/margince.cdx.json || { echo "FAIL: no SBOM found — run 'make sbom' first"; exit 1; }
	@set -e; d=$$(mktemp -d); trap 'rm -rf "$$d"' EXIT; \
	  jq -r '.components[]|select(.type=="file")|.name' $(SBOM_DIR)/margince.cdx.json | sort -u > "$$d/cdx.set"; \
	  jq -r '.files[].fileName|select(length>0)' $(SBOM_DIR)/margince.spdx221.json | sort -u > "$$d/s22.set"; \
	  jq -r '[.["@graph"][]|select(.type=="software_File")|.name]|.[]' $(SBOM_DIR)/margince.spdx300.json | sort -u > "$$d/s30.set"; \
	  if diff "$$d/cdx.set" "$$d/s22.set" && diff "$$d/s22.set" "$$d/s30.set"; then \
	    echo "OK: three SBOMs list the same $$(wc -l < "$$d/cdx.set" | tr -d ' ') files"; \
	  else \
	    echo "FAIL: SBOM file sets differ — see the diff above"; exit 1; \
	  fi
	@# The packages and their licenses, which the file sets above say nothing
	@# about: a supplement that reached two of the three documents drifted
	@# under this target for as long as it compared files alone.
	@bash scripts/sbom-license-parity.sh $(SBOM_DIR)

## sbom-census — the license gate's coverage check: every package a committed
## pnpm-lock.yaml resolves must be an npm component of the CycloneDX SBOM,
## because grant judges only what the SBOM lists. A scanner that reads the first
## YAML document of the lockfile and stops lists pnpm's own binaries and none of
## the web app, and that SBOM passes parity, validation and grant alike.
## scripts/sbom-census.sh reads every document with a YAML reader that shares no
## code with syft. It fails on a package the SBOM lacks, and on a document that
## resolves nothing or declares a lockfile version neither reader was checked
## against. `make sbom` runs it after parity; its verdict goes to stderr, which
## sbom-gate keeps.
##
## An empty SBOM_LOCKFILES reads every pnpm-lock.yaml committed at HEAD, the
## tree `make sbom` scanned; scripts/test-sbom-census.sh points it at planted files.
SBOM_LOCKFILES ?=
sbom-census:
	@test -f $(SBOM_DIR)/margince.cdx.json || { echo "FAIL: no SBOM found — run 'make sbom' first"; exit 1; }
	@./scripts/sbom-census.sh $(SBOM_PYTHON_IMAGE) $(SBOM_SCHEMA_DIR)/spdx-tools-requirements.txt $(SBOM_DIR)/margince.cdx.json $(SBOM_LOCKFILES)

## sbom-validate — conformance gate: each SBOM must validate against its own format,
## so a syft bump, a config change, or a normalization filter that emitted a malformed
## document fails here rather than being signed and shipped. sbom-parity proves the
## three agree with each other; this proves each is a valid document of its format.
## CycloneDX goes through the first-party cyclonedx-cli (bundles the spec schema);
## --fail-on-errors is load-bearing — without it the CLI prints "BOM is not valid" but
## still exits 0. SPDX 2.2.1 goes through pyspdxtools, which validates structure AND SPDX
## semantics (e.g. dataLicense must be CC0-1.0, at least one creator) and exits non-zero
## on an invalid document, so the recipe gates on its exit status and prints its report
## for context on failure. SPDX 3.0 has no usable semantic validator yet
## ($(SBOM_SCHEMA_DIR)/README.md records the finding) and validates structurally against
## the pinned schema. `make sbom` runs this after parity; CI runs `make sbom`, so every
## SBOM CI run is gated, and sbom-sign re-runs it so only valid bytes are signed.
sbom-validate:
	@test -f $(SBOM_DIR)/margince.cdx.json || { echo "FAIL: no SBOM found — run 'make sbom' first"; exit 1; }
	@echo "validating $(SBOM_DIR)/margince.cdx.json (CycloneDX)"
	@$(CYCLONEDX) validate --input-file $(SBOM_DIR)/margince.cdx.json --fail-on-errors
	@echo "validating $(SBOM_DIR)/margince.spdx221.json (SPDX 2.2.1, pyspdxtools)"
	@$(PYSPDX) bash -c '\
	  bash scripts/install-sbom-python.sh $(SBOM_SCHEMA_DIR)/spdx-tools-requirements.txt \
	    || { echo "FAIL: could not install the pinned SPDX validator"; exit 1; }; \
	  if ! pyspdxtools -i $(SBOM_DIR)/margince.spdx221.json; then echo "FAIL: $(SBOM_DIR)/margince.spdx221.json is not a valid SPDX 2.2.1 document"; exit 1; fi'
	@echo "validating $(SBOM_DIR)/margince.spdx300.json (SPDX 3.0.1 schema)"
	@# --fast: exhaustive mode keeps an evaluation trace per node and exhausts the runner's memory on a
	@# document that digests every committed file; fast mode still fails an invalid document (exit 2).
	@$(JSONSCHEMA) validate --fast $(SBOM_SCHEMA_DIR)/spdx-3.0.1/spdx-3.0.1.schema.json $(SBOM_DIR)/margince.spdx300.json
	@echo "OK: three SBOMs valid against their formats"

## sbom-sign — keyless-sign each generated SBOM with cosign (writes *.cosign.bundle; needs an OIDC token).
## Depends on parity + validate, not sbom: the signature must cover normalized,
## mutually agreeing, schema-valid bytes, but re-running generation here is wrong — in
## CI signing is a separate job (holding id-token: write) that consumes the generation
## job's artifact, and running the syft scan under that token is the isolation the SBOM
## workflow forbids. Both gates re-check the existing files cheaply and refuse to sign a
## stale, un-normalized, or malformed set.
##
## Signing is SKIPPED for a file that already carries a bundle at least as new as
## itself, and that is the recovery path rather than a micro-optimisation. A
## Rekor entry is permanent and cannot be retracted, so a re-run that signs
## again does not replace the first entry — it adds a second, and leaves the
## first as a claim in a public append-only log that no published artifact
## corroborates. The window is real: the entry is written before the bundle
## reaches disk and the bundle is published after that, so a job cancelled in
## between (a maintainer's hand, the runner's own ceiling) lands exactly there.
## Re-running the same workspace now converges instead of accumulating.
##
## The comparison is the SBOM's mtime against its bundle's, not the bundle's
## mere existence: a regenerated SBOM under an older bundle is a signature over
## bytes that are gone, and skipping there would publish a bundle that verifies
## against nothing.
##
## The prerequisites are a variable so scripts/test-sbom-sign.sh can drive the
## skip decision without standing up three pinned validator containers. It is
## the only override, and overriding it does not weaken CI: the workflow runs
## the bare target.
SBOM_SIGN_DEPS ?= sbom-parity sbom-validate
sbom-sign: $(SBOM_SIGN_DEPS)
	@mkdir -p $(COSIGN_HOME)
	@set -e; for f in $(SBOM_FILES); do \
	  if [ -s "$$f.cosign.bundle" ] && [ ! "$$f" -nt "$$f.cosign.bundle" ]; then \
	    echo "already signed: $$f"; \
	    continue; \
	  fi; \
	  echo "signing $$f"; \
	  $(COSIGN) sign-blob --yes --bundle "$$f.cosign.bundle" "$$f"; \
	done
	@echo "signed: $(addsuffix .cosign.bundle,$(SBOM_FILES))"

## release-sign — keyless-sign a tagged release: each image by digest, and the
## SHA256SUMS that covers every file on the release page, so one signature
## vouches for the bundles and the SBOMs. CI only: it needs the OIDC token, and
## release-tag.yml runs it after the build. The images are signed with the
## registry login the job wrote under $(COSIGN_HOME), because cosign runs in its
## own container and sees no other.
RELEASE_DIR ?= dist/release
COSIGN_REGISTRY ?= $(DOCKER_SBOM) -u $(shell id -u):$(shell id -g) -e HOME=/src/$(COSIGN_HOME) -e DOCKER_CONFIG=/src/$(COSIGN_HOME)/docker -e SIGSTORE_ID_TOKEN -e ACTIONS_ID_TOKEN_REQUEST_URL -e ACTIONS_ID_TOKEN_REQUEST_TOKEN $(COSIGN_IMAGE)
release-sign:
	@test -s $(RELEASE_DIR)/SHA256SUMS || { echo "FAIL: no $(RELEASE_DIR)/SHA256SUMS; the release build writes it"; exit 1; }
	@test -s $(RELEASE_DIR)/images.txt || { echo "FAIL: no $(RELEASE_DIR)/images.txt; the release build writes it"; exit 1; }
	@mkdir -p $(COSIGN_HOME)
	$(COSIGN) sign-blob --yes --bundle $(RELEASE_DIR)/SHA256SUMS.cosign.bundle $(RELEASE_DIR)/SHA256SUMS
	@set -e; while read -r ref; do \
	  echo "signing $$ref"; \
	  $(COSIGN_REGISTRY) sign --yes "$$ref"; \
	done < $(RELEASE_DIR)/images.txt

## sbom-check — license gate: grant fails if any bundled dependency uses a non-allowed license (.grant.yaml).
sbom-check:
	@test -f $(SBOM_DIR)/margince.cdx.json || { echo "FAIL: no SBOM found — run 'make sbom' first"; exit 1; }
	@$(GRANT) check $(SBOM_DIR)/margince.cdx.json -c .grant.yaml

# SBOM_GATE_ATTEMPTS is how many times the scan-and-judge pair may run before a
# denial is believed. Three: enough that two independent registry failures have
# to coincide, few enough that a real denial costs three scans rather than an
# afternoon.
SBOM_GATE_ATTEMPTS ?= 3

## sbom-gate — the license gate as CI runs it: scan, judge, and retry the PAIR.
##
## `.syft.yaml` sets `enrich: all`, so a scan asks the Go module proxy and the
## npm registry for licences. A lookup that FAILS resolves the package to no
## licence, and grant cannot tell "we could not ask" from "it has a forbidden
## one" — so it denies. Three concurrent scans hitting the registry together are
## enough, and the giveaway is that the denied set MOVES between runs of one
## commit: a missing licence does not wander.
##
## The retry wraps the pair rather than living inside `make sbom`, and that is
## the whole design. A retry keyed on "packages that resolved to no licence"
## would have to know which of those are legitimate — our own Go modules, and
## everything `sbom-supplement` fills in afterwards — which is `.grant.yaml`'s
## rules spelled a second time. The GATE is already the oracle for that, so
## asking it again duplicates nothing.
##
## The posture is unchanged. A package whose licence is genuinely absent
## resolves to nothing on every attempt and is denied on the last one, with
## grant's own output as the verdict. Retrying can only turn a network failure
## into the answer the network would have given.
sbom-gate:
	@set -e; 	  for attempt in $$(seq 1 $(SBOM_GATE_ATTEMPTS)); do 	    echo "license gate: attempt $$attempt of $(SBOM_GATE_ATTEMPTS)"; 	    $(MAKE) sbom >/dev/null; 	    if $(MAKE) sbom-check; then exit 0; fi; 	    if [ "$$attempt" -eq "$(SBOM_GATE_ATTEMPTS)" ]; then 	      echo "license gate: denied on every one of $(SBOM_GATE_ATTEMPTS) attempts — this is a licence, not a lookup"; 	      exit 1; 	    fi; 	    echo "license gate: retrying — a denial that moves between runs is a failed registry lookup, not a missing licence"; 	  done

.PHONY: third-party-files test-third-party-files

## third-party-files — require provenance and licence text for copied third-party files.
third-party-files:
	@bash scripts/third-party-files.sh

## test-third-party-files — prove missing provenance and copied-file SBOM drift fail.
test-third-party-files:
	@bash scripts/test-third-party-files.sh
