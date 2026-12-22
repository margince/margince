// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration

// Every census write on an archived record answers as an edit of that record
// does: 409 record_archived, with details.restorable, and nothing written. A
// record its own read hides once archived may answer 404 instead. A caller who
// cannot see the record gets 404 or 403 as on a live one. The same write on a
// live record first proves that the request reaches the record at all.

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"

	"github.com/margince/margince/backend/internal/compose/integration/apptest"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// censusProblem is the part of a refusal the census reads.
type censusProblem struct {
	Code    string         `json:"code"`
	Details map[string]any `json:"details"`
}

// censusContract is what every census slice reads from the contract.
type censusContract struct {
	doors map[string]archiveDoor
	// ownerOnly names the archives whose record the admin can hide from the
	// own-records member before archiving it.
	ownerOnly map[string]bool
	writes    map[string]censusWrite
}

// censusRun is the app and callers a slice of the census places is sent
// through.
type censusRun struct {
	*censusContract
	e, seat *apptest.AppEnv
	// me is the admin's user id, and colleague the own-records member's.
	me, colleague string
}

// censusSlices is how many tests the census places are dealt over. A place
// costs more the more records the places before it made. So each slice runs
// its share on an app and database of its own. As separate tests, the lane can
// run the slices in separate processes at once.
const censusSlices = 4

// censusAnswer is what one census place answered.
type censusAnswer struct {
	liveStatus  int
	liveProblem censusProblem
	status      int
	problem     censusProblem
	// hidden is whether the admin's own read of the archived record is 404.
	hidden      bool
	restorable  bool
	wrote       bool
	seatStatus  int
	seatProblem censusProblem
	seatWrote   bool
	// seatHidden is whether the own-records member's read of the record is
	// 404 or 403.
	seatHidden bool
}

func (a censusAnswer) archived() bool {
	if a.wrote {
		return false
	}
	if a.hidden && (a.status == http.StatusNotFound || a.status == http.StatusUnprocessableEntity && a.problem.refusesAReference()) {
		return true
	}
	return a.status == http.StatusConflict && a.problem.Code == "record_archived" && a.problem.Details["restorable"] == a.restorable
}

// answerText is how a waiver names an answer. It holds the status, the
// problem code, each field fault, and whether the write left a trace of the
// record. A waiver stops matching when the answer changes.
func answerText(status int, problem censusProblem, wrote bool) string {
	var text strings.Builder
	text.WriteString(strconv.Itoa(status))
	if problem.Code != "" {
		text.WriteString(" " + problem.Code)
	}
	for _, fault := range problem.fieldFaults() {
		text.WriteString(" (" + fault + ")")
	}
	if wrote {
		text.WriteString(" and writes")
	}
	return text.String()
}

// seatRefused is whether a caller who cannot see the record was refused as on
// a live one: 404 or 403. An id in a body may answer 422 reference_not_found.
// A caller who sees the record is held by the admin's answer.
func (a censusAnswer) seatRefused() bool {
	switch {
	case !a.seatHidden, a.seatStatus == http.StatusNotFound, a.seatStatus == http.StatusForbidden:
		return true
	case a.seatStatus == http.StatusUnprocessableEntity:
		return a.seatProblem.refusesAReference()
	}
	return false
}

// fieldFaults names each field error of a refusal as "field code".
func (p censusProblem) fieldFaults() []string {
	errs, ok := p.Details["errors"].([]any)
	if !ok {
		return nil
	}
	var faults []string
	for _, e := range errs {
		if entry, ok := e.(map[string]any); ok {
			faults = append(faults, fmt.Sprint(entry["field"], " ", entry["code"]))
		}
	}
	return faults
}

// refusesAReference is whether a 422 says a body id names nothing the caller
// can read.
func (p censusProblem) refusesAReference() bool {
	errs, ok := p.Details["errors"].([]any)
	if !ok {
		return false
	}
	for _, e := range errs {
		if field, ok := e.(map[string]any); ok && field["code"] == "reference_not_found" {
			return true
		}
	}
	return false
}

