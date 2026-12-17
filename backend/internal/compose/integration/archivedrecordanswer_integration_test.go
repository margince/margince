// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration

// Every archived kind answers the same way. A second archive is a no-op: the
// first status, no audit or event row, even with the first If-Match. An edit is
// 409 record_archived, whose details say whether the kind has a restore, and so
// is an archive under an archived parent. A caller who may not change the
// record gets 403, or 404 if it is hidden.
//
// Every delete in crm.yaml states x-archives, so a new archive fails here until
// it has a fixture.

import (
	"bytes"
	"context"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"

	"github.com/margince/margince/backend/internal/compose"
	"github.com/margince/margince/backend/internal/compose/integration/apptest"
	"github.com/margince/margince/backend/internal/modules/webhooks"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/blobstore"
	"github.com/margince/margince/backend/internal/shared/gatekit"
	"github.com/margince/margince/backend/internal/shared/ports/recordkinds"
)

// editableWhileArchived names the archive operations whose record still takes
// an edit after it is archived, and why.
var editableWhileArchived = gatekit.Waive(map[string]string{
	"archiveTag": "a live tag may hold an archived tag's name, so an admin renames the archived one before a restore",
})

// editStartsAgain names the archive operations whose path names the record's
// current part. The method beside it makes a new part or finds none, so it does
// not edit the archived row.
var editStartsAgain = gatekit.Waive(map[string]string{
	"endPartnerProgram":           "a put on an ended program starts the program again, as it promotes any company",
	"unlinkFinanceSourceCustomer": "a put links the customer again with a new link row",
	"unlinkChannel":               "the path names the record's live link: after the unlink the record has none, so a verbosity change is 404 and a link post makes a new one",
})

// archivesProvedInTheirPackage names the archive operations whose record needs
// a fake provider this app does not run, and the test that proves the rule.
var archivesProvedInTheirPackage = gatekit.Waive(map[string]string{
	"disconnectChannel":                    "a connection needs the fake bot API of package channels; TestASecondDisconnectWritesNothing there proves the repeat",
	"disconnectTelegramBusinessConnection": "a business connection needs the fake Telegram API of package channels; TestASecondDisconnectWritesNothing there proves the repeat",
	"disconnectWhatsAppConnection":         "a WhatsApp number needs the fake Graph API of package channels; TestASecondDisconnectWritesNothing there proves the repeat",
	"disconnectZaloOAConnection":           "a Zalo account needs the fake Zalo API of package channels; TestASecondDisconnectWritesNothing there proves the repeat",
	"unlinkChannel":                        "a link needs the fake Dispact API of package channels; TestASecondUnlinkWritesNothing there proves the repeat",
	"unlinkFinanceSourceCustomer":          "a link needs an accounting source this app does not compose; TestLinkingMovesACustomerAndUnlinkingTakesItOff in modules/finance proves the repeat",
})

// archiveDoor is one archive operation, and the edit of the same record.
type archiveDoor struct {
	method, path       string
	okStatus           int
	ifMatch            bool
	editMethod, record string
	// editConflict is whether the edit declares the 409 an archived record answers.
	editConflict bool
	// restoreDoor is whether the record has a restore operation of its own.
	restoreDoor bool
	// parent is the archive operation of the record above this one in the
	// path, or "" when the path names no archivable parent.
	parent string
}

// archivesMark is the delete operation's statement whether it archives.
const archivesMark = "x-archives"

// archivedSubject is one record a fixture made, ready to archive.
type archivedSubject struct {
	params      map[string]string
	record      string
	version     int64
	edit        AnyMap
	editHeaders map[string]string
}

// archiveDoorsOf reads every operation that archives a record: a delete
// marked x-archives, and any other operation named archive*. The record's own
// path is the archive's, or the one above a POST …/archive.
func archiveDoorsOf(t *testing.T) map[string]archiveDoor {
	t.Helper()
	doc := loadContract(t)
	doors := map[string]archiveDoor{}
	for path, item := range doc.Paths.Map() {
		for method, op := range item.Operations() {
			archives, _ := op.Extensions[archivesMark].(bool)
			if method != http.MethodDelete {
				archives = strings.HasPrefix(op.OperationID, "archive")
			}
			if !archives {
				continue
			}
			record := strings.TrimSuffix(path, "/archive")
			editMethod := editMethodOf(doc.Paths.Find(record))
			doors[op.OperationID] = archiveDoor{
				method: method, path: path, okStatus: okStatusOf(t, op), ifMatch: declaresIfMatch(op),
				editMethod: editMethod, record: record,
				editConflict: editMethod != "" && doc.Paths.Find(record).GetOperation(editMethod).Responses.Value("409") != nil,
				restoreDoor:  hasRestoreDoor(doc.Paths.Find(record + "/restore")),
			}
		}
	}
	for op, door := range doors {
		door.parent = parentDoorOf(door.record, doors)
		doors[op] = door
	}
	return doors
}

