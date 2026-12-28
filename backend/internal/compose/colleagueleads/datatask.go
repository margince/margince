// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// Package colleagueleads marks website-form leads that hold a colleague's address as tests.
// It takes the meetings, mail and tasks that capture filed on them off again.
// The lead and activity halves are sibling modules, so one transaction here does both.
package colleagueleads

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/datatask"
	"github.com/margince/margince/backend/internal/shared/kernel/systemtext"
)

// DataTask marks each open lead whose address is a colleague's and retracts
// what capture filed on it by that address. A lead that is marked leaves the
// scan, so a second run changes nothing.
func DataTask(rule contacts.ColleagueRule) datatask.Task {
	return datatask.Task{
		ID: "core/1797600004_colleague_test_leads", Version: 1,
		Title:    systemtext.Literal("datatask.title.core.1797600004_colleague_test_leads"),
		Requires: []string{"core/1797673571"},
		Steps: []datatask.Step{{
			Name: "mark_colleague_test_leads", Limit: 50, MinLimit: 5,
			Audit:    datatask.AuditPolicy{PerRecord: true},
			Estimate: contacts.EstimateColleagueCandidates,
			Batch:    batch(rule),
		}},
	}
}

func batch(rule contacts.ColleagueRule) func(context.Context, pgx.Tx, datatask.BatchIn) (datatask.BatchOut, error) {
	return func(ctx context.Context, tx pgx.Tx, in datatask.BatchIn) (datatask.BatchOut, error) {
		if err := auth.RequireSystem(ctx); err != nil {
			return datatask.BatchOut{}, err
		}
		after, err := datatask.UUIDCursor(in.Cursor)
		if err != nil {
			return datatask.BatchOut{}, err
		}
		leads, err := contacts.ColleagueCandidatesAfterTx(ctx, tx, after, in.Limit)
		if err != nil {
			return datatask.BatchOut{}, err
		}
		var now time.Time
		if err := tx.QueryRow(ctx, "SELECT now()").Scan(&now); err != nil {
			return datatask.BatchOut{}, err
		}
		changed := 0
		for _, lead := range leads {
			marked, err := contacts.MarkColleagueTestTx(ctx, tx, lead, rule)
			if err != nil {
				return datatask.BatchOut{}, err
			}
			if !marked {
				continue
			}
			if err := activities.RetireColleagueWorkTx(ctx, tx, lead, now); err != nil {
				return datatask.BatchOut{}, err
			}
			if _, err := activities.RetractColleagueLeadFilingsTx(ctx, tx, lead); err != nil {
				return datatask.BatchOut{}, err
			}
			changed++
		}
		return datatask.AdvanceUUID(in, leads, changed)
	}
}
