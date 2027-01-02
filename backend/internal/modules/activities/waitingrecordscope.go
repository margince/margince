// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

// Narrowing the waiting-reply walk to ONE record.
//
// The workspace-wide read is the Worklist's; this is what a record page asks,
// and the two share a statement rather than a resemblance. The narrowing goes
// inside that statement, before the scan cap's LIMIT: a record's own wait can
// sit outside the oldest WaitingScanCap threads workspace-wide, and narrowing
// after the cap would report nothing waiting on the very record being asked
// about.

import (
	"context"
	"fmt"
	"time"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/occurredday"
	"github.com/margince/margince/backend/internal/shared/ports/datasource"
)

// waitingReplyEntityClause narrows the thread walk to one record, in the SAME
// vocabulary linktarget.go and listActivitiesFilter's own entity_type/id
// filter use — a record type added to linkColumn or the company arm
// reaches this walk too, rather than a second copy silently missing it.
func waitingReplyEntityClause(entityType string, entityID ids.UUID, arg func(any) int) (string, error) {
	if entityType == string(datasource.RecordCompany) {
		// An account's timeline is wider than its direct links (mail is filed
		// against the contact it was with), so this reuses the SAME three-arm
		// walk the timeline list and the company view both read through —
		// see CompanyLinkedActivityExists.
		return CompanyLinkedActivityExists(arg(entityID)), nil
	}
	target, ok := linkTargetOf(entityType)
	if !ok {
		return "", &InvalidLinkTypeError{EntityType: entityType}
	}
	// The type is a literal from the link vocabulary, so a generic plan keeps
	// the partial index on it.
	return sprintf("EXISTS (SELECT 1 FROM activity_link el WHERE el.activity_id = a.id AND el.entity_type = '%s' AND el.%s = $%d)",
		target.kind, target.column, arg(entityID)), nil
}

// waitingReplyExistsClause builds the timeline list's `waiting_reply=true`
// filter: the SAME thread walk WaitingReplies runs for the Worklist,
// embedded as a subquery so the outer list's own entity/kind/cursor terms
// compose with it rather than duplicating what "unanswered" means.
//
// The subquery is uncorrelated — it computes its own candidate set rather
// than reading the outer FROM — so its own `a` alias shadowing the outer
// query's is harmless.
func waitingReplyExistsClause(ctx context.Context, arg func(any) int, asOf time.Time, entityType *string, entityID *ids.UUID, ownDomains []string, access activitySet, horizonDays int, alsoBeforeTheCap, unjudgedResponses string) (string, error) {
	instant := arg(asOf)
	content, err := auth.ActivityMessageContentClause(ctx, "a", arg)
	if err != nil {
		return "", err
	}
	// The same gate for the reply that may LIFT a snooze. A reply this
	// reader cannot see must not put the row back on their day: the row
	// reappearing is itself the disclosure that it arrived.
	backContent, requestTaskDiscover, err := access.waitingGates(ctx, arg)
	if err != nil {
		return "", err
	}
	linkVisible, err := auth.LinkTargetReadableClause(ctx, "wl", arg)
	if err != nil {
		return "", err
	}
	if linkVisible == "" {
		linkVisible = scopeUnbounded
	}
	entityClause := scopeUnbounded
	if entityType != nil && entityID != nil {
		entityClause, err = waitingReplyEntityClause(*entityType, *entityID, arg)
		if err != nil {
			return "", err
		}
	}
	// A caller's own narrowing joins the entity clause INSIDE the statement,
	// which is the only place it can go.
	//
	// The template caps its scan at the newest WaitingScanCap threads, so a
	// predicate applied to what comes back selects from those rather than from
	// the queue: the classifier's backlog, filtering for unjudged rows outside
	// this, would see only the newest 200 and never reach an older message once
	// those were judged. Nothing would fail — the backlog would report itself
	// empty with work still in it. Same reason the entity clause is here and
	// not outside, spelled in the template beside the hole.
	if alsoBeforeTheCap != "" {
		entityClause = "(" + entityClause + ") AND (" + alsoBeforeTheCap + ")"
	}
	// The SAME reader, horizon and live-record rules WaitingReplies applies
	// for the Worklist: a thread the Worklist would not name as waiting must
	// not be named by a record page either, and a per-record set-aside must
	// still be this reader's own.
	reader := arg(readerOrNobody(ctx))
	// Membership needs the capped ids, without the Worklist presentation joins.
	return "a.id IN (" +
		fmt.Sprintf(waitingCappedArmsSQL, instant, content, linkVisible, waitingLimitSQL(arg, WaitingScanCap),
			horizonOrDefault(horizonDays),
			liveRecord(openDealPredicate, "d"),
			liveRecord(workingLeadPredicate, "ld"),
			liveRecord(openDealPredicate, "openDeal"),
			reader,
			mailAttentionScope(ctx, entityClause, reader),
			neverRelaxed, neverRelaxed,
			neverRelaxed, fmt.Sprintf("$%d", arg(ownDomains)),
			messageSnoozeLiftedSQL(fmt.Sprintf("$%d", instant), backContent),
			"",
			neverRelaxed,
			noKeyset, "",
			neverRelaxed, unjudgedResponses, requestTaskDiscover, noWithheldColumns) +
		")", nil
}

