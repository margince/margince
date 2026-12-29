// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package sellerday

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/shared/homereview"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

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
