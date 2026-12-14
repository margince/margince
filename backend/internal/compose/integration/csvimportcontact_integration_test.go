// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration

// Importing a file of CONTACTS, end to end.
//
// Split from csvimport_integration_test.go on the object rather than the line
// count: a contact is the one import object whose identity lives in a child table
// and whose rows carry an edge to another record, so every promise here is one
// the company and lead paths never have to make.

import (
	"net/http"
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/compose/integration/apptest"
	"github.com/margince/margince/backend/internal/compose/integration/importjobtest"
)

// The other half of the same promise: a file of contacts the business already
// knows imports as CONTACTS, through the same dry-run-then-approve flow.
//
// Three things are asserted together because each one failing alone would still
// look like a working import: the dry run writes nothing, the commit creates
// contacts rather than leads, and re-running the identical file converges instead
// of reporting an update forever. That last one is the defect a contact object
// introduces on its own — an email is a child row, so a comparison that reads
// the record's flat fields finds no `email` and calls every row changed.
func TestCSVImportOfKnownContactsCreatesContacts(t *testing.T) {
	t.Parallel()
	e := setupImportApp(t)
	contactsBefore := importedContactCount(t, e)
	leadsBefore := leadCount(t, e)

	profile, status := importjobtest.UploadCSV(t, e, "contact", prospectCSV)
	if status != http.StatusOK {
		t.Fatalf("upload → %d, want 200", status)
	}
	if profile.RowsProfiled != 3 {
		t.Fatalf("profile = %+v, want 3 rows", profile)
	}

	run, runStatus := importjobtest.CreateRunWithMapping(t, e, "contact", profile.SourceRef,
		map[string]string{"Email": "email", "Full Name": "full_name", "Title": "title"})
	if runStatus != http.StatusAccepted {
		t.Fatalf("create run → %d, want 202", runStatus)
	}
	if got := importedContactCount(t, e); got != contactsBefore {
		t.Fatalf("the dry run created %d contacts; a validation pass writes nothing", got-contactsBefore)
	}

	var report importReportDTO
	if status := e.Call(t, http.MethodGet, "/v1/imports/"+run.ID+"/report", nil, nil, &report); status != http.StatusOK {
		t.Fatalf("report → %d, want 200", status)
	}
	if report.Disposition.Created != 3 {
		t.Fatalf("report = %+v, want 3 rows the commit will create", report)
	}

	var approved importjobtest.Run
	if status := importCall(t, e, run.ID, "approve", nil, &approved); status != http.StatusAccepted {
		t.Fatalf("approve → %d, want 202", status)
	}
	if got := importedContactCount(t, e); got != contactsBefore+3 {
		t.Fatalf("contacts = %d, was %d — a `contact` run creates contacts", got, contactsBefore)
	}
	if got := leadCount(t, e); got != leadsBefore {
		t.Fatalf("leads = %d, was %d — a `contact` run does not reach the lead table", got, leadsBefore)
	}

	// The same file again: every row is already here and unchanged, so the
	// commit has nothing to do. An `email` the comparison cannot read would
	// report three updates instead.
	second, secondStatus := importjobtest.UploadCSV(t, e, "contact", prospectCSV)
	if secondStatus != http.StatusOK {
		t.Fatalf("second upload → %d, want 200", secondStatus)
	}
	rerun, rerunStatus := importjobtest.CreateRunWithMapping(t, e, "contact", second.SourceRef,
		map[string]string{"Email": "email", "Full Name": "full_name", "Title": "title"})
	if rerunStatus != http.StatusAccepted {
		t.Fatalf("create re-run → %d, want 202", rerunStatus)
	}
	var rereport importReportDTO
	if status := e.Call(t, http.MethodGet, "/v1/imports/"+rerun.ID+"/report", nil, nil, &rereport); status != http.StatusOK {
		t.Fatalf("re-report → %d, want 200", status)
	}
	if rereport.Disposition.Created != 0 || rereport.Disposition.Updated != 0 {
		t.Fatalf("re-run = %+v, want nothing created and nothing updated — the file is unchanged", rereport.Disposition)
	}
}

