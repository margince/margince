// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package sellerday

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/modules/agents/runner"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/homereview"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// AdviceAccess proves what the reader could see when the review began.
// The passport stays out because it has its own column, which a renewal moves.
type AdviceAccess [sha256.Size]byte

const adviceAccessSQL = `SELECT (SELECT COALESCE(sum(access_version-scrub_version),0) FROM home_day_version_everyone),expiry.until` +
	reviewGrantSQL + reviewExpirySQL + `@teams::uuid[]` + liveReviewSQL + ` AND g.user_id=@reader`

func currentAdviceAccess(ctx context.Context, tx pgx.Tx, now time.Time) (AdviceAccess, error) {
	actor, ok := principal.Actor(ctx)
	if !ok {
		return AdviceAccess{}, apperrors.ErrPermissionDenied
	}
	var access int64
	var until time.Time
	err := tx.QueryRow(ctx, adviceAccessSQL, pgx.StrictNamedArgs{
		adviceReaderArg: actor.UserID, "teams": actor.TeamIDs, reviewNowParam: now, reviewSpecParam: runner.HomeReviewSpec().Name,
	}).Scan(&access, &until)
	if errors.Is(err, pgx.ErrNoRows) {
		return AdviceAccess{}, apperrors.ErrPermissionDenied
	}
	return accessStamp(actor.UserID, ids.Nil, access, until), err
}

func (p AdviceProposal) checkAccess(ctx context.Context, tx pgx.Tx, now time.Time) error {
	if err := waitForScrubs(ctx, tx); err != nil {
		return err
	}
	access, err := currentAdviceAccess(ctx, tx, now)
	if err != nil {
		return err
	}
	if access != p.Access {
		return apperrors.ErrConflict
	}
	return nil
}

// A field the reader can no longer see may stand in prose whose sources all remain readable.
func (r adviceRecord) readable(seat adviceSeat, access AdviceAccess, versions sourceVersions) error {
	if r.passport != seat.passport || !bytes.Equal(r.access, access[:]) {
		return apperrors.ErrNotFound
	}
	return versions.check(r.version.Evidence, false)
}

// AdviceRead supplies the facts and clock for a freshness check.
type AdviceRead struct {
	Now          time.Time
	Zone         string
	Rules        string
	Facts        string
	Completed    bool
	When         homereview.AdviceTiming
	VerifyReason func(revision ids.UUID, facts string, sources []ids.UUID) string
}

func (p AdviceProposal) check(now time.Time, zone string) homereview.AdviceCheck {
	return homereview.AdviceCheck{Now: now, ReaderZone: zone, Judged: p.Judged, Timing: p.Summary.When, GoodUntil: p.GoodUntil, MaxAge: p.MaxAge}
}

func (v AdviceVersion) atRead(at AdviceRead, moved bool) homereview.AdviceValidity {
	check := v.check(at.Now, at.Zone)
	check.Completed = at.Completed
	check.RulesChanged = v.Rules != at.Rules
	check.FactsChanged = moved || v.Facts != homereview.AdviceFacts([]string{at.Facts}, at.When)
	return check.Evaluate()
}

func (v *AdviceVersion) redact(at AdviceRead) {
	if v.Validity.AllowAction {
		return
	}
	old := v.Summary
	v.Summary = AdviceSummary{}
	if v.Validity.Reason != homereview.AdviceAged && v.Validity.Reason != homereview.AdviceDeadline {
		return
	}
	v.Summary.When, v.Summary.WhenSources = old.When, old.WhenSources
	if at.VerifyReason != nil && at.VerifyReason(v.ID, v.Facts, old.ReasonSources) == old.Reason {
		v.Summary.Reason, v.Summary.ReasonSources = old.Reason, old.ReasonSources
	}
}

// CurrentAdvice makes a hidden head indistinguishable from a missing one.
func CurrentAdvice(ctx context.Context, tx pgx.Tx, line AdviceLine, at AdviceRead) (AdviceVersion, error) {
	history, err := AdviceHistory(ctx, tx, line, at)
	if err != nil || len(history) == 0 {
		return AdviceVersion{Validity: homereview.AdviceValidity{Reason: homereview.AdviceUnavailable}}, err
	}
	return history[0], nil
}