// parentDoorOf is the archive whose record path is the longest one above record.
func parentDoorOf(record string, doors map[string]archiveDoor) string {
	parent, longest := "", 0
	for op, door := range doors {
		if strings.HasPrefix(record, door.record+"/") && len(door.record) > longest {
			parent, longest = op, len(door.record)
		}
	}
	return parent
}

// unmarkedDeletesOf names the deletes that do not state x-archives as a
// boolean, and the ones named archive* that state false.
func unmarkedDeletesOf(t *testing.T) []string {
	t.Helper()
	var unmarked []string
	for path, item := range loadContract(t).Paths.Map() {
		if item.Delete == nil {
			continue
		}
		archives, stated := item.Delete.Extensions[archivesMark].(bool)
		if !stated || (!archives && strings.HasPrefix(item.Delete.OperationID, "archive")) {
			unmarked = append(unmarked, "DELETE "+path)
		}
	}
	slices.Sort(unmarked)
	return unmarked
}

func okStatusOf(t *testing.T, op *openapi3.Operation) int {
	t.Helper()
	for code := range op.Responses.Map() {
		if status, err := strconv.Atoi(code); err == nil && status >= 200 && status < 300 {
			return status
		}
	}
	t.Fatalf("%s declares no 2xx", op.OperationID)
	return 0
}

func declaresIfMatch(op *openapi3.Operation) bool {
	for _, p := range op.Parameters {
		if p.Value != nil && p.Value.In == "header" && p.Value.Name == "If-Match" {
			return true
		}
	}
	return false
}

func hasRestoreDoor(item *openapi3.PathItem) bool {
	return item != nil && item.Post != nil
}

// editMethodOf is the method that edits the record at its own path, or ""
// when the record has no edit there.
func editMethodOf(item *openapi3.PathItem) string {
	switch {
	case item == nil:
		return ""
	case item.Patch != nil:
		return http.MethodPatch
	case item.Put != nil:
		return http.MethodPut
	}
	return ""
}

func TestEveryArchiveOperationHasAFixture(t *testing.T) {
	t.Parallel()
	for _, op := range unmarkedDeletesOf(t) {
		t.Errorf("%s states no %s: true or false, or names itself archive* and states false", op, archivesMark)
	}
	doors := archiveDoorsOf(t)
	for op := range doors {
		if _, ok := archiveFixtures[op]; !ok && !archivesProvedInTheirPackage.Waived(t, op) {
			t.Errorf("%s archives a record and has no fixture in archiveFixtures", op)
		}
	}
	for op := range archiveFixtures {
		if _, ok := doors[op]; !ok {
			t.Errorf("archiveFixtures names %s, which crm.yaml does not declare as an archive", op)
		}
	}
	for op, door := range doors {
		if door.editMethod == "" {
			continue
		}
		if editStartsAgain.Waived(t, op) || editableWhileArchived.Waived(t, op) {
			continue
		}
		if !door.editConflict {
			t.Errorf("the edit beside %s declares no 409, which it answers once the record is archived", op)
		}
	}
	editableWhileArchived.AssertAllMatched(t)
	editStartsAgain.AssertAllMatched(t)
	archivesProvedInTheirPackage.AssertAllMatched(t)
}

func TestEveryArchivedRecordAnswersTheSameWay(t *testing.T) {
	t.Parallel()
	doors := archiveDoorsOf(t)
	e := archivingApp(t)
	reader := readOnlySeat(t, e)
	ops := make([]string, 0, len(doors))
	for op := range doors {
		ops = append(ops, op)
	}
	slices.Sort(ops)
	for _, op := range ops {
		fixture, ok := archiveFixtures[op]
		if !ok {
			continue
		}
		t.Run(op, func(t *testing.T) {
			door := doors[op]
			subject := fixture(t, e)
			path := "/v1" + fillPath(door.path, subject.params)
			headers := map[string]string{}
			if door.ifMatch {
				headers["If-Match"] = strconv.FormatInt(subject.version, 10)
			}
			if status := e.Call(t, door.method, path, nil, headers, nil); status != door.okStatus {
				t.Fatalf("first archive → %d, want %d", status, door.okStatus)
			}
			assertReaderRefused(t, reader, door, path, headers, subject)
			before := tracesOf(t, e, subject.record)
			if status := e.Call(t, door.method, path, nil, headers, nil); status != door.okStatus {
				t.Fatalf("second archive → %d, want %d as the first", status, door.okStatus)
			}
			if after := tracesOf(t, e, subject.record); after != before {
				t.Errorf("second archive wrote audit or event rows: %d → %d", before, after)
			}
			if door.editMethod != "" && !slices.Contains(editStartsAgain.Subjects(), op) {
				restorable := door.restoreDoor || auth.RestoredByUndo(archivedKindOf(t, e, subject.record))
				assertEditAnswer(t, e, op, door, "/v1"+fillPath(door.record, subject.params), subject, restorable)
			}
			if door.parent != "" {
				assertArchivedParentAnswer(t, e, doors, door, fixture(t, e))
			}
		})
	}
}

