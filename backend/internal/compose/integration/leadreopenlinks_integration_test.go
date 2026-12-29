// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration

// The tags and Shortlists a disqualification takes off a lead, and what each way
// back puts on it again.

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/integration/apptest"
	"github.com/margince/margince/backend/internal/compose/integration/importjobtest"
)

// linksOf is every tag and Shortlist of a record, with who put it there, when
// and the member's note.
func linksOf(t *testing.T, e *apptest.AppEnv, id string) string {
	t.Helper()
	var links string
	if err := e.Owner.QueryRow(context.Background(), `
		SELECT jsonb_build_object(
		  'tags', (SELECT jsonb_agg(jsonb_build_array(t.name, g.assigned_by, g.assigned_by_kind, g.assigned_at) ORDER BY t.name)
		             FROM taggable g JOIN tag t ON t.id = g.tag_id WHERE g.entity_id = $1),
		  'lists', (SELECT jsonb_agg(jsonb_build_array(l.name, m.added_by, m.created_at, m.note) ORDER BY l.name)
		              FROM list_member m JOIN list l ON l.id = m.list_id WHERE m.entity_id = $1))::text`, id).Scan(&links); err != nil {
		t.Fatalf("reading the tags and lists of %s: %v", id, err)
	}
	return links
}

const shortlistNote = "met at the fair"

const noLinks = `{"tags": null, "lists": null}`

func tagNamesOf(t *testing.T, e *apptest.AppEnv, id string) string {
	t.Helper()
	var names string
	if err := e.Owner.QueryRow(context.Background(), `
		SELECT coalesce(string_agg(t.name, ', ' ORDER BY t.name), '')
		  FROM taggable g JOIN tag t ON t.id = g.tag_id WHERE g.entity_id = $1`, id).Scan(&names); err != nil {
		t.Fatalf("reading the tags of %s: %v", id, err)
	}
	return names
}

type archiveEvidence struct {
	Redacted bool `json:"redacted"`
	Cascade  struct {
		Tags []struct {
			TagID string `json:"tag_id"`
		} `json:"tags"`
		Lists []struct {
			ListID string `json:"list_id"`
		} `json:"list_memberships"`
	} `json:"archive_cascade"`
	RestoresArchive string `json:"restores_archive"`
	LeftBehind      []struct {
		Kind string `json:"kind"`
		ID   string `json:"id"`
	} `json:"left_behind"`
}

// evidenceOf reads the evidence of the record's newest audit row of one action.
func evidenceOf(t *testing.T, e *apptest.AppEnv, id, action string) archiveEvidence {
	t.Helper()
	var raw []byte
	if err := e.Owner.QueryRow(context.Background(), `
		SELECT coalesce(evidence, '{}') FROM audit_log WHERE entity_id = $1 AND action = $2
		 ORDER BY occurred_at DESC, id DESC LIMIT 1`, id, action).Scan(&raw); err != nil {
		t.Fatalf("reading the %s row of %s: %v", action, id, err)
	}
	var evidence archiveEvidence
	if err := json.Unmarshal(raw, &evidence); err != nil {
		t.Fatalf("decoding the %s evidence %s: %v", action, raw, err)
	}
	return evidence
}

func tagRecord(t *testing.T, e *apptest.AppEnv, entityType, id, name string) string {
	t.Helper()
	tag := createdRecord(t, e, "/v1/tags", AnyMap{"name": name})
	mustCall(t, e, "POST", "/v1/tags/"+tag+"/apply", AnyMap{"entity_type": entityType, "entity_id": id}, http.StatusCreated, nil)
	return tag
}

func shortlistRecord(t *testing.T, e *apptest.AppEnv, entityType, id, name string) string {
	t.Helper()
	list := createdRecord(t, e, "/v1/lists", AnyMap{"name": name, "entity_type": entityType, "list_type": "static"})
	mustCall(t, e, "POST", "/v1/lists/"+list+"/members",
		AnyMap{"entity_type": entityType, "entity_id": id, "note": shortlistNote}, http.StatusCreated, nil)
	return list
}

