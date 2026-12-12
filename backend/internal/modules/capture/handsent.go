// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capture

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/shared/kernel/correspondence"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

// HandSentCopy identifies an attested outbound email from its owner’s mailbox.
type HandSentCopy struct {
	Seat, Connection  ids.UUID
	Activity          ids.ActivityID
	Provider, Subject string
	To, Cc, Bcc       []string
	SentAt            time.Time
}

// HandSentReconcile matches a captured email against waiting deliveries.
type HandSentReconcile func(context.Context, pgx.Tx, HandSentCopy) error

// WithHandSentReconcile connects outbound capture to delivery reconciliation.
func (s *Sink) WithHandSentReconcile(reconcile HandSentReconcile) *Sink {
	s.handSentReconcile = reconcile
	return s
}

func (s *Sink) reconcileHandSentTx(ctx context.Context, tx pgx.Tx, rec connector.NormalizedRecord, activity ids.UUID) error {
	connection := runConnection(ctx)
	fields, ok := rec.Fields.(ActivityFields)
	if s.handSentReconcile == nil || !ok || connection == nil || rec.NaturalKey.SourceSystem != connector.EmailSourceSystem {
		return nil
	}
	rec, fields, err := s.asSentFromOwnAddressTx(ctx, tx, rec, fields)
	if err != nil || fields.Direction != connector.DirectionOutbound || !rec.Counterparty.SentByOwner() {
		return err
	}
	if fields.Envelope == nil || fields.Envelope.RecipientsUnreadable || fields.OccurredAt.IsZero() || fields.DateOnly {
		return nil
	}
	return s.handSentReconcile(ctx, tx, HandSentCopy{
		Seat: actorUserID(ctx), Connection: *connection, Activity: ids.From[ids.ActivityKind](activity),
		Provider: deliveringConnector(ctx), Subject: fields.Subject, To: fields.Envelope.DirectRecipients, Cc: capturedCopyRecipients(fields.Envelope), Bcc: fields.Envelope.BlindRecipients, SentAt: fields.OccurredAt,
	})
}

func capturedCopyRecipients(envelope *MailEnvelope) []string {
	cc := envelope.CopyRecipients
	if cc == nil {
		direct := map[string]bool{}
		for _, address := range envelope.DirectRecipients {
			direct[correspondence.Fold(address)] = true
		}
		for _, address := range envelope.OpenRecipients {
			if !direct[correspondence.Fold(address)] {
				cc = append(cc, address)
			}
		}
	}
	return cc
}
