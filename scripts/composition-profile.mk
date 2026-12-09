# Build commands omit examples. Development, generation, test and paid test-lane commands keep
# them under one exported choice, including recursive Make invocations. The
# migrate goals are development commands on the dev database: they compose what
# the api there composes, so a unit that owns tables never boots on an unapplied
# schema. A deployed install migrates with the image's own cmd/migrate.
# bench-plans runs integration tests on the template test-it builds, so it
# composes as test-it does.
# backend-clock-drift and compile-integration build for the integration lane,
# so they compose as test-db-up and that lane do.
COMPOSITION_FLAGS ?= $(if $(filter check% test% backend-clock-drift compile-integration repeat-changed-tests gen gen-% drift lint% fe-% e2e-agent-loop seed-dev verify-boot migrate migrate-up migrate-down bench-plans,$(MAKECMDGOALS)),-include-development)
export COMPOSITION_FLAGS