func TestAReopenedLeadHasItsTagsAndShortlistsAsTheyWere(t *testing.T) {
	t.Parallel()
	e, _ := listsApp(t, true)
	lead := createQuickFindLead(t, e, "Anna Example", "Northwind Traders")
	tagRecord(t, e, "lead", lead, "Product A")
	shortlistRecord(t, e, "lead", lead, "Calls")
	before := linksOf(t, e, lead)

	mustCall(t, e, "DELETE", "/v1/leads/"+lead, AnyMap{}, http.StatusOK, nil)
	if got := linksOf(t, e, lead); got != noLinks {
		t.Fatalf("a disqualified lead still holds %s", got)
	}
	mustCall(t, e, "POST", "/v1/leads/"+lead+"/reopen", nil, http.StatusOK, nil)

	if got := linksOf(t, e, lead); got != before {
		t.Errorf("after the reopen the lead holds %s, want %s", got, before)
	}
	if left := evidenceOf(t, e, lead, "restore").LeftBehind; len(left) != 0 {
		t.Errorf("the restore row names %+v as left behind, want nothing", left)
	}
}

func TestATagAndAShortlistArchivedSinceStayOffAReopenedLead(t *testing.T) {
	t.Parallel()
	e, _ := listsApp(t, true)
	lead := createQuickFindLead(t, e, "Anna Example", "Northwind Traders")
	goneTag := tagRecord(t, e, "lead", lead, "Product A")
	tagRecord(t, e, "lead", lead, "Product B")
	goneList := shortlistRecord(t, e, "lead", lead, "Calls")
	mustCall(t, e, "DELETE", "/v1/leads/"+lead, AnyMap{}, http.StatusOK, nil)
	mustCall(t, e, "DELETE", "/v1/tags/"+goneTag, nil, http.StatusOK, nil)
	mustCall(t, e, "DELETE", "/v1/lists/"+goneList, nil, http.StatusOK, nil)

	mustCall(t, e, "POST", "/v1/leads/"+lead+"/reopen", nil, http.StatusOK, nil)

	if got := tagNamesOf(t, e, lead); got != "Product B" {
		t.Errorf("the reopened lead's tags = %q, want the live one alone", got)
	}
	left := map[string]string{}
	for _, one := range evidenceOf(t, e, lead, "restore").LeftBehind {
		left[one.Kind] = one.ID
	}
	if len(left) != 2 || left["tag"] != goneTag || left["list"] != goneList {
		t.Errorf("the restore row names %v as left behind, want tag %s and list %s", left, goneTag, goneList)
	}
	historyNamesKindsAlone(t, e, lead, goneTag, goneList, shortlistNote)
}

