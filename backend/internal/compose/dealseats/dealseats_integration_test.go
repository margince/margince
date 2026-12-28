// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package dealseats_test

import (
	"context"
	"encoding/json"
	"log/slog"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/dealseats"
	"github.com/margince/margince/backend/internal/compose/integration/recordfixture"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	eventsapi "github.com/margince/margince/backend/internal/contracts/events"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/assignments"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/kernel/events"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/provenance"
)

// world is one open deal at a customer, its owner, a colleague and the
// customer's contacts, with the consumer that seats them.
type world struct {
	*recordfixture.Env
	trigger   *dealseats.Trigger
	company   ids.UUID
	deal      ids.UUID
	daniel    ids.UUID
	colleague ids.UUID
}

func newWorld(t *testing.T, description string) *world {
	t.Helper()
	e := recordfixture.Setup(t)
	w := &world{Env: e, trigger: dealseats.New(e.Pool, e.Contacts, slog.Default()), colleague: e.Rep2}
	w.company = e.SeedCompany(t, "newgen AG", &e.AdminUser)
	w.daniel = w.employ(t, "Daniel Terwersche", w.company)
	w.rename(t, e.Rep2, "Josh Ziethen")
	pipeline, open, _ := recordfixture.DealFixture(t, e)
	companyID := ids.From[ids.CompanyKind](w.company)
	d, err := e.Deals.CreateDeal(e.Admin(), deals.CreateDealInput{
		Source: provenance.RecordSourceManual, Name: "AI engineering audit",
		PipelineID: pipeline, StageID: open, CompanyID: &companyID,
		OwnerID: new(ids.From[ids.UserKind](e.AdminUser)), Description: &description,
	})
	if err != nil {
		t.Fatalf("opening the deal: %v", err)
	}
	w.deal = ids.UUID(d.Id)
	return w
}

func (w *world) employ(t *testing.T, name string, company ids.UUID) ids.UUID {
	t.Helper()
	contact := w.SeedContact(t, name, &w.AdminUser)
	companyID := ids.From[ids.CompanyKind](company)
	if _, err := w.Contacts.CreateRelationship(w.Admin(), contacts.CreateRelationshipInput{
		Kind: "employment", ContactID: new(ids.From[ids.ContactKind](contact)), CompanyID: &companyID,
		Source: provenance.RecordSourceManual,
	}); err != nil {
		t.Fatalf("employing %s: %v", name, err)
	}
	return contact
}

func (w *world) rename(t *testing.T, seat ids.UUID, name string) {
	t.Helper()
	if _, err := w.Pool.Exec(context.Background(), `UPDATE app_user SET display_name = $2 WHERE id = $1`, seat, name); err != nil {
		t.Fatalf("naming the seat: %v", err)
	}
}

// note files a note on the deal and hands the consumer its event.
func (w *world) note(t *testing.T, body string) {
	t.Helper()
	id := w.file(t, body)
	w.handle(t, "activity.captured", "activity", id, eventsapi.PublicEventActivityCaptured{Kind: "note"})
}

// file files a note on the deal without telling the consumer.
func (w *world) file(t *testing.T, body string) ids.UUID {
	t.Helper()
	subject := "Notes"
	a, _, err := w.Activities.LogActivity(w.Admin(), activities.LogActivityInput{
		Kind: string(commonapi.ActivityKindNote), Subject: &subject, Body: &body,
		Links: []activities.ActivityLinkInput{{EntityType: "deal", EntityID: w.deal}},
	})
	if err != nil {
		t.Fatalf("filing the note: %v", err)
	}
	return ids.UUID(a.Id)
}

//craft:ignore naked-any the payload goes straight to json.Marshal, and each call passes a different generated event struct
func (w *world) handle(t *testing.T, eventType, entityType string, entity ids.UUID, payload any) {
	t.Helper()
	raw, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	env := events.Envelope{
		EventID: ids.NewV7(), Type: eventType, Version: 1, OccurredAt: clocktest.Now(t).UTC(),
		Entity: events.EntityRef{Type: entityType, ID: entity}, Payload: raw,
		Trace: events.Trace{CorrelationID: ids.NewV7()},
	}
	if err := w.trigger.HandleEvent(context.Background(), env); err != nil {
		t.Fatalf("handling %s: %v", eventType, err)
	}
}