// A row whose address a previous run of this importer already landed: preview
// and commit must give the SAME answer, and here that answer is an update.
//
// The email is the source key, so the identity map recognises the row and the
// contact is corrected rather than duplicated — which is the whole point of
// keying a contact file on its addresses. What must never happen is the preview
// promising one disposition and the commit producing another.
func TestCSVImportOfAClaimedEmailPreviewsWhatTheCommitDoes(t *testing.T) {
	t.Parallel()
	e := setupImportApp(t)

	first, status := importjobtest.UploadCSV(t, e, "contact", prospectCSV)
	if status != http.StatusOK {
		t.Fatalf("upload → %d, want 200", status)
	}
	mapping := map[string]string{"Email": "email", "Full Name": "full_name", "Title": "title"}
	run, runStatus := importjobtest.CreateRunWithMapping(t, e, "contact", first.SourceRef, mapping)
	if runStatus != http.StatusAccepted {
		t.Fatalf("create run → %d, want 202", runStatus)
	}
	var approved importjobtest.Run
	if s := importCall(t, e, run.ID, "approve", nil, &approved); s != http.StatusAccepted {
		t.Fatalf("approve → %d, want 202", s)
	}

	// A second file naming the SAME address under a different name. The source
	// key is the email, so the identity map recognises the row and this is an
	// update — which is the right answer, and the one the commit must also give.
	const clash = "Email,Full Name,Title\n" +
		"ada@lovelace.example,Ada Byron,Countess\n" +
		"joan@clarke.example,Joan Clarke,Cryptanalyst\n"
	second, secondStatus := importjobtest.UploadCSV(t, e, "contact", clash)
	if secondStatus != http.StatusOK {
		t.Fatalf("second upload → %d, want 200", secondStatus)
	}
	rerun, rerunStatus := importjobtest.CreateRunWithMapping(t, e, "contact", second.SourceRef, mapping)
	if rerunStatus != http.StatusAccepted {
		t.Fatalf("create re-run → %d, want 202", rerunStatus)
	}

	var report importReportDTO
	if s := e.Call(t, http.MethodGet, "/v1/imports/"+rerun.ID+"/report", nil, nil, &report); s != http.StatusOK {
		t.Fatalf("report → %d, want 200", s)
	}
	if report.Disposition.Created != 1 || report.Disposition.Updated != 1 {
		t.Fatalf("preview = %+v, want 1 create and 1 update for the address already held", report.Disposition)
	}

	var reapproved importjobtest.Run
	if s := importCall(t, e, rerun.ID, "approve", nil, &reapproved); s != http.StatusAccepted {
		t.Fatalf("approve re-run → %d, want 202", s)
	}
	var after importReportDTO
	if s := e.Call(t, http.MethodGet, "/v1/imports/"+rerun.ID+"/report", nil, nil, &after); s != http.StatusOK {
		t.Fatalf("report after commit → %d, want 200", s)
	}
	if after.Disposition.Created != 1 || after.Disposition.Updated != 1 {
		t.Fatalf("commit = %+v, want the same 1 create and 1 update the preview promised", after.Disposition)
	}
}

