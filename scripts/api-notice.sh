#!/usr/bin/env bash
# Announces deprecated API operations and records the release that announced
# them. The rules are in docs/reference/api-compatibility.md.
#
# Usage:
#   scripts/api-notice.sh [--contract <file>] list
#   scripts/api-notice.sh [--contract <file>] record <release tag>
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
CRM_YAML="backend/api/crm.yaml"
REPO="${GITHUB_REPOSITORY:-margince/margince}"

fail() {
	echo "api-notice: $1" >&2
	exit 1
}

usage="usage: scripts/api-notice.sh [--contract <file>] list | record <release tag, such as v1.1.0>"

contract="$ROOT/$CRM_YAML"
if [[ "${1:-}" == --contract ]]; then
	[[ -f "${2:-}" ]] || fail "--contract needs a contract file; '${2:-}' is none."
	contract="$(cd "$(dirname "$2")" && pwd)/$(basename "$2")"
	shift 2
fi

command="${1:-}"
tag="${2:-}"
cd "$ROOT"

tool() {
	GOWORK="$ROOT/go.work" go run ./backend/tools/api-notice "$@"
}

case "$command" in
list)
	tool list -contract "$contract"
	;;
record)
	[[ -n "$tag" ]] || fail "name the published release, such as: make api-notice RELEASE=v1.1.0"
	command -v gh >/dev/null || fail "gh is not installed; it reads when the release was published."

	work="$(mktemp -d)"
	trap 'rm -rf "$work"' EXIT
	# GitHub answers 404 here for a draft too.
	gh api "repos/$REPO/releases/tags/$tag" >"$work/release.json" ||
		fail "gh found no published release $tag in $REPO (its answer is above). Publish the draft first, or check the tag and 'gh auth status'."
	git rev-parse -q --verify "refs/tags/$tag^{commit}" >/dev/null ||
		fail "the tag $tag is not in this clone. Run 'git fetch origin tag $tag', then run this again."
	git show "refs/tags/$tag:$CRM_YAML" >"$work/at-tag.yaml" ||
		fail "$tag holds no $CRM_YAML, so it announced no API operation."

	tool record -contract "$contract" -at-tag "$work/at-tag.yaml" \
		-release "$tag" -github-release "$work/release.json"
	;;
*)
	fail "$usage"
	;;
esac
