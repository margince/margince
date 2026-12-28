// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

// ListActivitiesTx keeps a composite read inside its existing transaction.
func ListActivitiesTx(ctx context.Context, tx pgx.Tx, in ListActivitiesInput) ([]commonapi.Activity, storekit.Page, error) {
	if err := requireActivityListScope(ctx, tx, in); err != nil {
		return nil, storekit.Page{}, err
	}
	if err := resolveListAccess(ctx, tx, &in); err != nil {
		return nil, storekit.Page{}, err
	}
	var err error
	limit := storekit.ClampLimit(in.Limit)
	scan := func(query timelinePage, sorted *storekit.ListSort, row pgx.CollectableRow) (pagedRow, error) {
		var copies SeatCopies
		activity, key, err := scanActivityPage(ctx, row, sorted, query.copyDest(&copies)...)
		copies.stamp(&activity)
		return pagedRow{activity, key, copies}, err
	}
	var sorted *storekit.ListSort
	var paged []pagedRow
	if gatesApart(ctx, tx, in) {
		sorted, paged, err = readAdmittedPage(ctx, tx, in, limit)
	} else {
		sorted, paged, err = readTimelinePage(ctx, tx, in, limit, scan)
	}
	if err != nil {
		return nil, storekit.Page{}, err
	}
	activities, page, err := pageListedRows(in, sorted, paged, limit)
	if err != nil {
		return nil, storekit.Page{}, err
	}
	err = finishListedRows(ctx, tx, in, activities)
	if err == nil && in.foldsInvitations() {
		err = WithInvitationSummaries(ctx, tx, activities)
	}
	if err != nil {
		return nil, storekit.Page{}, err
	}
	copies := make([]SeatCopies, len(activities))
	for i := range activities {
		copies[i] = paged[i].copies
	}
	if err := AttachCopyLinks(ctx, tx, activities, copies); err != nil {
		return nil, storekit.Page{}, err
	}
	return activities, page, nil
}

// resolveListAccess settles which mail seats, outside parties and waiting or
// company rows this caller may see, before any row is read.
func resolveListAccess(ctx context.Context, tx pgx.Tx, in *ListActivitiesInput) error {
	var err error
	if in.mailIdentities, err = listMailSeatIdentities(ctx, tx, *in); err != nil {
		return err
	}
	if in.WithOutsideParty || in.AwaitingOutcomeAsOf != nil {
		in.outsideParty = outsidePartyClause(ctx, tx)
	}
	if in.waitingAccess, err = waitingAccess(ctx, tx, *in); err != nil {
		return err
	}
	if !in.IncludeArchived && in.CollapseSeatCopies && in.EntityType != nil && *in.EntityType == linkEntityCompany && in.EntityID != nil && in.WithoutCopiesOf == nil {
		in.companyAccess, err = companyActivityAccess(ctx, tx, *in.EntityID)
	}
	return err
}

// finishListedRows fills a page with the facts its list asked for.
func finishListedRows(ctx context.Context, tx pgx.Tx, in ListActivitiesInput, activities []commonapi.Activity) error {
	if in.AuthorsOnly || in.FactsOnly {
		if err := withOvernightEvidence(ctx, tx, activities, listClock(in)); err != nil {
			return err
		}
	}
	switch {
	case in.AuthorsOnly:
		if err := withCorrespondents(ctx, tx, activities); err != nil {
			return err
		}
		return WithCreators(ctx, tx, activities)
	case in.FactsOnly:
		return WithEmailRowFacts(ctx, tx, activities, listClock(in))
	case in.LinkedFactsOnly:
		if err := WithEmailRowFacts(ctx, tx, activities, listClock(in)); err != nil {
			return err
		}
		return withTaskLinks(ctx, tx, activities, listClock(in))
	default:
		return FinishActivityRows(ctx, tx, in.Columns, activities, listClock(in))
	}
}

// FinishActivityRows fills rows read through ActivityProjection and
// ScanActivityRow with the rest a row off /activities carries. That is mail
// facts, links, creators, affordances and custom-field values. A reader outside
// this module that scans rows itself calls it, so its rows answer the same.
// A FactsOnly list stops after the first step, the mail facts.
func FinishActivityRows(ctx context.Context, tx pgx.Tx, columns CustomColumns, activities []commonapi.Activity, asOf time.Time) error {
	if err := WithEmailRowFacts(ctx, tx, activities, asOf); err != nil {
		return err
	}
	if err := withTaskLinks(ctx, tx, activities, asOf); err != nil {
		return err
	}
	if err := WithCreators(ctx, tx, activities); err != nil {
		return err
	}
	if err := WithOffersEmail(ctx, tx, activities); err != nil {
		return err
	}
	if err := WithFollowUpMail(ctx, tx, activities, asOf); err != nil {
		return err
	}
	if err := WithCommitmentAdmissions(ctx, tx, activities); err != nil {
		return err
	}
	if err := WithHeldAnswers(ctx, tx, activities); err != nil {
		return err
	}
	if err := StampActivityAffordances(ctx, tx, activities, asOf); err != nil {
		return err
	}
	return withCustomValues(ctx, tx, columns.cols, pageOf(activities))
}