// A contact file naming employers links each contact to their company, and says
// what it will do BEFORE anyone approves it.
//
// The whole flow in one test, because each half passing alone would still be a
// broken feature: the preview must report how many links will actually resolve
// (not how many the file asks for), and the commit must write exactly those.
//
// The companies arrive the way real ones do — created directly, not by a
// previous CSV run — because that is the case the importer's identity map
// cannot help with, and the one every real migration hits.
func TestCSVImportLinksContactsToTheirEmployers(t *testing.T) {
	t.Parallel()
	e := setupImportApp(t)
	for _, name := range []string{"Analytical Engines", "Bletchley Ltd"} {
		if status := e.Call(t, http.MethodPost, "/v1/companies",
			map[string]any{"source": "manual", "display_name": name}, nil, nil); status != http.StatusCreated {
			t.Fatalf("creating %q → %d, want 201", name, status)
		}
	}

	// Three contacts: two naming a company that exists, one naming a company
	// nobody has imported.
	const contacts = "Email,Full Name,Company\n" +
		"ada@x.test,Ada Lovelace,Analytical Engines\n" +
		"joan@bletchley.test,Joan Clarke,Bletchley Ltd\n" +
		"katherine@langley.test,Katherine Johnson,Langley Research\n"

	profile, status := importjobtest.UploadCSV(t, e, "contact", contacts)
	if status != http.StatusOK {
		t.Fatalf("upload → %d, want 200", status)
	}
	mapping := map[string]string{
		"Email": "email", "Full Name": "full_name", "Company": "company_name",
	}
	run, runStatus := importjobtest.CreateRunWithMapping(t, e, "contact", profile.SourceRef, mapping)
	if runStatus != http.StatusAccepted {
		t.Fatalf("create run → %d, want 202", runStatus)
	}

	var report importReportDTO
	if s := e.Call(t, http.MethodGet, "/v1/imports/"+run.ID+"/report", nil, nil, &report); s != http.StatusOK {
		t.Fatalf("report → %d, want 200", s)
	}
	if report.Links == nil {
		t.Fatal("the report carries no links section, so a contact approving it is told nothing about employers")
	}
	// The missing employer is created with its contact.
	if report.Links.Offered != 3 {
		t.Fatalf("links.offered = %d, want the 3 the file names", report.Links.Offered)
	}
	if report.Links.Applied != 0 {
		t.Fatalf("links.applied = %d on a dry run, want 0 — a dry run writes nothing", report.Links.Applied)
	}
	if len(report.Links.Unresolved) != 0 {
		t.Fatalf("unresolved = %+v, want all named employers to resolve or be created", report.Links.Unresolved)
	}

	var approved importjobtest.Run
	if s := importCall(t, e, run.ID, "approve", nil, &approved); s != http.StatusAccepted {
		t.Fatalf("approve → %d, want 202", s)
	}

	var after importReportDTO
	if s := e.Call(t, http.MethodGet, "/v1/imports/"+run.ID+"/report", nil, nil, &after); s != http.StatusOK {
		t.Fatalf("report after commit → %d, want 200", s)
	}
	if after.Links == nil || after.Links.Applied != 3 {
		t.Fatalf("links after commit = %+v, want the 3 the preview promised", after.Links)
	}
	// All three employer choices can be fulfilled.
	if got := importedContactCount(t, e); got != 3 {
		t.Fatalf("contacts = %d, want all 3 — a row's employer not resolving must not lose the contact", got)
	}
}

