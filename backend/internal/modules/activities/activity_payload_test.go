// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

// The activities family's payload builders: drives the functions this
// package's emit sites call — activityCapturedPayload (activity.go),
// activityUpdatedChangedFields (lifecycle.go's UpdateActivity), and
// relinkedChangedFields (lifecycle.go's RelinkActivity) — then round-trips
// each result through JSON exactly as storekit.EmitEvent marshals it into
// the outbox envelope's payload column. There is no non-integration harness
// in this repo that drives a Store method against a real Postgres (every
// such test lives under compose/integration, gated `//go:build
// integration`, needing db-up); testing the production
// payload-construction functions directly — the one place a schema/code
// mismatch would show up — is the honest substitute.

import (
	"context"
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"

	openapi_types "github.com/oapi-codegen/runtime/types"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	eventsapi "github.com/margince/margince/backend/internal/contracts/events"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/provenance"
)

// Ordinary direct logs carry no capture identity; website notes are checked separately.
func TestActivityCapturedPayload_DirectLog(t *testing.T) {
	payload, payloadErr := activityCapturedPayload(context.Background(), LogActivityInput{Kind: "meeting"})
	if payloadErr != nil {
		t.Fatal(payloadErr)
	}

	if !reflect.DeepEqual(payload.EventType(), "activity.captured") {
		t.Errorf("got %v, want %v", payload.EventType(), "activity.captured")
	}
	if !reflect.DeepEqual(payload.EntityType(), "activity") {
		t.Errorf("got %v, want %v", payload.EntityType(), "activity")
	}
	if !reflect.DeepEqual(payload.Kind, "meeting") {
		t.Errorf("got %v, want %v", payload.Kind, "meeting")
	}
	if payload.SourceSystem != nil {
		t.Errorf("expected nil, got %v", payload.SourceSystem)
	}

	raw, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if strings.Contains(string(raw), "source_system") {
		t.Errorf("an absent source_system must be omitted from the wire body, not marshaled as null: should not contain %v", "source_system")
	}
	var decoded eventsapi.PublicEventActivityCaptured
	if json.Unmarshal(raw, &decoded) != nil {
		t.Fatalf("unexpected error: %v", json.Unmarshal(raw, &decoded))
	}
	if !reflect.DeepEqual(decoded, payload) {
		t.Errorf("got %v, want %v", decoded, payload)
	}
}

// TestActivityCapturedKindJSONTagIsStable is the A9 key-binding regression
// test: automation/handlers_event.go's capturedActivityKind decodes
// activity.captured's outbox payload by the literal JSON key "kind"
// (automation cannot import the activities or contracts payload type — it
// reads the generic map[string]any the bus hands every subscriber). A
// future rename of this schema field must break THIS test, not silently
// stop the post_meeting_recap automation trigger from matching.
func TestActivityCapturedKindJSONTagIsStable(t *testing.T) {
	payload := eventsapi.PublicEventActivityCaptured{Kind: "meeting"}
	raw, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	var decoded map[string]any
	if json.Unmarshal(raw, &decoded) != nil {
		t.Fatalf("unexpected error: %v", json.Unmarshal(raw, &decoded))
	}
	got, ok := decoded["kind"]
	if !ok {
		t.Errorf(`expected JSON key "kind" (bound in automation/handlers_event.go's capturedActivityKind) in %s`, raw)
	}
	if !reflect.DeepEqual(got, "meeting") {
		t.Errorf("got %v, want %v", got, "meeting")
	}
}

// TestActivityArchivedEmitsTypedPayload proves the archive path emits the
// empty struct (activity.archived carries no data).
func TestActivityArchivedEmitsTypedPayload(t *testing.T) {
	payload := eventsapi.PublicEventActivityArchived{}
	if !reflect.DeepEqual(payload.EventType(), "activity.archived") {
		t.Errorf("got %v, want %v", payload.EventType(), "activity.archived")
	}
	if !reflect.DeepEqual(payload.EntityType(), "activity") {
		t.Errorf("got %v, want %v", payload.EntityType(), "activity")
	}

	raw, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !reflect.DeepEqual(string(raw), "{}") {
		t.Errorf("got %v, want %v", string(raw), "{}")
	}
}

