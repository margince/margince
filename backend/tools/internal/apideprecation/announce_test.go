// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package apideprecation

import (
	"slices"
	"strings"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"
)

const pendingContract = `openapi: 3.1.0
info: {title: Test, version: 1.0.0}
paths:
  /working:
    get:
      operationId: getWorking
      deprecated: true
      description: |
        The old read. Use the new one with care.
        Use ` + "`GET /new`" + ` for the day and
        ` + "`/gone`" + ` for the night.
      responses: {'200': {description: OK}, '501': {description: No provider is set}}
    post:
      operationId: postWorking
      deprecated: true
      description: Use ` + "`If-Match`" + ` with it.
      responses: {'200': {description: OK}}
  /gone:
    get:
      operationId: getGone
      deprecated: true
      x-deprecated-reason: Use ` + "`GET /new`" + ` instead.
      responses: {'410': {$ref: '#/components/responses/Retired'}}
  /unbuilt:
    post:
      operationId: postUnbuilt
      deprecated: true
      summary: Retired. Answers 501.
      responses: {'501': {description: Retired}}
  /announced:
    get:
      operationId: getAnnounced
      deprecated: true
      x-deprecation: {release: v1.0.0, announced_at: '2026-01-31T12:00:00Z'}
      responses: {'200': {description: OK}}
  /new:
    get:
      operationId: getNew
      parameters: [{name: old, in: query, deprecated: true, schema: {type: string}}]
      responses: {'200': {description: OK}}
components:
  responses:
    Retired: {description: Gone}
`

func pendingIn(t *testing.T, text string) []Operation {
	t.Helper()
	doc, err := openapi3.NewLoader().LoadFromData([]byte(text))
	if err != nil {
		t.Fatal(err)
	}
	pending, err := Pending(doc)
	if err != nil {
		t.Fatal(err)
	}
	return pending
}

func TestTheAnnouncementListsEachOperationWithoutANotice(t *testing.T) {
	const want = "- `GET /v1/gone` (`getGone`) already answers `410`. Use `GET /v1/new` instead.\n" +
		"- `POST /v1/unbuilt` (`postUnbuilt`) already answers `501`.\n" +
		"- `GET /v1/working` (`getWorking`) still works. Use `GET /v1/new` for the day and `/v1/gone` for the night.\n" +
		"- `POST /v1/working` (`postWorking`) still works.\n"
	got := Announcement(pendingIn(t, pendingContract))
	_, items, found := strings.Cut(got, ")).\n\n")
	if !found || !strings.HasPrefix(got, "### Deprecated API operations\n") || !strings.Contains(got, "3 calendar months") {
		t.Fatalf("the announcement does not state the window:\n%s", got)
	}
	if items != want {
		t.Fatalf("got\n%s\nwant\n%s", items, want)
	}
}

func TestAReplacementThatIsDeprecatedTooIsNamed(t *testing.T) {
	for _, op := range pendingIn(t, pendingContract) {
		var want []string
		if op.ID == "getWorking" {
			want = []string{"/v1/gone"}
		}
		if !slices.Equal(op.DeadReplacements, want) {
			t.Errorf("%s: deprecated replacements %v, want %v", op, op.DeadReplacements, want)
		}
	}
}

func TestAContractWithNothingToAnnounceSaysSo(t *testing.T) {
	text := "openapi: 3.1.0\ninfo: {title: Test, version: 1.0.0}\npaths: {}\n"
	if got := Announcement(pendingIn(t, text)); got != "No deprecated API operation is waiting for an announcement.\n" {
		t.Fatalf("got %q", got)
	}
}