func TestArchivedLinkAnchorsStayHiddenOnReads(t *testing.T) {
	t.Parallel()
	run := newCensusContract(t).newRun(t)
	for _, tc := range []struct{ archive, child string }{
		{"archiveCompany", "contracts"},
		{"archiveDeal", "stakeholders"},
		{"archiveProject", "stakeholders"},
	} {
		t.Run(tc.archive, func(t *testing.T) {
			subject := archiveFixtures[tc.archive](t, run.e)
			path := "/v1" + fillPath(run.doors[tc.archive].record, subject.params) + "/" + tc.child
			mustCall(t, run.e, http.MethodGet, path, nil, http.StatusOK, nil)
			run.archive(t, tc.archive, subject)
			mustCall(t, run.e, http.MethodGet, path, nil, http.StatusNotFound, nil)
		})
	}
}

func TestRecordLinksRequireALiveAnchor(t *testing.T) {
	t.Parallel()
	run := newCensusContract(t).newRun(t)
	for kind, archive := range map[string]string{"company": "archiveCompany", "contact": "archiveContact", "deal": "archiveDeal"} {
		t.Run(kind, func(t *testing.T) {
			subject := archiveFixtures[archive](t, run.e)
			path := "/v1/record-links?record_type=" + kind + "&record_id=" + subject.record
			mustCall(t, run.e, http.MethodGet, path, nil, http.StatusOK, nil)
			run.archive(t, archive, subject)
			mustCall(t, run.e, http.MethodGet, path, nil, http.StatusNotFound, nil)
		})
	}
}

func assertEditAnswer(t *testing.T, e *apptest.AppEnv, op string, door archiveDoor, path string, subject archivedSubject, restorable bool) {
	t.Helper()
	var problem struct {
		Code    string         `json:"code"`
		Details map[string]any `json:"details"`
	}
	status := e.Call(t, door.editMethod, path, subject.edit, subject.editHeaders, &problem)
	if slices.Contains(editableWhileArchived.Subjects(), op) {
		if status < 200 || status > 299 {
			t.Errorf("edit of the archived record → %d, want 2xx: it is editable while archived", status)
		}
		return
	}
	if status != http.StatusConflict || problem.Code != "record_archived" {
		t.Errorf("edit of the archived record → %d %q, want 409 record_archived", status, problem.Code)
	}
	if problem.Details["restorable"] != restorable {
		t.Errorf("the archived answer says restorable %v, want %v: the kind's restore is a restore operation or the history's undo",
			problem.Details["restorable"], restorable)
	}
}

// assertReaderRefused holds that a caller who may only read is refused an edit
// and an archive as on a live record. It is never 409 or the no-op success.
func assertReaderRefused(t *testing.T, reader *apptest.AppEnv, door archiveDoor, path string, headers map[string]string, subject archivedSubject) {
	t.Helper()
	if status := reader.Call(t, door.method, path, nil, headers, nil); !refusedAsLive(status) {
		t.Errorf("a read-only member's archive of the archived record → %d, want 403 or 404 as on a live record", status)
	}
	if door.editMethod == "" {
		return
	}
	edit := "/v1" + fillPath(door.record, subject.params)
	if status := reader.Call(t, door.editMethod, edit, subject.edit, subject.editHeaders, nil); !refusedAsLive(status) {
		t.Errorf("a read-only member's edit of the archived record → %d, want 403 or 404 as on a live record", status)
	}
}

func refusedAsLive(status int) bool {
	return status == http.StatusForbidden || status == http.StatusNotFound
}

