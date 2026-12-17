// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package correspondence

import (
	"context"
	"slices"
	"time"

	"github.com/margince/margince/backend/internal/compose/attention"
	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/capturekind"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// Waiting binds the who-is-waiting lane to the activities module's
// own gated read. The thread walk, the discover gate and the audience arm all
// live there; nothing about who may see what is decided here.
type Waiting struct {
	Activities *activities.Store
	Contacts   *contacts.Store
	// deals answers the same-day next-step figure /worklist/response carries
	// beside the waiting work's own two.
	Deals *deals.Store
}

// The instant comes from the caller so the whole read is one snapshot. Asking
// the clock again here would let the anti-joins judge against a moment the rest
// of the day was not read at.
// Answered asks the modules how fast the workspace replied over a window, and
// how often an at-risk deal got its next step the same day. Pass-throughs, like
// Hidden: every figure is SQL and belongs beside its query.
func (w Waiting) Answered(
	ctx context.Context, from, to time.Time, days attention.LocalDays,
) (attention.AnsweredWork, error) {
	got, err := w.Activities.ResponseWindow(ctx, from, to)
	if err != nil {
		return attention.AnsweredWork{}, err
	}
	steps, err := w.Deals.SameDayNextSteps(ctx, days.First, days.End)
	if err != nil {
		return attention.AnsweredWork{}, err
	}
	return attention.AnsweredWork{
		Answered:         got.Answered,
		MedianMinutes:    got.MedianMinutes,
		Disposed:         got.Disposed,
		DisposedNotSales: got.DisposedNotSales,
		AtRiskWithheld:   steps.Withheld,
		AtRiskJudged:     steps.Judged,
		AtRiskBooked:     steps.Booked,
		RecordedSince:    steps.RecordedSince,
	}, nil
}

// Hidden asks the module what its own hiding rules are keeping off the queue.
//
// A pass-through: the arithmetic is one read of the eligibility query per rule and
// belongs beside that query, not here. What this seam does is what every seam
// here does — carry the answer across in compose's own vocabulary.
func (w Waiting) Hidden(
	ctx context.Context, asOf time.Time,
) (attention.HiddenWork, error) {
	got, err := w.Activities.HiddenWaiting(ctx, asOf)
	if err != nil {
		return attention.HiddenWork{}, err
	}
	return attention.HiddenWork{
		Shown:            got.Shown,
		SetAside:         got.SetAside,
		NotSales:         got.NotSales,
		PastHorizon:      got.PastHorizon,
		Unlinked:         got.Unlinked,
		Colleagues:       got.Colleagues,
		InformsUs:        got.InformsUs,
		PrivateUnchecked: got.PrivateUnchecked,
		Truncated:        got.Truncated,
	}, nil
}

func (w Waiting) Unanswered(
	ctx context.Context, asOf time.Time, narrow attention.WaitingFor,
) ([]attention.WaitingCustomer, bool, error) {
	kept, summaries, cut, err := w.UnansweredMail(ctx, asOf, narrow)
	if err != nil {
		return nil, false, err
	}
	rows, err := w.asWaitingCustomers(ctx, kept, summaries)
	return rows, cut, err
}

func (w Waiting) UnansweredMail(ctx context.Context, asOf time.Time, narrow attention.WaitingFor) ([]activities.WaitingReply, map[ids.UUID]crmcontracts.EmailSummary, bool, error) {
	kept, cut, err := w.waitingPages(ctx, asOf, narrow)
	if err != nil {
		return nil, nil, false, err
	}
	summaries, err := w.emailRows(ctx, kept, asOf)
	return kept, summaries, cut, err
}

// asWaitingCustomers carries the module's rows across in the queue's
// vocabulary.
//
// Shared by Unanswered and HiddenRows rather than written twice: both answer
// with the same card, and the translation below — which verdict word changes a
// ranking, when a summary is withheld — is the part that would go quietly
// wrong in a second copy.
func (w Waiting) asWaitingCustomers(
	ctx context.Context, kept []activities.WaitingReply, summaries map[ids.UUID]crmcontracts.EmailSummary,
) ([]attention.WaitingCustomer, error) {
	suppliers, err := w.waitingSuppliers(ctx, kept)
	if err != nil {
		return nil, err
	}
	out := make([]attention.WaitingCustomer, 0, len(kept))
	for _, row := range kept {
		// Nil when this wait is not an email, or is one whose content the
		// reader may not read. A zero-valued struct would be a row claiming an
		// empty subject and a `team` badge, which is a message rather than the
		// absence of one.
		var summary *crmcontracts.EmailSummary
		if got, ok := summaries[row.ActivityID]; ok {
			summary = &got
		}
		supplier := suppliers[row.CompanyID]
		if row.CompanyID == (ids.UUID{}) {
			supplier = suppliers[row.ContactID]
		}
		out = append(out, attention.WaitingCustomer{
			ActivityID:         row.ActivityID,
			EmailSummary:       summary,
			Subject:            row.Subject,
			Since:              row.OccurredAt,
			ContactID:          row.ContactID,
			CompanyID:          row.CompanyID,
			DealID:             row.DealID,
			HasOpenDeal:        row.HasOpenDeal,
			Engaged:            row.Engaged,
			Threaded:           row.Threaded,
			AddressedElsewhere: row.AddressedElsewhere,
			// Translated here, at the one boundary that already crosses from
			// the module's vocabulary to the queue's. Only "informs us" changes
			// a ranking; unjudged and "asks us" both leave it alone, so the
			// queue never needs the word.
			AsksNothing:        row.OwedVerdict == activities.OwedVerdictInformsUs,
			ConfirmedRequest:   row.OwedVerdict == activities.OwedVerdictAsksUs,
			ActionUnconfirmed:  row.OwedVerdict == "",
			JudgeWithheld:      row.JudgeWithheld,
			OwnerWroteOnThread: row.OwnerWroteOnThread,
			NonBuyer:           row.CaptureLabel == capturekind.Other || (!row.HasOpenDeal && supplier),
			DirectRecipients:   row.DirectRecipients,
			OwnerID:            row.OwnerID,
			OwnerKnown:         row.OwnerKnown,
			EarlierRequests:    row.EarlierRequests,
			FirstAskedAt:       row.FirstAskedAt,
			MeetingBookedAt:    row.MeetingBookedAt,
			SenderWasStranger:  row.SenderWasStranger,
			BccOnly:            row.BccOnly,
			ForeignLink:        row.ForeignLink,
		})
	}
	return out, nil
}

// HiddenRows names the threads one hiding rule is keeping off this reader's
// page.
//
// A pass-through like Hidden: the difference between the relaxed and strict
// reads is the module's arithmetic, and belongs beside the query it differences.
func (w Waiting) HiddenRows(
	ctx context.Context, asOf time.Time, rule string,
) ([]attention.WaitingCustomer, error) {
	kept, err := w.Activities.HiddenWaitingRows(ctx, asOf, activities.HiddenRule(rule))
	if err != nil {
		return nil, err
	}
	summaries, err := w.emailRows(ctx, kept, asOf)
	if err != nil {
		return nil, err
	}
	return w.asWaitingCustomers(ctx, kept, summaries)
}

// waitingRefillRounds bounds how many pages one assembly will read.
//
// Three, not "until enough": each page is a full scan of the waiting predicate,
// and a workspace whose recent mail is ENTIRELY machine would otherwise walk
// its whole history to fill a queue that has nothing to show. Three pages is
// six hundred rows, which is past any flood a real installation produces and
// still one read of bounded cost.
const waitingRefillRounds = 3

// Machine senders can fill an entire page before filtering. Refill until
// enough cards survive, the scan runs out or the read budget is spent.
func (w Waiting) waitingPages(ctx context.Context, asOf time.Time, narrow attention.WaitingFor) ([]activities.WaitingReply, bool, error) {
	var kept []activities.WaitingReply
	var before activities.WaitingPosition
	cut := false
	for range waitingRefillRounds {
		rows, err := w.Activities.WaitingRepliesNarrowedBefore(ctx, asOf, before, WaitingNarrow(narrow))
		if err != nil {
			return nil, false, err
		}
		// Count the page before filtering and folding. A short list of
		// cards can still leave unanswered mail beyond the scan bound.
		cut = len(rows) >= activities.WaitingScanCap
		kept = append(kept, KeepWaitingCustomers(rows)...)
		if !cut || len(kept) >= activities.WaitingScanCap {
			break
		}
		// The page is ordered newest first, so the oldest row on it is where
		// the next page starts.
		last := rows[len(rows)-1]
		before = activities.WaitingPosition{At: last.OccurredAt, ID: last.ActivityID}
	}
	// A conversation can span two pages.
	return KeepWaitingCustomers(kept), cut, nil
}

// sentBySendingSystem is a message a sending system wrote that asks us nothing.
// The stamp covers mail captured since capture wrote it. The rule itself
// covers the rest, chat included, while the data task stamps older mail.
func sentBySendingSystem(row activities.WaitingReply) bool {
	machine := row.SenderIsMachine || capture.IsMachineAddress(row.Sender)
	return machine && row.OwedVerdict != activities.OwedVerdictAsksUs
}

// KeepWaitingCustomers folds unanswered requests into the newest card.
// Each request still settles independently. Setting aside a card covers
// earlier requests in that conversation as well.
func KeepWaitingCustomers(rows []activities.WaitingReply) []activities.WaitingReply {
	kept := make([]activities.WaitingReply, 0, len(rows))
	seen := make(map[string]bool, len(rows))
	cardOf := make(map[string]int, len(rows))
	for _, row := range rows {
		if sentBySendingSystem(row) {
			continue
		}
		if row.OwedVerdict == activities.OwedVerdictAsksUs && row.ThreadKey != "" {
			conversation := row.Kind + "\x00" + row.ChannelProvider + "\x00" + row.ThreadKey
			if at, folded := cardOf[conversation]; folded {
				foldIntoCard(&kept[at], row)
				continue
			}
			cardOf[conversation] = len(kept)
		}
		if row.Subject != "" && row.OwedVerdict != activities.OwedVerdictAsksUs {
			key := row.Sender + "\x00" + row.Subject
			if seen[key] {
				continue
			}
			seen[key] = true
		}
		kept = append(kept, row)
	}
	return kept
}

// foldIntoCard adds an earlier request to its conversation's card. The card is
// the newest request, whichever order the rows arrive in.
//
// Either side may already be a card: the lane folds each scan page and then the
// pages together, so the counts and first dates of both are merged.
func foldIntoCard(card *activities.WaitingReply, other activities.WaitingReply) {
	count := card.EarlierRequests + other.EarlierRequests + 1
	first := earliestAsk(*card, other)
	if other.OccurredAt.After(card.OccurredAt) {
		*card = other
	}
	card.EarlierRequests, card.FirstAskedAt = count, first
}

// earliestAsk is when the first request among two cards arrived.
func earliestAsk(a, b activities.WaitingReply) time.Time {
	first := a.OccurredAt
	for _, at := range []time.Time{a.FirstAskedAt, b.FirstAskedAt, b.OccurredAt} {
		if !at.IsZero() && at.Before(first) {
			first = at
		}
	}
	return first
}

// emailRows filters channel messages before fetching summaries, since they
// have no email row. The summary reader keeps its own content gate.
func (w Waiting) emailRows(
	ctx context.Context, rows []activities.WaitingReply, asOf time.Time,
) (map[ids.UUID]crmcontracts.EmailSummary, error) {
	var emailIDs []ids.UUID
	for _, row := range rows {
		if row.Kind == string(crmcontracts.ActivityKindEmail) {
			emailIDs = append(emailIDs, row.ActivityID)
		}
	}
	if len(emailIDs) == 0 {
		// An empty map rather than a nil one, for the reason the reader itself
		// gives: the caller reads this by key, and "no emails in this lane" is
		// the same answer to that question as "no rows for you".
		return map[ids.UUID]crmcontracts.EmailSummary{}, nil
	}
	return EmailSummariesReusingPlans(ctx, w.Activities, emailIDs, asOf)
}

// EmailSummariesReusingPlans reads the email rows behind a lane's rows. Its
// statements key on the ids and spell kinds as literals, so the generic plan
// serves. Planned at every call, they cost more to plan than to run.
func EmailSummariesReusingPlans(
	ctx context.Context, store *activities.Store, activityIDs []ids.UUID, asOf time.Time,
) (map[ids.UUID]crmcontracts.EmailSummary, error) {
	var summaries map[ids.UUID]crmcontracts.EmailSummary
	err := database.ReuseGenericPlans(ctx, func(ctx context.Context) error {
		var err error
		summaries, err = store.EmailSummariesByIDAt(ctx, activityIDs, asOf)
		return err
	})
	return summaries, err
}

// WaitingNarrow carries the lane's narrowing across in the store's vocabulary.
func WaitingNarrow(narrow attention.WaitingFor) activities.WaitingNarrow {
	return activities.WaitingNarrow{Owner: narrow.Owner, Team: narrow.Team, Seats: narrow.Seats, Unowned: narrow.Unowned}
}

// WaitingAfter judges the next messages past a position, oldest first, and
// draws the cards among them as the lane draws them.
func (w Waiting) WaitingAfter(
	ctx context.Context, asOf time.Time, narrow attention.WaitingFor, after string, judge int,
) (attention.WaitingTail, error) {
	var from activities.WaitingPosition
	if after != "" {
		position, err := storekit.DecodeOpaque[activities.WaitingPosition](after)
		if err != nil {
			return attention.WaitingTail{}, err
		}
		from = position
	}
	read, err := w.Activities.WaitingCardsAfter(ctx, asOf, WaitingNarrow(narrow), from, judge)
	if err != nil {
		return attention.WaitingTail{}, err
	}
	// The store drops stamped mail before its fold. Mail from before the stamp
	// is dropped here; one sender's machine mail folds only with itself.
	read.Cards = slices.DeleteFunc(read.Cards, sentBySendingSystem)
	summaries, err := w.emailRows(ctx, read.Cards, asOf)
	if err != nil {
		return attention.WaitingTail{}, err
	}
	rows, err := w.asWaitingCustomers(ctx, read.Cards, summaries)
	if err != nil {
		return attention.WaitingTail{}, err
	}
	tail := attention.WaitingTail{More: read.More, Cards: make([]attention.Positioned[attention.WaitingCustomer], len(rows))}
	for i, row := range rows {
		position, err := storekit.EncodeOpaque(activities.WaitingPosition{At: read.Cards[i].OccurredAt, ID: read.Cards[i].ActivityID})
		if err != nil {
			return attention.WaitingTail{}, err
		}
		tail.Cards[i] = attention.Positioned[attention.WaitingCustomer]{Row: row, After: position}
	}
	if !read.Through.At.IsZero() {
		if tail.Through, err = storekit.EncodeOpaque(read.Through); err != nil {
			return attention.WaitingTail{}, err
		}
		tail.ThroughAt = read.Through.At
	}
	return tail, nil
}

// DealsWaiting names which of these deals a waiting card names, judged as the
// tail judges its cards, machine senders included.
func (w Waiting) DealsWaiting(
	ctx context.Context, asOf time.Time, narrow attention.WaitingFor, deals []ids.UUID,
) (map[ids.UUID]bool, error) {
	cards, err := w.Activities.WaitingCardsOnDeals(ctx, asOf, WaitingNarrow(narrow), deals)
	if err != nil {
		return nil, err
	}
	named := map[ids.UUID]bool{}
	for _, card := range slices.DeleteFunc(cards, sentBySendingSystem) {
		if !card.DealID.IsZero() {
			named[card.DealID] = true
		}
	}
	return named, nil
}

// CardsAmong names which of these messages are waiting cards the tail serves
// under the narrowing, machine senders left out as the tail leaves them.
func (w Waiting) CardsAmong(
	ctx context.Context, asOf time.Time, narrow attention.WaitingFor, messages []ids.UUID,
) (map[ids.UUID]bool, error) {
	cards, err := w.Activities.WaitingCardsAmong(ctx, asOf, WaitingNarrow(narrow), messages)
	if err != nil {
		return nil, err
	}
	served := map[ids.UUID]bool{}
	for _, card := range slices.DeleteFunc(cards, sentBySendingSystem) {
		served[card.ActivityID] = true
	}
	return served, nil
}

// init binds the own-domain list for the activities reads that have no store.
// The History mail badge then tests a colleague's invitation as the Worklist does.
func init() {
	activities.UseColleagueDomains(capture.TrustedColleagueDomainsTx)
}