//testdb:serial sends every write, mail sends included, and TestOnlyAHumansFirstSendIsCounted counts the process's sends
func TestEveryWriteOnAnArchivedRecordAnswersArchivedSlice1(t *testing.T) { checkCensusSlice(t, 0) }

//testdb:serial sends every write, mail sends included, and TestOnlyAHumansFirstSendIsCounted counts the process's sends
func TestEveryWriteOnAnArchivedRecordAnswersArchivedSlice2(t *testing.T) { checkCensusSlice(t, 1) }

//testdb:serial sends every write, mail sends included, and TestOnlyAHumansFirstSendIsCounted counts the process's sends
func TestEveryWriteOnAnArchivedRecordAnswersArchivedSlice3(t *testing.T) { checkCensusSlice(t, 2) }

//testdb:serial sends every write, mail sends included, and TestOnlyAHumansFirstSendIsCounted counts the process's sends
func TestEveryWriteOnAnArchivedRecordAnswersArchivedSlice4(t *testing.T) { checkCensusSlice(t, 3) }

// censusSliceTest names the tests that deal the census places. A slice with no
// test of its own would leave its places unsent and still read green.
const censusSliceTest = "TestEveryWriteOnAnArchivedRecordAnswersArchivedSlice"

func TestEveryCensusSliceHasItsOwnTest(t *testing.T) {
	t.Parallel()
	file, err := parser.ParseFile(token.NewFileSet(), "archivedwritecensusrun_integration_test.go", nil, parser.SkipObjectResolution)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, decl := range file.Decls {
		if fn, ok := decl.(*ast.FuncDecl); ok && strings.HasPrefix(fn.Name.Name, censusSliceTest) {
			got = append(got, fn.Name.Name)
		}
	}
	slices.Sort(got)
	want := make([]string, censusSlices)
	for i := range want {
		want[i] = censusSliceTest + strconv.Itoa(i+1)
	}
	if !slices.Equal(got, want) {
		t.Errorf("the census slice tests are %v, want %v: one per slice of censusSlices", got, want)
	}
}

// Only the first slice holds the places no fixture can make a record for, so
// their waivers have one owner.
func checkCensusSlice(t *testing.T, slice int) {
	places, unstated := archivedWriteCensus(t)
	if len(unstated) > 0 {
		t.Fatalf("%d request ids state no %s; TestEveryRequestIdStatesTheRecordItNames names them", len(unstated), namesRecordMark)
	}
	contract := newCensusContract(t)
	if slice == 0 {
		contract.holdUnsendable(t, places)
	}
	run := contract.newRun(t)
	for i := slice; i < len(places); i += censusSlices {
		if place := places[i]; contract.sendable(place) {
			t.Run(place.String(), func(t *testing.T) { run.check(t, place) })
		}
	}
	owns := censusWaiverOwner(places, slice)
	requestsTheCensusCannotBuild.AssertMatchedWhere(t, owns)
	answersAsLiveOnArchived.AssertMatchedWhere(t, owns)
	hiddenRecordAnswers.AssertMatchedWhere(t, owns)
	refusedOtherwiseOnArchived.AssertMatchedWhere(t, owns)
}

// censusWaiverOwner is whether a waiver keyed `<place> answers …` belongs to
// slice. The first slice owns a key whose place the census no longer has. So a
// waiver left behind by a removed write is still reported.
func censusWaiverOwner(places []recordPlace, slice int) func(string) bool {
	sliceOf := make(map[string]int, len(places))
	for i, place := range places {
		sliceOf[place.String()] = i % censusSlices
	}
	return func(subject string) bool {
		place, _, _ := strings.Cut(subject, " answers ")
		return sliceOf[place] == slice
	}
}

// doorsNeeded are the archives a place needs a record of. One is the archive
// it names; the other makes the record its write is sent on.
func (c *censusContract) doorsNeeded(place recordPlace) []string {
	return []string{place.door, leafDoorOf(c.writes[place.op].path, c.doors)}
}

