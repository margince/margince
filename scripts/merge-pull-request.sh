#!/usr/bin/env bash
# merge-pull-request.sh — print the pull request that carried COMMIT_SHA, as a
# JSON array of at most one {number, merged_at, head_sha}.
#
# GitHub writes the link from a commit to its pull request after the merge, at
# times minutes later. So the number in the commit's subject is a second
# source, taken only if that pull request says it merged as this commit.
#
# `[]` means both sources answered and neither names one. A failed link read
# stops the script; a failed pull request read is retried. A failure prints nothing.
set -euo pipefail

: "${GH_TOKEN:?reading pull requests needs a token}"
: "${REPO:?REPO must name the repository}"
: "${COMMIT_SHA:?COMMIT_SHA must name the commit that landed}"

# One element, by the rule the judge applies: the endpoint can list several
# pull requests, and the head and the verdict must come from the same one.
linked() {
	gh api "repos/$REPO/commits/$COMMIT_SHA/pulls" \
		--jq '[[.[] | {number, merged_at, head_sha: .head.sha}] | min_by(.number)] | map(select(. != null))'
}

message="$(git log -1 --format=%B "$COMMIT_SHA")"

claimed_number() {
	local subject="${message%%$'\n'*}"
	subject="${subject%$'\r'}"
	if [[ "$subject" =~ ^Merge\ pull\ request\ \#([0-9]+)\ from\  ]] || [[ "$subject" =~ \(\#([0-9]+)\)$ ]]; then
		echo "${BASH_REMATCH[1]}"
	fi
}

claimed() {
	local number answer
	number="$(claimed_number)" || return 1
	if [[ -z "$number" ]]; then
		echo '[]'
		return
	fi
	if ! answer="$(gh api "repos/$REPO/pulls/$number")"; then
		# On a refused read gh prints the error body. A 404 is an answer: the
		# subject names an issue, or a number nothing has.
		jq -ce 'select(.status == "404") | []' <<<"$answer" || return 1
		return
	fi
	jq -c --arg sha "$COMMIT_SHA" \
		'[select(.merged and .merge_commit_sha == $sha) | {number, merged_at, head_sha: .head.sha}]' <<<"$answer"
}

for attempt in 1 2 3 4 5; do
	[[ "$attempt" -eq 1 ]] || sleep 10
	pulls="$(linked)"
	[[ "$pulls" != "[]" ]] || pulls="$(claimed)" || pulls=unread
	[[ "$pulls" == "[]" || "$pulls" == unread ]] || break
	echo "attempt $attempt: no pull request found for $COMMIT_SHA yet" >&2
done
[[ "$pulls" != unread ]] || exit 1
printf '%s\n' "$pulls"
