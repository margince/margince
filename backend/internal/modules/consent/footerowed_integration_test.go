// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package consent

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/ports/commsauthz"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

// stageFollowupRefusedAsMarketing stages a deal follow-up that the engine reads
// as marketing and refuses under enforce, and checks transmit still refuses it.
// footer holds what the caller states about the body's advertising duties.
func stageFollowupRefusedAsMarketing(t *testing.T, e *resolveEnv, footer commsauthz.Request) ids.UUID {
	t.Helper()
	e.livesIn(t, reviewableMarketingCountry())
	e.seedPurpose(t, "newsletter", "marketing")
	delivery := e.plantDelivery(t)
	if err := e.store.db.Tx(e.ctx, func(tx pgx.Tx) error {
		set, err := e.gate.AuthorizeStagingTx(e.ctx, tx, delivery, commsauthz.Request{
			Recipients: []connector.Recipient{{Email: e.address}}, Context: commsauthz.CategoryActiveDealFollowup,
			Subject: "S", Body: "b",
			OmitsAdvertisingDuties: footer.OmitsAdvertisingDuties, CarriesAdvertisingDuties: footer.CarriesAdvertisingDuties,
		})
		if err != nil {
			return err
		}
		if d := set.Decisions[0]; d.Resolved != commsauthz.CategoryMarketing || d.Verdict == commsauthz.VerdictAllow {
			t.Fatalf("staging decision = %+v, want a refusal read as marketing", d)
		}
		return nil
	}); err != nil {
		t.Fatalf("staging the delivery: %v", err)
	}
	if ticket := transmitFollowup(t, e, delivery, 1); ticket.Allowed {
		t.Fatalf("transmit before consent = %+v, want the refusal staging recorded", ticket)
	}
	return delivery
}

func transmitFollowup(t *testing.T, e *resolveEnv, delivery ids.UUID, attempt int) commsauthz.TransmitTicket {
	t.Helper()
	ticket, err := e.gate.AuthorizeTransmit(e.ctx, commsauthz.TransmitRequest{
		DeliveryID: delivery, Attempt: attempt, Recipients: []connector.Recipient{{Email: e.address}},
		Subject: "S", Body: "b",
	})
	if err != nil {
		t.Fatalf("authorizing the transmit: %v", err)
	}
	return ticket
}

// TestATransmitRefusesAFooterOwedSinceStaging: a deal follow-up refused as
// marketing is staged without the footer, as a send anyway goes out as the
// claimed kind. Observe mode then lifts that refusal, so transmit names the
// missing footer, a refusal no recorded decision can answer.
//
// Mutation: drop the footerOwedSinceStaging check in transmitVerdictTx.
func TestATransmitRefusesAFooterOwedSinceStaging(t *testing.T) {
	t.Parallel()
	e := setupResolve(t)
	delivery := stageFollowupRefusedAsMarketing(t, e, commsauthz.Request{OmitsAdvertisingDuties: true})
	e.grantNewsletter(t)
	e.observeEveryCategory(t)
	ticket := transmitFollowup(t, e, delivery, 2)
	if ticket.Allowed || ticket.ConsentRefused || ticket.Reason != errFooterOwedSinceStaging.Error() {
		t.Errorf("transmit under observe = %+v, want a refusal for the missing footer", ticket)
	}
}

// TestATransmitTrustsTheFooterTheStagedBodyCarried: the same refused follow-up,
// staged with the footer in its body. Consent and observe mode then make it
// marketing that sends, and transmit must not ask for a footer already there.
//
// Mutation: derive the staged footer from the refused decision instead of the
// stored advertising_footer key, and transmit refuses for the missing footer.
func TestATransmitTrustsTheFooterTheStagedBodyCarried(t *testing.T) {
	t.Parallel()
	e := setupResolve(t)
	delivery := stageFollowupRefusedAsMarketing(t, e, commsauthz.Request{CarriesAdvertisingDuties: true})
	e.grantNewsletter(t)
	e.observeEveryCategory(t)
	if ticket := transmitFollowup(t, e, delivery, 2); ticket.Reason == errFooterOwedSinceStaging.Error() {
		t.Errorf("transmit under observe = %+v, want no refusal for a footer the body carried", ticket)
	}
}

// TestAStagingRowWithoutAFooterRecordIsParkedOnceTheFooterIsOwed: a row with no
// advertising_footer key counts the footer only if its own set owed it. Such a
// row comes from a caller that stated nothing, or from before the key.
//
// Mutation: read a missing key as carried whenever a recipient resolved to
// marketing, and both cases transmit without refusing for the footer.
func TestAStagingRowWithoutAFooterRecordIsParkedOnceTheFooterIsOwed(t *testing.T) {
	t.Parallel()
	for name, stage := range map[string]func(*testing.T, *resolveEnv) ids.UUID{
		"a caller that states nothing": func(t *testing.T, e *resolveEnv) ids.UUID {
			return stageFollowupRefusedAsMarketing(t, e, commsauthz.Request{})
		},
		"a row staged before the key": func(t *testing.T, e *resolveEnv) ids.UUID {
			delivery := stageFollowupRefusedAsMarketing(t, e, commsauthz.Request{CarriesAdvertisingDuties: true})
			tag, err := e.owner.Exec(context.Background(), `
				UPDATE communication_decision SET evidence = evidence - 'advertising_footer'
				 WHERE delivery_id = $1 AND phase = 'staging' AND evidence ? 'advertising_footer'`, delivery)
			if err != nil || tag.RowsAffected() == 0 {
				t.Fatalf("removing the footer record from the staging row: %v (rows %d)", err, tag.RowsAffected())
			}
			return delivery
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			e := setupResolve(t)
			delivery := stage(t, e)
			e.grantNewsletter(t)
			e.observeEveryCategory(t)
			if ticket := transmitFollowup(t, e, delivery, 2); ticket.Allowed || ticket.Reason != errFooterOwedSinceStaging.Error() {
				t.Errorf("transmit under observe = %+v, want a refusal for the footer", ticket)
			}
		})
	}
}