// appendWaitingReplyClause is listActivitiesFilter's `waiting_reply=true`
// term, split out so that already-long function does not have to grow to
// hold it. A no-op when the caller did not ask for the filter.
func appendWaitingReplyClause(ctx context.Context, in ListActivitiesInput, arg func(any) int, where []string) ([]string, error) {
	if in.WaitingReplyAsOf == nil {
		return where, nil
	}
	readersOwn := ""
	if recordWaitingRead(in) {
		readersOwn = readerResponsibilitySQL(ctx, in, arg)
	}
	clause, err := waitingReplyExistsClause(ctx, arg, *in.WaitingReplyAsOf, in.EntityType, in.EntityID, in.ownDomains, in.waitingAccess, in.horizonDays, readersOwn, reviewDeclines)
	if err != nil {
		return nil, err
	}
	return append(where, clause), nil
}

// recordWaitingRead is a waiting_reply read narrowed to one record, the read
// behind a record page's "Just in" line.
func recordWaitingRead(in ListActivitiesInput) bool {
	return in.WaitingReplyAsOf != nil && in.EntityType != nil && in.EntityID != nil
}

// readerResponsibilitySQL hides a colleague's unanswered mail on the record,
// which is the colleague's next step and never this reader's.
func readerResponsibilitySQL(ctx context.Context, in ListActivitiesInput, arg func(any) int) string {
	identities := fmt.Sprintf("$%d::jsonb", arg(in.mailIdentities))
	return notAColleaguesOwnMailSQL(identities, fmt.Sprintf("$%d::uuid", arg(readerOrNobody(ctx))))
}

func appendRequestReviewClause(ctx context.Context, in ListActivitiesInput, arg func(any) int, where []string) ([]string, error) {
	asOf := in.RequestCurrentAsOf
	if asOf == nil {
		asOf = in.RequestReviewAsOf
	}
	if asOf == nil {
		return where, nil
	}
	instant := fmt.Sprintf("$%d::timestamptz", arg(*asOf))
	ownDomains := fmt.Sprintf("$%d", arg(in.ownDomains))
	var request string
	if in.RequestCurrentAsOf == nil {
		request = reviewWorkSQL(instant, storekit.WaitingHorizonSQL(*asOf, arg))
	} else {
		request = requestAtAnyAgeOrCurrent(in, instant, arg)
	}
	backContent, err := auth.ActivityContentClause(ctx, "back", arg)
	if err != nil {
		return nil, err
	}
	wake := messageSnoozeLiftedSQL(instant, backContent)
	reader := arg(readerOrNobody(ctx))
	disposition := mailAttentionScope(ctx, "NOT "+readerSetAsideSQL(fmt.Sprintf("$%d", reader), wake), reader)
	// A colleague's mail is not a customer waiting, as in the Worklist lane,
	// unless a human took it on as a request.
	colleague := "(" + acceptedRequestSQL + " OR NOT " + ownDomainSenderAtSQL("a", ownDomains) + ")"
	return append(where, "("+request+")", occurredday.BegunSQL("a", instant), disposition, colleague), nil
}

// anyRequestAgeDays is a horizon no stored request is older than.
const anyRequestAgeDays = "100000"

// requestAtAnyAgeOrCurrent is currentRequestSQL, or for RequestUnansweredAnyAge
// the same rule at any age over the requests nobody has replied to.
func requestAtAnyAgeOrCurrent(in ListActivitiesInput, instant string, arg func(any) int) string {
	days := anyRequestAgeDays
	if !in.RequestUnansweredAnyAge {
		days = storekit.WaitingHorizonSQL(*in.RequestCurrentAsOf, arg)
	}
	request := currentRequestSQL(instant, days, responsibleSeatSQL(in, instant, days, arg))
	if !in.RequestUnansweredAnyAge {
		return request
	}
	return "(" + request + ") AND NOT " + storekit.RepliedSQL("a", instant)
}

// responsibleSeatSQL keeps the mail one seat answers for, which is who gets the
// work. What the customer is owed does not depend on it. A mail either the
// seats' or the inactive owners' map gives a seat is owed.
func responsibleSeatSQL(in ListActivitiesInput, instant, days string, arg func(any) int) string {
	if in.RequestOwedToBuyer {
		return scopeUnbounded
	}
	identities := fmt.Sprintf("$%d::jsonb", arg(in.mailIdentities))
	responsible := personalMailResponsibilitySQL(nil, identities, arg, instant, days)
	if len(in.ownerMailIdentities) == 0 {
		return responsible
	}
	owned := storekit.WithOwnerMailIdentitiesSQL(identities, fmt.Sprintf("$%d::jsonb", arg(in.ownerMailIdentities)), batchDealOwnerSQL)
	return "(" + responsible + " OR " + personalMailResponsibilitySQL(nil, owned, arg, instant, days) + ")"
}