// A company whose legal form differs from the file's is NOT the same company.
//
// This is the finding that makes the difference between a review queue and a
// write. NormalizeCompanyName strips legal suffixes, so `Acme Inc` and `Acme GmbH`
// normalize alike — right for asking a human "are these two the same?", wrong
// for deciding it. Two different legal entities linked by a guess is a wrong
// answer nobody sees; a missing link is one the report names.
func TestCSVImportDoesNotLinkAcrossLegalForms(t *testing.T) {
	t.Parallel()
	e := setupImportApp(t)
	if status := e.Call(t, http.MethodPost, "/v1/companies",
		map[string]any{"source": "manual", "display_name": "Northwind GmbH"}, nil, nil); status != http.StatusCreated {
		t.Fatalf("creating the company → %d, want 201", status)
	}

	const contacts = "Email,Full Name,Company\nada@x.test,Ada Lovelace,Northwind Inc\n"
	profile, status := importjobtest.UploadCSV(t, e, "contact", contacts)
	if status != http.StatusOK {
		t.Fatalf("upload → %d, want 200", status)
	}
	run, runStatus := importjobtest.CreateRunWithMapping(t, e, "contact", profile.SourceRef, map[string]string{
		"Email": "email", "Full Name": "full_name", "Company": "company_name",
	})
	if runStatus != http.StatusAccepted {
		t.Fatalf("create run → %d, want 202", runStatus)
	}

	var report importReportDTO
	if s := e.Call(t, http.MethodGet, "/v1/imports/"+run.ID+"/report", nil, nil, &report); s != http.StatusOK {
		t.Fatalf("report → %d, want 200", s)
	}
	if report.Links == nil || len(report.Links.Unresolved) != 0 {
		t.Fatalf("links: %+v", report.Links)
	}
	var approved importjobtest.Run
	if status := importCall(t, e, run.ID, "approve", nil, &approved); status != http.StatusAccepted {
		t.Fatalf("approve: %d", status)
	}
	var companies struct {
		Data []struct {
			DisplayName string `json:"display_name"`
		} `json:"data"`
	}
	if status := e.Call(t, http.MethodGet, "/v1/companies", nil, nil, &companies); status != http.StatusOK {
		t.Fatal(status)
	}
	names := map[string]bool{}
	for _, company := range companies.Data {
		names[company.DisplayName] = true
	}
	if !names["Northwind Inc"] || !names["Northwind GmbH"] {
		t.Fatalf("distinct companies: %v", names)
	}
}

// A row the commit will refuse takes its employer link down with it.
//
// The contact is never created, so there is nobody to link. A preview counting
// that link as resolvable would promise something the commit cannot do, which is
// the disagreement the whole dry run exists to prevent.
func TestCSVImportDoesNotPromiseLinksForRowsThatWillNotLand(t *testing.T) {
	t.Parallel()
	e := setupImportApp(t)
	if status := e.Call(t, http.MethodPost, "/v1/companies",
		map[string]any{"source": "manual", "display_name": "Analytical Engines"}, nil, nil); status != http.StatusCreated {
		t.Fatalf("creating the company → %d, want 201", status)
	}

	// The second row's address is malformed, so the store refuses it before the
	// write transaction opens — and the preview already knows that.
	const contacts = "Email,Full Name,Company\n" +
		"ada@x.test,Ada Lovelace,Analytical Engines\n" +
		"not-an-address,Broken Row,Analytical Engines\n"
	profile, status := importjobtest.UploadCSV(t, e, "contact", contacts)
	if status != http.StatusOK {
		t.Fatalf("upload → %d, want 200", status)
	}
	run, runStatus := importjobtest.CreateRunWithMapping(t, e, "contact", profile.SourceRef, map[string]string{
		"Email": "email", "Full Name": "full_name", "Company": "company_name",
	})
	if runStatus != http.StatusAccepted {
		t.Fatalf("create run → %d, want 202", runStatus)
	}

	var report importReportDTO
	if s := e.Call(t, http.MethodGet, "/v1/imports/"+run.ID+"/report", nil, nil, &report); s != http.StatusOK {
		t.Fatalf("report → %d, want 200", s)
	}
	if report.Links == nil || report.Links.Offered != 1 {
		t.Fatalf("links = %+v, want only the landing row's link offered", report.Links)
	}
	if len(report.Links.Unresolved) != 1 || report.Links.Unresolved[0].ReasonCode != "link_row_not_imported" {
		t.Fatalf("unresolved = %+v, want the refused row's link reported as having no row to link",
			report.Links.Unresolved)
	}

	var approved importjobtest.Run
	if s := importCall(t, e, run.ID, "approve", nil, &approved); s != http.StatusAccepted {
		t.Fatalf("approve → %d, want 202", s)
	}
	var after importReportDTO
	if s := e.Call(t, http.MethodGet, "/v1/imports/"+run.ID+"/report", nil, nil, &after); s != http.StatusOK {
		t.Fatalf("report after commit → %d, want 200", s)
	}
	if after.Links == nil || after.Links.Applied != 1 || after.Links.Offered != 1 {
		t.Fatalf("links = %+v, want the one link the preview promised, written, and no link of the refused row offered", after.Links)
	}
}

