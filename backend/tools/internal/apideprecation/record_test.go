// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package apideprecation

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/getkin/kin-openapi/openapi3"

	"github.com/margince/margince/backend/internal/shared/gatekit"
)

const (
	announcedAt = "2026-06-30T12:00:00Z"
	noticeBlock = "      x-deprecation:\n        release: v1.1.0\n        announced_at: '" + announcedAt + "'\n"
	recordable  = `openapi: 3.1.0
info: {title: Test, version: 1.0.0}   # odd   spacing stays
paths:
  /old:
    get:
      operationId: getOld
      # why it is old
      deprecated: true   # a trailing comment
      summary: "Quoted"
      responses: {'200': {description: OK}}
    post:
      operationId: postOld
      responses: {'200': {description: OK}}
      deprecated: true
  /old/{id}:
    get:
      deprecated: true
      operationId: getOldOne
      parameters: [{name: id, in: path, required: true, schema: {type: string}}]
      responses: {'200': {description: OK}}
`
)

var dayAfter = time.Date(2026, 7, 1, 12, 0, 0, 0, time.UTC)

func release(notes string) Release {
	return Release{Tag: "v1.1.0", PublishedAt: announcedAt, Notes: notes}
}

func announcing(lines string) Release {
	return release("### " + AnnouncementHeading + "\n\n" + lines)
}

func names(ops []Operation) string {
	var ids []string
	for _, op := range ops {
		ids = append(ids, op.ID)
	}
	return strings.Join(ids, " ")
}

func TestRecordDatesWhatTheAnnouncementListedAndLeavesEveryOtherByte(t *testing.T) {
	want := strings.Replace(recordable, "# a trailing comment\n", "# a trailing comment\n"+noticeBlock, 1)
	want = strings.Replace(want, "      deprecated: true\n  /old/{id}:", "      deprecated: true\n"+noticeBlock+"  /old/{id}:", 1)
	want = strings.Replace(want, "      deprecated: true\n      operationId: getOldOne", "      deprecated: true\n"+noticeBlock+"      operationId: getOldOne", 1)
	notes := Announcement(pendingIn(t, recordable))

	for name, eol := range map[string]string{"unix newlines": "\n", "windows newlines": "\r\n"} {
		t.Run(name, func(t *testing.T) {
			contract := strings.ReplaceAll(recordable, "\n", eol)
			got, err := Record([]byte(contract), []byte(contract), release(strings.ReplaceAll(notes, "\n", eol)), dayAfter)
			if err != nil {
				t.Fatal(err)
			}
			if string(got.Contract) != strings.ReplaceAll(want, "\n", eol) {
				t.Fatalf("got\n%s", got.Contract)
			}
			again, err := Record(got.Contract, []byte(contract), release(notes), dayAfter)
			if err != nil || len(again.Dated) != 0 || string(again.Contract) != string(got.Contract) {
				t.Fatalf("a second run changed the contract: dated=%v err=%v", again.Dated, err)
			}
		})
	}
}

func TestARecordedContractPassesTheNoticeChecksAndStartsTheWindow(t *testing.T) {
	got, err := Record([]byte(recordable), []byte(recordable), release(Announcement(pendingIn(t, recordable))), dayAfter)
	if err != nil {
		t.Fatal(err)
	}
	load := func(text string) *openapi3.T {
		doc, err := openapi3.NewLoader().LoadFromData([]byte(text))
		if err != nil {
			t.Fatal(err)
		}
		return doc
	}
	before, after := load(recordable), load(string(got.Contract))
	if err := CheckChanges(before, after, "", dayAfter); err != nil {
		t.Fatal(err)
	}
	notices, err := Notices(after)
	if err != nil {
		t.Fatal(err)
	}
	if len(notices) != 3 {
		t.Fatalf("got %d notices, want 3", len(notices))
	}
	for key, notice := range notices {
		if notice.Release != "v1.1.0" || notice.AnnouncedAt != announcedAt || notice.SunsetAt != "" {
			t.Errorf("%s: %+v", key, notice)
		}
		if err := notice.CheckRemoval("v1.2.0", time.Date(2026, 9, 30, 12, 0, 0, 0, time.UTC)); err != nil {
			t.Errorf("%s: %v", key, err)
		}
	}
}

func TestADeprecatedLineAtTheEndOfTheFileKeepsItsMissingNewline(t *testing.T) {
	head, _, _ := strings.Cut(recordable, "\n  /old/{id}:")
	got, err := Record([]byte(head), []byte(head), announcing("`POST /v1/old` (`postOld`)"), dayAfter)
	if err != nil {
		t.Fatal(err)
	}
	if want := head + "\n" + strings.TrimSuffix(noticeBlock, "\n"); string(got.Contract) != want {
		t.Fatalf("got\n%s", got.Contract)
	}
}

