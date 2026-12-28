// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package activities

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/testdb"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

type hookedTimer struct{ scheduled func() }

func (h hookedTimer) ScheduleTx(context.Context, pgx.Tx, ids.UUID, time.Time) error {
	h.scheduled()
	return nil
}

func TestAMoveAnswersItsOwnVersionWhenAnotherScreenMovesTheMessageNext(t *testing.T) {
	t.Parallel()
	e := setupSend(t)
	id := scheduleBerlinSend(t, e)
	other := draftStore(e)
	human := e.as(principal.RowScopeAll)
	before, err := other.GetScheduledSend(human, id)
	if err != nil {
		t.Fatal(err)
	}
	mine := SendSchedule{At: draftClock.Add(48 * time.Hour), TZ: "Europe/Berlin"}
	theirs := SendSchedule{At: draftClock.Add(96 * time.Hour), TZ: "Europe/Berlin"}

	written, otherMoved := false, false
	otherMoves := func() {
		if otherMoved {
			return
		}
		otherMoved = true
		if _, err := other.RescheduleScheduledSend(human, id, theirs, before.Version+1,
			&recordingTimer{}, stubConsentGate{}, &recordingStager{}); err != nil {
			t.Errorf("the other screen's move: %v", err)
		}
	}
	// Any connection taken after the write lets the other screen in first.
	config := e.pool.Config()
	config.PrepareConn = func(context.Context, *pgx.Conn) (bool, error) {
		if written {
			otherMoves()
		}
		return true, nil
	}
	pool, err := testdb.OwnPoolFromConfig(context.Background(), config)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	store := NewStore(database.BindTo(pool, ids.From[ids.WorkspaceKind](e.ws))).
		WithClock(func() time.Time { return draftClock })

	answered, err := store.RescheduleScheduledSend(human, id, mine, before.Version,
		hookedTimer{scheduled: func() { written = true }}, stubConsentGate{}, &recordingStager{})
	if err != nil {
		t.Fatal(err)
	}
	otherMoves()

	if answered.Version != before.Version+1 || !answered.ScheduledAt.Equal(mine.At) {
		t.Errorf("the move answered version %d at %s, want version %d at %s",
			answered.Version, answered.ScheduledAt.UTC(), before.Version+1, mine.At)
	}
	// Undo sends the old moment against the version the move answered.
	_, err = other.RescheduleScheduledSend(human, id, SendSchedule{At: before.ScheduledAt, TZ: before.ScheduledTZ},
		answered.Version, &recordingTimer{}, stubConsentGate{}, &recordingStager{})
	if !errors.Is(err, apperrors.ErrVersionSkew) {
		t.Errorf("Undo after the other screen's move = %v, want ErrVersionSkew", err)
	}
	after, err := other.GetScheduledSend(human, id)
	if err != nil {
		t.Fatal(err)
	}
	if !after.ScheduledAt.Equal(theirs.At) {
		t.Errorf("the message is due %s, want the other screen's %s", after.ScheduledAt.UTC(), theirs.At)
	}
}