// A company whose display and legal names fold alike is ONE company, not an
// ambiguity with itself.
//
// The lookup matches the file's name against display_name OR legal_name, so a
// company called "Kelvin Systems" in both satisfies it twice. Today that is one
// row and one company, because the OR is a predicate over the row — but the
// index this replaced counted NAMES and needed a per-company `seen` set to
// avoid exactly this, and any rewrite that goes back to matching name by name
// (a UNION, a lateral over both columns) brings the defect with it. What it
// looks like is a contact told that a second Kelvin Systems exists, which is a
// company they will then go and create.
func TestCSVImportLinksACompanyWhoseTwoNamesAreTheSame(t *testing.T) {
	t.Parallel()
	e := setupImportApp(t)
	if status := e.Call(t, http.MethodPost, "/v1/companies",
		map[string]any{"source": "manual", "display_name": "Kelvin Systems", "legal_name": "Kelvin Systems"},
		nil, nil); status != http.StatusCreated {
		t.Fatalf("creating the company → %d, want 201", status)
	}

	report := importOneEmployer(t, e, "Kelvin Systems")
	if report.Links == nil {
		t.Fatal("the report carries no links section")
	}
	if len(report.Links.Unresolved) != 0 {
		t.Fatalf("the link was refused: %+v — one company answering to one name twice is still "+
			"one company, and reporting it as ambiguous invents a second one", report.Links.Unresolved)
	}
	if report.Links.Offered != 1 {
		t.Fatalf("links.offered = %d, want the 1 the file names", report.Links.Offered)
	}
}

// A file naming a company by its REGISTERED name links, and two companies
// sharing a name do not.
//
// Both arms in one case because they are the two halves of the same read: it
// matches display_name or legal_name, and it must stop at "more than one".
// Split, the first could pass against a read that matched everything.
func TestCSVImportResolvesALegalNameAndRefusesASharedOne(t *testing.T) {
	t.Parallel()
	e := setupImportApp(t)
	if status := e.Call(t, http.MethodPost, "/v1/companies",
		map[string]any{"source": "manual", "display_name": "Faraday", "legal_name": "Faraday Electrical AG"},
		nil, nil); status != http.StatusCreated {
		t.Fatalf("creating the company → %d, want 201", status)
	}
	if report := importOneEmployer(t, e, "Faraday Electrical AG"); len(report.Links.Unresolved) != 0 {
		t.Errorf("a file naming the company by its registered name did not link: %+v — the CRM may "+
			"hold either name and a migration spells whichever the old system did",
			report.Links.Unresolved)
	}

	// A second company wearing the first one's TRADING name. Which one employs
	// the contact is a question only a human can answer.
	if status := e.Call(t, http.MethodPost, "/v1/companies",
		map[string]any{"source": "manual", "display_name": "Faraday", "legal_name": "Faraday Holdings SE"},
		nil, nil); status != http.StatusCreated {
		t.Fatalf("creating the second company → %d, want 201", status)
	}
	report := importOneEmployer(t, e, "Faraday")
	if len(report.Links.Unresolved) != 1 {
		t.Fatalf("links = %+v, want the shared name reported unresolved rather than linked to "+
			"whichever company the read happened to see first", report.Links)
	}
	if !strings.Contains(strings.ToLower(report.Links.Unresolved[0].Reason), "several companies") {
		t.Errorf("reason = %q, want it to say the name is shared — a contact told 'not found' "+
			"would go and create a third Faraday", report.Links.Unresolved[0].Reason)
	}
}

