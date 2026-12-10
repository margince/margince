// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package consent

import (
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/shared/ports/commsauthz"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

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
	e.livesIn(t, reviewableMarketingCountry())
	e.seedPurpose(t, "newsletter", "marketing")
	delivery := e.plantDelivery(t)
	recipients := []connector.Recipient{{Email: e.address}}
	if err := e.store.db.Tx(e.ctx, func(tx pgx.Tx) error {
		set, err := e.gate.AuthorizeStagingTx(e.ctx, tx, delivery, commsauthz.Request{
			Recipients: recipients, Context: commsauthz.CategoryActiveDealFollowup,
			Subject: "S", Body: "b", OmitsAdvertisingDuties: true,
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
	transmit := func(attempt int) commsauthz.TransmitTicket {
		ticket, err := e.gate.AuthorizeTransmit(e.ctx, commsauthz.TransmitRequest{
			DeliveryID: delivery, Attempt: attempt, Recipients: recipients,
			Subject: "S", Body: "b",
		})
		if err != nil {
			t.Fatalf("authorizing the transmit: %v", err)
		}
		return ticket
	}
	if ticket := transmit(1); ticket.Allowed {
		t.Fatalf("transmit before consent = %+v, want the refusal staging recorded", ticket)
	}
	e.grantNewsletter(t)
	e.observeEveryCategory(t)
	ticket := transmit(2)
	if ticket.Allowed || ticket.ConsentRefused || ticket.Reason != errFooterOwedSinceStaging.Error() {
		t.Errorf("transmit under observe = %+v, want a refusal for the missing footer", ticket)
	}
}
