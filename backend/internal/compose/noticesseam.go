// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

// The notification transport: a durable notice row with its own read-state.
// Recording the row IS the delivery, which is what lets an engine record a
// notify action successful the moment Notify returns without claiming a
// channel this repo does not have — the exact honesty the nil-Notifier skip
// used to protect.

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/modules/identity"
	"github.com/margince/margince/backend/internal/modules/notices"
	"github.com/margince/margince/backend/internal/platform/mailcopy"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/systemtext"
	"github.com/margince/margince/backend/internal/shared/ports/datasource"
)

// noticeKindAutomation labels a notice an automation's notify action raised.
const noticeKindAutomation = "automation"

// noticeKindLeadSLA labels the lead-SLA escalation notice.
const noticeKindLeadSLA = "lead_sla"

// noticeKindCaptureBacklog labels the notice raised when a seat's capture
// backlog stops moving.
const noticeKindCaptureBacklog = "capture_backlog_stalled"

// noticesNotifier adapts the notices store onto automation's Notifier seam.
// The recipient arrives from the automation's own decoded arguments; the
// store's FK is what refuses a recipient who is not a live seat, and the
// principal (the engine's system identity) is what captured_by records — the
// notice never impersonates anyone.
type noticesNotifier struct{ store *notices.Store }

func (n noticesNotifier) Notify(
	ctx context.Context, recipient ids.UUID, subject, body string, target datasource.EntityRef, dedupe string, origin *commonapi.NoticeOrigin,
) error {
	_, err := n.store.Create(ctx, notices.NewNotice{
		SystemText: systemtext.MessageIn(ctx),
		Recipient:  ids.From[ids.UserKind](recipient),
		Kind:       noticeKindAutomation,
		Origin:     origin,
		DedupeKey:  dedupe,
		Subject:    subject,
		Body:       body,
		// A firing that named no record writes no target: the zero EntityRef
		// carries an empty type, and Target.Named() is what the store asks.
		Target: notices.Target{Type: string(target.Type), ID: target.ID},
	})
	return err
}

// NotifyTx writes an automation notice on the caller's transaction, for a
// notice that must commit with the change it announces: a rule pausing itself.
func (n noticesNotifier) NotifyTx(
	ctx context.Context, tx pgx.Tx, recipient ids.UUID, subject, body string, target datasource.EntityRef, dedupe string,
) error {
	_, err := n.store.CreateTx(ctx, tx, notices.NewNotice{
		SystemText: systemtext.MessageIn(ctx),
		Recipient:  ids.From[ids.UserKind](recipient),
		Kind:       noticeKindAutomation,
		DedupeKey:  dedupe,
		Subject:    subject,
		Body:       body,
		Target:     notices.Target{Type: string(target.Type), ID: target.ID},
	})
	return err
}

// NewBacklogStallNotifier raises the capture-backlog notice for one seat.
//
// Straight to notices.Store.Create rather than through the Notifier seam,
// because this caller HAS a natural key for the event and the seam has no way to
// carry one. The key names the seat and the day: a stall is a standing condition
// and the pass that finds it runs hourly, so without a key it writes one line
// per sweep forever, and with a key that named only the seat it would write one
// line ever and go unnoticed on the second week.
func NewBacklogStallNotifier(
	store *notices.Store, pool *pgxpool.Pool, clock func() time.Time,
) BacklogNotifier {
	return func(ctx context.Context, seat ids.UUID, waiting int) error {
		// The notice is stored and the digest mail quotes its subject, so it
		// speaks the installation's language in both places.
		words := mailcopy.For(identity.BaseLanguageForPrompt(ctx, pool))
		_, err := store.Create(ctx, notices.NewNotice{
			Recipient:  ids.From[ids.UserKind](seat),
			Kind:       noticeKindCaptureBacklog,
			SystemText: &systemtext.Message{Subject: systemtext.Sentence("notice.NoticeBacklogSubject"), Body: systemtext.Sentence("notice.NoticeBacklogBody", systemtext.Count(int64(waiting)))},
			Subject:    words.NoticeBacklogSubject,
			Body:       fmt.Sprintf(words.NoticeBacklogBody, waiting),
			DedupeKey: fmt.Sprintf("capture_backlog_stalled:%s:%s",
				seat, clock().UTC().Format(time.DateOnly)),
		})
		return err
	}
}
