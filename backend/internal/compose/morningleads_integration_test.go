// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package compose

// A lead the morning mail names is held until the send, as a deal is.

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/compose/integration"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

const mailedLeadName = "Anna Weber"

// seedDueLead files a lead that wrote in two hours before the morning and has
// no answer, so Home lists it for its owner, or for the team when nobody owns it.
func seedDueLead(t *testing.T, b *briefJobEnv, morning time.Time, owner *ids.UUID) ids.UUID {
	t.Helper()
	b.WsExec(t, `UPDATE role SET permissions = jsonb_set(permissions, '{objects,lead}', '{"read":true,"update":true}'::jsonb) WHERE key = 'brief_reader'`)
	b.WsExec(t, `INSERT INTO setting (key, value) VALUES
		('contacts.first_response_enabled', 'true'::jsonb),
		('contacts.first_response_target_minutes', to_jsonb(60::int))
	 ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value`)
	lead, at, inbound := ids.NewV7(), morning.Add(-2*time.Hour), "inbound"
	const email = "anna@example.test"
	b.WsExec(t, `INSERT INTO lead (id, full_name, email, status, source, captured_by, owner_id, created_at)
		VALUES ($1, $2, $3, 'new', 'inbound', 'human:x', $4, $5)`, lead, mailedLeadName, email, owner, at)
	if _, _, err := b.Activities.LogActivity(b.Admin(), activities.LogActivityInput{
		Kind: "email", Subject: new("Enquiry"), Direction: &inbound, OccurredAt: &at, CounterpartyEmail: email,
		Links: []activities.ActivityLinkInput{{EntityType: "lead", EntityID: lead}},
	}); err != nil {
		t.Fatal(err)
	}
	return lead
}

func TestALeadThatChangedBeforeTheReservationIsNotMailed(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		unassigned bool
		change     func(t *testing.T, b *briefJobEnv, lead ids.UUID)
	}{
		"handed to a colleague": {change: func(t *testing.T, b *briefJobEnv, lead ids.UUID) {
			b.WsExec(t, `UPDATE lead SET owner_id = $2 WHERE id = $1`, lead, b.Rep2)
		}},
		"archived": {change: func(t *testing.T, b *briefJobEnv, lead ids.UUID) {
			b.WsExec(t, `UPDATE lead SET archived_at = now() WHERE id = $1`, lead)
		}},
		"unassigned and taken by a colleague": {unassigned: true, change: func(t *testing.T, b *briefJobEnv, lead ids.UUID) {
			b.WsExec(t, `UPDATE lead SET owner_id = $2 WHERE id = $1`, lead, b.Rep2)
		}},
		"unassigned and answered": {unassigned: true, change: func(t *testing.T, b *briefJobEnv, lead ids.UUID) {
			b.WsExec(t, `UPDATE lead SET first_response_at = now() WHERE id = $1`, lead)
		}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			relay := &countingMailer{}
			b := setupBriefJob(t).withMailer(relay)
			morning := time.Date(2026, 6, 4, 9, 0, 0, 0, time.UTC)
			b.now = morning
			owner := &b.Rep1
			if tc.unassigned {
				owner = nil
			}
			seedWorkFor(t, b.Env, morning, b.Rep1)
			lead := seedDueLead(t, b, morning, owner)
			ctx := liveSeatCtx(t, b.Env, b.Rep1)
			candidate, ready, err := b.worker.prepareMorningMail(ctx, morning)
			if err != nil || !ready || !strings.Contains(candidate.body.Text, mailedLeadName) {
				t.Fatalf("the first read did not name the lead (ready %v, err %v)", ready, err)
			}
			tc.change(t, b, lead)
			b.worker.sendMorning(ctx, candidate, morning)
			if relay.count() != 1 {
				t.Fatalf("the rest of the morning was mailed %d times, want once", relay.count())
			}
			if strings.Contains(relay.bodies[0], mailedLeadName) {
				t.Errorf("the mail names a lead Home no longer offers the reader:\n%s", relay.bodies[0])
			}
		})
	}
}

// The render reads Home again, so only the hold itself sees a change that
// lands after the last reading.
func TestALeadHandedOverAfterTheLastReadingRefusesTheReservation(t *testing.T) {
	t.Parallel()
	b := setupBriefJob(t)
	now := clocktest.Now(t)
	lead := seedDueLead(t, b, now, &b.Rep1)
	reader := liveSeatCtx(t, b.Env, b.Rep1)
	refs := morningRefs([]morningItem{{source: morningHomeLead, id: lead.String()}}, digestLines{})
	basis := readBasis(reader, t, b.Env, b.Rep1, refs, now)
	if len(basis.excluded) != 0 || !hasRow(basis, mailedLeadBasis) {
		t.Fatalf("the basis does not rest on the lead: %+v", basis)
	}
	if err := holdBasis(reader, b.Env, basis, now); err != nil {
		t.Fatalf("an unchanged lead refused the reservation: %v", err)
	}
	if _, err := integration.OwnerConn(t).Exec(context.Background(), `UPDATE lead SET owner_id = $2 WHERE id = $1`, lead, b.Rep2); err != nil {
		t.Fatal(err)
	}
	if err := holdBasis(reader, b.Env, basis, now); !errors.Is(err, errSendBasisChanged) {
		t.Fatalf("a lead handed to a colleague returned %v, want the reservation refused", err)
	}
	if again := readBasis(reader, t, b.Env, b.Rep1, refs, now); !again.excluded[lead] {
		t.Fatal("a lead handed to a colleague is still in the basis")
	}
}
