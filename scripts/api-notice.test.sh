#!/usr/bin/env bash
# The API notice wrapper's own test: the real tool, a stubbed gh and a
# throwaway repository, so it needs no network and no release.
#
# Usage: bash scripts/api-notice.test.sh
set -euo pipefail

root="$(cd "$(dirname "$0")/.." && pwd)"
source "$root/scripts/lib-git-fixture.sh"
fixture="$(mktemp -d)"
trap 'rm -rf "$fixture"' EXIT
(cd "$root" && GOWORK="$root/go.work" go build -o "$fixture/tool" ./backend/tools/api-notice)

repo="$fixture/repo"
mkdir -p "$repo/scripts" "$repo/backend/api" "$fixture/bin"
cp "$root/scripts/api-notice.sh" "$repo/scripts/"
export API_NOTICE_FIXTURE="$fixture"
unset GITHUB_REPOSITORY

cat >"$fixture/bin/go" <<'GO'
#!/usr/bin/env bash
[[ "$1 $2" == "run ./backend/tools/api-notice" ]] || exit 70
shift 2
exec "$API_NOTICE_FIXTURE/tool" "$@"
GO
cat >"$fixture/bin/gh" <<'GH'
#!/usr/bin/env bash
[[ "$1" == api && $# == 2 ]] || exit 71
answer="$API_NOTICE_FIXTURE/releases/${2#repos/margince/margince/releases/tags/}.json"
if [[ ! -f "$answer" ]]; then
	echo "gh: Not Found (HTTP 404)" >&2
	exit 1
fi
cat "$answer"
GH
chmod +x "$fixture/bin/go" "$fixture/bin/gh"
export PATH="$fixture/bin:$PATH"

FAILURES=0
bad() {
	printf 'FAIL: %s\n' "$1"
	FAILURES=$((FAILURES + 1))
}

contract="$repo/backend/api/crm.yaml"

# refuses <reason> <text the message must hold> <arguments...>
refuses() {
	local reason="$1" want="$2" got before
	shift 2
	before="$(cat "$contract")"
	if got="$("$repo/scripts/api-notice.sh" "$@" 2>&1)"; then
		bad "$reason: accepted"
	elif [[ "$got" != *"$want"* ]]; then
		bad "$reason: the message was: $got"
	fi
	[[ "$(cat "$contract")" == "$before" ]] || bad "$reason: the contract changed"
}

# release <tag> <draft> <prerelease> <notes, as a JSON string body>
release() {
	mkdir -p "$fixture/releases"
	printf '{"tag_name":"%s","draft":%s,"prerelease":%s,"published_at":"2026-01-31T12:00:00Z","body":"%s"}\n' \
		"$1" "$2" "$3" "$4" >"$fixture/releases/$1.json"
}

cat >"$contract" <<'YAML'
openapi: 3.1.0
info: {title: Test, version: 1.0.0}
paths:
  /old:
    get:
      operationId: getOld
      deprecated: true
      responses: {'200': {description: OK}}
  /later:
    get:
      operationId: getLater
      responses: {'200': {description: OK}}
YAML
git -C "$repo" init -q
git -C "$repo" config user.name Fixture
git -C "$repo" config user.email fixture@example.test
git -C "$repo" add .
git -C "$repo" commit -qm fixture
for tag in v1.1.0 v1.2.0-rc.1 v1.3.0 v1.4.0 v1.6.0 v1.7.0 v1.8.0; do
	git -C "$repo" tag -a "$tag" -m "$tag"
done
awk '{ print } /operationId: getLater/ { print "      deprecated: true" }' "$contract" >"$fixture/marked.yaml"
cp "$fixture/marked.yaml" "$contract"

list="$("$repo/scripts/api-notice.sh" list)"
[[ "$list" == *'- `GET /v1/old` (`getOld`) still works.'* ]] || bad "list left out a pending operation: $list"

release v1.1.0 false false '### Deprecated API operations\r\n\r\n- `GET /v1/old` (`getOld`) still works.\n- `GET /v1/later` (`getLater`) still works.'
release v1.2.0-rc.1 false true '### Deprecated API operations\r\n\r\n- `GET /v1/old` (`getOld`) still works.'
release v1.3.0 true false '### Deprecated API operations\r\n\r\n- `GET /v1/old` (`getOld`) still works.'
release v1.4.0 false false 'Nothing about the API.'
release v1.6.0 false false '## Fixes\n\n- `GET /v1/old` (`getOld`) no longer fails on an empty list.'
release v1.7.0 false false '- `GET /v1/old` (`getOld`) is not deprecated any more.\n\n### Deprecated API operations\r\n\r\nNone.'
release v1.8.0 false false '### Deprecated API operations\r\n\r\n- `GET /v1/old` (`getOld`) still works.\r\n```sh\r\n```'
release v1.5.0 false false '### Deprecated API operations\r\n\r\n- `GET /v1/old` (`getOld`) still works.'

refuses 'no command' 'usage:'
refuses 'no release' 'make api-notice RELEASE=v1.1.0' record ''
refuses 'a contract that is not there' '--contract needs' --contract "$fixture/none.yaml" list
refuses 'no published release' 'Publish the draft first' record v9.0.0
refuses 'a pre-release' 'next stable release' record v1.2.0-rc.1
refuses 'a draft' 'publish it first' record v1.3.0
refuses 'notes that announce nothing' 'GET /v1/old (getOld)' record v1.4.0
refuses 'a bug fix that names an operation' 'have no heading "Deprecated API operations"' record v1.6.0
refuses 'a withdrawn deprecation' 'under "Deprecated API operations"' record v1.7.0
refuses 'a code block in the section' 'line 4 of the notes of v1.8.0' record v1.8.0
refuses 'a tag that is not fetched' 'git fetch origin tag v1.5.0' record v1.5.0

cp "$contract" "$fixture/copy.yaml"
want="$(awk -v quote="'" '
	{ print }
	/operationId: getOld/ { old = 1 }
	old && /deprecated: true/ {
		print "      x-deprecation:"
		print "        release: v1.1.0"
		print "        announced_at: " quote "2026-01-31T12:00:00Z" quote
		old = 0
	}' "$contract")"

before="$(cat "$contract")"
(cd "$fixture" && "$repo/scripts/api-notice.sh" --contract copy.yaml record v1.1.0 >/dev/null)
[[ "$(cat "$fixture/copy.yaml")" == "$want" ]] || bad "--contract did not write the named file"
[[ "$(cat "$contract")" == "$before" ]] || bad "--contract wrote the repository's contract"

report="$("$repo/scripts/api-notice.sh" record v1.1.0)"
[[ "$(cat "$contract")" == "$want" ]] || bad "record wrote: $(cat "$contract")"
[[ "$report" == *'GET /v1/old (getOld): recorded v1.1.0'* ]] || bad "record did not name what it dated: $report"
[[ "$report" == *'GET /v1/later (getLater): no notice: not yet deprecated in v1.1.0'* ]] ||
	bad "record did not name what was marked after the tag: $report"

"$repo/scripts/api-notice.sh" record v1.1.0 >/dev/null || bad "a second run failed"
[[ "$(cat "$contract")" == "$want" ]] || bad "a second run changed the contract"

if ((FAILURES)); then
	printf '%d case(s) failed\n' "$FAILURES"
	exit 1
fi
echo "api-notice: every case holds"