// seats answers the live stakeholders and colleagues on the deal that
// Margince added.
func (w *world) seats(t *testing.T) (stakeholders, colleagues []ids.UUID) {
	t.Helper()
	err := database.WithTx(w.Admin(), w.Pool, func(tx pgx.Tx) error {
		rows, err := tx.Query(context.Background(), `SELECT contact_id FROM relationship
			WHERE kind = 'deal_stakeholder' AND deal_id = $1 AND archived_at IS NULL AND source = $2`, w.deal, dealseats.Source)
		if err != nil {
			return err
		}
		if stakeholders, err = pgx.CollectRows(rows, pgx.RowTo[ids.UUID]); err != nil {
			return err
		}
		rows, err = tx.Query(context.Background(), `SELECT a.user_id FROM record_assignment a
			JOIN record_role r ON r.id = a.role_id AND r.key = 'deal_team'
			WHERE a.deal_id = $1 AND a.archived_at IS NULL AND a.source = $2`, w.deal, dealseats.Source)
		if err != nil {
			return err
		}
		colleagues, err = pgx.CollectRows(rows, pgx.RowTo[ids.UUID])
		return err
	})
	if err != nil {
		t.Fatalf("reading the deal's seats: %v", err)
	}
	return stakeholders, colleagues
}

func only(t *testing.T, what string, got []ids.UUID, want ids.UUID) {
	t.Helper()
	if len(got) != 1 || got[0] != want {
		t.Fatalf("%s = %v, want only %s", what, got, want)
	}
}

func none(t *testing.T, what string, got []ids.UUID) {
	t.Helper()
	if len(got) != 0 {
		t.Fatalf("%s = %v, want none", what, got)
	}
}

// The deal's description names its contact, and a note on it names the
// colleague who takes the work. Both are seated; the owner is already on it.
func TestADealSeatsWhomItsRecordsName(t *testing.T) {
	t.Parallel()
	w := newWorld(t, "Audit offer. Contact: Daniel Terwersche. Intro via Stefan.")
	w.handle(t, "deal.created", "deal", w.deal, eventsapi.PublicEventDealCreated{Name: "AI engineering audit"})
	stakeholders, colleagues := w.seats(t)
	only(t, "stakeholders after the deal is created", stakeholders, w.daniel)
	none(t, "colleagues after the deal is created", colleagues)

	w.note(t, "Lars asked Josh Ziethen to lead the audit, with Rep as reviewer.")
	_, colleagues = w.seats(t)
	only(t, "colleagues after the note", colleagues, w.colleague)
}

// A seat someone removed stays removed: Margince reads the same note again and
// adds nobody back.
func TestARemovedSeatIsNeverAddedBack(t *testing.T) {
	t.Parallel()
	w := newWorld(t, "Contact: Daniel Terwersche.")
	w.handle(t, "deal.created", "deal", w.deal, eventsapi.PublicEventDealCreated{Name: "AI engineering audit"})
	var edge ids.UUID
	if err := w.Pool.QueryRow(context.Background(), `SELECT id FROM relationship
		WHERE kind = 'deal_stakeholder' AND deal_id = $1`, w.deal).Scan(&edge); err != nil {
		t.Fatalf("finding the seat: %v", err)
	}
	if _, err := w.Contacts.ArchiveRelationship(w.Admin(), edge, nil); err != nil {
		t.Fatalf("removing the seat: %v", err)
	}
	w.note(t, "Daniel Terwersche wrote back.")
	stakeholders, _ := w.seats(t)
	none(t, "stakeholders after the removed contact is named again", stakeholders)
}

// A name only seats someone it can only mean. That is a contact at the deal's
// own company whose name no colleague of theirs shares. The text must be one
// the whole workspace may read.
func TestANameSeatsOnlyTheContactItCanOnlyMean(t *testing.T) {
	t.Parallel()
	w := newWorld(t, "")
	elsewhere := w.SeedCompany(t, "Other GmbH", &w.AdminUser)
	w.employ(t, "Mara Lenz", elsewhere)
	w.employ(t, "Tim Berg", w.company)
	w.employ(t, "Tim Berg", w.company)
	w.note(t, "Mara Lenz and Tim Berg joined the call.")
	stakeholders, _ := w.seats(t)
	none(t, "stakeholders from a foreign and an ambiguous name", stakeholders)

	private := w.file(t, "Daniel Terwersche asked about pricing.")
	if _, err := w.Activities.SetAudience(w.Admin(), ids.From[ids.ActivityKind](private), activities.SetAudienceInput{Audience: "participants"}); err != nil {
		t.Fatalf("limiting the note: %v", err)
	}
	w.handle(t, "activity.captured", "activity", private, eventsapi.PublicEventActivityCaptured{Kind: "note"})
	stakeholders, _ = w.seats(t)
	none(t, "stakeholders from a private note", stakeholders)
}