func requireActivityListScope(ctx context.Context, tx pgx.Tx, in ListActivitiesInput) error {
	if err := auth.Require(ctx, "activity", principal.ActionRead); err != nil {
		return err
	}
	if in.AssigneeID != nil && (in.AsOf == nil || in.AsOf.IsZero()) {
		return apperrors.ErrInvalidArgument
	}

	// A visible sibling link cannot grant access to the requested target.
	if err := ensureNarrowingTargetVisible(ctx, tx, in.EntityType, in.EntityID); err != nil {
		return err
	}
	if in.WithinProjectID != nil {
		if err := RequireProjectScope(ctx, tx, *in.WithinProjectID); err != nil {
			return err
		}
	}
	if in.SourceActivityID != nil {
		if _, err := readActivityContent(ctx, tx, *in.SourceActivityID, storekit.IncludeArchived); err != nil {
			return err
		}
	}
	return nil
}

// listClock is the instant a page is judged at. A store read sets AsOf from
// its clock; without one it is the wall clock that clock defaults to.
func listClock(in ListActivitiesInput) time.Time {
	return orWallClock(in.AsOf)
}

// orWallClock is at, or the wall clock the store's clock defaults to.
func orWallClock(at *time.Time) time.Time {
	if at != nil {
		return *at
	}
	return time.Now()
}

// pagedRow is one scanned row with its sort key and the copies folded into it.
type pagedRow struct {
	activity commonapi.Activity
	key      *string
	copies   SeatCopies
}

// pageListedRows cuts the scanned rows to the page and encodes where the next
// page starts, and each row's position when the caller asked for them.
func pageListedRows(in ListActivitiesInput, sorted *storekit.ListSort, paged []pagedRow, limit int) ([]commonapi.Activity, storekit.Page, error) {
	activities := make([]commonapi.Activity, 0, len(paged))
	for _, row := range paged {
		activities = append(activities, row.activity)
	}
	if in.positions != nil && in.RequestReviewAsOf == nil && in.RequestCurrentAsOf == nil {
		for i := range min(len(paged), limit) {
			after, err := sorted.EncodePageCursor("activities", paged[i].key, paged[i].activity.CreatedAt, ids.UUID(paged[i].activity.Id))
			if err != nil {
				return nil, storekit.Page{}, err
			}
			*in.positions = append(*in.positions, after)
		}
	}
	var page storekit.Page
	if len(activities) > limit {
		activities = activities[:limit]
		if in.RequestReviewAsOf == nil && in.RequestCurrentAsOf == nil {
			last := activities[limit-1]
			next, err := sorted.EncodePageCursor("activities", paged[limit-1].key, last.CreatedAt, ids.UUID(last.Id))
			if err != nil {
				return nil, storekit.Page{}, err
			}
			page = storekit.Page{HasMore: true, NextCursor: next}
		}
		// Request priority has no resumable cursor; its count still includes later rows.
	}
	return activities, page, nil
}

// readTimelinePage runs the page statement, widening a collapsed page's fold
// bound while it came up short of the page and its lookahead row.
func readTimelinePage(
	ctx context.Context, tx pgx.Tx, in ListActivitiesInput, limit int,
	scan func(timelinePage, *storekit.ListSort, pgx.CollectableRow) (pagedRow, error),
) (*storekit.ListSort, []pagedRow, error) {
	bounds := []int{0}
	switch {
	case in.foldBounds != nil:
		bounds = in.foldBounds
	case in.CollapseSeatCopies:
		bounds = connector.FoldBounds(limit + 1)
	}
	var (
		sorted *storekit.ListSort
		paged  []pagedRow
	)
	for _, foldRows := range bounds {
		query, err := timelinePageAt(ctx, in, limit, foldRows)
		if err != nil {
			return nil, nil, err
		}
		sorted = query.sorted
		rows, err := tx.Query(ctx, query.sql, listPlanArgs(ctx, in, query.args)...)
		if err != nil {
			return nil, nil, err
		}
		// Collected rather than streamed: AttachLinks runs a second query on
		// this same transaction, which needs the cursor already closed.
		paged, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (pagedRow, error) { return scan(query, sorted, row) })
		if err != nil {
			return nil, nil, err
		}
		copies := make([]SeatCopies, len(paged))
		for i := range paged {
			copies[i] = paged[i].copies
		}
		if !connector.FoldIncomplete(len(copies), limit+1, FoldedInFull(copies)) {
			break
		}
	}
	return sorted, paged, nil
}

func withTaskLinks(ctx context.Context, tx pgx.Tx, page []commonapi.Activity, asOf time.Time) error {
	if err := AttachLinks(ctx, tx, page); err != nil {
		return err
	}
	return withOvernightEvidence(ctx, tx, page, asOf)
}
