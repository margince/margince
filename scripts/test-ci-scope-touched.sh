#!/usr/bin/env bash
# test-ci-scope-touched.sh: ci-scope-touched.sh answers `yes` for a change in
# its scope, however the change is held, and `no` for one outside it.
set -euo pipefail

here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
script="$here/ci-scope-touched.sh"
# shellcheck source=scripts/lib-git-fixture.sh
source "$here/lib-git-fixture.sh"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT

fail() {
	echo "FAIL: $*" >&2
	exit 1
}

# A repository of its own, with the script where it looks for ci.yml.
repo="$tmp/repo"
mkdir -p "$repo/scripts" "$repo/.github/workflows"
cp "$script" "$repo/scripts/"
cat >"$repo/.github/workflows/ci.yml" <<'YAML'
jobs:
  changes:
    steps:
      - id: filter
        with:
          filters: |
            backend_db: &backend_db
              - 'backend/**'
            frontend:
              # A comment line is not a glob.
              - 'frontend/**'
              - 'backend/api/**'
              - '**/go.sum'
              - 'backend/kernel/*/testdata/*'
            aliased:
              - *backend_db
YAML
git -C "$repo" init -q
mkdir -p "$repo/frontend" && echo kept >"$repo/frontend/kept.ts"
git -C "$repo" add -A
git -C "$repo" -c user.email=t@t -c user.name=t commit -q -m base
base="$(git -C "$repo" rev-parse HEAD)"

answer() { (cd "$repo" && scripts/ci-scope-touched.sh frontend "$base"); }

# Each case starts from the base with a clean tree.
case_is() {
	local name="$1" want="$2" setup="$3"
	git -C "$repo" reset -q --hard "$base"
	git -C "$repo" clean -qfdx -e scripts -e .github
	(cd "$repo" && eval "$setup")
	local got
	got="$(answer)"
	[[ "$got" == "$want" ]] || fail "$name: answered $got, want $want"
	echo "ok: $name"
}

commit='git add -A && git -c user.email=t@t -c user.name=t commit -q -m c'
case_is "no change" no ""
case_is "a backend file outside the scope" no "mkdir -p backend/x && echo a > backend/x/a.go && $commit"
case_is "a committed frontend file" yes "echo a > frontend/a.ts && $commit"
case_is "a staged frontend file" yes "echo a > frontend/a.ts && git add frontend/a.ts"
case_is "an untracked frontend file" yes "echo a > frontend/a.ts"
case_is "an unstaged edit" yes "echo b >> frontend/kept.ts"
case_is "the contract under backend/" yes "mkdir -p backend/api && echo a > backend/api/crm.yaml && $commit"
case_is "a go.sum at the root" yes "echo a > go.sum && $commit"
case_is "a nested go.sum" yes "mkdir -p tools/x && echo a > tools/x/go.sum && $commit"
case_is "one star stays in one directory" no "mkdir -p backend/kernel/a/b/testdata && echo a > backend/kernel/a/b/testdata/x && $commit"
case_is "one star matches its directory" yes "mkdir -p backend/kernel/a/testdata && echo a > backend/kernel/a/testdata/x && $commit"

# The base moves on after the fork: its frontend change is not this change.
git -C "$repo" reset -q --hard "$base"
git -C "$repo" clean -qfdx -e scripts -e .github
git -C "$repo" checkout -q -b upstream
echo a >"$repo/frontend/upstream.ts"
(cd "$repo" && eval "$commit")
git -C "$repo" checkout -q --detach "$base"
mkdir -p "$repo/backend/y" && echo a >"$repo/backend/y/a.go"
(cd "$repo" && eval "$commit")
got="$(cd "$repo" && scripts/ci-scope-touched.sh frontend upstream)"
[[ "$got" == no ]] || fail "a frontend change only on the moved base: answered $got, want no"
echo "ok: a frontend change only on the moved base"

list="$(cd "$repo" && scripts/ci-scope-touched.sh --list frontend)"
[[ "$list" == $'frontend/**\nbackend/api/**\n**/go.sum\nbackend/kernel/*/testdata/*' ]] || fail "--list frontend printed: $list"
echo "ok: --list prints the scope's globs and no comment"

refused() {
	local name="$1" pattern="$2"
	shift 2
	local out
	if out="$(cd "$repo" && scripts/ci-scope-touched.sh "$@" 2>&1)"; then
		fail "$name: exited 0 with: $out"
	fi
	[[ "$out" == *"$pattern"* ]] || fail "$name: said $out"
	echo "ok: $name"
}
refused "an unknown scope" "lists no paths" missing "$base"
refused "an alias" "YAML alias" aliased "$base"
refused "a base that is not a commit" "is not a commit" frontend no-such-ref
git -C "$repo" checkout -q --detach "$base"
export GIT_CONFIG_COUNT=2 GIT_CONFIG_KEY_1=diff.algorithm GIT_CONFIG_VALUE_1=invalid
refused "a git diff that fails" "diff.algorithm" frontend "$base"
export GIT_CONFIG_COUNT=1

echo "PASS: ci-scope-touched.sh holds on all 17 cases"