// readOnlySeat signs in a member who holds the Read-only role.
func readOnlySeat(t *testing.T, e *apptest.AppEnv) *apptest.AppEnv {
	t.Helper()
	const email, password = "reader@archived-answer.test", "archived-answer-reader-password"
	reader := createdRecord(t, e, "/v1/users", AnyMap{"email": email, "display_name": "Rhea Reader", "role": "read_only"})
	apptest.SetPasswordByLink(t, e, reader, password)
	return e.AsSecondSeat(t, email, password)
}

// archivedKindOf is the entity type the audit trail names record by, its
// archive's where it has one.
func archivedKindOf(t *testing.T, e *apptest.AppEnv, record string) string {
	t.Helper()
	var kind string
	err := e.Pool.QueryRow(context.Background(), `
		SELECT entity_type FROM audit_log
		 WHERE entity_id::text = $1 OR after::text LIKE '%' || $1 || '%'
		 ORDER BY entity_id::text = $1 DESC, action = 'archive' DESC, occurred_at DESC LIMIT 1`, record).Scan(&kind)
	if err != nil {
		t.Fatalf("reading the archive audit row of %s: %v", record, err)
	}
	return kind
}

// assertArchivedParentAnswer archives the parent of a fresh subject, then
// archives the subject under it.
func assertArchivedParentAnswer(t *testing.T, e *apptest.AppEnv, doors map[string]archiveDoor, door archiveDoor, subject archivedSubject) {
	t.Helper()
	parent := doors[door.parent]
	headers := map[string]string{}
	if parent.ifMatch {
		headers["If-Match"] = strconv.FormatInt(versionAt(t, e, "/v1"+fillPath(parent.record, subject.params)), 10)
	}
	if status := e.Call(t, parent.method, "/v1"+fillPath(parent.path, subject.params), nil, headers, nil); status != parent.okStatus {
		t.Fatalf("archiving the parent with %s → %d, want %d", door.parent, status, parent.okStatus)
	}
	headers = map[string]string{}
	if door.ifMatch {
		headers["If-Match"] = strconv.FormatInt(subject.version, 10)
	}
	var problem struct {
		Code string `json:"code"`
	}
	status := e.Call(t, door.method, "/v1"+fillPath(door.path, subject.params), nil, headers, &problem)
	if status != http.StatusConflict || problem.Code != "record_archived" {
		t.Errorf("archive under an archived parent → %d %q, want 409 record_archived", status, problem.Code)
	}
}

// versionAt reads the version a record answers at its own path.
func versionAt(t *testing.T, e *apptest.AppEnv, path string) int64 {
	t.Helper()
	var record struct {
		Version int64 `json:"version"`
	}
	if status := e.Call(t, "GET", path, nil, nil, &record); status != http.StatusOK {
		t.Fatalf("reading %s → %d", path, status)
	}
	return record.Version
}

func TestAnArchivedRecordTheCallerCannotSeeIsNotFound(t *testing.T) {
	t.Parallel()
	e := archivingApp(t)
	contact := madeContact(t, e).ID
	mustCall(t, e, "PATCH", "/v1/contacts/"+contact, AnyMap{"visibility": "owner"}, http.StatusOK, nil)
	mustCall(t, e, "DELETE", "/v1/contacts/"+contact, nil, http.StatusOK, nil)

	var role struct {
		Key string `json:"key"`
	}
	mustCall(t, e, "POST", "/v1/roles", AnyMap{"copy_from": "rep", "name": "Own contacts"}, http.StatusCreated, &role)
	mustCall(t, e, "PATCH", "/v1/roles/"+role.Key, AnyMap{"row_scope": "own"}, http.StatusOK, nil)
	const email, password = "rep@archived-answer.test", "archived-answer-rep-password"
	rep := createdRecord(t, e, "/v1/users", AnyMap{"email": email, "display_name": "Rae Rep", "role": role.Key})
	apptest.SetPasswordByLink(t, e, rep, password)
	seat := e.AsSecondSeat(t, email, password)
	if status := seat.Call(t, "GET", "/v1/contacts/"+contact, nil, nil, nil); status != http.StatusNotFound {
		t.Fatalf("the rep read a colleague's contact → %d, want it hidden from them", status)
	}

	for _, call := range []struct{ method, label string }{{"PATCH", "edit"}, {"DELETE", "archive"}} {
		if status := seat.Call(t, call.method, "/v1/contacts/"+contact, AnyMap{"full_name": "Seen"}, nil, nil); status != http.StatusNotFound {
			t.Errorf("%s of a colleague's archived contact → %d, want 404", call.label, status)
		}
	}
}

