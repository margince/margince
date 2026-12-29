#!/usr/bin/env bash
# Prove check-comment-budget.sh fails on an over-budget change, passes an
# ordinary one, and does not judge a change too small to judge.
#
# The case that matters is the first. A budget gate that cannot fail reads
# exactly like a tree that is within budget, and this one is measured on a diff
# rather than on the tree, so nothing else in the repository would notice.
#
# Each case builds a throwaway repository with its own origin/main, so no case
# depends on the real tree's state or on another case.
set -uo pipefail
cd "$(dirname "$0")/.."
# shellcheck source=scripts/lib-git-fixture.sh
source "$(pwd)/scripts/lib-git-fixture.sh"

GATE_SRC="$(pwd)/scripts/check-comment-budget.sh"
# The gate splices two awk sources; a fixture that copied only the script would
# fail on their absence and every case would read as the gate refusing.
SCAN_SRC="$(pwd)/scripts/lib-commentscan.awk"
COUNT_SRC="$(pwd)/scripts/lib-commentcount.awk"
fails=0
ran=0

# fixture <dir> — a repo with an origin/main to measure against.
fixture() {
	local dir="$1"
	mkdir -p "$dir/scripts" "$dir/backend"
	cp "$GATE_SRC" "$dir/scripts/check-comment-budget.sh"
	cp "$SCAN_SRC" "$COUNT_SRC" "$dir/scripts/"
	git -C "$dir" init -q --template=
	git -C "$dir" config user.email t@example.com
	git -C "$dir" config user.name t
	git -C "$dir" commit -q --allow-empty -m base
	git -C "$dir" branch -f origin/main HEAD
	# The gate asks for `origin/main`; a local branch of that name answers it
	# without a remote, which a throwaway repo has no way to provide.
	git -C "$dir" symbolic-ref refs/remotes/origin/main refs/heads/origin/main
}

# expect <name> <want-exit> — run the gate in $dir and judge its status.
expect() {
	local name="$1" want="$2" got
	# The fixture repo has only origin/main, so a caller's CHECK_BASE_REF or BASE must not reach the gate.
	( cd "$dir" && env -u CHECK_BASE_REF -u BASE ./scripts/check-comment-budget.sh ) >/dev/null 2>&1
	got=$?
	ran=$((ran + 1))
	if [[ "$got" != "$want" ]]; then
		echo "FAIL: ${name} — gate exited ${got}, expected ${want}"
		fails=$((fails + 1))
	fi
}

tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT

# An over-budget change: twenty comment lines explaining twelve of code.
dir="$tmp/over"
fixture "$dir"
{
	for i in $(seq 1 20); do echo "// why line ${i}"; done
	for i in $(seq 1 12); do echo "x${i} := ${i}"; done
} > "$dir/backend/over.go"
git -C "$dir" add -A && git -C "$dir" commit -q -m over
expect "an over-budget change fails" 1

# An ordinary change: four comment lines over twenty of code.
dir="$tmp/ok"
fixture "$dir"
{
	for i in $(seq 1 4); do echo "// why line ${i}"; done
	for i in $(seq 1 20); do echo "x${i} := ${i}"; done
} > "$dir/backend/ok.go"
git -C "$dir" add -A && git -C "$dir" commit -q -m ok
expect "an ordinary change passes" 0

# Under the floor: a three-line fix carrying a five-line why is not judged.
dir="$tmp/floor"
fixture "$dir"
{
	for i in $(seq 1 5); do echo "// why line ${i}"; done
	for i in $(seq 1 3); do echo "x${i} := ${i}"; done
} > "$dir/backend/floor.go"
git -C "$dir" add -A && git -C "$dir" commit -q -m floor
expect "a change under the floor is not judged" 0

# doc.go is a package's documentation, not an explanation of nearby code.
dir="$tmp/docgo"
fixture "$dir"
{
	for i in $(seq 1 30); do echo "// package prose ${i}"; done
	for i in $(seq 1 12); do echo "x${i} := ${i}"; done
} > "$dir/backend/doc.go"
git -C "$dir" add -A && git -C "$dir" commit -q -m docgo
expect "doc.go is exempt" 0

