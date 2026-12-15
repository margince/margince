// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

// Work next: with no buyer signal left on Home, up to three deals worth the
// reader's time, each with the reason it was picked. The brief's ranking picks
// them, because the brief already weighs value, timing and warmth. They stand
// outside every count and never include a deal that is a row of its own.

import (
	"context"
	"log/slog"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/margince/margince/backend/internal/compose/briefs"
	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/kernel/langcopy"
	"github.com/margince/margince/backend/internal/shared/kernel/workweek"
)

const (
	// workNextLimit is how many deals Home proposes at most.
	workNextLimit = 3
	// workNextQuiet is how long a deal must have been without an exchange to be
	// proposed. A fresher one waits for the buyer, and nagging is not work.
	workNextQuiet = 7 * 24 * time.Hour
	// workNextPlanned is how soon a dated item makes a deal already planned.
	workNextPlanned = 48 * time.Hour
)

var workNextWords = map[string]langcopy.Phrase{
	"closing": {En: "Its close date is near or has just passed.", De: "Das Abschlussdatum ist nah oder gerade verstrichen.", Vi: "Ngày chốt đã gần hoặc vừa qua."},
	"large":   {En: "One of your largest open deals, and it has been quiet.", De: "Einer deiner größten offenen Deals, und es ist ruhig geworden.", Vi: "Một trong các deal mở lớn nhất của bạn, và đã im ắng."},
	"likely":  {En: "A good chance to win, and it has been quiet.", De: "Gute Gewinnchance, und es ist ruhig geworden.", Vi: "Cơ hội thắng tốt, và đã im ắng."},
	"warm":    {En: "The relationship is warm and the deal has been quiet.", De: "Die Beziehung ist warm, und der Deal ist ruhig geworden.", Vi: "Mối quan hệ tốt và deal đã im ắng."},
	"next":    {En: "Next in your brief, and it has been quiet.", De: "Als Nächstes in deinem Morgenbericht, und es ist ruhig geworden.", Vi: "Tiếp theo trong bản tóm tắt của bạn, và đã im ắng."},
}

// workNextReason names the strongest factor of the brief's ranking.
func workNextReason(spoken langcopy.Spoken, v briefs.BriefFeatureVector) string {
	switch {
	case v.Timing >= 0.9:
		return spoken.Say(workNextWords["closing"])
	case v.Revenue >= 0.7:
		return spoken.Say(workNextWords["large"])
	case v.Winnability >= 0.7:
		return spoken.Say(workNextWords["likely"])
	case v.Warmth >= 0.6:
		return spoken.Say(workNextWords["warm"])
	}
	return spoken.Say(workNextWords["next"])
}

// needsReaderNow says a row is a buyer signal that counts for today.
func needsReaderNow(row crmcontracts.HomeDealRow) bool {
	if !row.CountsForToday {
		return false
	}
	switch row.State {
	case crmcontracts.HomeDealRowStateActNow, crmcontracts.HomeDealRowStateSuggested, crmcontracts.HomeDealRowStateReview:
		return true
	}
	return false
}

// workNextEligible says a row may be proposed. It is the reader's own deal,
// held by no state of its own, with no exchange for a week and not planned.
func workNextEligible(row crmcontracts.HomeDealRow, lastExchange time.Time, now time.Time) bool {
	if row.State != crmcontracts.HomeDealRowStateScheduled && row.State != crmcontracts.HomeDealRowStateWaiting {
		return false
	}
	if row.Source.DeliveryIssue != nil || row.PauseEndsAt != nil || row.AssessmentPending != nil && *row.AssessmentPending || row.NotRight != nil || row.Colleague != nil && row.Colleague.Answering != nil {
		return false
	}
	if row.ReaderRole != crmcontracts.HomeDealRowReaderRoleDealOwner && row.ReaderRole != crmcontracts.HomeDealRowReaderRoleBoth {
		return false
	}
	if !lastExchange.IsZero() && now.Sub(lastExchange) < workNextQuiet {
		return false
	}
	return row.Due == nil || row.Due.At.Sub(now) > workNextPlanned
}

// workNext reads the proposals, or none. It reads nothing while a buyer
// signal is left. A failed read costs the list and nothing else.
func (h homeDealSource) workNext(ctx context.Context, tx pgx.Tx, f homeFacts, rows []crmcontracts.HomeDealRow, failed *[]string) []crmcontracts.HomeWorkNext {
	if len(rows) == 0 {
		return nil
	}
	if slices.ContainsFunc(rows, needsReaderNow) {
		return nil
	}
	if f.lastExchange == nil {
		// Without the real last exchange a quiet deal looks like one written to
		// yesterday. No list is better than a wrong one.
		return nil
	}
	var list briefs.WorkNextList
	err := database.WithDegradableRead(ctx, homeOptionalBudget, func(context.Context) (err error) {
		list, err = briefs.WorkNextCandidatesTx(ctx, tx, f.reader)
		return err
	})
	if err != nil {
		slog.WarnContext(ctx, "the Home work next list failed", "error", err)
		*failed = append(*failed, "work_next")
		return nil
	}
	byID := make(map[openapi_types.UUID]crmcontracts.HomeDealRow, len(rows))
	for _, row := range rows {
		byID[row.Id] = row
	}
	spoken := langcopy.For(f.language)
	out := []crmcontracts.HomeWorkNext{}
	if !workNextBriefFresh(list.GeneratedAt, f.now, f.loc) {
		return nil
	}
	for _, c := range list.Candidates {
		row, ok := byID[openapi_types.UUID(c.DealID)]
		if !ok || !workNextEligible(row, f.lastExchange[c.DealID], f.now) {
			continue
		}
		next := crmcontracts.HomeWorkNext{Id: row.Id, Name: row.Name, Reason: workNextReason(spoken, c.Features)}
		if row.Company != nil {
			next.Company = &row.Company.Name
		}
		out = append(out, next)
		if len(out) == workNextLimit {
			break
		}
	}
	return out
}

// workNextBriefFresh says the brief was made today or on the working day before.
// An older brief ranks deals by a day that has gone, so its reasons would be
// stale. Work days default to Monday to Friday here.
func workNextBriefFresh(generated, now time.Time, loc *time.Location) bool {
	if generated.IsZero() {
		return false
	}
	cutoff, ok := workweek.PreviousStart(nil, now.In(loc), 0)
	return ok && !generated.Before(cutoff)
}
