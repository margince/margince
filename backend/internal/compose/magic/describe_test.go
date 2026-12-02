// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package magic

import (
	"context"
	"fmt"
	"reflect"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// unmasked is the receipt's field mask for a reader nothing is withheld from,
// built the way the service builds it. These tests are about the sentence a row
// becomes; what a masked reader sees of its images is
// TestAReceiptLineWithholdsWhatTheReaderMayNotSee.
func unmasked(t *testing.T) imageMask {
	t.Helper()
	mask, err := newImageMask(principal.WithActor(context.Background(), principal.Principal{Type: principal.PrincipalSystem}))
	if err != nil {
		t.Fatalf("building the receipt's field mask: %v", err)
	}
	return mask
}

// auditRow is one machine update of a contact named Anna Keller.
func auditRow(actor, before, after, evidence string, at time.Time) entry {
	name := "Anna Keller"
	e := entry{
		ID: ids.NewV7(), OccurredAt: at, Action: actionUpdate, EntityType: "contact",
		EntityID: ids.NewV7(), ActorType: "system", ActorID: actor, Label: &name,
	}
	if before != "" {
		e.Before = []byte(before)
	}
	if after != "" {
		e.After = []byte(after)
	}
	if evidence != "" {
		e.Evidence = []byte(evidence)
	}
	return e
}

// companyRow is one update of a company by the site-reading agent.
func companyRow(before, after, evidence string, at time.Time) entry {
	e := auditRow("agent:deepread", before, after, evidence, at)
	e.EntityType = typeCompany
	return e
}

// Mail filed under a contact reads as that, says why, and names the job.
func TestAMailFilingSaysWhatItDidAndWhy(t *testing.T) {
	line, _, ok := lineOf(unmasked(t), auditRow("link-reconcile", "", `{"cohort_linked": 0, "cohort_promoted": 1}`, "", time.Now()))
	if !ok {
		t.Fatal("a mail filing was not shown")
	}
	if line.Summary.Key != "magic.action.mail_filed" || line.Reason == nil || line.Reason.Key != "magic.why.mail_filed" {
		t.Fatalf("summary %q reason %v, want the mail-filing sentence and its reason", line.Summary.Key, line.Reason)
	}
	if line.Actor.Label == nil || line.Actor.Label.Key != "magic.by.mail_filing" {
		t.Fatalf("actor label %v, want the mail-filing job", line.Actor.Label)
	}
	if line.Entity == nil || line.Entity.Label == nil || *line.Entity.Label != "Anna Keller" {
		t.Fatal("the line does not name the contact")
	}
}

// An enrichment names the fields it changed and the page it read them on.
func TestAFieldChangeNamesTheFieldsAndTheSource(t *testing.T) {
	line, _, ok := lineOf(unmasked(t), auditRow("agent:deepread",
		`{"first_name": null, "title": null}`, `{"first_name": "Lea", "title": "Counsel"}`,
		`{"source": "site_read", "source_ref": "site_read:https://www.studiolegal.de/de/team"}`, time.Now()))
	if !ok {
		t.Fatal("a field change was not shown")
	}
	if line.Summary.Key != "magic.action.fields_changed" || (*line.Summary.Values)["fields"] != "first name, title" {
		t.Fatalf("summary %q values %v, want the changed fields", line.Summary.Key, line.Summary.Values)
	}
	if line.Reason == nil || line.Reason.Key != "magic.why.site_read" || (*line.Reason.Values)["site"] != "studiolegal.de" {
		t.Fatalf("reason %v, want the site it was read on", line.Reason)
	}
}

// An agent's change says why in the agent's own words, the reason it had to
// give for the write.
func TestAnAgentsFieldChangeGivesTheReasonItStated(t *testing.T) {
	line, _, ok := lineOf(unmasked(t), auditRow("agent:deepread",
		`{"title": "Analyst"}`, `{"title": "CTO"}`,
		`{"stated_reason": "Her signature on 14 Nov names her CTO."}`, clocktest.Now(t)))
	if !ok {
		t.Fatal("a field change was not shown")
	}
	if line.Reason == nil || line.Reason.Key != "magic.why.stated" || (*line.Reason.Values)["why"] != "Her signature on 14 Nov names her CTO." {
		t.Fatalf("reason %v, want the reason the agent gave", line.Reason)
	}
}

// The website reader records the page it read as source_url, which is the
// shape every live row carries.
func TestASiteReadNamesTheSiteItRecordedAsSourceURL(t *testing.T) {
	line, _, ok := lineOf(unmasked(t), companyRow(
		`{"industry": null}`, `{"industry": "Legal services"}`,
		`{"source": "site_read", "source_url": "https://www.studiolegal.de/de/about"}`, time.Now()))
	if !ok {
		t.Fatal("a site read was not shown")
	}
	if line.Reason == nil || line.Reason.Key != "magic.why.site_read" || (*line.Reason.Values)["site"] != "studiolegal.de" {
		t.Fatalf("reason %v, want the site it was read on", line.Reason)
	}
}

// A logo row records the IMAGE's address, often on a CDN; naming that host as
// the site would be wrong, so the reason says the company's website instead.
func TestALogoReadDoesNotNameTheImageHostAsTheSite(t *testing.T) {
	logo := "https://cdn.prod.website-files.com/66ded54b/webclip.png"
	line, _, ok := lineOf(unmasked(t), companyRow(
		`{"industry": null, "logo": null}`, `{"industry": "Legal services", "logo": "`+logo+`"}`,
		`{"source": "site_read", "source_url": "`+logo+`"}`, time.Now()))
	if !ok {
		t.Fatal("a logo read was not shown")
	}
	if line.Reason == nil || line.Reason.Key != "magic.why.site_read_unnamed" || line.Reason.Values != nil {
		t.Fatalf("reason %v, want the unnamed website reason", line.Reason)
	}
}

// One website reader run over many companies is one line, and that line does
// not name one company's site as the source for all of them.
func TestASiteReadOverManyRecordsIsOneLineWithoutOneSite(t *testing.T) {
	now := time.Now()
	var entries []entry
	for i, site := range []string{"https://a.example/about", "https://b.example/about", "https://c.example/logo.png"} {
		after := `{"industry": "Software"}`
		entries = append(entries, companyRow(`{"industry": null}`, after,
			`{"source": "site_read", "source_url": "`+site+`"}`, now.Add(-time.Duration(i)*time.Second)))
	}
	lines, _ := linesOf(unmasked(t), entries, nil, 100)
	var industry []int
	for i, l := range lines {
		if (*l.Summary.Values)["fields"] == "industry" {
			industry = append(industry, i)
		}
	}
	if len(industry) != 1 {
		t.Fatalf("got %d industry lines, want the three page reads folded into one", len(industry))
	}
	l := lines[industry[0]]
	if l.Count == nil || *l.Count != 3 || l.Reason == nil || l.Reason.Key != "magic.why.site_read_each" {
		t.Fatalf("count %v reason %v, want 3 records read on each company's own website", l.Count, l.Reason)
	}
}

// One record read from two sites names neither, rather than the newer alone.
func TestOneRecordReadFromTwoSitesNamesNeither(t *testing.T) {
	now := time.Now()
	first := companyRow(`{"industry": null}`, `{"industry": "Software"}`,
		`{"source": "site_read", "source_url": "https://a.example/about"}`, now)
	second := first
	second.ID = ids.NewV7()
	second.OccurredAt = now.Add(-time.Minute)
	second.Evidence = []byte(`{"source": "site_read", "source_url": "https://b.example/about"}`)
	lines, _ := linesOf(unmasked(t), []entry{first, second}, nil, 100)
	if len(lines) != 1 || lines[0].Reason == nil || lines[0].Reason.Key != "magic.why.site_read_unnamed" {
		t.Fatalf("got %d lines, reason %v; want one line naming no single site", len(lines), lines[0].Reason)
	}
}

// A website field whose value IS the page read still names that site: only
// the logo's address is an image rather than a page.
func TestAWebsiteReadThatWritesTheWebsiteNamesTheSite(t *testing.T) {
	site := "https://www.studiolegal.de"
	line, _, ok := lineOf(unmasked(t), companyRow(
		`{"website": null, "industry": null}`, `{"website": "`+site+`", "industry": "Legal services"}`,
		`{"source": "site_read", "source_url": "`+site+`"}`, time.Now()))
	if !ok || line.Reason == nil || line.Reason.Key != "magic.why.site_read" || (*line.Reason.Values)["site"] != "studiolegal.de" {
		t.Fatalf("reason %v, want the site it was read on", line.Reason)
	}
}

// The mail reader's reply sorting is bookkeeping, not a change to report.
func TestTheMailReadersReplySortingIsNotShown(t *testing.T) {
	e := auditRow("system:owed_verdict", `{"owed_verdict": null, "owed_verdict_ruleset": null}`,
		`{"owed_verdict": "informs_us", "owed_verdict_ruleset": "prompts-82e2"}`, "", time.Now())
	e.EntityType = "activity"
	if _, _, ok := lineOf(unmasked(t), e); ok {
		t.Fatal(`the mail reader's reply sorting was shown as "Changed owed verdict"`)
	}
}

// An update that moved nothing a reader cares about is not a line.
func TestAnUpdateThatSaysNothingIsNotShown(t *testing.T) {
	for _, e := range []entry{
		auditRow("system", "", "", "", time.Now()),
		auditRow("agent:knowledge-ingest", `{"chunk_count": 0}`, `{"chunk_count": 25}`, "", time.Now()),
		auditRow("system", `{"stage": "a"}`, `{"stage": "a"}`, "", time.Now()),
	} {
		if _, _, ok := lineOf(unmasked(t), e); ok {
			t.Errorf("%s %s after=%s was shown; it changed nothing a reader can use", e.ActorID, e.Action, e.After)
		}
	}
}

// One job doing one thing to many records is one line with a count, counted
// over every row read rather than over the page's line limit.
func TestOneJobOnManyRecordsIsOneLineWithACount(t *testing.T) {
	now := time.Now()
	var entries []entry
	for i := range 250 {
		entries = append(entries, auditRow("link-reconcile", "", `{"cohort_linked": 1, "cohort_promoted": 0}`, "",
			now.Add(-time.Duration(i)*time.Second)))
	}
	entries = append(entries, auditRow("system", "", "", "", now))
	lines, housekeeping := linesOf(unmasked(t), entries, nil, 100)
	if len(lines) != 1 {
		t.Fatalf("got %d lines, want the job folded into one", len(lines))
	}
	if lines[0].Count == nil || *lines[0].Count != 250 {
		t.Fatalf("count %v, want 250 — every row of the job, not the page limit", lines[0].Count)
	}
	if housekeeping != 1 {
		t.Fatalf("housekeeping %d, want the one row that said nothing counted", housekeeping)
	}
}

// Two passes of one job over the same record count that record once.
func TestAGroupCountsRecordsNotAuditRows(t *testing.T) {
	now := time.Now()
	first := auditRow("link-reconcile", "", `{"cohort_linked": 1, "cohort_promoted": 0}`, "", now)
	again := first
	again.ID = ids.NewV7()
	again.OccurredAt = now.Add(-time.Minute)
	other := auditRow("link-reconcile", "", `{"cohort_linked": 1, "cohort_promoted": 0}`, "", now.Add(-2*time.Minute))
	lines, _ := linesOf(unmasked(t), []entry{first, again, other}, nil, 100)
	if len(lines) != 1 || lines[0].Count == nil || *lines[0].Count != 2 {
		t.Fatalf("got %d lines with count %v, want one line counting the two distinct records", len(lines), lines[0].Count)
	}
}

// A line drawn from a read that was cut short says its count is a floor.
//
// The grouping sees only the rows the read returned, so a job over more records
// than readCap is reported at the cap. Left unqualified the receipt states a
// number it cannot know, and the direction of the error is the bad one: it
// understates how far a machine went.
func TestALineFromACutReadSaysItsCountIsAFloor(t *testing.T) {
	first := auditRow("agent:deepread", "", `{"cohort_linked": 0, "cohort_promoted": 1}`, "", time.Now())
	second := auditRow("agent:deepread", "", `{"cohort_linked": 0, "cohort_promoted": 1}`, "", time.Now().Add(-time.Minute))

	lines, _ := linesOf(unmasked(t), []entry{first, second}, map[string]bool{"contact": true}, 100)
	if len(lines) != 1 {
		t.Fatalf("got %d lines, want the two rows folded into one", len(lines))
	}
	if lines[0].CountIsFloor == nil || !*lines[0].CountIsFloor {
		t.Error("a line from a contact read that hit its cap does not say its count is a floor")
	}
}

// A line from a read that came back short states its count flat, so the floor
// flag cannot be something every receipt carries.
func TestALineFromACompleteReadStatesItsCountFlat(t *testing.T) {
	first := auditRow("agent:deepread", "", `{"cohort_linked": 0, "cohort_promoted": 1}`, "", time.Now())
	second := auditRow("agent:deepread", "", `{"cohort_linked": 0, "cohort_promoted": 1}`, "", time.Now().Add(-time.Minute))

	lines, _ := linesOf(unmasked(t), []entry{first, second}, map[string]bool{"deal": true}, 100)
	if len(lines) != 1 {
		t.Fatalf("got %d lines, want the two rows folded into one", len(lines))
	}
	if lines[0].CountIsFloor != nil {
		t.Errorf("a line from an uncut contact read claims its count is a floor; only the deal arm was cut")
	}
}

func TestForecastCorrectionExplainsReviewWithoutRepeatingPrivateBasis(t *testing.T) {
	row := auditRow("system:close-date", `{"win_probability_override":90}`, `{"win_probability_override":45}`,
		`{"close_date_correction":"downgrade_and_review","basis":"Restricted correspondence"}`, whenStaged)
	row.EntityType = typeDeal
	line, _, ok := lineOf(unmasked(t), row)
	if !ok || line.Summary.Key != "magic.action.forecast_changed" || line.Reason == nil || line.Reason.Key != "magic.why.forecast_review" || line.Reason.Values != nil {
		t.Fatalf("forecast reason = %+v, admitted = %v", line.Reason, ok)
	}
	changes := changesOf(row)
	if len(changes) != 1 || changes[0].Field != "win_probability_override" || fmt.Sprint(changes[0].Before) != "90" || fmt.Sprint(changes[0].After) != "45" {
		t.Fatalf("forecast changes = %+v", changes)
	}
}

func TestUnknownForecastEvidenceKeepsTheActualFieldChange(t *testing.T) {
	for _, evidence := range []string{
		`{"close_date_correction":true}`,
		`{"close_date_correction":"unknown_action"}`,
	} {
		row := auditRow("system:close-date", `{"win_probability_override":90}`, `{"win_probability_override":45}`, evidence, whenStaged)
		row.EntityType = typeDeal
		line, _, ok := lineOf(unmasked(t), row)
		if !ok || line.Summary.Key != "magic.action.fields_changed" || line.Reason != nil {
			t.Fatalf("evidence %s: summary=%+v reason=%+v admitted=%v", evidence, line.Summary, line.Reason, ok)
		}
	}
}

func TestReceiptOmitsInternalFieldsFromSummaryAndDetails(t *testing.T) {
	for _, after := range []string{
		`{"reply_verdict":"needs_reply"}`,
		`{"commitment_admission":{"status":"admitted"}}`,
		`{"task_activity_id":"internal-link"}`,
	} {
		row := auditRow("system:owed_verdict", "", after, "", whenStaged)
		if _, ok := describe(row); ok || len(changesOf(row)) != 0 {
			t.Fatalf("internal update was described: %s", after)
		}
	}
	row := auditRow("system:owed_verdict", `{"title":"Old"}`,
		`{"title":"New","reply_verdict":"needs_reply","task_activity_id":"internal-link","commitment_admission":{"status":"admitted"}}`, "", whenStaged)
	description, ok := describe(row)
	if !ok || description.summary.Values == nil || (*description.summary.Values)["fields"] != "title" {
		t.Fatalf("business change missing or internal names exposed: %+v", description)
	}
	changes := changesOf(row)
	if len(changes) != 1 || changes[0].Field != "title" || changes[0].After != "New" {
		t.Fatalf("business change detail = %+v", changes)
	}
}

func TestForecastReceiptUsesOnlyRecordedNumericBasis(t *testing.T) {
	for _, action := range []string{"auto_apply", "provisional_confirm"} {
		evidence := `{"close_date_correction":"` + action + `","close_date_sample_count":24,"close_date_median_stage_days":12.5,"close_date_remaining_stages":2}`
		reason := forecastCorrectionReason(objectOf([]byte(evidence)))
		if reason == nil || reason.Key != "magic.why.forecast_date_basis" || reason.Values == nil {
			t.Fatalf("numeric basis not described: %+v", reason)
		}
		values := *reason.Values
		if values["sample_count"] != "24" || values["median_days"] != "12.5" || values["remaining_stages"] != "2" {
			t.Fatalf("invented or missing basis: %v", values)
		}
	}
	for _, basis := range []string{
		`{}`, `{"close_date_sample_count":24}`,
		`{"close_date_sample_count":19,"close_date_median_stage_days":12,"close_date_remaining_stages":2}`,
		`{"close_date_sample_count":24,"close_date_median_stage_days":0,"close_date_remaining_stages":2}`,
		`{"close_date_sample_count":"24","close_date_median_stage_days":12,"close_date_remaining_stages":2}`,
		`{"close_date_sample_count":24,"close_date_median_stage_days":12,"close_date_remaining_stages":1.5}`,
	} {
		reason := forecastDateReason(objectOf([]byte(basis)))
		if reason.Key != "magic.why.forecast_date" || reason.Values != nil {
			t.Fatalf("unrecorded basis invented from %s: %+v", basis, reason)
		}
	}
}

// The arms read a row's images only when it is an update. No other admitted
// action may need them to say what it did or to fold with its job's rows.
func TestOnlyAnUpdateNeedsItsImagesToBeDescribedAndGrouped(t *testing.T) {
	types := []string{typeDeal, typeCompany, typeContact, typeLead, typeProject, typeActivity}
	for action := range admitted {
		if action == actionUpdate {
			continue
		}
		for _, entityType := range types {
			read := entry{
				Action: action, EntityType: entityType, ActorID: "agent:enrich",
				Before: []byte(`{"next_step": "Qualify"}`), After: []byte(`{"next_step": "Propose"}`),
			}
			unread := read
			unread.Before, unread.After = nil, nil
			withImages, describedWith := describeEntry(read)
			without, describedWithout := describeEntry(unread)
			if describedWith != describedWithout || !reflect.DeepEqual(withImages, without) {
				t.Errorf("%s on %s: described %v %+v with images, %v %+v without",
					action, entityType, describedWith, withImages, describedWithout, without)
			}
			keyWith, _ := groupKeyOf(read)
			keyWithout, _ := groupKeyOf(unread)
			if keyWith != keyWithout {
				t.Errorf("%s on %s groups as %q with images and %q without", action, entityType, keyWith, keyWithout)
			}
		}
	}
}

// A saved activity is named by its kind; an unknown kind keeps the general sentence.
func TestACreatedActivityIsNamedByItsKind(t *testing.T) {
	for kind, want := range map[string]string{
		"email":   "magic.action.create_activity_email",
		"meeting": "magic.action.create_activity_meeting",
		"fax":     "magic.action.create_activity",
	} {
		row := auditRow("connector:gmail", "", "", "", whenStaged)
		row.Action, row.EntityType, row.ActivityKind = actionCreate, typeActivity, &kind
		if d, ok := describe(row); !ok || d.summary.Key != want {
			t.Errorf("%s: summary = %q (described %v), want %q", kind, d.summary.Key, ok, want)
		}
	}
}

// A change that is one action reads as that action, never as its field names.
func TestAPlainChangeReadsAsOneAction(t *testing.T) {
	for name, tc := range map[string]struct{ before, after, want string }{
		"a calendar guest sync": {
			`{"guests_added": null, "guest_links_added": null}`, `{"guests_added": 2, "guest_links_added": 1}`,
			"magic.action.guests_synced_from_calendar",
		},
		"a task marked done":     {`{"is_done": false}`, `{"is_done": true}`, "magic.action.task_done"},
		"a task reopened":        {`{"is_done": true}`, `{"is_done": false}`, "magic.action.task_reopened"},
		"guests and a title":     {`{"guests_added": null, "subject": "A"}`, `{"guests_added": 1, "subject": "B"}`, "magic.action.fields_changed"},
		"done and a due date":    {`{"is_done": false, "due_at": null}`, `{"is_done": true, "due_at": "2026-12-01"}`, "magic.action.task_done_fields_changed"},
		"done and a subject":     {`{"is_done": false, "subject": "A"}`, `{"is_done": true, "subject": "B"}`, "magic.action.task_done_fields_changed"},
		"reopened and a subject": {`{"is_done": true, "subject": "A"}`, `{"is_done": false, "subject": "B"}`, "magic.action.task_reopened_fields_changed"},
		"a subject alone":        {`{"subject": "A"}`, `{"subject": "B"}`, "magic.action.fields_changed"},
	} {
		t.Run(name, func(t *testing.T) {
			row := auditRow("system:calendar", tc.before, tc.after, `{}`, clocktest.Now(t))
			row.EntityType = typeActivity
			line, _, ok := lineOf(unmasked(t), row)
			if !ok {
				t.Fatal("the change was not shown")
			}
			if line.Summary.Key != tc.want {
				t.Errorf("summary %q, want %q", line.Summary.Key, tc.want)
			}
		})
	}
}

// A completion written with other fields names only the other fields.
func TestACompletionWithOtherFieldsListsOnlyTheOthers(t *testing.T) {
	row := auditRow("agent:triage", `{"is_done": false, "subject": "A", "due_at": null}`,
		`{"is_done": true, "subject": "B", "due_at": "2026-12-01"}`, `{}`, clocktest.Now(t))
	row.EntityType = typeActivity
	line, _, ok := lineOf(unmasked(t), row)
	if !ok || line.Summary.Values == nil {
		t.Fatal("the change was not shown with values")
	}
	if got := (*line.Summary.Values)["fields"]; got != "due at, subject" {
		t.Errorf("fields %q, want %q", got, "due at, subject")
	}
}