// A read share lets its holder open a colleague's record and not change it.
// Once the record is archived, the holder's edit still answers that 403, and
// only a caller who could change the record learns it is archived.
func TestAReadShareHolderIsRefusedAnArchivedRecordAsALiveOne(t *testing.T) {
	t.Parallel()
	e := archivingApp(t)
	var role struct {
		Key string `json:"key"`
	}
	mustCall(t, e, "POST", "/v1/roles", AnyMap{"copy_from": "rep", "name": "Own records"}, http.StatusCreated, &role)
	mustCall(t, e, "PATCH", "/v1/roles/"+role.Key, AnyMap{"row_scope": "own"}, http.StatusOK, nil)
	const email, password = "sharee@archived-answer.test", "archived-answer-sharee-password"
	sharee := createdRecord(t, e, "/v1/users", AnyMap{"email": email, "display_name": "Sam Sharee", "role": role.Key})
	apptest.SetPasswordByLink(t, e, sharee, password)
	seat := e.AsSecondSeat(t, email, password)

	source := madeContact(t, seat)
	records := []struct {
		kind, path string
		record     madeRecord
		edit       AnyMap
	}{
		{"contact", "/v1/contacts/", madeContact(t, e), AnyMap{"full_name": "Edited"}},
		{"company", "/v1/companies/", madeCompany(t, e), AnyMap{"display_name": "Edited GmbH"}},
		{"deal", "/v1/deals/", madeDeal(t, e), AnyMap{"name": "Edited"}},
		{"project", "/v1/projects/", made(t, e, "/v1/projects", AnyMap{"name": "Shared project", "company_id": madeCompany(t, e).ID, "source": "manual"}), AnyMap{"name": "Edited"}},
	}
	for _, r := range records {
		t.Run(r.kind, func(t *testing.T) {
			mustCall(t, e, "POST", "/v1/record-grants", AnyMap{
				"record_type": r.kind, "record_id": r.record.ID, "subject_type": "user", "subject_id": sharee, "access": "read",
			}, http.StatusCreated, nil)
			checkRefusal := func(state string) {
				t.Helper()
				if status := seat.Call(t, "PATCH", r.path+r.record.ID, r.edit, nil, nil); status != http.StatusForbidden {
					t.Errorf("editing the %s %s returned %d, want 403", state, r.kind, status)
				}
				if !recordkinds.IsLinkEnd(r.kind) {
					return
				}
				status, code := callForCode(t, seat, http.MethodPost, "/v1/record-links", AnyMap{
					"from_type": "contact", "from_id": source.ID, "to_type": r.kind, "to_id": r.record.ID, "link_type": "related_to",
				})
				if status != http.StatusForbidden || code != "attach_authority" {
					t.Errorf("linking to the %s %s returned %d %q, want 403 attach_authority", state, r.kind, status, code)
				}
			}
			checkRefusal("live")
			if status := e.Call(t, "DELETE", r.path+r.record.ID, nil, nil, nil); status < 200 || status > 299 {
				t.Fatalf("archiving the %s → %d, want 2xx", r.kind, status)
			}
			checkRefusal("archived")
		})
	}
}

// archivingApp is an app that serves every kind of record a client can archive.
func archivingApp(t *testing.T) *apptest.AppEnv {
	t.Helper()
	cipher, err := webhooks.NewCipher(bytes.Repeat([]byte{0x5a}, webhooks.WebhookKeyBytes))
	if err != nil {
		t.Fatalf("cipher: %v", err)
	}
	e := apptest.SetupAppWithOptions(t, compose.WithListsEnabled(true),
		compose.WithBlobstore(blobstore.NewMemory()), compose.WithWebhookSigningKey(cipher))
	e.BootstrapWorkspace(t)
	e.DescribeCompany(t)
	return e
}

// tracesOf counts the audit and outbox rows that name record.
func tracesOf(t *testing.T, e *apptest.AppEnv, record string) int {
	t.Helper()
	var n int
	err := e.Pool.QueryRow(context.Background(), `
		SELECT (SELECT count(*) FROM audit_log WHERE entity_id::text = $1 OR after::text LIKE '%' || $1 || '%')
		     + (SELECT count(*) FROM event_outbox WHERE envelope::text LIKE '%' || $1 || '%')`, record).Scan(&n)
	if err != nil {
		t.Fatalf("counting the rows that name %s: %v", record, err)
	}
	return int(n)
}

func fillPath(path string, params map[string]string) string {
	for name, value := range params {
		path = strings.ReplaceAll(path, "{"+name+"}", value)
	}
	return path
}
