// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration

// A record a request body names goes through the row-scope gate. A live
// record the caller cannot read answers 422 reference_not_found on the field,
// as an id that names nothing does, and the write lands nothing.

import (
	"context"
	"net/http"
	"testing"

	"github.com/margince/margince/backend/internal/compose/integration/apptest"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// hiddenContact is a live contact of the admin's that the own-records member
// cannot read, with one file on it.
type hiddenContact struct {
	id, file string
}

func madeHiddenContact(t *testing.T, e *apptest.AppEnv) hiddenContact {
	t.Helper()
	contact := madeContact(t, e).ID
	mustCall(t, e, "PATCH", "/v1/contacts/"+contact, AnyMap{"visibility": "owner"}, http.StatusOK, nil)
	status, raw := apptest.UploadAs(t, e, nil, "contact", contact, []byte("%PDF-1.4 hidden file"))
	if status != http.StatusCreated {
		t.Fatalf("uploading the file → %d: %s", status, raw)
	}
	return hiddenContact{id: contact, file: apptest.AttachmentIDOf(t, raw)}
}

// assertRefusedAsMissing holds that a write answers 422 reference_not_found on
// field.
func assertRefusedAsMissing(t *testing.T, seat *apptest.AppEnv, what, method, path string, body AnyMap, field string) {
	t.Helper()
	answer := callKeepingBody(t, seat, method, path, body)
	problem := answer.problem()
	if answer.status != http.StatusUnprocessableEntity || !problem.refusesAReference() || !problem.namesField(field) {
		t.Errorf("%s → %d %v, want 422 reference_not_found on %s", what, answer.status, problem.Details, field)
	}
}

// namesField is whether a refusal names field.
func (p censusProblem) namesField(field string) bool {
	errs, ok := p.Details["errors"].([]any)
	if !ok {
		return false
	}
	for _, e := range errs {
		if entry, ok := e.(map[string]any); ok && entry["field"] == field {
			return true
		}
	}
	return false
}

func TestABuyerInSignalEvidenceGoesThroughTheRowScopeGate(t *testing.T) {
	t.Parallel()
	e := archivingApp(t)
	seat, _ := ownRecordsSeat(t, e)
	hidden := madeHiddenContact(t, e)
	own := made(t, seat, "/v1/companies", AnyMap{"display_name": "Seat Signal GmbH", "source": "manual"})
	signal := func(buyer string) AnyMap {
		return AnyMap{
			"kind": "other", "summary": "They named a buyer", "source": "manual",
			"entity_type": "company", "entity_id": own.ID,
			"evidence": []AnyMap{{"snippet": "Our buyer will sign.", "buyer_contact_id": buyer}},
		}
	}

	before := tracesOf(t, e, hidden.id)
	assertRefusedAsMissing(t, seat, "a signal citing a buyer the member cannot read", "POST", "/v1/signals", signal(hidden.id), "evidence")
	ownBuyer := made(t, seat, "/v1/contacts", AnyMap{"full_name": "Seat Buyer", "source": "manual", "linkedin_url": apptest.ContactProfile()})
	created := made(t, seat, "/v1/signals", signal(ownBuyer.ID))
	assertRefusedAsMissing(t, seat, "evidence edited to a buyer the member cannot read", "PATCH", "/v1/signals/"+created.ID,
		AnyMap{"evidence": signal(hidden.id)["evidence"]}, "evidence")
	if after := tracesOf(t, e, hidden.id); after != before {
		t.Errorf("the refused writes left audit or outbox rows naming the hidden buyer: %d → %d", before, after)
	}
}

// Row scope reaches every contact here. Only the missing contact read keeps a
// contact that exists from answering apart from an id that names nothing.
func TestALinkToATypeTheCallerCannotReadAnswersAsAMissingRecord(t *testing.T) {
	t.Parallel()
	e := archivingApp(t)
	var role struct {
		Key string `json:"key"`
	}
	mustCall(t, e, "POST", "/v1/roles", AnyMap{"copy_from": "rep", "name": "Logs without contacts"}, http.StatusCreated, &role)
	mustCall(t, e, "PATCH", "/v1/roles/"+role.Key, AnyMap{"row_scope": "all"}, http.StatusOK, nil)
	mustCall(t, e, "PATCH", "/v1/roles/"+role.Key+"/objects/contact",
		AnyMap{"create": false, "read": false, "update": false, "delete": false}, http.StatusOK, nil)
	seat := roleSeat(t, e, "logger@link-target-read.test", role.Key)
	own := made(t, seat, "/v1/companies", AnyMap{"display_name": "Logger Signal GmbH", "source": "manual"})

	activity := map[string]int{}
	for what, contact := range map[string]string{"a contact that exists": madeContact(t, e).ID, "an id that names nothing": ids.NewV7().String()} {
		assertRefusedAsMissing(t, seat, "a signal citing "+what, "POST", "/v1/signals", AnyMap{
			"kind": "other", "summary": "They named a buyer", "source": "manual",
			"entity_type": "company", "entity_id": own.ID,
			"evidence": []AnyMap{{"snippet": "Our buyer will sign.", "buyer_contact_id": contact}},
		}, "evidence")
		activity[what] = callKeepingBody(t, seat, "POST", "/v1/activities", AnyMap{
			"kind": "note", "subject": "Linked note", "source": "manual",
			"links": []AnyMap{{"entity_type": "contact", "entity_id": contact}},
		}).status
	}
	if existing, none := activity["a contact that exists"], activity["an id that names nothing"]; existing != none || existing < 400 {
		t.Errorf("a note linked to a contact that exists → %d, to an id that names nothing → %d, want one refusal for both", existing, none)
	}
}

func TestTheRecordAnActivityWasPolishedOnGoesThroughTheRowScopeGate(t *testing.T) {
	t.Parallel()
	e := archivingApp(t)
	seat, _ := ownRecordsSeat(t, e)
	hidden := madeHiddenContact(t, e)
	assertRefusedAsMissing(t, seat, "a note polished on a contact the member cannot read", "POST", "/v1/activities", AnyMap{
		"kind": "note", "subject": "Polished words", "source": "manual",
		"ai_assisted_on": AnyMap{"entity_type": "contact", "entity_id": hidden.id},
	}, "ai_assisted_on")
}

func TestADealInARetiredPipelineIsRefusedAsAMissingPipeline(t *testing.T) {
	t.Parallel()
	e := archivingApp(t)
	seat, _ := ownRecordsSeat(t, e)
	pipeline := madePipeline(t, e)
	var stage string
	if err := e.Pool.QueryRow(context.Background(), `SELECT id::text FROM stage WHERE pipeline_id = $1 LIMIT 1`, pipeline.ID).Scan(&stage); err != nil {
		t.Fatalf("reading the pipeline's stage: %v", err)
	}
	archived(t, e, "/v1/pipelines/"+pipeline.ID)
	deal := AnyMap{"name": "Late deal", "pipeline_id": pipeline.ID, "stage_id": stage, "source": "manual"}
	for caller, env := range map[string]*apptest.AppEnv{"the admin": e, "the own-records member": seat} {
		assertRefusedAsMissing(t, env, caller+"'s deal in a retired pipeline", "POST", "/v1/deals", deal, "pipeline_id")
	}
}

func TestAPinOnARecordRowGoesThroughTheRowScopeGate(t *testing.T) {
	t.Parallel()
	e := archivingApp(t)
	seat, _ := ownRecordsSeat(t, e)
	hidden := madeHiddenContact(t, e)
	note := made(t, e, "/v1/activities", AnyMap{
		"kind": "note", "subject": "Hidden note", "source": "manual",
		"links": []AnyMap{{"entity_type": "contact", "entity_id": hidden.id}},
	})
	if status := seat.Call(t, "GET", "/v1/activities/"+note.ID, nil, nil, nil); status != http.StatusNotFound {
		t.Fatalf("the member read the note on a hidden contact → %d, want 404", status)
	}
	pin := func(row string) int {
		return seat.Call(t, "PUT", "/v1/worklist/pins", AnyMap{"source": "customer_waiting", "row_id": row}, nil, nil)
	}
	if status := pin(note.ID); status != http.StatusNotFound {
		t.Errorf("a pin on an activity the member cannot read → %d, want 404", status)
	}
	if status := pin(ids.NewV7().String()); status != http.StatusNotFound {
		t.Errorf("a pin on an activity id that names nothing → %d, want 404", status)
	}
	own := made(t, seat, "/v1/activities", AnyMap{"kind": "note", "subject": "Own note", "source": "manual"})
	if status := pin(own.ID); status < 200 || status > 299 {
		t.Errorf("a pin on the member's own activity → %d, want 2xx", status)
	}
	if status := seat.Call(t, "PUT", "/v1/worklist/pins", AnyMap{"source": "relationship_decay", "row_id": hidden.id}, nil, nil); status != http.StatusNotFound {
		t.Errorf("a pin on a contact the member cannot read → %d, want 404", status)
	}
}

// A draft keeps its words over a file the caller cannot read: it leaves the
// file out and stores no reference to it.
func TestADraftStoresNoFileTheCallerCannotRead(t *testing.T) {
	t.Parallel()
	e := archivingApp(t)
	seat, _ := ownRecordsSeat(t, e)
	hidden := madeHiddenContact(t, e)
	anchor := made(t, seat, "/v1/contacts", AnyMap{"full_name": "Seat Anchor", "source": "manual", "linkedin_url": apptest.ContactProfile()})
	var draft struct {
		ID                     string `json:"id"`
		Attachments            []any  `json:"attachments"`
		AttachmentsUnavailable int    `json:"attachments_unavailable"`
	}
	mustCall(t, seat, "PUT", "/v1/mail-drafts", AnyMap{
		"anchor_type": "contact", "anchor_id": anchor.ID, "subject": "Hello", "body": "Words to keep",
		"attachment_ids": []string{hidden.file},
	}, http.StatusOK, &draft)
	if len(draft.Attachments) != 0 || draft.AttachmentsUnavailable != 1 {
		t.Errorf("the draft answered %d files and %d unavailable, want none and 1", len(draft.Attachments), draft.AttachmentsUnavailable)
	}
	var stored int
	if err := e.Pool.QueryRow(context.Background(), `SELECT cardinality(attachment_ids) FROM mail_draft WHERE id = $1`, draft.ID).Scan(&stored); err != nil {
		t.Fatalf("reading the stored draft: %v", err)
	}
	if stored != 0 {
		t.Errorf("the draft stored %d file references, want none", stored)
	}
}