func TestAnOperationTheReleaseDidNotAnnounceStaysPending(t *testing.T) {
	atTag := strings.Replace(recordable, "      deprecated: true\n      operationId: getOldOne", "      operationId: getOldOne", 1)
	notes := "- `GET /v1/old` (`getOld`) still works.\n- `GET /v1/old/{id}` (`getOldOne`) still works.\n"
	got, err := Record([]byte(recordable), []byte(atTag), announcing(notes), dayAfter)
	if err != nil {
		t.Fatal(err)
	}
	if names(got.Dated) != "getOld" || names(got.Unannounced) != "postOld" || names(got.MarkedLater) != "getOldOne" {
		t.Fatalf("dated=%q unannounced=%q marked later=%q", names(got.Dated), names(got.Unannounced), names(got.MarkedLater))
	}
	if strings.Count(string(got.Contract), "x-deprecation:") != 1 {
		t.Fatalf("got\n%s", got.Contract)
	}
	again, err := Record(got.Contract, []byte(atTag), announcing(notes), dayAfter)
	if err != nil || string(again.Contract) != string(got.Contract) {
		t.Fatalf("a second run did not hold: %v", err)
	}
}

func TestNotesThatOnlyMentionAnOperationAnnounceNothing(t *testing.T) {
	for _, notes := range []string{
		"",
		"`GET /v1/old` answers faster.",
		"`getOld` answers faster.",
		"`GET /v1/old/{id}` replaces `getOld`.",
		"`GET /v1/old` is faster.\n`getOld` too.",
	} {
		got, err := Record([]byte(recordable), []byte(recordable), announcing(notes), dayAfter)
		if err == nil || !strings.Contains(err.Error(), "GET /v1/old (getOld)") {
			t.Errorf("%q: error %v does not name the operation", notes, err)
		}
		if string(got.Contract) != recordable {
			t.Errorf("%q: the contract changed", notes)
		}
	}
}

func TestOnlyTheAnnouncementHeadingDatesAnOperation(t *testing.T) {
	const listed = "- `GET /v1/old` (`getOld`) still works.\n"
	for name, tc := range map[string]struct{ notes, dated, refusal string }{
		"a bug fix": {
			notes:   "## Fixes\n\n- `GET /v1/old` (`getOld`) no longer fails on an empty list.\n",
			refusal: `have no heading "Deprecated API operations"`,
		},
		"a withdrawn deprecation": {
			notes:   "- `GET /v1/old` (`getOld`) is not deprecated any more.\n",
			refusal: `have no heading "Deprecated API operations"`,
		},
		"a line after the next heading": {
			notes:   "### Deprecated API operations\n\nNone.\n\n### Fixes\n\n" + listed,
			refusal: `under "Deprecated API operations"`,
		},
		"a line after a higher heading": {
			notes:   "### Deprecated API operations\n\nNone.\n\n# Fixes\n\n" + listed,
			refusal: `under "Deprecated API operations"`,
		},
		"the generated half under a top-level heading": {
			notes:   "# Deprecated API operations\n\nNone.\n\n" + generatedMarker + "\r\n\n## Changes\n\n" + listed,
			refusal: `under "Deprecated API operations"`,
		},
		"the section inside a comment": {
			notes:   "Notes.\n<!-- draft\n### Deprecated API operations\n\n" + listed + "-->\n",
			refusal: `have no heading "Deprecated API operations"`,
		},
		"a listed line inside a comment": {
			notes:   "### Deprecated API operations\n\nNone. <!-- " + listed + "-->\n<!-- " + strings.TrimSpace(listed) + " -->\n",
			refusal: `under "Deprecated API operations"`,
		},
		"a line after an underlined heading": {
			notes:   "### Deprecated API operations\n\nNone.\n\nFixes\n-----\n\n" + listed,
			refusal: `under "Deprecated API operations"`,
		},
		"an underlined heading that names the operation": {
			notes:   "### Deprecated API operations\n\nNone.\n\n`GET /v1/old` (`getOld`) is faster\n===\n",
			refusal: `under "Deprecated API operations"`,
		},
		"a comment that closes above the line": {
			notes: "### Deprecated API operations\n<!-- check\nthese -->\n" + listed, dated: "getOld",
		},
		"a rule under a list": {
			notes: "### Deprecated API operations\n\n- Read the policy.\n---\n" + listed, dated: "getOld",
		},
		"a comment sign in inline code": {
			notes: "We now strip `<!--` from pasted mail.\n\n### Deprecated API operations\n\n" + listed, dated: "getOld",
		},
		"a shell comment in a code block": {
			notes: "### Deprecated API operations\n\n```sh\n# list them\nmake api-deprecations\n```\n\n" + listed, dated: "getOld",
		},
		"a comment sign in a code block": {
			notes: "### Deprecated API operations\n\n~~~html\n<!-- draft\n~~~\n" + listed, dated: "getOld",
		},
		"a shorter and another mark inside a code block": {
			notes: "### Deprecated API operations\n\n````md\n```\n~~~~\n# not a heading\n````\n" + listed, dated: "getOld",
		},
		"a listed line in a code block": {
			notes:   "### Deprecated API operations\n\n```\n" + listed + "```\n",
			refusal: `under "Deprecated API operations"`,
		},
		"the heading in a code block that never closes": {
			notes:   "```\n### Deprecated API operations\n\n" + listed,
			refusal: `have no heading "Deprecated API operations"`,
		},
		"a tilde block whose opening line holds a backtick": {
			notes:   "### Deprecated API operations\n\n~~~sh `x`\n" + listed + "~~~\n",
			refusal: `under "Deprecated API operations"`,
		},
		"a line after such a tilde block": {
			notes: "### Deprecated API operations\n\n~~~sh `x`\n# a comment\n~~~\n" + listed, dated: "getOld",
		},
		"a longer route and a longer operationId": {
			notes:   "### Deprecated API operations\n\n- `GET /v1/old.csv` (`getOld.csv`) still works.\n",
			refusal: `under "Deprecated API operations"`,
		},
		"a longer operationId": {
			notes:   "### Deprecated API operations\n\n- `GET /v1/old` (`getOld.csv`) still works.\n",
			refusal: `under "Deprecated API operations"`,
		},
		"a route at the end of a sentence": {
			notes: "### Deprecated API operations\n\nUse getOld no more, nor GET /v1/old.\n", dated: "getOld",
		},
		"the heading's words in a sentence": {
			notes:   "Deprecated API operations\n\n" + listed,
			refusal: `have no heading "Deprecated API operations"`,
		},
		"a top-level heading":   {notes: "# Deprecated API operations\n" + listed, dated: "getOld"},
		"a sixth-level heading": {notes: "###### Deprecated API operations ######\n" + listed, dated: "getOld"},
		"a heading below it":    {notes: "## Deprecated API operations\n\n### Deals\n\n" + listed, dated: "getOld"},
		"windows newlines":      {notes: "## Fixes\r\n\r\n## Deprecated API operations\r\n\r\n" + strings.ReplaceAll(listed, "\n", "\r\n"), dated: "getOld"},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := Record([]byte(recordable), []byte(recordable), release(tc.notes), dayAfter)
			if tc.refusal == "" && err != nil || tc.refusal != "" && (err == nil || !strings.Contains(err.Error(), tc.refusal)) {
				t.Fatalf("error %v, want %q", err, tc.refusal)
			}
			if names(got.Dated) != tc.dated {
				t.Fatalf("dated %q, want %q", names(got.Dated), tc.dated)
			}
		})
	}
}

