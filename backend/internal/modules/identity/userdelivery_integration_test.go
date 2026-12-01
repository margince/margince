// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package identity

// A member choosing what the product may send them.
//
// The properties worth a real database: never-chosen is a different answer from
// chosen-none, an omitted field is left alone rather than cleared, a save that
// moves nothing writes nothing, and the change is auditable.

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/values"
)

// The distinction the nullable columns exist for.
//
// A member who never chose follows the installation's default and moves if that
// default moves; one who chose "none" has made a decision that stays. A shape
// that collapsed them would silently freeze today's default for everybody who
// ever opened the settings page.
func TestNeverChosenIsNotTheSameAsChoosingNone(t *testing.T) {
	t.Parallel()
	svc, ctx, _ := seatChoosingALanguage(t)

	fresh, err := svc.MyDelivery(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if fresh.Weekly != nil {
		t.Errorf("a seat that never chose reads as %q, wanted absent", *fresh.Weekly)
	}

	none := DeliveryNone
	after, err := svc.SaveMyDelivery(ctx, Delivery{Weekly: &none})
	if err != nil {
		t.Fatal(err)
	}
	if after.Weekly == nil || *after.Weekly != DeliveryNone {
		t.Errorf("after choosing none the setting reads as %v, wanted none", after.Weekly)
	}
}

// An omitted field is left alone, never cleared.
//
// A client that renders three controls and sends two must not reset the third —
// the settings page is exactly where that mistake costs somebody their mail
// without anybody choosing it.
func TestAnOmittedFieldIsLeftAlone(t *testing.T) {
	t.Parallel()
	svc, ctx, _ := seatChoosingALanguage(t)

	email, none := DeliveryEmail, DeliveryNone
	if _, err := svc.SaveMyDelivery(ctx, Delivery{MorningBrief: &email, Weekly: &none}); err != nil {
		t.Fatal(err)
	}

	// A second save that mentions only the weekly.
	quiet := true
	after, err := svc.SaveMyDelivery(ctx, Delivery{QuietDay: &quiet})
	if err != nil {
		t.Fatal(err)
	}

	if after.MorningBrief == nil || *after.MorningBrief != DeliveryEmail {
		t.Errorf("the untouched morning setting came back as %v, wanted the email it held",
			after.MorningBrief)
	}
	if after.Weekly == nil || *after.Weekly != DeliveryNone {
		t.Errorf("the untouched weekly setting came back as %v, wanted the none it held",
			after.Weekly)
	}
}

// A save that moves nothing writes nothing.
//
// A settings page saves on every render, and a ledger full of changes nobody
// made is a ledger nobody can read.
func TestASaveThatChangesNothingWritesNothing(t *testing.T) {
	t.Parallel()
	svc, ctx, userID := seatChoosingALanguage(t)

	email := DeliveryEmail
	if _, err := svc.SaveMyDelivery(ctx, Delivery{MorningBrief: &email}); err != nil {
		t.Fatal(err)
	}
	before := deliveryAudits(t, svc, userID)
	if before != 1 {
		t.Fatalf("the first save wrote %d audit rows, wanted 1 — without this the "+
			"no-op check below proves nothing", before)
	}
	assertDeliveryWriteReadsBack(t, svc, userID)

	if _, err := svc.SaveMyDelivery(ctx, Delivery{MorningBrief: &email}); err != nil {
		t.Fatal(err)
	}

	if after := deliveryAudits(t, svc, userID); after != before {
		t.Errorf("re-choosing the same setting wrote %d further audit rows, wanted none",
			after-before)
	}
}

// A choice outside the vocabulary is refused rather than stored.
func TestAnUnknownDeliveryChoiceIsRefused(t *testing.T) {
	t.Parallel()
	svc, ctx, _ := seatChoosingALanguage(t)

	pigeon := "carrier_pigeon"
	if _, err := svc.SaveMyDelivery(ctx, Delivery{Weekly: &pigeon}); err == nil {
		t.Error("an unknown delivery choice was accepted")
	}

	hour := 47
	if _, err := svc.SaveMyDelivery(ctx, Delivery{HourLocal: &hour}); err == nil {
		t.Error("an hour outside a day was accepted")
	}
}

// A team that is gone is a choice to correct on its field, not a missing route.
func TestAGoneTeamIsRefusedOnItsField(t *testing.T) {
	t.Parallel()
	svc, ctx, userID := seatChoosingALanguage(t)
	ctx = principal.WithActor(ctx, principal.Principal{
		Type: principal.PrincipalHuman, ID: "human:" + userID.String(), UserID: userID,
		Permissions: principal.Permissions{
			Objects: map[string]principal.ObjectGrant{
				"deal":           {Read: true},
				"team_oversight": {Read: true},
			},
			RowScope: principal.RowScopeAll,
		},
	})

	gone, team := ids.NewV7(), RoutineTeam
	_, err := svc.SaveMyDelivery(ctx, Delivery{Scope: &team, TeamID: &gone})
	var fault *values.ParseError
	if !errors.As(err, &fault) || fault.Field != "routine_mail_team_id" || fault.Code != deliveryTeamGone {
		t.Fatalf("a team no row holds answered %v, wanted %s on routine_mail_team_id", err, deliveryTeamGone)
	}
}

// deliveryAudits counts the audit rows a delivery write leaves behind.
func deliveryAudits(t *testing.T, svc *Service, userID ids.UUID) int {
	t.Helper()
	ctx := context.Background()
	var n int
	if err := svc.db.Tx(ctx, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx,
			`SELECT count(*) FROM audit_log
			  WHERE entity_type = 'user' AND entity_id = $1
			    AND after ? 'morning_brief_delivery'`, userID).Scan(&n)
	}); err != nil {
		t.Fatal(err)
	}
	return n
}

// assertDeliveryWriteReadsBack reads the newest user_delivery.changed on the
// seat and the audit row its trace names. The seat row must share their transaction.
func assertDeliveryWriteReadsBack(t *testing.T, svc *Service, userID ids.UUID) {
	t.Helper()
	ctx := context.Background()
	var rowXact, auditXact, eventXact string
	if err := svc.db.Tx(ctx, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `
			SELECT u.xmin::text, a.xmin::text, o.xmin::text
			  FROM event_outbox o
			  JOIN audit_log a ON a.id::text = o.envelope #>> '{trace,audit_log_id}'
			  JOIN app_user u ON u.id = a.entity_id
			 WHERE o.envelope->>'type' = 'user_delivery.changed' AND o.envelope #>> '{entity,id}' = u.id::text
			   AND a.entity_type = 'user' AND a.action = 'update' AND u.id = $1
			 ORDER BY o.seq DESC LIMIT 1`, userID).Scan(&rowXact, &auditXact, &eventXact)
	}); err != nil {
		t.Fatalf("reading back the delivery change with its audit row: %v", err)
	}
	if auditXact != rowXact || eventXact != rowXact {
		t.Errorf("the seat, audit and event were written by transactions %s, %s and %s; they must be one",
			rowXact, auditXact, eventXact)
	}
}
