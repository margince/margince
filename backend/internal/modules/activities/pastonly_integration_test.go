// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package activities

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// noonStore writes at noon UTC of the test's day, in a UTC installation.
func noonStore(t *testing.T, e *sendEnv) (*Store, time.Time) {
	t.Helper()
	noon := clocktest.Now(t).UTC().Truncate(24 * time.Hour).Add(12 * time.Hour)
	store := meetingStore(e).WithClock(func() time.Time { return noon }).
		WithRecordZone(func(context.Context, pgx.Tx) (*time.Location, error) { return time.UTC, nil })
	return store, noon
}

// A note or a call records what already happened, so a time still to come is
// refused whoever logs it, a pasted call transcript included.
func TestALoggedExchangeDatedAheadIsRefused(t *testing.T) {
	t.Parallel()
	e := setupSend(t)
	customer := seedCustomer(t, e)
	store, noon := noonStore(t, e)
	subject, body := "Deal at risk", "No reply since the proposal."
	for name, in := range map[string]LogActivityInput{
		"note":            {Kind: string(crmcontracts.ActivityKindNote)},
		"call":            {Kind: string(crmcontracts.ActivityKindCall)},
		"call transcript": {Kind: string(crmcontracts.ActivityKindCall), SourceSystem: new(transcriptSourceSystem)},
	} {
		in.Subject, in.Body, in.OccurredAt, in.Source = &subject, &body, new(noon.Add(6*time.Hour)), "manual"
		in.Links = []ActivityLinkInput{{EntityType: "contact", EntityID: customer}}
		_, _, err := store.LogActivity(meetingCtx(e), in)
		if _, ok := errors.AsType[*LoggedAheadError](err); !ok {
			t.Errorf("a %s six hours ahead answered %v, want LoggedAheadError", name, err)
		}
	}
}

// What the rule admits: a writer's clock a minute fast, a date-only entry for
// today, and a meeting booked for tomorrow.
func TestTheAheadRuleAdmitsDriftTodayAndBookings(t *testing.T) {
	t.Parallel()
	e := setupSend(t)
	customer := seedCustomer(t, e)
	store, noon := noonStore(t, e)
	subject, booked := "Spoke to the buyer", "booked"
	link := []ActivityLinkInput{{EntityType: "contact", EntityID: customer}}
	for name, in := range map[string]LogActivityInput{
		"a note a minute ahead":     {Kind: string(crmcontracts.ActivityKindNote), Subject: &subject, Body: &subject, OccurredAt: new(noon.Add(time.Minute))},
		"a note dated today":        {Kind: string(crmcontracts.ActivityKindNote), Subject: &subject, Body: &subject, OccurredAt: new(noon.Add(11 * time.Hour)), OccurredPrecision: PrecisionDay},
		"a meeting booked tomorrow": {Kind: string(crmcontracts.ActivityKindMeeting), Subject: &subject, OccurredAt: new(noon.AddDate(0, 0, 1)), MeetingStatus: &booked},
	} {
		in.Source, in.Links = "manual", link
		if _, _, err := store.LogActivity(meetingCtx(e), in); err != nil {
			t.Errorf("%s was refused: %v", name, err)
		}
	}
}

// An edit that moves a note's time ahead is refused like a new note would be.
func TestMovingALoggedNoteAheadIsRefused(t *testing.T) {
	t.Parallel()
	e := setupSend(t)
	customer := seedCustomer(t, e)
	store, noon := noonStore(t, e)
	subject := "Called back"
	note, _, err := store.LogActivity(meetingCtx(e), LogActivityInput{
		Kind: string(crmcontracts.ActivityKindNote), Subject: &subject, Body: &subject, OccurredAt: new(noon.Add(-time.Hour)),
		Source: "manual", Links: []ActivityLinkInput{{EntityType: "contact", EntityID: customer}},
	})
	if err != nil {
		t.Fatalf("logging the note: %v", err)
	}
	_, err = store.UpdateActivity(meetingCtx(e), ids.From[ids.ActivityKind](ids.UUID(note.Id)), UpdateActivityInput{OccurredAt: new(noon.AddDate(0, 0, 1))})
	if _, ok := errors.AsType[*LoggedAheadError](err); !ok {
		t.Errorf("moving the note to tomorrow answered %v, want LoggedAheadError", err)
	}
}

// A patch that sends a synced note's stored time again leaves it, ahead or not.
func TestResendingASyncedNotesTimeIsAdmitted(t *testing.T) {
	t.Parallel()
	e := setupSend(t)
	customer := seedCustomer(t, e)
	store, noon := noonStore(t, e)
	subject, ahead := "Planned agenda", noon.AddDate(0, 0, 1)
	note, _, err := store.LogActivity(meetingCtx(e), LogActivityInput{
		Kind: string(crmcontracts.ActivityKindNote), Subject: &subject, Body: &subject, OccurredAt: &ahead,
		Source: "capture", SourceSystem: new("notes-sync"), SourceID: &subject,
		Links: []ActivityLinkInput{{EntityType: "contact", EntityID: customer}},
	})
	if err != nil {
		t.Fatalf("logging the synced note: %v", err)
	}
	if _, err := store.UpdateActivity(meetingCtx(e), ids.From[ids.ActivityKind](ids.UUID(note.Id)), UpdateActivityInput{OccurredAt: &note.OccurredAt}); err != nil {
		t.Errorf("resending the stored time answered %v, want it admitted", err)
	}
}