# A comment REDUCTION: the rewrite shortens prose, so every rewritten line reads
# as added against unchanged code. Judged on additions alone this is a ratio of
# many-to-nothing, and the gate would block the cleanup it exists to ask for.
dir="$tmp/reduction"
fixture "$dir"
{
	for i in $(seq 1 30); do echo "// a long-winded explanation, line ${i}"; done
	for i in $(seq 1 20); do echo "x${i} := ${i}"; done
} > "$dir/backend/wordy.go"
git -C "$dir" add -A && git -C "$dir" commit -q -m wordy
git -C "$dir" branch -f origin/main HEAD
{
	echo "// the same why, said once"
	for i in $(seq 1 20); do echo "x${i} := ${i}"; done
} > "$dir/backend/wordy.go"
git -C "$dir" add -A && git -C "$dir" commit -q -m trimmed
expect "a change that removes comment lines passes" 0

# A BLOCK comment is prose, not code. Judged by a `^//` test every line of one
# counts as code, so this change would read as 22 code lines carrying 2 comments
# and pass — prose written this way buying budget rather than spending it.
dir="$tmp/blockcomment"
fixture "$dir"
{
	echo "package p"
	echo "/*"
	for i in $(seq 1 20); do echo "a long explanation, line ${i}"; done
	echo "*/"
	for i in $(seq 1 12); do echo "x${i} := ${i}"; done
} > "$dir/backend/blocky.go"
git -C "$dir" add -A && git -C "$dir" commit -q -m blocky
expect "block-comment prose counts as comment, not code" 1

# TypeScript is judged by the same bar as Go.
dir="$tmp/tsover"
fixture "$dir"
mkdir -p "$dir/frontend/src"
{
	for i in $(seq 1 20); do echo "// why line ${i}"; done
	for i in $(seq 1 12); do echo "const x${i} = ${i};"; done
} > "$dir/frontend/src/over.ts"
git -C "$dir" add -A && git -C "$dir" commit -q -m tsover
expect "an over-budget TypeScript change fails" 1

# Generated types carry the contract's descriptions as comments; a contract
# change regenerates them, and that is not prose an author wrote.
dir="$tmp/tsgen"
fixture "$dir"
mkdir -p "$dir/frontend/src/api"
{
	for i in $(seq 1 30); do echo "/** field ${i} */"; done
	for i in $(seq 1 12); do echo "f${i}: string;"; done
} > "$dir/frontend/src/api/schema.d.ts"
git -C "$dir" add -A && git -C "$dir" commit -q -m tsgen
expect "generated TypeScript types are exempt" 0

# A Go raw string may end in a backslash. Read with TypeScript's rules, the
# backslash escapes the closing backtick and every comment below reads as code.
dir="$tmp/goraw"
fixture "$dir"
{
	echo "var dir = \`C:\\\`"
	for i in $(seq 1 20); do echo "// why line ${i}"; done
	for i in $(seq 1 12); do echo "x${i} := ${i}"; done
} > "$dir/backend/raw.go"
git -C "$dir" add -A && git -C "$dir" commit -q -m goraw
expect "a diff is read with the string rules of its file's language" 1

# Go directives instruct the toolchain, so twenty of them buy no prose; the
# same words with a space after the slashes are prose and still count.
for form in directive prose; do
	dir="$tmp/$form"
	fixture "$dir"
	slashes="//"
	[[ "$form" == prose ]] && slashes="// "
	{
		for i in $(seq 1 20); do echo "${slashes}go:build tag${i}"; done
		for i in $(seq 1 12); do echo "x${i} := ${i}"; done
	} > "$dir/backend/tags.go"
	git -C "$dir" add -A && git -C "$dir" commit -q -m "$form"
done
dir="$tmp/directive"
expect "Go directives are not comment lines" 0
dir="$tmp/prose"
expect "a directive's words after a space are prose" 1

if (( fails )); then
	echo "FAIL: test-check-comment-budget — ${fails} of ${ran} case(s) failed"
	exit 1
fi
echo "OK: test-check-comment-budget — ${ran} cases"
