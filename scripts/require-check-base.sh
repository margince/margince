#!/usr/bin/env bash
# Ends `make check` before its first step when the branch has no base to be judged
# against. There some diff-scoped gates skip, and the others fail late in the run.
#
# Usage: bash scripts/require-check-base.sh <base-ref>
set -euo pipefail

base="${1:-}"
if [[ -z "$base" ]]; then
	echo "make check: CHECK_BASE_REF is set to nothing. Unset it, or name the branch this one merges into: CHECK_BASE_REF=<remote>/<branch> make check" >&2
	exit 1
fi

# A ref can resolve in a shallow clone and still share no commit with HEAD.
if git merge-base --end-of-options HEAD "$base" >/dev/null 2>&1; then
	exit 0
fi

if git rev-parse --verify -q --end-of-options "$base^{commit}" >/dev/null 2>&1; then
	missing="$base and HEAD share no commit in this clone"
else
	missing="there is no $base in this clone"
fi

remote="${base%%/*}"
if [[ "$base" == */* ]] && git remote get-url "$remote" >/dev/null 2>&1; then
	into="$(printf '%q %q' "$remote" "+refs/heads/${base#*/}:refs/remotes/$base")"
else
	remote=""
	into="<remote> +refs/heads/<branch>:refs/remotes/<remote>/<branch>"
fi
fetch="git fetch $into"
hint=""

# The base's remote may lack the commits HEAD is cut off at, so HEAD's own remote deepens it.
if [[ "$(git rev-parse --is-shallow-repository 2>/dev/null)" == true ]]; then
	own="$(git config "branch.$(git symbolic-ref --quiet --short HEAD).remote" || true)"
	if [[ -z "$own" || "$own" == . ]]; then
		own="$(git remote)"
		if [[ "$own" == *$'\n'* ]]; then
			own="$(grep -x origin <<<"$own" || true)"
			[[ -z "$own" ]] || hint="
  If HEAD came from another remote, run this next: git fetch --unshallow <remote>"
		fi
	fi
	if [[ "$own" == "$remote" ]]; then
		fetch="git fetch --unshallow $into"
	else
		[[ -z "$own" ]] || own="$(printf %q "$own")"
		fetch="git fetch --unshallow ${own:-<remote>}
    $fetch"
	fi
fi

cat >&2 <<MESSAGE
make check: $missing, so the gates that judge only what this branch changed have nothing to compare it with.
  Fetch the base with its history:
    $fetch$hint
  If the base is under another remote or name:
    CHECK_BASE_REF=<remote>/<branch> make check
MESSAGE
exit 1
