// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package consent

import (
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/shared/ports/commsauthz"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

// The final send check runs read-only, so nothing it reaches may lock a row.
// Every category is staged naming every kind of evidence record, then checked
// again at the wire: each answers, none fails on the database.
//
// Mutation: probe the named deal with auth.EnsureLinkTarget again and the
// categories that reach the validators fail with SQLSTATE 25006.
func TestTheFinalSendCheckReadsEveryEvidenceRecordWithoutALock(t *testing.T) {
	t.Parallel()
	for _, category := range commsauthz.Categories() {
		t.Run(string(category), func(t *testing.T) {
			t.Parallel()
			e := setupResolve(t)
			company := e.company(t)
			deal := e.openDeal(t, "open", true)
			req := commsauthz.Request{
				Recipients: []connector.Recipient{{Email: e.address}}, Context: category,
				Subject: "S", Body: "b",
				Evidence: commsauthz.Evidence{
					DealID: deal, InvoiceID: e.invoice(t, company, false), ContractID: e.contract(t, company, &deal),
					ActivityID: e.inboundFrom(t, "their-thread", e.address, clocktest.Now(t).Add(-24*time.Hour)),
				},
			}
			delivery := e.plantDelivery(t)
			if err := e.store.db.Tx(e.ctx, func(tx pgx.Tx) error {
				_, err := e.gate.AuthorizeStagingTx(e.ctx, tx, delivery, req)
				return err
			}); err != nil {
				t.Fatalf("staging: %v", err)
			}
			wire := commsauthz.TransmitRequest{DeliveryID: delivery, Attempt: 1, Recipients: req.Recipients, Subject: "S", Body: "b"}
			issued, err := e.gate.AuthorizeTransmit(e.ctx, wire)
			if err != nil {
				t.Fatalf("authorizing the transmit: %v", err)
			}
			if _, err := e.gate.RecheckTransmit(e.ctx, wire, issued); err != nil {
				t.Fatalf("the final send check failed instead of answering: %v", err)
			}
		})
	}
}

// A refused message sent on a recorded exception is checked again at the wire
// too, which reads the exception and every stop recorded after it.
//
// Mutation: lock a row in instructionStillAnswers and this check fails with
// SQLSTATE 25006 instead of answering.
func TestTheFinalSendCheckReadsAnExceptionWithoutALock(t *testing.T) {
	t.Parallel()
	e := setupResolve(t)
	delivery, authorize := e.stagedMarketingDelivery(t)
	e.putUnderException(t, delivery, false)
	issued := authorize(1)
	if !issued.ConsentRefused {
		t.Fatalf("issued ticket %+v, want a refusal the exception answers", issued)
	}
	if _, err := e.gate.RecheckTransmit(e.ctx, transmitRequestForTest(e, delivery, 1), issued); err != nil {
		t.Fatalf("the final send check failed instead of answering: %v", err)
	}
}
