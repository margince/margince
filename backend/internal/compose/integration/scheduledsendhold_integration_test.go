// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration

// What a queued message does when its recipient answers before it is due. A
// stop holds marketing at once. A reply pauses a deal follow-up until the rep
// has read it. Both go through the real scheduling door, the real fire
// path and the real consumer.

import (
	"context"
	"io"
	"log/slog"
	"maps"
	"net/http"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose"
	"github.com/margince/margince/backend/internal/compose/integration/apptest"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/identity"
	"github.com/margince/margince/backend/internal/platform/clocktest"
	kevents "github.com/margince/margince/backend/internal/shared/kernel/events"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

func (p *preflightEnv) scheduledCreation(t *testing.T, id ids.UUID) time.Time {
	t.Helper()
	var at time.Time
	if err := apptest.InWorkspace(p.AppEnv, t, func(tx pgx.Tx) error {
		return tx.QueryRow(t.Context(), "SELECT created_at FROM scheduled_send WHERE id = @id", pgx.NamedArgs{"id": id}).Scan(&at)
	}); err != nil {
		t.Fatalf("reading the scheduled creation: %v", err)
	}
	return at
}

// scheduleClaiming schedules a send through the reply door with the reason
// the rep claimed, and returns the scheduled record's id.
func (p *preflightEnv) scheduleClaiming(t *testing.T, claim AnyMap) ids.UUID {
	t.Helper()
	return p.scheduleClaimingAt(t, claim, "/v1/activities/"+p.activityID+"/send-email")
}

func (p *preflightEnv) scheduleClaimingAt(t *testing.T, claim AnyMap, path string) ids.UUID {
	t.Helper()
	// Scheduling asks the engine what the fire will ask, so the message goes
	// out on a deal's evidence. A marketing claim is then written onto the
	// frozen row. It stands for a message that was allowed when scheduled and
	// is held later by a stop.
	if p.dealID == "" {
		p.stakeADeal(t)
	}
	marketing := claim["communication_context"] == "marketing"
	frozenClaim := claim
	if marketing {
		frozenClaim = AnyMap{}
		for key, value := range claim {
			if key != "communication_context" && key != "marketing_purpose" {
				frozenClaim[key] = value
			}
		}
		if _, named := frozenClaim["consent_purpose"]; !named {
			frozenClaim["consent_purpose"] = "transactional"
		}
	}
	body := AnyMap{
		"subject": "Next steps", "body": "Written the night before.",
		"to":           []string{"buyer@preflight.test"},
		"scheduled_at": clocktest.Now(t).Add(2 * time.Hour).UTC().Format(time.RFC3339),
		"scheduled_tz": "Europe/Berlin",
	}
	if path == "/v1/emails" {
		links := []AnyMap{{"entity_type": "contact", "entity_id": p.contactID}}
		if p.dealID != "" {
			links = append(links, AnyMap{"entity_type": "deal", "entity_id": p.dealID})
		}
		body["links"] = links
	}
	maps.Copy(body, frozenClaim)
	var scheduled struct {
		ID     string `json:"id"`
		Detail string `json:"detail"`
	}
	if status := p.Call(t, "POST", path, body, nil, &scheduled); status != http.StatusCreated {
		t.Logf("refused: %s", scheduled.Detail)
		t.Fatalf("scheduling %v → %d, want 201", claim, status)
	}
	if marketing {
		purpose, _ := claim["marketing_purpose"].(string)
		legacy, _ := claim["consent_purpose"].(string)
		p.inWorkspace(t, `UPDATE scheduled_send
			SET payload = payload || jsonb_build_object('context', 'marketing', 'marketing_purpose', $2::text, 'consent_purpose', $3::text)
			WHERE id = $1`, uuidOf(t, scheduled.ID), purpose, legacy)
	}
	return uuidOf(t, scheduled.ID)
}

// A stop holds the contact's queued marketing when it is recorded, not when
// the message comes due, and raises one card in the rep's inbox. Mail with
// another reason stays queued, and a stop delivered twice holds nothing twice
// and raises no second card.
//
// Mutation: make PendingMarketingToContact match no context, and the marketing
// message stays scheduled; build the consumer's store without the send
// assembly, and no card is raised.
func TestAStopHoldsQueuedMarketingAtOnce(t *testing.T) {
	t.Parallel()
	p := setupPreflight(t)
	p.connect(t, apptest.GmailReadonlyScope, apptest.GmailSendScope)
	p.stakeADeal(t)
	marketing := p.scheduleClaiming(t, AnyMap{"communication_context": "marketing"})
	other := p.scheduleClaiming(t, AnyMap{"consent_purpose": "transactional"})

	stop := compose.NewScheduledSendStop(p.Pool, identity.NewService(p.Pool), slog.New(slog.NewTextHandler(io.Discard, nil)))
	env := kevents.Envelope{
		EventID: ids.NewV7(), Type: "consent.suppressed", Version: 1, OccurredAt: clocktest.Now(t).UTC(),
		Entity:  kevents.EntityRef{Type: "contact", ID: uuidOf(t, p.contactID)},
		Payload: []byte(`{"kind":"objection","decided_by_level":"subject"}`),
		Trace:   kevents.Trace{CorrelationID: ids.NewV7()},
	}
	for range 2 {
		if err := stop.HandleEvent(context.Background(), env); err != nil {
			t.Fatalf("handling the stop: %v", err)
		}
	}

	if status, reason := p.scheduledStatus(t, marketing); status != activities.ScheduledStatusHeld || reason != activities.HeldRecipientStopped {
		t.Fatalf("marketing after a stop: status %q reason %q, want held as %q", status, reason, activities.HeldRecipientStopped)
	}
	if status, _ := p.scheduledStatus(t, other); status != activities.ScheduledStatusScheduled {
		t.Fatalf("a message with another reason reads %q after a marketing stop, want it still scheduled", status)
	}
	if _, found := p.heldCardFor(t, marketing); !found {
		t.Fatal("the stopped message raised no card in its rep's inbox")
	}
	if n := p.cardsFor(t, marketing); n != 1 {
		t.Fatalf("a stop delivered twice raised %d cards, want 1", n)
	}
	if n := p.eventsOnTraceOf(t, env); n == 0 {
		t.Fatal("the hold wrote no event on the stop's trace, so it cannot be followed back to the stop")
	}
}

// eventsOnTraceOf counts the events caused by env that kept its correlation id.
func (p *preflightEnv) eventsOnTraceOf(t *testing.T, env kevents.Envelope) int {
	t.Helper()
	var n int
	if err := apptest.InWorkspace(p.AppEnv, t, func(tx pgx.Tx) error {
		return tx.QueryRow(context.Background(), `
			SELECT count(*) FROM event_outbox
			 WHERE envelope->'trace'->>'correlation_id' = $1
			   AND envelope->'trace'->>'causation_id' = $2`,
			env.Trace.CorrelationID.String(), env.EventID.String()).Scan(&n)
	}); err != nil {
		t.Fatalf("reading the stop's trace: %v", err)
	}
	return n
}

// cardsFor counts the approval rows raised for one held message.
func (p *preflightEnv) cardsFor(t *testing.T, id ids.UUID) int {
	t.Helper()
	var n int
	if err := apptest.InWorkspace(p.AppEnv, t, func(tx pgx.Tx) error {
		return tx.QueryRow(context.Background(),
			`SELECT count(*) FROM approval WHERE proposed_change->>'scheduled_send_id' = $1`, id.String()).Scan(&n)
	}); err != nil {
		t.Fatalf("counting the cards: %v", err)
	}
	return n
}

// A withdrawal reaches only the marketing it withdrew, and a lead's
// consent.changed is not about any contact's queue.
func TestAWithdrawalHoldsOnlyTheMarketingItCovers(t *testing.T) {
	t.Parallel()
	p := setupPreflight(t)
	p.connect(t, apptest.GmailReadonlyScope, apptest.GmailSendScope)
	p.stakeADeal(t)
	newsletter := p.scheduleClaiming(t, AnyMap{"communication_context": "marketing", "marketing_purpose": "newsletter"})
	events := p.scheduleClaiming(t, AnyMap{"communication_context": "marketing", "marketing_purpose": "events"})
	// The legacy purpose key names the purpose the engine judges, so a
	// withdrawal reaches it; a message naming no purpose is judged against it.
	legacy := p.scheduleClaiming(t, AnyMap{"communication_context": "marketing", "consent_purpose": "Newsletter"})
	purposeless := p.scheduleClaiming(t, AnyMap{"communication_context": "marketing"})
	legacyOther := p.scheduleClaiming(t, AnyMap{"communication_context": "marketing", "consent_purpose": "events"})

	stop := compose.NewScheduledSendStop(p.Pool, identity.NewService(p.Pool), slog.New(slog.NewTextHandler(io.Discard, nil)))
	changed := func(entityType string) kevents.Envelope {
		return kevents.Envelope{
			EventID: ids.NewV7(), Type: "consent.changed", Version: 1, OccurredAt: clocktest.Now(t).UTC(),
			Entity:  kevents.EntityRef{Type: entityType, ID: uuidOf(t, p.contactID)},
			Payload: []byte(`{"purpose_id":"` + ids.NewV7().String() + `","purpose":"newsletter","new_state":"withdrawn"}`),
			Trace:   kevents.Trace{CorrelationID: ids.NewV7()},
		}
	}
	if err := stop.HandleEvent(context.Background(), changed("lead")); err != nil {
		t.Fatalf("handling a lead's withdrawal: %v", err)
	}
	if status, _ := p.scheduledStatus(t, newsletter); status != activities.ScheduledStatusScheduled {
		t.Fatalf("a lead's withdrawal held a contact's message: %q", status)
	}
	if err := stop.HandleEvent(context.Background(), changed("contact")); err != nil {
		t.Fatalf("handling the withdrawal: %v", err)
	}
	if status, reason := p.scheduledStatus(t, newsletter); status != activities.ScheduledStatusHeld || reason != activities.HeldRecipientStopped {
		t.Fatalf("the withdrawn purpose: status %q reason %q, want held", status, reason)
	}
	if status, _ := p.scheduledStatus(t, events); status != activities.ScheduledStatusScheduled {
		t.Fatalf("another purpose reads %q after a newsletter withdrawal, want it still scheduled", status)
	}
	if status, _ := p.scheduledStatus(t, legacyOther); status != activities.ScheduledStatusScheduled {
		t.Errorf("a legacy key for another purpose reads %q after a newsletter withdrawal, want it still scheduled", status)
	}
	for name, id := range map[string]ids.UUID{"the legacy purpose key": legacy, "no purpose at all": purposeless} {
		if status, reason := p.scheduledStatus(t, id); status != activities.ScheduledStatusHeld || reason != activities.HeldRecipientStopped {
			t.Errorf("%s: status %q reason %q, want held", name, status, reason)
		}
	}
}

// An address the stopped contact no longer holds is not theirs. After it moved
// to another contact, a stop on the first holds nothing sent to it. A stop on
// the contact who holds it now does.
//
// Mutation: drop `ce.archived_at IS NULL` from PendingMarketingToContact, and
// the first stop holds the message.
func TestAStopDoesNotReachAnAddressTheContactNoLongerHolds(t *testing.T) {
	t.Parallel()
	p := setupPreflight(t)
	p.connect(t, apptest.GmailReadonlyScope, apptest.GmailSendScope)
	p.stakeADeal(t)
	marketing := p.scheduleClaiming(t, AnyMap{"communication_context": "marketing"})
	if err := apptest.InWorkspace(p.AppEnv, t, func(tx pgx.Tx) error {
		_, err := tx.Exec(context.Background(),
			`UPDATE contact_email SET archived_at = now() WHERE contact_id = $1`, uuidOf(t, p.contactID))
		return err
	}); err != nil {
		t.Fatalf("taking the address off the first contact: %v", err)
	}
	var holder struct {
		ID string `json:"id"`
	}
	if status := p.Call(t, "POST", "/v1/contacts", AnyMap{
		"source": "manual", "full_name": "New Holder",
		"emails": []AnyMap{{"email": "buyer@preflight.test"}},
	}, nil, &holder); status != http.StatusCreated {
		t.Fatalf("giving the address to another contact → %d", status)
	}

	stop := compose.NewScheduledSendStop(p.Pool, identity.NewService(p.Pool), slog.New(slog.NewTextHandler(io.Discard, nil)))
	suppressed := func(contact string) kevents.Envelope {
		return kevents.Envelope{
			EventID: ids.NewV7(), Type: "consent.suppressed", Version: 1, OccurredAt: clocktest.Now(t).UTC(),
			Entity:  kevents.EntityRef{Type: "contact", ID: uuidOf(t, contact)},
			Payload: []byte(`{"kind":"objection","decided_by_level":"subject"}`),
			Trace:   kevents.Trace{CorrelationID: ids.NewV7()},
		}
	}
	if err := stop.HandleEvent(context.Background(), suppressed(p.contactID)); err != nil {
		t.Fatalf("handling the first contact's stop: %v", err)
	}
	if status, _ := p.scheduledStatus(t, marketing); status != activities.ScheduledStatusScheduled {
		t.Fatalf("a stop on the address's former holder held the message: %q", status)
	}
	if err := stop.HandleEvent(context.Background(), suppressed(holder.ID)); err != nil {
		t.Fatalf("handling the holder's stop: %v", err)
	}
	if status, reason := p.scheduledStatus(t, marketing); status != activities.ScheduledStatusHeld || reason != activities.HeldRecipientStopped {
		t.Fatalf("a stop on the address's holder: status %q reason %q, want held", status, reason)
	}
}
