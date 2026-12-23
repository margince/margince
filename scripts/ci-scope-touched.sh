#!/usr/bin/env bash
# ci-scope-touched.sh <scope> <base>: does this checkout's change touch a path
# that ci.yml's `changes` filter lists under <scope>? Prints `yes` or `no`.
# `ci-scope-touched.sh --list <scope>` prints the scope's globs instead.
#
# The change is what a local check judges: commits since the fork from <base>, plus staged,
# unstaged and untracked files. Git's `:(glob)` pathspec matches the globs, so
# `**` spans directories as it does for the filter.
set -euo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
workflow="${CI_SCOPE_WORKFLOW:-$root/.github/workflows/ci.yml}"

list=0
if [[ "${1:-}" == "--list" ]]; then
	list=1
	shift
fi
scope="${1:-}"
base="${2:-}"
if [[ -z "$scope" ]] || { ((list == 0)) && [[ -z "$base" ]]; }; then
	echo "usage: ci-scope-touched.sh <scope> <base> | --list <scope>" >&2
	exit 2
fi

# The scope's list inside the `filters: |` block: every `- '<glob>'` below
# `<scope>:` until a line indented no deeper than that key.
globs="$(awk -v scope="$scope" '
	/^[[:space:]]*filters:[[:space:]]*\|[[:space:]]*$/ { infilters = 1; next }
	!infilters { next }
	/^[[:space:]]*(#.*)?$/ { next }
	{ match($0, /^[[:space:]]*/); indent = RLENGTH }
	key && indent <= keyindent { exit }
	key && /^[[:space:]]*- \*/ { print "ALIAS " $0; next }
	key {
		line = $0
		sub(/^[[:space:]]*- /, "", line)
		gsub(/^'\''|'\''[[:space:]]*$/, "", line)
		print line
		next
	}
	$0 ~ "^[[:space:]]*" scope ":[[:space:]]*(&[a-z_]+)?[[:space:]]*$" { key = 1; keyindent = indent }
' "$workflow")"

if [[ -z "$globs" ]]; then
	echo "ci-scope-touched: $workflow lists no paths under the \`$scope\` filter, so every change would read as untouched" >&2
	exit 1
fi
if grep -q '^ALIAS ' <<<"$globs"; then
	echo "ci-scope-touched: the \`$scope\` filter uses a YAML alias, which this reader does not expand" >&2
	exit 1
fi
if ((list == 1)); then
	printf '%s\n' "$globs"
	exit 0
fi

pathspecs=()
while IFS= read -r glob; do pathspecs+=(":(glob)$glob"); done <<<"$globs"

cd "$root"
if ! git rev-parse --verify --quiet "$base^{commit}" >/dev/null; then
	echo "ci-scope-touched: base $base is not a commit here" >&2
	exit 1
fi
# From the fork point, so a file the base moved on since then is not this
# change. A failed git command fails the script rather than reading as `no`.
fork="$(git merge-base "$base" HEAD)"
changed="$(git diff --name-only "$fork" -- "${pathspecs[@]}" &&
	git ls-files --others --exclude-standard -- "${pathspecs[@]}")"
if [[ -n "$changed" ]]; then echo yes; else echo no; fi
