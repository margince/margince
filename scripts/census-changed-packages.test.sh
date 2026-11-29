#!/usr/bin/env bash
set -euo pipefail
source_root="$(cd "$(dirname "$0")/.." && pwd)"
source "$source_root/scripts/lib-git-fixture.sh"
scratch="$(mktemp -d)"
trap 'rm -rf "$scratch"' EXIT
work="$scratch/with space"
mkdir -p "$work/backend/core" "$work/backend/service" "$work/backend/integration" "$work/backend/gates" "$work/backend/tools" "$work/extension"
cat > "$work/go.work" <<'EOF'
go 1.23
use (
 ./backend
 ./backend/tools
 ./extension
)
EOF
printf 'module example.test/backend\ngo 1.23\nrequire example.test/extension v0.0.0\n' > "$work/backend/go.mod"
printf 'module example.test/tools\ngo 1.23\nrequire example.test/backend v0.0.0\n' > "$work/backend/tools/go.mod"
printf 'module example.test/extension\ngo 1.23\n' > "$work/extension/go.mod"
printf 'package extension\nfunc Value() int { return 1 }\n' > "$work/extension/value.go"
printf 'package core\nimport "example.test/extension"\nfunc Value() int { return extension.Value() }\n' > "$work/backend/core/core.go"
printf 'package service\nimport "example.test/backend/core"\nfunc Value() int { return core.Value() }\n' > "$work/backend/service/service.go"
printf 'package tools\nimport "example.test/backend/core"\nfunc Value() int { return core.Value() }\n' > "$work/backend/tools/tool.go"
# These declarations make real test binaries for go list; the shell assertions
# below judge the production selector's result, not the fixture functions.
for name in core service; do
 printf 'package %s\nimport "testing"\nfunc TestValue(t *testing.T) { if Value() < 0 { t.Fatal("negative") } }\n' "$name" > "$work/backend/$name/value_test.go"
done
printf 'package tools\nimport "testing"\nfunc TestValue(t *testing.T) { if Value() < 0 { t.Fatal("negative") } }\n' > "$work/backend/tools/value_test.go"
printf 'package gates\n' > "$work/backend/gates/gates.go"
printf '//go:build integration\n\npackage integration\nimport "testing"\nfunc TestIntegration(t *testing.T) { t.Fatal("not a unit test") }\n' > "$work/backend/integration/only_test.go"
git -C "$work" init -q
git -C "$work" add backend extension go.work
snapshot="$(git -C "$work" write-tree)"
base="$(printf 'fixture\n' | git -C "$work" -c user.name=Fixture -c user.email=fixture@example.test commit-tree "$snapshot")"
git -C "$work" update-ref HEAD "$base"
export GOWORK="$work/go.work"
cd "$work/backend"
printf '\n// integration change\n' >> integration/only_test.go
actual="$(bash "$source_root/scripts/census-changed-packages.sh" "$base")"
[[ -z "$actual" ]] || { echo 'FAIL: integration-only change selected unit packages' >&2; exit 1; }
printf 'package extension\nfunc Value() int { return 2 }\n' > "$work/extension/value.go"
expected="$(printf '%s\n' example.test/backend/core example.test/backend/service example.test/tools)"
actual="$(bash "$source_root/scripts/census-changed-packages.sh" "$base")"
[[ "$actual" == "$expected" ]] || { printf 'FAIL: changed dependency selected:\n%s\n' "$actual" >&2; exit 1; }
git -C "$work" restore --worktree backend/integration/only_test.go extension/value.go
printf 'package core\nimport "example.test/extension"\nfunc Value() int { return extension.Value() + 1 }\n' > core/core.go
actual="$(bash "$source_root/scripts/census-changed-packages.sh" "$base")"
[[ "$actual" == "$expected" ]] || { echo 'FAIL: production change missed a dependent test binary' >&2; exit 1; }
printf 'package core\nimport (\n' > core/core.go
if bash "$source_root/scripts/census-changed-packages.sh" "$base" > "$scratch/selector-error" 2>&1; then
 echo 'FAIL: broken package graph passed the selector' >&2; exit 1
fi
ln -s "$source_root/scripts" "$work/scripts"
printf '1.0.0\n' > "$work/VERSION"
if make --no-print-directory -f "$source_root/backend/Makefile" test-input-census-changed CHECK_WRITERS_RAN=1 CHECK_BASE_REF="$base" "GOWORK_COMPOSED=GOWORK='$work/go.work'" > "$scratch/consumer-error" 2>&1; then
 echo 'FAIL: the Make consumer hid the selector failure' >&2; exit 1
fi
grep -q 'core/core.go' "$scratch/consumer-error" || { cat "$scratch/consumer-error" >&2; echo 'FAIL: consumer did not reach the broken graph' >&2; exit 1; }
echo 'PASS: unit dependency census, integration exclusion, path spaces and failure propagation'