// historyNamesKindsAlone reads the lead's history as the History tab does. The
// restore entry names a list and a tag, and no entry holds any of the secrets.
func historyNamesKindsAlone(t *testing.T, e *apptest.AppEnv, lead string, secrets ...string) {
	t.Helper()
	var raw json.RawMessage
	mustCall(t, e, "GET", "/v1/records/lead/"+lead+"/history", nil, http.StatusOK, &raw)
	var page struct {
		Data []struct {
			Action     string `json:"action"`
			LeftBehind []struct {
				Kind string `json:"kind"`
			} `json:"left_behind"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &page); err != nil {
		t.Fatalf("decoding the history: %v", err)
	}
	restores := 0
	for _, entry := range page.Data {
		var kinds []string
		for _, left := range entry.LeftBehind {
			kinds = append(kinds, left.Kind)
		}
		slices.Sort(kinds)
		var want []string
		if entry.Action == "restore" {
			restores++
			want = []string{"list", "tag"}
		}
		if !slices.Equal(kinds, want) {
			t.Errorf("the history's %s entry names %v as left behind, want %v", entry.Action, kinds, want)
		}
	}
	if restores != 1 {
		t.Errorf("the history holds %d restore entries, want the reopen", restores)
	}
	for _, secret := range secrets {
		if strings.Contains(string(raw), secret) {
			t.Errorf("the history answers %q, which this read must not name", secret)
		}
	}
}

func TestAnErasedLeadReopensWithoutTheLinksItsClosureKept(t *testing.T) {
	t.Parallel()
	e, _ := listsApp(t, true)
	const address = "erased@northwind.example"
	lead := createdRecord(t, e, "/v1/leads", AnyMap{"full_name": "Anna Example", "email": address, "source": "manual"})
	tagRecord(t, e, "lead", lead, "Product A")
	shortlistRecord(t, e, "lead", lead, "Calls")
	mustCall(t, e, "DELETE", "/v1/leads/"+lead, AnyMap{}, http.StatusOK, nil)
	if kept := evidenceOf(t, e, lead, "archive").Cascade; len(kept.Tags) != 1 || len(kept.Lists) != 1 {
		t.Fatalf("premise: the closure keeps the tag and the list, got %+v", kept)
	}
	contact := createdRecord(t, e, "/v1/contacts", AnyMap{
		"full_name": "Anna Example", "source": "manual", "emails": []AnyMap{{"email": address, "email_type": "work", "is_primary": true}},
	})

	eraseBooker(t, e, contact)

	if kept := evidenceOf(t, e, lead, "archive"); !kept.Redacted || len(kept.Cascade.Tags)+len(kept.Cascade.Lists) != 0 {
		t.Errorf("the erasure left %+v on the lead's archive row", kept)
	}
	mustCall(t, e, "POST", "/v1/leads/"+lead+"/reopen", nil, http.StatusOK, nil)
	if got := linksOf(t, e, lead); got != noLinks {
		t.Errorf("a reopen from behind the erasure put back %s", got)
	}
}

func TestTheUndoOfNotInterestedPutsTheLeadsTagsBack(t *testing.T) {
	t.Parallel()
	a := newOutcomeApp(t)
	lead := a.ownedLead(AnyMap{"full_name": "Pat Prospect", "email": "pat@prospect.example", "source": "manual"})
	tagRecord(t, a.e, "lead", lead, "Product A")
	before := linksOf(t, a.e, lead)
	closed := a.mustOutcome(AnyMap{
		"item": AnyMap{"kind": "lead", "id": lead}, "outcome": "not_interested", "text": "No budget", "reason_id": a.noInterestReasonID(),
	})
	if got := linksOf(t, a.e, lead); got != noLinks {
		t.Fatalf("premise: the outcome takes the tag off, the lead holds %s", got)
	}

	a.undo(closed.Receipt)

	if got := linksOf(t, a.e, lead); got != before {
		t.Errorf("after the undo the lead holds %s, want %s", got, before)
	}
}

// importUnderTag imports one record under the run's own tag with one more tag
// from its row, undoes the run and answers the record.
func importUnderTag(t *testing.T, e *apptest.AppEnv, object, csv, tag string, mapping map[string]string) string {
	t.Helper()
	profile, _ := importjobtest.UploadCSV(t, e, object, csv)
	var run importjobtest.Run
	if status := importjobtest.CallTestRun(t, e, "/v1/imports", map[string]any{
		"connector": "csv", "object": object, "source_ref": profile.SourceRef, "mapping": mapping, "context_tag_id": tag,
	}, &run); status != http.StatusAccepted {
		t.Fatalf("create the %s run → %d, want 202", object, status)
	}
	approveAndRead(t, e, run.ID)
	var id string
	if err := e.Owner.QueryRow(context.Background(), `SELECT entity_id FROM taggable WHERE tag_id = $1`, tag).Scan(&id); err != nil {
		t.Fatalf("premise: the run files its %s under its tag: %v", object, err)
	}
	if got := tagNamesOf(t, e, id); got != "Batch, DACH" {
		t.Fatalf("premise: the imported %s holds the tags %q", object, got)
	}
	if status := importCall(t, e, run.ID, "undo", nil, nil); status != http.StatusAccepted {
		t.Fatalf("undo the %s run → %d, want 202", object, status)
	}
	if got := tagNamesOf(t, e, id); got != "" {
		t.Fatalf("premise: the undone %s holds no tag, got %q", object, got)
	}
	return id
}

func TestARecordBackFromAnUndoneImportHasItsTagsButNotTheImports(t *testing.T) {
	t.Parallel()
	for object, of := range map[string]struct {
		csv     string
		mapping map[string]string
	}{
		"lead":    {"Name,Email,Tags\nAda Lead,ada@import.example,DACH\n", map[string]string{"Name": "full_name", "Email": "email", "Tags": "tags"}},
		"contact": {"Name,Email,Tags\nAda Contact,ada@import.example,DACH\n", map[string]string{"Name": "full_name", "Email": "email", "Tags": "tags"}},
		"company": {"Name,Tags\nImport GmbH,DACH\n", map[string]string{"Name": "display_name", "Tags": "tags"}},
	} {
		t.Run(object, func(t *testing.T) {
			t.Parallel()
			e := setupImportApp(t)
			batch := createdRecord(t, e, "/v1/tags", AnyMap{"name": "Batch"})
			id := importUnderTag(t, e, object, of.csv, batch, of.mapping)

			if object == "lead" {
				mustCall(t, e, "POST", "/v1/leads/"+id+"/reopen", nil, http.StatusOK, nil)
			} else {
				putArchivedRecordBack(t, e, object, id)
			}

			if got := tagNamesOf(t, e, id); got != "DACH" {
				t.Errorf("the restored %s holds the tags %q, want DACH alone", object, got)
			}
		})
	}
}

func putArchivedRecordBack(t *testing.T, e *apptest.AppEnv, entityType, id string) {
	t.Helper()
	var version int64
	if err := e.Owner.QueryRow(context.Background(),
		`SELECT version FROM `+pgx.Identifier{entityType}.Sanitize()+` WHERE id = $1`, id).Scan(&version); err != nil {
		t.Fatalf("reading the archived %s: %v", entityType, err)
	}
	for _, entry := range readHistory(t, e, entityType, id).Data {
		if entry.Action != "archive" {
			continue
		}
		if status, _ := restore(t, e, entityType, id, entry.ID, version); status != http.StatusOK {
			t.Fatalf("putting the %s back → %d, want 200", entityType, status)
		}
		return
	}
	t.Fatalf("the %s's history has no archive entry", entityType)
}

func TestAProjectsArchiveNamesTheTagsAndShortlistsItDropped(t *testing.T) {
	t.Parallel()
	e, _ := listsApp(t, true)
	company := createdRecord(t, e, "/v1/companies", AnyMap{"display_name": "Northwind Traders", "source": "manual"})
	project := createdRecord(t, e, "/v1/projects", AnyMap{"name": "ERP replacement", "company_id": company, "source": "manual"})
	tag := tagRecord(t, e, "project", project, "Product A")
	list := shortlistRecord(t, e, "project", project, "Rollouts")

	mustCall(t, e, "DELETE", "/v1/projects/"+project, nil, http.StatusNoContent, nil)

	dropped := evidenceOf(t, e, project, "archive").Cascade
	if len(dropped.Tags) != 1 || dropped.Tags[0].TagID != tag || len(dropped.Lists) != 1 || dropped.Lists[0].ListID != list {
		t.Errorf("the archive row names %+v, want tag %s and list %s", dropped, tag, list)
	}
}

func historyEntryOf(t *testing.T, e *apptest.AppEnv, lead, action string) historyEntry {
	t.Helper()
	for _, entry := range readHistory(t, e, "lead", lead).Data {
		if entry.Action == action {
			return entry
		}
	}
	t.Fatalf("the lead's history has no %s entry", action)
	return historyEntry{}
}

func TestAReopenOffersNoUndoWhileAnEditBeforeItDoes(t *testing.T) {
	t.Parallel()
	e := apptest.SetupApp(t)
	e.BootstrapWorkspace(t)
	lead := createQuickFindLead(t, e, "Anna Example", "Northwind Traders")
	undoOf := func(action, want string) historyEntry {
		t.Helper()
		entry := historyEntryOf(t, e, lead, action)
		if entry.Undoable.Undoable != (want == "") || (want != "" && reasonOf(entry) != want) {
			t.Errorf("the %s entry answers undoable=%v reason=%s, want reason %q", action, entry.Undoable.Undoable, reasonOf(entry), want)
		}
		return entry
	}
	mustCall(t, e, "PATCH", "/v1/leads/"+lead, AnyMap{"title": "Head of Sales"}, http.StatusOK, nil)
	undoOf("update", "")

	mustCall(t, e, "DELETE", "/v1/leads/"+lead, AnyMap{}, http.StatusOK, nil)
	undoOf("update", "record_archived")
	mustCall(t, e, "POST", "/v1/leads/"+lead+"/reopen", nil, http.StatusOK, nil)

	reopened := undoOf("restore", "not_a_replayable_verb")
	if status, _ := restore(t, e, "lead", lead, reopened.ID, readLeadScore(t, e, lead).Version); status != http.StatusConflict {
		t.Errorf("undoing the reopen = %d, want 409 as its entry says", status)
	}
	changed := undoOf("update", "")
	if status, _ := restore(t, e, "lead", lead, changed.ID, readLeadScore(t, e, lead).Version); status != http.StatusOK {
		t.Errorf("undoing the title change = %d, want 200", status)
	}
}
