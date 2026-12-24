// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/shared/kernel/occurredday"
)

// pastOnlyKinds are the entries someone writes down after the fact. A meeting
// can be booked ahead and a task is owed work. Mail and chat carry their
// transport's own time, which the activity clocks already bound.
var pastOnlyKinds = []string{
	string(crmcontracts.ActivityKindNote),
	string(crmcontracts.ActivityKindCall),
}

// clockDriftAllowance is how far ahead of the server a writer's "now" may run
// before its time reads as still to come.
const clockDriftAllowance = 5 * time.Minute

// LoggedAheadError refuses a note or call dated after now.
type LoggedAheadError struct{ Kind string }

func (e *LoggedAheadError) Error() string {
	return fmt.Sprintf("a %s records something that already happened, and this time has not come yet; send the time it happened, or leave occurred_at out for now", e.Kind)
}

// FieldFault names occurred_at, the value the caller sent too early.
func (e *LoggedAheadError) FieldFault() (field, code, message string) {
	return auditFieldOccurredAt, codeInFuture, e.Error()
}

// refuseLoggedAhead refuses a typed entry dated ahead. An entry synced from a
// source system keeps the time its source stated; a pasted transcript is typed.
func refuseLoggedAhead(ctx context.Context, tx pgx.Tx, in LogActivityInput) error {
	if (in.SourceSystem != nil && *in.SourceSystem != transcriptSourceSystem) || in.OccurredAt == nil {
		return nil
	}
	return refuseAheadAt(ctx, tx, in.Kind, *in.OccurredAt, storedPrecision(in.OccurredPrecision), orWallClock(in.recordedAt))
}

// refusePatchedAhead is refuseLoggedAhead for a patch that moves the time,
// whatever the source: the new time is the caller's, not the source's.
func refusePatchedAhead(ctx context.Context, tx pgx.Tx, current crmcontracts.Activity, in UpdateActivityInput) error {
	if in.OccurredAt == nil && in.OccurredPrecision == nil {
		return nil
	}
	at, precision := current.OccurredAt, string(current.OccurredPrecision)
	if in.OccurredAt != nil {
		at = *in.OccurredAt
	}
	if in.OccurredPrecision != nil {
		precision = *in.OccurredPrecision
	}
	if at.Equal(current.OccurredAt) && precision == string(current.OccurredPrecision) {
		return nil
	}
	return refuseAheadAt(ctx, tx, string(current.Kind), at, precision, orWallClock(in.recordedAt))
}

// refuseAheadAt asks occurredday's BegunSQL, the rule the activity clocks
// count by, so an entry it admits is one those clocks count.
func refuseAheadAt(ctx context.Context, tx pgx.Tx, kind string, at time.Time, precision string, asOf time.Time) error {
	if !slices.Contains(pastOnlyKinds, kind) {
		return nil
	}
	var begun bool
	moment := `SELECT $1::timestamptz AS occurred_at, $2::text AS occurred_precision`
	if err := tx.QueryRow(ctx, `SELECT `+occurredday.BegunSQL("m", "$3::timestamptz")+` FROM (`+moment+`) m`,
		at, precision, asOf.Add(clockDriftAllowance)).Scan(&begun); err != nil {
		return fmt.Errorf("activities: reading whether the entry has happened: %w", err)
	}
	if !begun {
		return &LoggedAheadError{Kind: kind}
	}
	return nil
}