func TestAFuturePublicationIsRefused(t *testing.T) {
	notes := Announcement(pendingIn(t, recordable))
	if _, err := Record([]byte(recordable), []byte(recordable), release(notes), dayAfter.AddDate(0, 0, -2)); err == nil {
		t.Fatal("a release published after now was recorded")
	}
}

func TestAnInlineOperationIsRefusedByName(t *testing.T) {
	inline := "openapi: 3.1.0\ninfo: {title: Test, version: 1.0.0}\npaths:\n  /old:\n    get: {operationId: getOld, deprecated: true, responses: {'200': {description: OK}}}\n"
	_, err := Record([]byte(inline), []byte(inline), announcing("`GET /v1/old` (`getOld`)"), dayAfter)
	if err == nil || !strings.Contains(err.Error(), "GET /v1/old: write the operation as an indented block") {
		t.Fatalf("error %v", err)
	}
}

func TestOnlyAPublishedStableReleaseIsRead(t *testing.T) {
	const stable = `{"tag_name":"v1.1.0","published_at":"2026-06-30T12:00:00Z","body":"notes"}`
	got, err := ReadRelease(strings.NewReader(stable), "v1.1.0")
	if err != nil || got != release("notes") {
		t.Fatalf("release=%+v err=%v", got, err)
	}
	for _, tc := range []struct{ name, tag, answer, want string }{
		{"draft", "v1.1.0", `{"tag_name":"v1.1.0","draft":true,"published_at":null}`, "publish it first"},
		{"pre-release", "v1.1.0", `{"tag_name":"v1.1.0","prerelease":true,"published_at":"2026-06-30T12:00:00Z"}`, "next stable release"},
		{"candidate tag", "v1.1.0-rc.1", `{"tag_name":"v1.1.0-rc.1","published_at":"2026-06-30T12:00:00Z"}`, "next stable release"},
		{"another release", "v1.2.0", stable, "pass the tag"},
		{"no JSON", "v1.1.0", "", "read the GitHub release"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := ReadRelease(strings.NewReader(tc.answer), tc.tag)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error %v, want %q", err, tc.want)
			}
		})
	}
}

func TestTheReleaseWorkflowWritesTheMarkerTheNotesEndAt(t *testing.T) {
	const path = "../../../../.github/workflows/release-tag.yml"
	if err := gatekit.DeclareInputs(os.Getenv, path); err != nil {
		t.Fatal(err)
	}
	workflow, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(workflow), "marker='"+generatedMarker+"'") {
		t.Errorf("release-tag.yml does not write %q, so the generated half would be read as the announcement", generatedMarker)
	}
}