// importOneEmployer runs a one-row contact file naming `company` as the
// employer and answers the dry run's report.
func importOneEmployer(t *testing.T, e *apptest.AppEnv, company string) importReportDTO {
	t.Helper()
	contacts := "Email,Full Name,Company\nada" + strings.ToLower(strings.Fields(company)[0]) +
		"@x.test,Ada Lovelace," + company + "\n"
	profile, status := importjobtest.UploadCSV(t, e, "contact", contacts)
	if status != http.StatusOK {
		t.Fatalf("upload → %d, want 200", status)
	}
	run, runStatus := importjobtest.CreateRunWithMapping(t, e, "contact", profile.SourceRef, map[string]string{
		"Email": "email", "Full Name": "full_name", "Company": "company_name",
	})
	if runStatus != http.StatusAccepted {
		t.Fatalf("create run → %d, want 202", runStatus)
	}
	var report importReportDTO
	if s := e.Call(t, http.MethodGet, "/v1/imports/"+run.ID+"/report", nil, nil, &report); s != http.StatusOK {
		t.Fatalf("report → %d, want 200", s)
	}
	return report
}

// Undoing a run that UPDATED a contact tells the caller what it did not
// reverse.
//
// Undo archives the rows a run created, which is what its own contract says.
// A second run correcting an address the first one landed creates nothing, so
// undo has nothing to archive and the corrected value stays.
//
// The run was still reported as undone. Somebody undoing a wrong correction was
// told it had been taken back while it stood.
func TestUndoingAnUpdateOnlyRunSaysWhatItDidNotReverse(t *testing.T) {
	t.Parallel()
	e := setupImportApp(t)
	mapping := map[string]string{"Email": "email", "Full Name": "full_name", "Title": "title"}

	const firstFile = "Email,Full Name,Title\nada@lovelace.example,Ada Lovelace,Old title\n"
	first, status := importjobtest.UploadCSV(t, e, "contact", firstFile)
	if status != http.StatusOK {
		t.Fatalf("upload → %d, want 200", status)
	}
	run, runStatus := importjobtest.CreateRunWithMapping(t, e, "contact", first.SourceRef, mapping)
	if runStatus != http.StatusAccepted {
		t.Fatalf("create run → %d, want 202", runStatus)
	}
	if s := importCall(t, e, run.ID, "approve", nil, nil); s != http.StatusAccepted {
		t.Fatalf("approve → %d, want 202", s)
	}

	// The same address, a new title: an update, and the run creates nothing.
	const correction = "Email,Full Name,Title\nada@lovelace.example,Ada Lovelace,New title\n"
	second, secondStatus := importjobtest.UploadCSV(t, e, "contact", correction)
	if secondStatus != http.StatusOK {
		t.Fatalf("second upload → %d, want 200", secondStatus)
	}
	rerun, rerunStatus := importjobtest.CreateRunWithMapping(t, e, "contact", second.SourceRef, mapping)
	if rerunStatus != http.StatusAccepted {
		t.Fatalf("create re-run → %d, want 202", rerunStatus)
	}
	if s := importCall(t, e, rerun.ID, "approve", nil, nil); s != http.StatusAccepted {
		t.Fatalf("approve the correction → %d, want 202", s)
	}
	if got := contactTitle(t, e, "ada@lovelace.example"); got != "New title" {
		t.Fatalf("title after the correction = %q, want New title", got)
	}
	// The premise this rests on: the run itself says it corrected one record.
	var ran importReportDTO
	if s := e.Call(t, http.MethodGet, "/v1/imports/"+rerun.ID+"/report", nil, nil, &ran); s != http.StatusOK {
		t.Fatalf("report → %d, want 200", s)
	}
	if ran.Disposition.Updated != 1 || ran.Disposition.Created != 0 {
		t.Fatalf("the correcting run reports %+v, want 1 update and no creation", ran.Disposition)
	}

	if s := importCall(t, e, rerun.ID, "undo", nil, nil); s != http.StatusAccepted {
		t.Fatalf("undo → %d, want 202", s)
	}
	// The undo endpoint answers with the run; the reversal's own report is
	// served beside the import report, which is where a reader finds it.
	var after importReportWithUndoDTO
	if s := e.Call(t, http.MethodGet, "/v1/imports/"+rerun.ID+"/report", nil, nil, &after); s != http.StatusOK {
		t.Fatalf("report after undo → %d, want 200", s)
	}
	if after.Undo == nil {
		t.Fatalf("the run reports no reversal after being undone: %+v", after)
	}
	// The run reversed nothing, because it created nothing. The report has to
	// carry that, so a reader is not told the correction was taken back.
	if after.Undo.ReversedCount != 0 {
		t.Errorf("reversed_count = %d, want 0: the run created nothing to archive", after.Undo.ReversedCount)
	}
	if after.Undo.UpdatesNotReversed != 1 {
		t.Errorf("updates_not_reversed = %d, want 1: the run corrected one contact and undo left it corrected",
			after.Undo.UpdatesNotReversed)
	}
	if got := contactTitle(t, e, "ada@lovelace.example"); got != "New title" {
		t.Errorf("title after undo = %q: undo archives what a run created and restores no value, "+
			"so this is what the report must admit to", got)
	}
}

