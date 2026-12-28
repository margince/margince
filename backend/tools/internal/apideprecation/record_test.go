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
	pending := pendingIn(t, recordable)
	notes := Announcement(pending)

	for name, eol := range map[string]string{"unix newlines": "\n", "windows newlines": "\r\n"} {
		t.Run(name, func(t *testing.T) {
			contract := strings.ReplaceAll(recordable, "\n", eol)
			got, err := Record([]byte(contract), []byte(contract), release(strings.ReplaceAll(notes, "\n", eol)), dayAfter)
			if err != nil {
				t.Fatal(err)
			}
			if names(got.Dated) != names(pending) || string(got.Contract) != strings.ReplaceAll(want, "\n", eol) {
				t.Fatalf("got\n%s", got.Contract)
			}
			again, err := Record(got.Contract, []byte(contract), release(notes), dayAfter)
			if err != nil || len(again.Dated) != 0 || string(again.Contract) != string(got.Contract) {
				t.Fatalf("a second run changed the contract: dated=%v err=%v", again.Dated, err)
			}
		})
	}
}

func TestTheAnnouncementReadBackDatesEveryOperationItLists(t *testing.T) {
	pending := pendingIn(t, pendingContract)
	got, err := Record([]byte(pendingContract), []byte(pendingContract), release(Announcement(pending)), dayAfter)
	if err != nil || names(got.Dated) != names(pending) {
		t.Fatalf("dated %q (%v), want %q", names(got.Dated), err, names(pending))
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
	got, err := Record([]byte(head), []byte(head), announcing("- `POST /v1/old` (`postOld`)"), dayAfter)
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

func TestOnlyALineThatStartsAsPrintedAnnouncesAnOperation(t *testing.T) {
	const printed = "- `GET /v1/old` (`getOld`)"
	for name, tc := range map[string]struct {
		line  string
		dated string
	}{
		"as printed":                     {printed + " still works.", "getOld"},
		"other text after it":            {printed + ", see below", "getOld"},
		"nothing after it":               {printed, "getOld"},
		"nothing at all":                 {"", ""},
		"an indented copy":               {"  " + printed, ""},
		"a quoted copy":                  {"> " + printed, ""},
		"a copy later in a line":         {"- See " + printed, ""},
		"another bullet":                 {"* `GET /v1/old` (`getOld`)", ""},
		"a route that goes on with .csv": {"- `GET /v1/old.csv` (`getOld`)", ""},
		"a route that goes on with a :":  {"- `GET /v1/old:preview` (`getOld`)", ""},
		"a longer operationId":           {"- `GET /v1/old` (`getOld.csv`)", ""},
		"the route alone":                {"- `GET /v1/old` answers faster.", ""},
	} {
		t.Run(name, func(t *testing.T) {
			refusal := ""
			if tc.dated == "" {
				refusal = `under "Deprecated API operations"`
			}
			checkRecord(t, "### Deprecated API operations\n\n"+tc.line+"\n", tc.dated, refusal)
		})
	}
}

func TestOnlyTheSectionOfTheAnnouncementIsRead(t *testing.T) {
	const (
		listed  = "- `GET /v1/old` (`getOld`) still works.\n"
		section = "### Deprecated API operations\n\n"

		noHeading = `have no heading "Deprecated API operations"`
		notListed = `under "Deprecated API operations"`
	)
	for name, tc := range map[string]struct{ notes, dated, refusal string }{
		"a bug fix":                         {notes: "## Fixes\n\n" + listed, refusal: noHeading},
		"the heading's words in a sentence": {notes: "Deprecated API operations\n\n" + listed, refusal: noHeading},
		"a line above the heading":          {notes: listed + "\n" + section + "None.\n", refusal: notListed},
		"a heading of the same level":       {notes: section + "### Fixes\n\n" + listed, refusal: notListed},
		"a higher heading":                  {notes: section + "# Fixes\n\n" + listed, refusal: notListed},
		"an indented heading":               {notes: section + "  ## Fixes\n\n" + listed, refusal: notListed},
		"an empty heading":                  {notes: section + "###\n\n" + listed, refusal: notListed},
		"a line of dashes":                  {notes: section + "Fixes\n-----\n" + listed, refusal: notListed},
		"a line of equals signs":            {notes: section + "Fixes\n===\n" + listed, refusal: notListed},
		"no heading, and a code block":      {notes: "## Upgrade\n\n```sh\nmake\n```\n\n" + listed, refusal: noHeading},
		"the generated half":                {notes: "# Deprecated API operations\n\n" + generatedMarker + "\n\n## Changes\n\n" + listed, refusal: notListed},

		"a top-level heading":     {notes: "# Deprecated API operations\n" + listed, dated: "getOld"},
		"a sixth-level heading":   {notes: "###### Deprecated API operations\n" + listed, dated: "getOld"},
		"a heading below it":      {notes: "## Deprecated API operations\n\n### Deals\n\n" + listed, dated: "getOld"},
		"the generated half next": {notes: section + listed + generatedMarker + "\n\n```sh\n", dated: "getOld"},
		"a code block after it":   {notes: section + listed + "\n### Upgrade\n\n```sh\n", dated: "getOld"},
	} {
		t.Run(name, func(t *testing.T) {
			checkRecord(t, tc.notes, tc.dated, tc.refusal)
			checkRecord(t, strings.ReplaceAll(tc.notes, "\n", "\r\n"), tc.dated, tc.refusal)
		})
	}
}

func TestNotesThatHideOrRepeatTheSectionAreRefused(t *testing.T) {
	const (
		listed  = "- `GET /v1/old` (`getOld`) still works.\n"
		section = "### Deprecated API operations\n"
	)
	for name, tc := range map[string]struct {
		notes, refusal string
	}{
		"a code block in the section":                                {section + "```sh\nmake\n```\n" + listed, "line 2 of the notes"},
		"a tilde block below the lines":                              {section + listed + "~~~\n~~~\n", "line 3 of the notes"},
		"a code block in a list item":                                {section + "- ```md\n  " + listed + "  ```\n", "line 2 of the notes"},
		"a comment in the section":                                   {section + listed + "Text <!-- " + listed + "-->\n", "line 3 of the notes"},
		"a comment behind uneven backticks":                          {section + "Use `` <!-- `\n" + listed + "-->\n", "line 2 of the notes"},
		"a closed code block above it":                               {"Upgrade:\n```sh\nmake\n```\n\n" + section + listed, "above line 2,"},
		"a comment above it":                                         {"<!-- draft -->\n" + section + listed, "above line 1,"},
		"a comment sign in code above it":                            {"We now strip `<!--` from mail.\n" + section + listed, "above line 1,"},
		"a heading in a comment":                                     {"Notes.\n<!-- draft\n" + section + listed + "-->\n", "above line 2,"},
		"a heading in a block of six backticks, and another heading": {"``````md\n" + section + listed + "## Fixes\n``````\n", "above line 1,"},
		"a heading in a code block that never closes":                {"```\n" + section + listed, "above line 1,"},
		"the heading twice":                                          {section + listed + "## Fixes\n\n" + section, "line 5 of the notes"},
		"the heading twice, one below":                               {"# Deprecated API operations\n" + section + listed, "line 2 of the notes"},
	} {
		t.Run(name, func(t *testing.T) {
			checkRecord(t, tc.notes, "", tc.refusal)
		})
	}
}

// checkRecord wants a refusal to leave every byte of the contract.
func checkRecord(t *testing.T, notes, dated, refusal string) {
	t.Helper()
	got, err := Record([]byte(recordable), []byte(recordable), release(notes), dayAfter)
	if refusal == "" && err != nil || refusal != "" && (err == nil || !strings.Contains(err.Error(), refusal)) {
		t.Fatalf("error %v, want %q", err, refusal)
	}
	if names(got.Dated) != dated {
		t.Fatalf("dated %q, want %q", names(got.Dated), dated)
	}
	if refusal != "" && string(got.Contract) != recordable {
		t.Fatalf("the refusal changed the contract to\n%s", got.Contract)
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
	_, err := Record([]byte(inline), []byte(inline), announcing("- `GET /v1/old` (`getOld`)"), dayAfter)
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
