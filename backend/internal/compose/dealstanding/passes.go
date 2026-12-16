// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package dealstanding

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/margince/margince/backend/internal/compose/dealstatus"
	"github.com/margince/margince/backend/internal/modules/identity"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/ports/authz"
)

// pageSize is how many deals one sweep transaction recomputes.
const pageSize = 100

// OwnerSeat binds a deal owner's own principal, as the identity service
// resolves it now. It answers false for an owner who may not sign in. A review
// that asks a colleague to share mail with the owner uses it.
func OwnerSeat(seats *identity.Service) dealstatus.SeatContext {
	return seatOf(seats.EffectiveAuthorityTx)
}

// OwnerReadingSeat binds the deal owner's grants whatever the owner's status.
// A deal's standing and its Home sentence are computed with it. An open deal
// gets them while its owner is invited, suspended, deactivated or archived.
// It answers false only for an owner who is an agent or no member.
func OwnerReadingSeat(seats *identity.Service) dealstatus.SeatContext {
	return seatOf(seats.OwnerReadingAuthorityTx)
}

func seatOf(resolve func(ctx context.Context, tx pgx.Tx, owner ids.UUID) (authz.RBAC, principal.SeatType, error)) dealstatus.SeatContext {
	return func(ctx context.Context, tx pgx.Tx, owner ids.UUID) (context.Context, bool, error) {
		rbac, seat, err := resolve(ctx, tx, owner)
		if errors.Is(err, apperrors.ErrNotFound) || errors.Is(err, apperrors.ErrPermissionDenied) {
			return nil, false, nil
		}
		if err != nil {
			return nil, false, err
		}
		return principal.WithActor(ctx, authz.HumanPrincipal(owner, rbac, seat)), true, nil
	}
}

// OpenDeals pages the open deals in id order.
type OpenDeals interface {
	OpenDealsToStandTx(ctx context.Context, tx pgx.Tx, after ids.UUID, limit int, missingOnly bool, version int) ([]ids.UUID, error)
	OpenDealsDueTx(ctx context.Context, tx pgx.Tx, now time.Time, limit int) ([]ids.UUID, error)
}

// Passes recomputes stored standings: one deal at a time for the consumer's
// jobs, and every open deal for the sweep and the backfill.
type Passes struct {
	pool   *pgxpool.Pool
	stored *dealstatus.StoredStandings
	open   OpenDeals
	// reviews opens and settles the holder reviews of hidden deal mail. Nil
	// leaves them alone.
	reviews *HolderReviews
	log     *slog.Logger
	now     func() time.Time
}

// NewPasses binds the computation to the database.
func NewPasses(pool *pgxpool.Pool, stored *dealstatus.StoredStandings, open OpenDeals, log *slog.Logger) *Passes {
	return &Passes{pool: pool, stored: stored, open: open, log: log, now: time.Now}
}

// WithClock sets the clock the due sweep reads boundaries against.
func (p *Passes) WithClock(now func() time.Time) *Passes {
	withClock := *p
	withClock.now = now
	return &withClock
}

// WithHolderReviews makes each recompute also keep the holder reviews of the
// deals true.
func (p *Passes) WithHolderReviews(reviews *HolderReviews) *Passes {
	withReviews := *p
	withReviews.reviews = reviews
	return &withReviews
}

// Recompute stores the standing of each deal in one transaction, and keeps its
// holder reviews true in the same one.
func (p *Passes) Recompute(ctx context.Context, dealIDs []ids.UUID) (int, error) {
	changed := 0
	err := database.WithTx(ctx, p.pool, func(tx pgx.Tx) error {
		// Its row-scope reads plan for far longer than they run.
		return database.ReuseGenericPlansTx(ctx, tx, func() error {
			var err error
			changed, err = p.stored.RecomputeTx(ctx, tx, dealIDs)
			if err != nil || p.reviews == nil {
				return err
			}
			return p.reviews.ReconcileTx(ctx, tx, dealIDs, p.now())
		})
	})
	return changed, err
}

// RecomputeOne stores the standing of one deal in the caller's transaction. It
// leaves out the holder reviews. A write that touches no mail has no reason to
// reconcile them, so the call costs only the deal's own recompute.
func (p *Passes) RecomputeOne(ctx context.Context, deal ids.UUID) error {
	return database.WithTx(ctx, p.pool, func(tx pgx.Tx) error {
		_, err := p.stored.RecomputeTx(ctx, tx, []ids.UUID{deal})
		return err
	})
}

// Sweep recomputes the open deals page by page, each page in its own
// transaction. With missingOnly it takes only those with no standing at the
// current rule version.
func (p *Passes) Sweep(ctx context.Context, missingOnly bool) error {
	after, seen, changed := ids.Nil, 0, 0
	for {
		var page []ids.UUID
		err := database.WithTx(ctx, p.pool, func(tx pgx.Tx) error {
			var err error
			page, err = p.open.OpenDealsToStandTx(ctx, tx, after, pageSize, missingOnly, dealstatus.StandingVersion)
			return err
		})
		if err != nil {
			return err
		}
		if len(page) == 0 {
			p.log.InfoContext(ctx, "deal standing pass done", "deals", seen, "changed", changed, "missing_only", missingOnly)
			return nil
		}
		n, err := p.Recompute(ctx, page)
		if err != nil {
			return err
		}
		after, seen, changed = page[len(page)-1], seen+len(page), changed+n
	}
}

// SweepDue recomputes the open deals whose stored boundary has come, a page at
// a time, each in its own transaction. A recompute moves a deal's boundary past
// now, so a page is not read twice. It returns how many deals it recomputed.
func (p *Passes) SweepDue(ctx context.Context) (int, error) {
	now, seen := p.now(), 0
	for {
		var page []ids.UUID
		err := database.WithTx(ctx, p.pool, func(tx pgx.Tx) error {
			var err error
			page, err = p.open.OpenDealsDueTx(ctx, tx, now, pageSize)
			return err
		})
		if err != nil || len(page) == 0 {
			return seen, err
		}
		if _, err := p.Recompute(ctx, page); err != nil {
			return seen, err
		}
		seen += len(page)
		if len(page) < pageSize {
			return seen, nil
		}
	}
}