// An edit that cannot change who the deal names reads nothing.
func TestADealEditOutsideItsTextSeatsNobody(t *testing.T) {
	t.Parallel()
	w := newWorld(t, "Contact: Daniel Terwersche.")
	w.handle(t, "deal.updated", "deal", w.deal, eventsapi.PublicEventDealUpdated{
		ChangedFields: map[string]any{"amount_minor": 500000},
	})
	stakeholders, _ := w.seats(t)
	none(t, "stakeholders after an amount change", stakeholders)

	w.handle(t, "deal.updated", "deal", w.deal, eventsapi.PublicEventDealUpdated{
		ChangedFields: map[string]any{"description": "Contact: Daniel Terwersche."},
	})
	stakeholders, _ = w.seats(t)
	only(t, "stakeholders after the description changed", stakeholders, w.daniel)
}

// A task filed on the deal seats the colleague it is assigned to, though its
// text names nobody.
func TestATaskSeatsTheColleagueItIsAssignedTo(t *testing.T) {
	t.Parallel()
	w := newWorld(t, "")
	subject := "Send the audit offer"
	a, _, err := w.Activities.LogActivity(w.Admin(), activities.LogActivityInput{
		Kind: string(commonapi.ActivityKindTask), Subject: &subject,
		AssigneeID: new(ids.From[ids.UserKind](w.colleague)),
		Links:      []activities.ActivityLinkInput{{EntityType: "deal", EntityID: w.deal}},
	})
	if err != nil {
		t.Fatalf("filing the task: %v", err)
	}
	w.handle(t, "activity.captured", "activity", ids.UUID(a.Id), eventsapi.PublicEventActivityCaptured{Kind: "task"})
	_, colleagues := w.seats(t)
	only(t, "colleagues after the task", colleagues, w.colleague)
}

// A colleague's seat ends when they leave, and a later activity that names
// them does not seat them again.
func TestAnEndedSeatIsNotBroughtBackByANewActivity(t *testing.T) {
	t.Parallel()
	w := newWorld(t, "")
	w.note(t, "Josh Ziethen took the call.")
	_, colleagues := w.seats(t)
	only(t, "colleagues after the first note", colleagues, w.colleague)

	err := database.WithTx(w.Admin(), w.Pool, func(tx pgx.Tx) error {
		return assignments.EndAutomaticMemberAssignmentsOnRemovalTx(w.Admin(), tx, w.colleague)
	})
	if err != nil {
		t.Fatalf("ending the seat: %v", err)
	}
	w.note(t, "Josh Ziethen joined the next call.")
	_, colleagues = w.seats(t)
	none(t, "colleagues after the seat ended and a new note named them", colleagues)
}

// A colleague added to a logged call afterwards is seated as if named at
// logging. A seat that was ended stays ended when the list is saved again.
func TestAColleagueAddedToALoggedCallIsSeated(t *testing.T) {
	t.Parallel()
	w := newWorld(t, "")
	subject := "Call with Daniel"
	logged, _, err := w.Activities.LogActivity(w.Admin(), activities.LogActivityInput{
		Kind: string(commonapi.ActivityKindCall), Subject: &subject, Source: "manual",
		Links: []activities.ActivityLinkInput{
			{EntityType: "deal", EntityID: w.deal}, {EntityType: "contact", EntityID: w.daniel},
		},
	})
	if err != nil {
		t.Fatalf("logging the call: %v", err)
	}
	call := ids.UUID(logged.Id)
	w.handle(t, "activity.captured", "activity", call, eventsapi.PublicEventActivityCaptured{Kind: "call"})
	_, colleagues := w.seats(t)
	none(t, "colleagues before anyone is added", colleagues)

	attendees := []ids.UserID{ids.From[ids.UserKind](w.colleague)}
	if _, err := w.Activities.UpdateActivity(w.Admin(), ids.From[ids.ActivityKind](call), activities.UpdateActivityInput{AttendeeUserIDs: &attendees}); err != nil {
		t.Fatalf("adding the colleague: %v", err)
	}
	changed := eventsapi.PublicEventActivityUpdated{ChangedFields: eventsapi.PublicEventActivityChangedFields{ParticipantsChanged: new(true)}}
	w.handle(t, "activity.updated", "activity", call, changed)
	_, colleagues = w.seats(t)
	only(t, "colleagues after the colleague is added to the call", colleagues, w.colleague)

	err = database.WithTx(w.Admin(), w.Pool, func(tx pgx.Tx) error {
		return assignments.EndAutomaticMemberAssignmentsOnRemovalTx(w.Admin(), tx, w.colleague)
	})
	if err != nil {
		t.Fatalf("ending the seat: %v", err)
	}
	w.handle(t, "activity.updated", "activity", call, changed)
	_, colleagues = w.seats(t)
	none(t, "colleagues after the seat ended and the call was saved again", colleagues)
}