// contactTitle reads one imported contact's title through the API.
func contactTitle(t *testing.T, e *apptest.AppEnv, email string) string {
	t.Helper()
	var contacts struct {
		Data []AnyMap `json:"data"`
	}
	if status := e.Call(t, http.MethodGet, "/v1/contacts?limit=100", nil, nil, &contacts); status != http.StatusOK {
		t.Fatalf("GET /v1/contacts → %d, want 200", status)
	}
	for _, c := range contacts.Data {
		if c["primary_email"] == email || c["email"] == email {
			if title, ok := c["title"].(string); ok {
				return title
			}
			return ""
		}
	}
	t.Fatalf("no imported contact carries the address %s", email)
	return ""
}

// A file whose contacts an undone import made can be staged and run again. The
// undo archived them, so their addresses are free to be created once more.
func TestAnUndoneImportCanBeStagedAndRunAgain(t *testing.T) {
	t.Parallel()
	e := setupImportApp(t)
	mapping := map[string]string{"Email": "email", "Full Name": "full_name", "Title": "title"}
	const file = "Email,Full Name,Title\nada@lovelace.example,Ada Lovelace,Analyst\n"

	first, status := importjobtest.UploadCSV(t, e, "contact", file)
	if status != http.StatusOK {
		t.Fatalf("upload → %d, want 200", status)
	}
	run, runStatus := importjobtest.CreateRunWithMapping(t, e, "contact", first.SourceRef, mapping)
	if runStatus != http.StatusAccepted {
		t.Fatalf("create run → %d, want 202", runStatus)
	}
	if s := importCall(t, e, run.ID, "approve", nil, nil); s != http.StatusAccepted {
		t.Fatalf("approve → %d, want 202", s)
	}
	if s := importCall(t, e, run.ID, "undo", nil, nil); s != http.StatusAccepted {
		t.Fatalf("undo → %d, want 202", s)
	}

	again, status := importjobtest.UploadCSV(t, e, "contact", file)
	if status != http.StatusOK {
		t.Fatalf("second upload → %d, want 200", status)
	}
	rerun, rerunStatus := importjobtest.CreateRunWithMapping(t, e, "contact", again.SourceRef, mapping)
	if rerunStatus != http.StatusAccepted {
		t.Fatalf("staging the file again → %d, want 202", rerunStatus)
	}
	if s := importCall(t, e, rerun.ID, "approve", nil, nil); s != http.StatusAccepted {
		t.Fatalf("approve the second run → %d, want 202", s)
	}
	if got := importedContactCount(t, e); got != 1 {
		t.Fatalf("contacts after the second run = %d, want 1", got)
	}
}