// TestActivityUpdatedChangedFields_FieldPatch proves
// activityUpdatedChangedFields maps UpdateActivity's optional-field input
// onto the typed changed_fields struct — subject/occurred_at/is_done
// touched, body/due_at/remind_at/assignee_id untouched (and therefore
// omitted, not nulled).
func TestActivityUpdatedChangedFields_FieldPatch(t *testing.T) {
	subject := "Follow-up call"
	occurredAt := time.Date(2026, 7, 22, 10, 0, 0, 0, time.UTC)
	isDone := true
	in := UpdateActivityInput{
		Subject:    &subject,
		OccurredAt: &occurredAt,
		IsDone:     &isDone,
	}

	fields := activityUpdatedChangedFields(in, commonapi.Activity{})
	if fields.Subject == nil {
		t.Fatalf("expected non-nil value")
	}
	if !reflect.DeepEqual(*fields.Subject, subject) {
		t.Errorf("got %v, want %v", *fields.Subject, subject)
	}
	if fields.OccurredAt == nil {
		t.Fatalf("expected non-nil value")
	}
	if !reflect.DeepEqual(*fields.OccurredAt, occurredAt) {
		t.Errorf("got %v, want %v", *fields.OccurredAt, occurredAt)
	}
	if fields.IsDone == nil {
		t.Fatalf("expected non-nil value")
	}
	if !(*fields.IsDone) {
		t.Error("expected the condition to be true")
	}
	if fields.Body != nil {
		t.Errorf("expected nil, got %v", fields.Body)
	}
	if fields.DueAt != nil {
		t.Errorf("expected nil, got %v", fields.DueAt)
	}
	if fields.RemindAt != nil {
		t.Errorf("expected nil, got %v", fields.RemindAt)
	}
	if fields.AssigneeId != nil {
		t.Errorf("expected nil, got %v", fields.AssigneeId)
	}
	if fields.Relinked != nil {
		t.Errorf("expected nil, got %v", fields.Relinked)
	}

	payload := eventsapi.PublicEventActivityUpdated{ChangedFields: fields}
	if !reflect.DeepEqual(payload.EventType(), "activity.updated") {
		t.Errorf("got %v, want %v", payload.EventType(), "activity.updated")
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if strings.Contains(string(raw), "due_at") {
		t.Errorf("an untouched field must be omitted from changed_fields, not marshaled as null: should not contain %v", "due_at")
	}
	var decoded eventsapi.PublicEventActivityUpdated
	if json.Unmarshal(raw, &decoded) != nil {
		t.Fatalf("unexpected error: %v", json.Unmarshal(raw, &decoded))
	}
	if !reflect.DeepEqual(decoded, payload) {
		t.Errorf("got %v, want %v", decoded, payload)
	}
}

// TestActivityUpdatedChangedFields_BodyIsPresenceOnly proves the body delta
// carries a presence flag, not the (potentially large) body content —
// matching updateDelta's existing "body: true" convention.
func TestActivityUpdatedChangedFields_BodyIsPresenceOnly(t *testing.T) {
	body := "a very long email body that must never be echoed onto the wire"
	in := UpdateActivityInput{Body: &body}

	fields := activityUpdatedChangedFields(in, commonapi.Activity{})
	if fields.Body == nil {
		t.Fatalf("expected non-nil value")
	}
	if !(*fields.Body) {
		t.Error("expected the condition to be true")
	}

	raw, err := json.Marshal(fields)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if strings.Contains(string(raw), body) {
		t.Errorf("the body's content must never be published on the wire: should not contain %v", body)
	}
}

// TestRelinkedChangedFields proves RelinkActivity's changed_fields carries
// the relinked target as a typed sub-object, not the old ad hoc nested map.
func TestRelinkedChangedFields(t *testing.T) {
	entityID := ids.NewV7()
	fields := relinkedChangedFields("deal", entityID)

	if fields.Relinked == nil {
		t.Fatalf("expected non-nil value")
	}
	if !reflect.DeepEqual(fields.Relinked.EntityType, "deal") {
		t.Errorf("got %v, want %v", fields.Relinked.EntityType, "deal")
	}
	if !reflect.DeepEqual(fields.Relinked.EntityId, openapi_types.UUID(entityID)) {
		t.Errorf("got %v, want %v", fields.Relinked.EntityId, openapi_types.UUID(entityID))
	}
	if fields.Subject != nil {
		t.Errorf("expected nil, got %v", fields.Subject)
	}

	payload := eventsapi.PublicEventActivityUpdated{ChangedFields: fields}
	raw, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	var decoded eventsapi.PublicEventActivityUpdated
	if json.Unmarshal(raw, &decoded) != nil {
		t.Fatalf("unexpected error: %v", json.Unmarshal(raw, &decoded))
	}
	if !reflect.DeepEqual(decoded, payload) {
		t.Errorf("got %v, want %v", decoded, payload)
	}
}

// The meeting's outcome reaches the delta a subscriber reads.
//
// activity.updated is a BOUNDED delta with a fixed key set, so a field the
// update can write and the payload omits is a change no consumer can see. That
// failure is silent in both directions: the write lands, the event fires, and
// the subscriber is told the fields it already knew about.
func TestActivityUpdatedChangedFields_MeetingStatus(t *testing.T) {
	held := "held"
	fields := activityUpdatedChangedFields(UpdateActivityInput{MeetingStatus: &held}, commonapi.Activity{})

	if fields.MeetingStatus == nil {
		t.Fatal("recording how a meeting went reached no subscriber")
	}
	if string(*fields.MeetingStatus) != held {
		t.Errorf("the delta says %q, want %q", *fields.MeetingStatus, held)
	}
	// Untouched fields stay omitted rather than nulled, like every other field
	// on this payload: a key present at null says the update cleared it.
	if fields.Subject != nil || fields.IsDone != nil {
		t.Errorf("a meeting-status patch claimed other fields moved: %+v", fields)
	}
}

// And an update that says nothing about it carries nothing.
func TestActivityUpdatedChangedFields_MeetingStatusUntouched(t *testing.T) {
	subject := "Renamed"
	fields := activityUpdatedChangedFields(UpdateActivityInput{Subject: &subject}, commonapi.Activity{})

	if fields.MeetingStatus != nil {
		t.Errorf("a rename told subscribers the meeting outcome changed: %v",
			*fields.MeetingStatus)
	}
}

// An activity an import wrote names the run, so a consumer that reacts to new
// work can tell brought-in history from it. A live write carries neither member.
func TestAnActivityCapturedPayloadNamesTheImportRunThatWroteIt(t *testing.T) {
	run := ids.NewV7()
	marked, payloadErr := activityCapturedPayload(storekit.WithImportRun(context.Background(), run), LogActivityInput{Kind: "note"})
	if payloadErr != nil {
		t.Fatal(payloadErr)
	}
	if marked.Imported == nil || !*marked.Imported ||
		marked.ImportRunId == nil || ids.UUID(*marked.ImportRunId) != run {
		t.Fatalf("payload = %+v, want imported with the run's id", marked)
	}
	ordinary, payloadErr := activityCapturedPayload(context.Background(), LogActivityInput{Kind: "note"})
	if payloadErr != nil {
		t.Fatal(payloadErr)
	}
	raw, err := json.Marshal(ordinary)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if strings.Contains(string(raw), "imported") || strings.Contains(string(raw), "import_run_id") {
		t.Errorf("a live write's payload names an import: %s", raw)
	}
}

// A retyped task changes its one step, so a type-only patch must say so.
func TestActivityUpdatedChangedFields_TaskType(t *testing.T) {
	meet := commonapi.TaskTypeMeet
	fields := activityUpdatedChangedFields(UpdateActivityInput{TaskType: &meet}, commonapi.Activity{})
	if fields.TaskType == nil || string(*fields.TaskType) != string(meet) {
		t.Fatalf("a type-only patch carried task type %v, want meet", fields.TaskType)
	}
	if fields.Subject != nil || fields.IsDone != nil {
		t.Errorf("a type-only patch claimed other fields moved: %+v", fields)
	}
}

func TestOnlyWebsiteNotesCarryAnAcceptedSubmissionKey(t *testing.T) {
	formSource, key := provenance.WebFormSource, "00000000-0000-7000-8000-000000000001:accepted-submission"
	otherSource, body := "manual", "Private text must stay out of the event"
	for _, tc := range []struct {
		name, kind string
		source     *string
		want       bool
	}{
		{"website note", "note", &formSource, true},
		{"ordinary note", "note", &otherSource, false},
		{"website task", "task", &formSource, false},
		{"missing source", "note", nil, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			payload, payloadErr := activityCapturedPayload(context.Background(), LogActivityInput{Kind: tc.kind, SourceSystem: tc.source, SourceID: &key, Body: &body})
			if payloadErr != nil {
				t.Fatal(payloadErr)
			}
			raw, err := json.Marshal(payload)
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(string(raw), body) {
				t.Fatal("event copied the submitted text")
			}
			if tc.want {
				if payload.WebsiteSubmissionKey == nil || *payload.WebsiteSubmissionKey != key || payload.SourceSystem == nil || *payload.SourceSystem != formSource {
					t.Fatalf("website identity missing from %+v", payload)
				}
			} else if payload.WebsiteSubmissionKey != nil {
				t.Fatalf("non-website note carried a website identity: %+v", payload)
			}
		})
	}
}
