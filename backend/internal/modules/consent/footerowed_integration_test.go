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
func stageFollowupRefusedAsMarketing(t *testing.T, e *resolveEnv, omitsFooter bool) ids.UUID {
	t.Helper()
	e.livesIn(t, reviewableMarketingCountry())
	e.seedPurpose(t, "newsletter", "marketing")
	delivery := e.plantDelivery(t)
	if err := e.store.db.Tx(e.ctx, func(tx pgx.Tx) error {
		set, err := e.gate.AuthorizeStagingTx(e.ctx, tx, delivery, commsauthz.Request{
			Recipients: []connector.Recipient{{Email: e.address}}, Context: commsauthz.CategoryActiveDealFollowup,
			Subject: "S", Body: "b", OmitsAdvertisingDuties: omitsFooter,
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
// marketing is staged without the unsubscribe footer, because a send anyway
// goes out as the claimed kind. An admin then switches to observe mode, where
// that refusal no longer binds, so the recipient would get marketing. Transmit
// names the missing footer, a refusal no recorded decision can answer.
//
// Mutation: drop the footerOwedSinceStaging check in transmitVerdictTx and
// the reason no longer names the footer.
func TestATransmitRefusesAFooterOwedSinceStaging(t *testing.T) {
	t.Parallel()
	e := setupResolve(t)
	delivery := stageFollowupRefusedAsMarketing(t, e, true)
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
	delivery := stageFollowupRefusedAsMarketing(t, e, false)
	e.grantNewsletter(t)
	e.observeEveryCategory(t)
	if ticket := transmitFollowup(t, e, delivery, 2); ticket.Reason == errFooterOwedSinceStaging.Error() {
		t.Errorf("transmit under observe = %+v, want no refusal for a footer the body carried", ticket)
	}
}

// TestAStagingRowWithoutAFooterRecordCarriedItWhenReadAsMarketing: a row staged
// before the footer was recorded has no advertising_footer key. Such a body
// carried the footer whenever an identified recipient resolved to marketing.
//
// Mutation: read an absent key as "no footer", and transmit refuses for it.
func TestAStagingRowWithoutAFooterRecordCarriedItWhenReadAsMarketing(t *testing.T) {
	t.Parallel()
	e := setupResolve(t)
	delivery := stageFollowupRefusedAsMarketing(t, e, true)
	tag, err := e.owner.Exec(context.Background(), `
		UPDATE communication_decision SET evidence = evidence - 'advertising_footer'
		 WHERE delivery_id = $1 AND phase = 'staging' AND evidence ? 'advertising_footer'`, delivery)
	if err != nil || tag.RowsAffected() == 0 {
		t.Fatalf("removing the footer record from the staging row: %v (rows %d)", err, tag.RowsAffected())
	}
	e.grantNewsletter(t)
	e.observeEveryCategory(t)
	if ticket := transmitFollowup(t, e, delivery, 2); ticket.Reason == errFooterOwedSinceStaging.Error() {
		t.Errorf("transmit under observe = %+v, want the footer a marketing reading implied", ticket)
	}
}