// A Latin-1 file is refused at the upload with a 422 that names the file.
func TestUploadRefusesAFileThatIsNotUTF8(t *testing.T) {
	t.Parallel()
	e := setupImportApp(t)
	latin1 := "Email,Full Name\nrene@example.test,Ren\xe9 Dupont\n"

	status, refusals := uploadRefusal(t, e, "contact", latin1)
	if status != http.StatusUnprocessableEntity {
		t.Fatalf("upload of a Latin-1 file → %d, want 422", status)
	}
	if len(refusals) != 1 || refusals[0].Code != "not_utf8" || refusals[0].Field != "file" {
		t.Fatalf("refusals = %+v, want one not_utf8 on file", refusals)
	}
}

// A row whose address belongs to a sending system names no contact. The dry run
// skips it with its reason, and the commit skips the same row. The report a
// reader approves is the one the import carries out.
func TestCSVImportSkipsARowWithASendingSystemsAddressInPreviewAndCommit(t *testing.T) {
	t.Parallel()
	e := setupImportApp(t)
	contactsBefore := importedContactCount(t, e)
	const file = "Email,Full Name,First Name,Last Name\n" +
		"signing-noreply@machine-import.example,Signing-Noreply,Contact,A\n" +
		"ada@machine-import.example,Signing-Noreply,Ada,Lovelace\n"

	profile, status := importjobtest.UploadCSV(t, e, "contact", file)
	if status != http.StatusOK {
		t.Fatalf("upload → %d, want 200", status)
	}
	run, runStatus := importjobtest.CreateRunWithMapping(t, e, "contact", profile.SourceRef,
		map[string]string{"Email": "email", "Full Name": "full_name", "First Name": "first_name", "Last Name": "last_name"})
	if runStatus != http.StatusAccepted {
		t.Fatalf("create run → %d, want 202", runStatus)
	}
	var report struct {
		Disposition importDispositionDTO `json:"disposition"`
		Issues      []struct {
			Line       int    `json:"line"`
			ReasonCode string `json:"reason_code"`
		} `json:"issues"`
	}
	if status := e.Call(t, http.MethodGet, "/v1/imports/"+run.ID+"/report", nil, nil, &report); status != http.StatusOK {
		t.Fatalf("report → %d, want 200", status)
	}
	if report.Disposition.Created != 1 || report.Disposition.Skipped != 1 {
		t.Fatalf("preview = %+v, want 1 created and 1 skipped", report.Disposition)
	}
	if len(report.Issues) != 1 || report.Issues[0].ReasonCode != "email_names_no_contact" {
		t.Fatalf("issues = %+v, want the one row skipped as email_names_no_contact", report.Issues)
	}

	var approved importjobtest.Run
	if status := importCall(t, e, run.ID, "approve", nil, &approved); status != http.StatusAccepted {
		t.Fatalf("approve → %d, want 202", status)
	}
	if got := importedContactCount(t, e); got != contactsBefore+1 {
		t.Fatalf("contacts = %d, was %d; want the one human row created", got, contactsBefore)
	}
	var committed struct {
		Disposition importDispositionDTO `json:"disposition"`
	}
	if status := e.Call(t, http.MethodGet, "/v1/imports/"+run.ID+"/report", nil, nil, &committed); status != http.StatusOK {
		t.Fatalf("committed report → %d, want 200", status)
	}
	if committed.Disposition.Created != 1 || committed.Disposition.Skipped != 1 {
		t.Fatalf("commit = %+v, want what the preview promised", committed.Disposition)
	}
	var listed struct {
		Data []struct {
			FullName string `json:"full_name"`
		} `json:"data"`
	}
	if status := e.Call(t, http.MethodGet, "/v1/contacts?limit=100", nil, nil, &listed); status != http.StatusOK {
		t.Fatalf("list → %d", status)
	}
	names := map[string]bool{}
	for _, c := range listed.Data {
		names[c.FullName] = true
	}
	if !names["Ada Lovelace"] || names["Signing-Noreply"] {
		t.Errorf("imported names = %v, want Ada Lovelace named from her name parts and no Signing-Noreply", names)
	}
}