func (c *censusContract) sendable(place recordPlace) bool {
	for _, door := range c.doorsNeeded(place) {
		if _, ok := archiveFixtures[door]; !ok && door != "" {
			return false
		}
	}
	return true
}

func (c *censusContract) holdUnsendable(t *testing.T, places []recordPlace) {
	t.Helper()
	for _, place := range places {
		for _, door := range c.doorsNeeded(place) {
			if _, ok := archiveFixtures[door]; !ok && door != "" {
				if !writesOnRecordsThisAppCannotMake.Waived(t, door) {
					t.Errorf("%s has no fixture to make its record", door)
				}
				break
			}
		}
	}
	writesOnRecordsThisAppCannotMake.AssertAllMatched(t)
}

// check holds one census place to its archived answer, or to the waiver that
// names the answer it gives.
func (run *censusRun) check(t *testing.T, place recordPlace) {
	t.Helper()
	answer := run.answer(t, place)
	if !answer.archived() && (answer.liveStatus < 200 || answer.liveStatus > 299) {
		unreached := place.String() + " answers " + answerText(answer.liveStatus, answer.liveProblem, false) + " when live"
		if !requestsTheCensusCannotBuild.Waived(t, unreached) {
			t.Errorf("on a live record → %d %q %v: the request does not reach the record, so the archived answer %d proves nothing; fix it in censusRequestFixes (waiver key %q)",
				answer.liveStatus, answer.liveProblem.Code, answer.liveProblem.Details, answer.status, unreached)
		}
		return
	}
	seatWaiver := place.String() + " answers " + answerText(answer.seatStatus, answer.seatProblem, answer.seatWrote)
	if (!answer.seatRefused() || answer.seatWrote) && !hiddenRecordAnswers.Waived(t, seatWaiver) {
		t.Errorf("a member who cannot see the archived record → %d %q, want 404 or 403 as on a live one (waiver key %q)",
			answer.seatStatus, answer.seatProblem.Code, seatWaiver)
	}
	if answer.archived() {
		return
	}
	waiver := place.String() + " answers " + answerText(answer.status, answer.problem, answer.wrote)
	if answersAsLiveOnArchived.Waived(t, waiver) || refusedOtherwiseOnArchived.Waived(t, waiver) {
		return
	}
	t.Errorf("on the archived record → %d %q %v (restorable want %v, read hidden %v), wrote %v; want 409 record_archived and nothing written (waiver key %q)",
		answer.status, answer.problem.Code, answer.problem.Details, answer.restorable, answer.hidden, answer.wrote, waiver)
}

func newCensusContract(t *testing.T) *censusContract {
	t.Helper()
	doc := loadContract(t)
	writes := map[string]censusWrite{}
	for _, w := range writesOf(doc) {
		writes[w.op] = w
	}
	doors := archiveDoorsOf(t)
	ownerOnly := map[string]bool{}
	for op, door := range doors {
		ownerOnly[op] = takesOwnerVisibility(doc.Paths.Find(door.record))
	}
	return &censusContract{doors: doors, ownerOnly: ownerOnly, writes: writes}
}

// newRun boots an app of its own, with its own database, for one slice.
func (c *censusContract) newRun(t *testing.T) *censusRun {
	t.Helper()
	e := archivingApp(t)
	seat, colleague := ownRecordsSeat(t, e)
	return &censusRun{censusContract: c, e: e, seat: seat, me: myUserID(t, e), colleague: colleague}
}

// takesOwnerVisibility is whether the record's edit sets visibility to owner,
// which hides the record from a member who sees only their own records.
func takesOwnerVisibility(item *openapi3.PathItem) bool {
	if item == nil || item.Patch == nil || item.Patch.RequestBody == nil {
		return false
	}
	media := item.Patch.RequestBody.Value.Content.Get("application/json")
	if media == nil || media.Schema == nil {
		return false
	}
	visibility, ok := propertiesOf(media.Schema.Value)["visibility"]
	return ok && slices.Contains(visibility.Value.Enum, any("owner"))
}

