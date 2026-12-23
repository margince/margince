// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package dealadvice

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/integration"
	"github.com/margince/margince/backend/internal/compose/integration/recordfixture"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

var seatClock = time.Date(2026, 6, 4, 12, 0, 0, 0, time.UTC)

func seatedDeal(t *testing.T) (*recordfixture.Env, ids.UUID, ids.UUID) {
	t.Helper()
	e := recordfixture.Setup(t)
	pipeline, stage, _ := recordfixture.DealFixture(t, e)
	deal := e.SeedDeal(t, "Renewal", pipeline, stage, &e.Rep1)
	contact := recordfixture.SeedStakeholder(t, e, integration.OwnerConn(t), deal)
	return e, deal, contact
}

// The batch never hands such a reader a seat, since the contact row scope
// hides it; these two reads still answer for whoever calls them.
func TestAReaderWithoutContactAccessGetsNoNamesAndFilesAgainstNoSeat(t *testing.T) {
	t.Parallel()
	e, _, contact := seatedDeal(t)
	reader := e.As(e.Rep1, []ids.UUID{e.Team1}, principal.Permissions{
		Objects: map[string]principal.ObjectGrant{"deal": {Read: true}},
	})
	seated := []deals.DealStakeholder{{ContactID: contact, Role: "champion"}}
	err := database.WithTx(reader, e.Pool, func(tx pgx.Tx) error {
		names, err := seatNamesForCard(reader, tx, contacts.NewStore(e.DB()), seated)
		if err != nil {
			return err
		}
		attachable, err := seatsThisReaderMayFileAgainst(reader, tx, seated)
		if len(names) != 0 || len(attachable) != 0 {
			t.Errorf("names = %v, attachable = %v; want neither for a reader without contact access", names, attachable)
		}
		return err
	})
	if err != nil {
		t.Fatalf("a denied contact read is no error to the card: %v", err)
	}
}

func TestAReaderWithoutDealAccessGetsNoSeats(t *testing.T) {
	t.Parallel()
	e, deal, _ := seatedDeal(t)
	reader := e.As(e.Rep1, []ids.UUID{e.Team1}, principal.Permissions{
		Objects: map[string]principal.ObjectGrant{"contact": {Read: true}},
	})
	err := database.WithTx(reader, e.Pool, func(tx pgx.Tx) error {
		seats, err := dealSeatBatchReader(contacts.NewStore(e.DB()))(reader, tx, []ids.UUID{deal}, seatClock)
		if len(seats) != 0 {
			t.Errorf("seats = %+v, want none for a reader who may not read the deal", seats)
		}
		return err
	})
	if err != nil {
		t.Fatalf("a denied deal read is no error to the advice: %v", err)
	}
}

// Every seat read runs in the caller's transaction. A broken one must come
// back as an error, not as a deal with no seats.
func TestEverySeatReadReportsABrokenTransaction(t *testing.T) {
	t.Parallel()
	e, deal, contact := seatedDeal(t)
	seated := []deals.DealStakeholder{{ContactID: contact, Role: "champion"}}
	store := contacts.NewStore(e.DB())
	reads := map[string]func(context.Context, pgx.Tx) error{
		"batch": func(ctx context.Context, tx pgx.Tx) error {
			_, err := dealSeatBatchReader(store)(ctx, tx, []ids.UUID{deal}, seatClock)
			return err
		},
		"names": func(ctx context.Context, tx pgx.Tx) error {
			_, err := seatNamesForCard(ctx, tx, store, seated)
			return err
		},
		"filing": func(ctx context.Context, tx pgx.Tx) error {
			_, err := seatsThisReaderMayFileAgainst(ctx, tx, seated)
			return err
		},
	}
	for name, read := range reads {
		t.Run(name, func(t *testing.T) {
			ctx := e.Admin()
			tx, err := e.Pool.Begin(ctx)
			if err != nil {
				t.Fatal(err)
			}
			defer func() {
				if err := tx.Rollback(ctx); err != nil {
					t.Error(err)
				}
			}()
			if _, err := tx.Exec(ctx, "SELECT 1/0"); err == nil {
				t.Fatal("the statement meant to break the transaction succeeded")
			}
			if err := read(ctx, tx); err == nil {
				t.Fatal("a read in a broken transaction reported no error")
			}
		})
	}
}

func TestTheCardReaderReportsAReadItCouldNotStart(t *testing.T) {
	t.Parallel()
	e, deal, _ := seatedDeal(t)
	ctx, cancel := context.WithCancel(e.Admin())
	cancel()
	if _, err := dealSeatReader(e.Pool)(ctx, ids.From[ids.DealKind](deal), seatClock); err == nil {
		t.Fatal("a cancelled read returned a committee")
	}
}
