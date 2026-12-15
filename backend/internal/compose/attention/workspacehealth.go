// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package attention

// The stores behind WorkspaceHealth. Each is the module's own workspace read,
// the one the System health page and the per-seat lanes already use.

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/aiactivity"
	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// WorkspaceHealthStores reads the workspace's System issues for Home.
type WorkspaceHealthStores struct {
	DB       *database.DB
	Bookings *activities.Store
	AIWork   *aiactivity.Store
	Now      func() time.Time
}

// OthersCapture lists the connections that need care, other than the reader's own,
// and the messaging accounts that wait for an admin.
func (w WorkspaceHealthStores) OthersCapture(ctx context.Context) ([]WorkspaceCapture, error) {
	me, ok := principal.Actor(ctx)
	if !ok {
		return nil, apperrors.ErrPermissionDenied
	}
	var out []WorkspaceCapture
	err := w.DB.Tx(ctx, func(tx pgx.Tx) error {
		concerns, err := capture.FleetConcernsTx(ctx, tx, w.Now())
		if err != nil {
			return err
		}
		for _, c := range concerns {
			if c.UserID != nil && *c.UserID == me.UserID {
				continue
			}
			item := WorkspaceCapture{ConnectionID: c.Connection.ID, Since: c.Connection.ConcernSince}
			if c.Connection.AccountLabel != nil {
				item.AccountLabel = *c.Connection.AccountLabel
			}
			out = append(out, item)
		}
		accounts, err := capture.MessagingAccountConcernsTx(ctx, tx, w.Now())
		if err != nil {
			return err
		}
		for _, c := range accounts {
			out = append(out, messagingAccountOf(c))
		}
		return nil
	})
	return out, err
}

// OwnMessaging lists the messaging accounts the reader's own seats file
// through that wait for an admin, as System health counts them.
func (w WorkspaceHealthStores) OwnMessaging(ctx context.Context) ([]WorkspaceCapture, error) {
	var out []WorkspaceCapture
	err := w.DB.Tx(ctx, func(tx pgx.Tx) error {
		accounts, err := capture.OwnMessagingAccountConcernsTx(ctx, tx, w.Now())
		for _, c := range accounts {
			out = append(out, messagingAccountOf(c))
		}
		return err
	})
	return out, err
}

func messagingAccountOf(c capture.MessagingConcern) WorkspaceCapture {
	return WorkspaceCapture{
		ConnectionID: c.ConnectionID, SeatID: c.SeatID, LinkSeats: c.LinkSeats, AccountLabel: c.AccountLabel, Since: c.Since,
		Messaging: messagingOf(c),
	}
}

// messagingOf names the channel and cause of an account on the Messaging
// accounts page, which lists Telegram bots beside the accounts chat seats file
// through. Any other channel stays a capture issue, fixed in Diagnostics.
func messagingOf(c capture.MessagingConcern) *crmcontracts.HomeSystemMessaging {
	if c.Provider != capture.ProviderTelegram && !capture.IsChatSeatProvider(c.Provider) {
		return nil
	}
	return &crmcontracts.HomeSystemMessaging{Provider: c.Provider, Concern: crmcontracts.HomeSystemMessagingConcern(c.Concern)}
}

// OthersBooking lists the paused booking pages of other hosts.
func (w WorkspaceHealthStores) OthersBooking(ctx context.Context) ([]WorkspaceBooking, error) {
	found, err := w.Bookings.OthersBookingPageConcerns(ctx)
	out := make([]WorkspaceBooking, 0, len(found))
	for _, b := range found {
		out = append(out, WorkspaceBooking{PageID: b.PageID, Title: b.Title})
	}
	return out, err
}

// OthersAIWork lists the failed and stalled AI runs of other seats.
func (w WorkspaceHealthStores) OthersAIWork(ctx context.Context, since time.Time, limit int) ([]WorkspaceAIRun, error) {
	found, err := w.AIWork.OthersTroubled(ctx, since, limit)
	out := make([]WorkspaceAIRun, 0, len(found))
	for _, r := range found {
		run := WorkspaceAIRun{ID: r.ID, OccurredAt: r.OccurredAt}
		if r.SubjectLabel != nil {
			run.SubjectLabel = *r.SubjectLabel
		}
		out = append(out, run)
	}
	return out, err
}