// ownRecordsSeat signs in a member whose role reaches only their own records.
func ownRecordsSeat(t *testing.T, e *apptest.AppEnv) (*apptest.AppEnv, string) {
	t.Helper()
	var role struct {
		Key string `json:"key"`
	}
	mustCall(t, e, "POST", "/v1/roles", AnyMap{"copy_from": "rep", "name": "Census own records"}, http.StatusCreated, &role)
	mustCall(t, e, "PATCH", "/v1/roles/"+role.Key, AnyMap{"row_scope": "own"}, http.StatusOK, nil)
	const email, password = "rep@archived-census.test", "archived-census-rep-password"
	rep := createdRecord(t, e, "/v1/users", AnyMap{"email": email, "display_name": "Cass Census", "role": role.Key})
	apptest.SetPasswordByLink(t, e, rep, password)
	return e.AsSecondSeat(t, email, password), rep
}

// leafDoorOf is the archive whose record path is the longest prefix of path.
func leafDoorOf(path string, doors map[string]archiveDoor) string {
	leaf, longest := "", 0
	for op, door := range doors {
		if (path == door.record || strings.HasPrefix(path, door.record+"/")) && len(door.record) > longest {
			leaf, longest = op, len(door.record)
		}
	}
	return leaf
}

// answer sends place's write twice as the admin: on a live record, which
// proves the request reaches the record, and on an archived one. The member
// who sees only their own records sends the second.
func (run *censusRun) answer(t *testing.T, place recordPlace) censusAnswer {
	t.Helper()
	live, _ := run.prepare(t, place, false)
	var answer censusAnswer
	answer.liveStatus, answer.liveProblem = live.send(t, run.e)

	req, archivedID := run.prepare(t, place, true)
	door := run.doors[place.door]
	recordPath := "/v1" + fillPath(door.record, map[string]string{lastParam(door.record): archivedID})
	answer.restorable = door.restoreDoor || auth.RestoredByUndo(archivedKindOf(t, run.e, archivedID))
	answer.hidden = callKeepingBody(t, run.e, http.MethodGet, recordPath, nil).status == http.StatusNotFound
	before := tracesOf(t, run.e, archivedID)
	answer.status, answer.problem = req.send(t, run.e)
	answer.wrote = tracesOf(t, run.e, archivedID) != before
	seatRead := callKeepingBody(t, run.seat, http.MethodGet, recordPath, nil).status
	answer.seatHidden = seatRead == http.StatusNotFound || seatRead == http.StatusForbidden
	req.headers["Idempotency-Key"] = ids.NewV7().String()
	req.readVersion(t, run.e)
	before = tracesOf(t, run.e, archivedID)
	answer.seatStatus, answer.seatProblem = req.send(t, run.seat)
	answer.seatWrote = tracesOf(t, run.e, archivedID) != before
	if !answer.archived() {
		t.Logf("sent %s %s %v", req.method, req.path, req.body)
	}
	return answer
}

// prepare makes the records place's write names, archives the one at the
// place when archive is set, and builds the request.
func (run *censusRun) prepare(t *testing.T, place recordPlace, archive bool) (censusRequest, string) {
	t.Helper()
	w := run.writes[place.op]
	door := run.doors[place.door]
	leaf := leafDoorOf(w.path, run.doors)
	var params map[string]string
	var recordID string
	if place.in == "path" && strings.HasPrefix(w.path+"/", door.record+"/") {
		subject := archiveFixtures[leaf](t, run.e)
		params = subject.params
		recordID = params[lastParam(door.record)]
		if archive {
			run.archive(t, place.door, subject)
		}
	} else {
		subject := archiveFixtures[place.door](t, run.e)
		recordID = subject.record
		if archive {
			run.archive(t, place.door, subject)
		}
		if leaf != "" {
			params = archiveFixtures[leaf](t, run.e).params
		}
	}
	b := &requestBuilder{t: t, e: run.e, doors: run.doors, place: place, archived: recordID, kind: kindToken(door), me: run.me, colleague: run.colleague}
	req := censusRequest{method: w.method, path: b.pathOf(w, params), headers: map[string]string{"Idempotency-Key": ids.NewV7().String()}}
	req.body, req.multipart = b.bodyOf(w)
	if fix, ok := censusRequestFixes[place.op]; ok {
		fix(b, &req)
	}
	if declaresIfMatch(w.operation) && leaf != "" {
		req.versionOf = "/v1" + fillPath(run.doors[leaf].record, params)
		req.readVersion(t, run.e)
	}
	if req.subject != "" {
		recordID = req.subject
	}
	return req, recordID
}

