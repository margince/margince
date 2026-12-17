// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// Package dealadvice binds the same seat and correspondence reads for deal cards and batch advice.
package dealadvice

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/margince/margince/backend/internal/compose/capturehealth"
	"github.com/margince/margince/backend/internal/compose/dealstatus"
	"github.com/margince/margince/backend/internal/compose/network"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/modules/dealrooms"
	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// Cards loads individual committee details as well as batch advice.
func Cards(pool *pgxpool.Pool, install deals.Installation, now func() time.Time) *dealstatus.Service {
	return Current(pool, install, now).WithSeats(dealSeatReader(pool))
}

// Current batches seat names and access checks across candidate deals.
func Current(pool *pgxpool.Pool, install deals.Installation, now func() time.Time) *dealstatus.Service {
	db := database.ForInstallation(pool)
	return dealstatus.NewService(pool, deals.NewStore(db, install),
		activities.NewStore(db), dealrooms.NewStore(db), now).
		WithSeatBatch(dealSeatBatchReader(contacts.NewStore(db))).WithMailCoverage(capturehealth.MailCoverage(db))
}

// Read names and coverage in one snapshot so both describe the same seats.
func dealSeatReader(pool *pgxpool.Pool) dealstatus.SeatReader {
	contactsStore := contacts.NewStore(database.ForInstallation(pool))
	return func(ctx context.Context, dealID ids.DealID, now time.Time) (dealstatus.Committee, error) {
		var committee dealstatus.Committee
		err := database.WithTx(ctx, pool, func(tx pgx.Tx) error {
			coverage, err := network.CoverageFor(ctx, tx, dealID, now)
			if err != nil {
				return err
			}
			names, err := seatNamesForCard(ctx, tx, contactsStore, coverage.Stakeholders)
			if err != nil {
				return err
			}
			attachable, err := seatsThisReaderMayFileAgainst(ctx, tx, coverage.Stakeholders)
			if err != nil {
				return err
			}
			committee.Seats = make([]dealstatus.Seat, 0, len(coverage.Stakeholders))
			for _, s := range coverage.Stakeholders {
				committee.Seats = append(committee.Seats, dealstatus.Seat{
					Role: s.Role, Name: names[s.ContactID], Engaged: s.Engaged,
					ContactID: s.ContactID, Attachable: attachable[s.ContactID],
				})
			}
			for _, r := range coverage.Risks {
				committee.Risks = append(committee.Risks, dealstatus.CoverageRisk{
					Kind: r.Kind, Summary: r.Summary, DaysSinceTouch: r.DaysSinceTouch,
				})
			}
			return nil
		})
		if err != nil {
			return dealstatus.Committee{}, err
		}
		return committee, nil
	}
}

// Reading a contact does not grant permission to file against it.
// Use the batch check to avoid locking rows on a read.
func seatsThisReaderMayFileAgainst(
	ctx context.Context, tx pgx.Tx, seats []deals.DealStakeholder,
) (map[ids.UUID]bool, error) {
	attachable := map[ids.UUID]bool{}
	if len(seats) == 0 {
		return attachable, nil
	}
	// A reader without contact access cannot file against any seat.
	if err := auth.Require(ctx, "contact", principal.ActionRead); err != nil {
		if errors.Is(err, apperrors.ErrPermissionDenied) {
			return attachable, nil
		}
		return nil, err
	}
	seated := make([]ids.UUID, 0, len(seats))
	for _, s := range seats {
		seated = append(seated, s.ContactID)
	}
	attachable, err := auth.AttachableSubset(ctx, tx, "contact", seated)
	if err != nil {
		// Keep the advice when the reader cannot use its filing links.
		if errors.Is(err, apperrors.ErrPermissionDenied) {
			return map[ids.UUID]bool{}, nil
		}
		return nil, fmt.Errorf("read which seated contacts accept filed work: %w", err)
	}
	return attachable, nil
}

// A deal reader without contact access sees roles and counts without names.
func seatNamesForCard(
	ctx context.Context, tx pgx.Tx, store *contacts.Store, seats []deals.DealStakeholder,
) (map[ids.UUID]string, error) {
	if len(seats) == 0 {
		return map[ids.UUID]string{}, nil
	}
	seated := make([]ids.ContactID, 0, len(seats))
	for _, s := range seats {
		seated = append(seated, ids.From[ids.ContactKind](s.ContactID))
	}
	names, err := store.ContactNamesTx(ctx, tx, seated)
	if err != nil {
		if errors.Is(err, apperrors.ErrPermissionDenied) {
			return map[ids.UUID]string{}, nil
		}
		return nil, err
	}
	return names, nil
}
