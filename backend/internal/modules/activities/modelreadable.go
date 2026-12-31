// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/threadverdict"
)

// modelReadableSQL is whether a background pass may send the text of activity
// alias to a model. The activity must pass, and so must every message a task
// quotes, archived ones included where archiving withholds the task's text.
//
// A restriction on the activity's own contacts is left to the model router. It
// refuses the request, and the job then waits for the restriction to be lifted.
func modelReadableSQL(alias string, private bool) string {
	return `(` + unheldJudgeableSQL(alias, private) + ` AND NOT EXISTS (
 SELECT 1 FROM (` + auth.TaskEvidenceSQL(alias) + `) evidence JOIN activity quoted ON quoted.id = evidence.id
 WHERE (evidence.live AND quoted.archived_at IS NOT NULL) OR NOT ` + comparableSQL("quoted", private) + `))`
}

// unheldJudgeableSQL is judgeableAudienceSQL that also asks about every seat's
// hold while no mailbox has captured its copy of alias.
func unheldJudgeableSQL(alias string, private bool) string {
	return `(` + judgeableAudienceSQL(alias, private) + `
   AND NOT (` + uncapturedSQL(alias) + ` AND ` + threadverdict.AnySeatHoldsSQL(alias) + `))`
}

// ModelReadableTx is modelReadableSQL under this installation's setting, for a
// background pass outside the module.
func ModelReadableTx(ctx context.Context, tx pgx.Tx, alias string) (string, error) {
	private, err := privateMailRequests(ctx, tx)
	if err != nil {
		return "", err
	}
	return modelReadableSQL(alias, private), nil
}

// AllModelReadable is whether a model may read every listed activity, for text
// that was written from them. No router is asked about these, so a restriction
// refuses them here.
func (s *Store) AllModelReadable(ctx context.Context, listed []ids.UUID) (all bool, err error) {
	err = s.tx(ctx, func(tx pgx.Tx) error {
		if err := auth.Require(ctx, linkEntityActivity, principal.ActionRead); err != nil {
			return err
		}
		readable, err := ModelReadableTx(ctx, tx, "a")
		if err != nil {
			return err
		}
		return tx.QueryRow(ctx, `SELECT NOT EXISTS (SELECT 1 FROM unnest($1::uuid[]) listed WHERE NOT EXISTS (
 SELECT 1 FROM activity a WHERE a.id = listed AND a.archived_at IS NULL AND `+readable+`
   AND NOT `+auth.ActivityRestrictedSQL("a.id")+`))`, listed).Scan(&all)
	})
	return all, err
}

// AwaitsThreadVerdict is AwaitsThreadVerdictTx in a transaction of its own.
func (s *Store) AwaitsThreadVerdict(ctx context.Context, id ids.ActivityID) (awaits bool, err error) {
	err = s.tx(ctx, func(tx pgx.Tx) error {
		awaits, err = AwaitsThreadVerdictTx(ctx, tx, id)
		return err
	})
	return awaits, err
}

// AwaitsThreadVerdictTx is whether a model may read the activity only after a
// privacy check lands, on its own thread or on that of a mail it quotes. A landed check does not always emit an event,
// so a pass that skipped the activity asks this to know that it must come back.
func AwaitsThreadVerdictTx(ctx context.Context, tx pgx.Tx, id ids.ActivityID) (bool, error) {
	if err := auth.EnsureActivityVisible(ctx, tx, id.UUID); err != nil {
		return false, err
	}
	private, err := privateMailRequests(ctx, tx)
	if err != nil {
		return false, err
	}
	var awaits bool
	err = tx.QueryRow(ctx, `SELECT coalesce(bool_or(`+comparisonWaitsSQL("needed", private)+`), false) FROM activity needed
 WHERE needed.id = $1 OR needed.id IN (SELECT evidence.id FROM activity task CROSS JOIN LATERAL (`+auth.TaskEvidenceSQL("task")+`) evidence WHERE task.id = $1)`,
		id).Scan(&awaits)
	return awaits, err
}
