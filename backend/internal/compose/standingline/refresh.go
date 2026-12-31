// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package standingline

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/ai"
	"github.com/margince/margince/backend/internal/modules/identity"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/platform/generatedsummary"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// ActivityReader is the activities store's gated reads, run as the system.
type ActivityReader interface {
	GetActivity(ctx context.Context, id ids.ActivityID, archived storekit.ArchivedFilter) (commonapi.Activity, error)
	ListActivities(ctx context.Context, in activities.ListActivitiesInput) ([]commonapi.Activity, storekit.Page, error)
	AwaitsThreadVerdict(ctx context.Context, id ids.ActivityID) (bool, error)
	AllModelReadable(ctx context.Context, listed []ids.UUID) (bool, error)
}

// Refresher checks each record an activity landed on.
type Refresher struct {
	pool           *pgxpool.Pool
	activities     ActivityReader
	lane           Completer
	routingVersion func() string
	now            func() time.Time
}

// NewRefresher binds the reads and the summarize lane a line is written with.
func NewRefresher(
	pool *pgxpool.Pool, reader ActivityReader, lane Completer, routingVersion func() string, now func() time.Time,
) *Refresher {
	return &Refresher{pool: pool, activities: reader, lane: lane, routingVersion: routingVersion, now: now}
}

// listedActivities is read a little past RecentActivities, so a row
// FromActivities drops does not leave the line short.
const listedActivities = RecentActivities + 3

// Refresh checks the line of every contact, company and project the activity
// is filed on. An archived or deleted activity has no line to check, so its
// check is done; a retry would only find it gone again. One that waits for its
// thread's privacy check answers ErrThreadVerdictPending, so the caller asks again.
func (r *Refresher) Refresh(ctx context.Context, activityID ids.ActivityID) error {
	activity, err := r.activities.GetActivity(ctx, activityID, storekit.LiveOnly)
	if errors.Is(err, apperrors.ErrNotFound) || errors.Is(err, apperrors.ErrArchived) {
		return nil
	}
	if err != nil {
		return err
	}
	if activity.Links == nil {
		return nil
	}
	lang := identity.BaseLanguageForPrompt(ctx, r.pool)
	for _, link := range *activity.Links {
		kind := string(link.EntityType)
		if kind != KindContact && kind != KindCompany && kind != KindProject {
			continue
		}
		record := generatedsummary.StandingRecord{EntityType: kind, EntityID: ids.UUID(link.EntityId)}
		if err := r.check(ctx, record, lang); err != nil {
			return err
		}
	}
	awaits, err := r.activities.AwaitsThreadVerdict(ctx, activityID)
	if errors.Is(err, apperrors.ErrNotFound) {
		return nil
	}
	if err == nil && awaits {
		return activities.ErrThreadVerdictPending
	}
	return err
}

// RefreshDue revisits one record even when no new activity arrived.
func (r *Refresher) RefreshDue(ctx context.Context) error {
	var record generatedsummary.StandingRecord
	var found bool
	err := database.WithTx(ctx, r.pool, func(tx pgx.Tx) error {
		var err error
		record, found, err = generatedsummary.ClaimStandingLineTx(ctx, tx)
		return err
	})
	if err != nil || !found {
		return err
	}
	return r.check(ctx, record, identity.BaseLanguageForPrompt(ctx, r.pool))
}

// check rewrites one record's line when its newest activities moved and the
// model says the shown line no longer holds.
func (r *Refresher) check(ctx context.Context, record generatedsummary.StandingRecord, lang string) error {
	read, err := r.read(ctx, record, lang)
	if err == nil && read.fingerprint == "" {
		return r.retire(ctx, record)
	}
	if err != nil || (read.found && read.shown == read.fingerprint) {
		return err
	}
	answer, err := Write(ai.WithSubject(ctx, ids.Ref{Type: record.EntityType, ID: record.EntityID}, ""), r.lane, read.input, lang)
	if err != nil {
		return fmt.Errorf("check the status line of a %s: %w", record.EntityType, err)
	}
	if answer.Text == "" {
		if !read.found {
			return r.retire(ctx, record)
		}
		return database.WithTx(ctx, r.pool, func(tx pgx.Tx) error {
			return generatedsummary.TouchStandingLineTx(ctx, tx, record, read.fingerprint)
		})
	}
	evidence := make([]ids.UUID, len(answer.Cited))
	for i, cited := range answer.Cited {
		parsed, err := ids.Parse(cited)
		if err != nil {
			return fmt.Errorf("cite an activity in a status line: %w", err)
		}
		evidence[i] = parsed
	}
	return generatedsummary.SaveStandingLine(ctx, r.pool, record, generatedsummary.StandingLine{
		Text: answer.Text, Evidence: evidence, Language: lang,
		Fingerprint: read.fingerprint, WrittenAt: r.now().UTC(),
	}, func(ctx context.Context) (string, error) {
		again, err := r.read(ctx, record, lang)
		return again.fingerprint, err
	})
}

func (r *Refresher) retire(ctx context.Context, record generatedsummary.StandingRecord) error {
	return database.WithTx(ctx, r.pool, func(tx pgx.Tx) error {
		return generatedsummary.RetireExpiredLineTx(ctx, tx, record)
	})
}

// reading is a record's newest activities beside the line it shows now. Its
// fingerprint is empty when there is nothing recent to write a line from.
type reading struct {
	input       Input
	fingerprint string
	shown       string
	found       bool
}

// read gathers what a line is written from. The save runs it again, so both
// derive the fingerprint the same way.
func (r *Refresher) read(ctx context.Context, record generatedsummary.StandingRecord, lang string) (reading, error) {
	limit := listedActivities
	rows, _, err := r.activities.ListActivities(ctx, activities.ListActivitiesInput{
		EntityType: &record.EntityType, EntityID: &record.EntityID, Limit: &limit, ModelReadable: true,
	})
	if err != nil {
		return reading{}, err
	}
	var shown generatedsummary.StandingLine
	var found bool
	if err := database.WithTx(ctx, r.pool, func(tx pgx.Tx) error {
		shown, found, err = generatedsummary.ReadStandingLineTx(ctx, tx, record)
		return err
	}); err != nil {
		return reading{}, err
	}
	if shown.Expired {
		shown, found = generatedsummary.StandingLine{}, false
	}
	previous := shown.Text
	readable, err := r.activities.AllModelReadable(ctx, shown.Evidence)
	if err != nil {
		return reading{}, err
	}
	if !readable {
		// The line may repeat words a model may no longer read.
		previous = ""
	}
	in := FromActivities(record.EntityType, previous, rows)
	if len(in.Recent) == 0 {
		return reading{}, nil
	}
	fingerprint, err := Fingerprint(in, r.routingVersion(), lang)
	return reading{input: in, fingerprint: fingerprint, shown: shown.Fingerprint, found: found}, err
}