// readVersion sets If-Match to the version the record of the path answers
// now, so a second send does not trip on the first one's change.
func (r censusRequest) readVersion(t *testing.T, e *apptest.AppEnv) {
	t.Helper()
	if r.versionOf == "" {
		return
	}
	if version, ok := readVersion(t, e, r.versionOf); ok {
		r.headers["If-Match"] = strconv.FormatInt(version, 10)
	}
}

// archive archives the record doorOp names, with the params subject's
// fixture made, hidden first from the own-records member where its kind can
// be. A record with no read of its own is still at its fixture's version.
func (run *censusRun) archive(t *testing.T, doorOp string, subject archivedSubject) {
	t.Helper()
	door := run.doors[doorOp]
	record := "/v1" + fillPath(door.record, subject.params)
	if run.ownerOnly[doorOp] {
		mustCall(t, run.e, "PATCH", record, AnyMap{"visibility": "owner"}, http.StatusOK, nil)
	}
	headers := map[string]string{}
	if door.ifMatch {
		version, ok := readVersion(t, run.e, record)
		if !ok {
			version = subject.version
		}
		headers["If-Match"] = strconv.FormatInt(version, 10)
	}
	if status := run.e.Call(t, door.method, "/v1"+fillPath(door.path, subject.params), nil, headers, nil); status != door.okStatus {
		t.Fatalf("archiving %s → %d, want %d", door.path, status, door.okStatus)
	}
}

// readVersion is the version a record answers at its own path, when it
// answers one.
func readVersion(t *testing.T, e *apptest.AppEnv, path string) (int64, bool) {
	t.Helper()
	var record struct {
		Version int64 `json:"version"`
	}
	answer := callKeepingBody(t, e, http.MethodGet, path, nil)
	if answer.status != http.StatusOK || json.Unmarshal(answer.body, &record) != nil {
		return 0, false
	}
	return record.Version, true
}

// lastParam is the name of the parameter that ends a record path.
func lastParam(record string) string {
	open := strings.LastIndex(record, "{")
	return strings.TrimSuffix(record[open+1:], "}")
}

// wireAnswer is one response, whatever its content type.
type wireAnswer struct {
	status int
	body   []byte
}

// callKeepingBody sends one JSON request and keeps the response as it came: a census
// write may answer a file or no body at all.
//
//craft:ignore naked-any a request body is whatever JSON shape the contract declares
func callKeepingBody(t *testing.T, e *apptest.AppEnv, method, path string, body any, headers ...map[string]string) wireAnswer {
	t.Helper()
	var payload io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("encoding the body of %s %s: %v", method, path, err)
		}
		payload = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(context.Background(), method, e.TS.URL+path, payload)
	if err != nil {
		t.Fatalf("building %s %s: %v", method, path, err)
	}
	req.Header.Set("Content-Type", "application/json")
	for _, set := range headers {
		for name, value := range set {
			req.Header.Set(name, value)
		}
	}
	resp, err := e.Client.Do(req) //nolint:bodyclose // closed by apptest.CloseBody below; bodyclose only recognises a Close in the same package
	if err != nil {
		t.Fatalf("%s %s: %v", method, path, err)
	}
	defer apptest.CloseBody(t, resp)
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("reading the answer of %s %s: %v", method, path, err)
	}
	return wireAnswer{status: resp.StatusCode, body: raw}
}
