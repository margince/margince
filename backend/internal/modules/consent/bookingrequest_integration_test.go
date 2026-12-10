// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package consent

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/ports/commsauthz"
)

// booked plants a meeting the subject booked through a public booking page,
// a week out, and records its inquiry the way the booking door does.
func (e *resolveEnv) booked(t *testing.T, status string) ids.UUID {
	t.Helper()
	ctx := context.Background()
	meeting := ids.NewV7()
	if _, err := e.owner.Exec(ctx, `
		INSERT INTO activity (id, kind, occurred_at, source, captured_by, meeting_status)
		VALUES ($1, 'meeting', now() + interval '7 days', 'public_booking', 'system:public_booking', $2)`,
		meeting, status); err != nil {
		t.Fatalf("planting the booked meeting: %v", err)
	}
	if _, err := e.owner.Exec(ctx, `
		INSERT INTO activity_participant (activity_id, contact_id, role) VALUES ($1, $2, 'attendee')`,
		meeting, e.contact); err != nil {
		t.Fatalf("planting the booker: %v", err)
	}
	if err := e.store.RecordInquiry(e.ctx, e.contact, meeting, e.address); err != nil {
		t.Fatalf("recording the booking's inquiry: %v", err)
	}
	return meeting
}

// resolveFor asks the engine what a message to address is, for this env's subject.
func (e *resolveEnv) resolveFor(t *testing.T, address string, req commsauthz.Request) resolution {
	t.Helper()
	var out resolution
	if err := e.store.db.Tx(e.ctx, func(tx pgx.Tx) error {
		var err error
		out, err = e.gate.resolveCategory(e.ctx, tx, req, subjectRef{Kind: entityContact, ID: e.contact.String(), Address: address})
		return err
	}); err != nil {
		t.Fatalf("resolving: %v", err)
	}
	return out
}

// A public booking is the booker's request about every deal its meeting is
// filed on, held or not, for the address they booked from only.
//
// Mutation: drop the booking arm from requestedNegotiation and every allowed
// case is refused; write the inquiry without its address and "another address"
// is allowed.
func TestABookingIsTheBookersRequestAboutTheDealItsMeetingIsFiledOn(t *testing.T) {
	t.Parallel()
	const otherAddress = "dana@home.test"
	for name, tc := range map[string]struct {
		status  string
		filed   bool
		retract bool
		to      string
		allowed bool
	}{
		"a booked meeting":                {status: "booked", filed: true, allowed: true},
		"a held meeting":                  {status: "held", filed: true, allowed: true},
		"a canceled meeting":              {status: "canceled", filed: true, allowed: true},
		"a no-show":                       {status: "no_show", filed: true, allowed: true},
		"another address of the booker":   {status: "held", filed: true, to: otherAddress},
		"a meeting not filed on the deal": {status: "held"},
		"a retracted booking":             {status: "held", filed: true, retract: true},
	} {
		t.Run(name, func(t *testing.T) {
			e := setupResolve(t)
			if _, err := e.owner.Exec(context.Background(), `
				INSERT INTO contact_email (contact_id, email, is_primary, source, captured_by)
				VALUES ($1, $2, false, 'manual', 'human:x')`, e.contact, otherAddress); err != nil {
				t.Fatal(err)
			}
			deal := e.openDeal(t, "open", true)
			meeting := e.booked(t, tc.status)
			if tc.filed {
				e.fileOnDeal(t, meeting, deal)
			}
			if tc.retract {
				if _, err := e.owner.Exec(context.Background(), `
					UPDATE consent_qualifying_event SET retracted_at = @at WHERE source_entity_id = @meeting`,
					pgx.StrictNamedArgs{"at": clocktest.Now(t), "meeting": meeting}); err != nil {
					t.Fatal(err)
				}
			}
			to := e.address
			if tc.to != "" {
				to = tc.to
			}

			got := e.resolveFor(t, to, commsauthz.Request{
				Context: commsauthz.CategoryActiveDealFollowup, Evidence: commsauthz.Evidence{DealID: deal},
			})
			if tc.allowed {
				if !got.Supported || got.Category != commsauthz.CategoryActiveDealFollowup {
					t.Fatalf("follow-up to %s = %+v, want a supported deal follow-up", to, got)
				}
				return
			}
			if got.Supported || got.Reason != commsauthz.ReasonDealNotRequested {
				t.Fatalf("follow-up to %s: supported=%v reason=%q, want deal_not_requested", to, got.Supported, got.Reason)
			}
		})
	}
}
