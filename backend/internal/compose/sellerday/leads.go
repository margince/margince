// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package sellerday

import (
	"context"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/attention"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/homereview"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

func leadConversation(l contacts.HomeLead, now time.Time) bool {
	if l.OwnerID != nil && (l.UpcomingMeeting != nil || len(l.ActivityIDs) > 0) && l.AssessmentStatus == string(commonapi.LeadAssessmentStatusReview) {
		return true
	}
	if l.OwnerID == nil || l.LastActivityAt == nil || l.Historical(now) {
		return false
	}
	switch commonapi.LeadAssessmentStatus(l.AssessmentStatus) {
	case commonapi.LeadAssessmentStatusWaiting:
		return true
	case commonapi.LeadAssessmentStatusReview:
		return l.LastInboundAt != nil
	}
	return false
}

// A seller's later notes must not crowd the request out of the review.
func leadCitations(lead contacts.HomeLead) []ids.UUID {
	keys := slices.Clip(lead.ActivityIDs)
	for _, id := range lead.InboundIDs {
		if !slices.Contains(keys, id) {
			keys = append(keys, id)
		}
	}
	if id := lead.UpcomingMeeting; id != nil && !slices.Contains(keys, *id) {
		keys = append(keys, *id)
	}
	return keys
}

// Hydrate citations through the timeline's own permission and content checks.
func leadHistory(ctx context.Context, tx pgx.Tx, in *homereview.Input, leads []contacts.HomeLead, now time.Time, openTasks map[string]bool) error {
	links := make(map[string]contacts.HomeLead)
	for _, lead := range leads {
		if len(lead.ActivityIDs) > 0 || lead.UpcomingMeeting != nil {
			lead.ActivityIDs = leadCitations(lead)
			links[lead.ID.String()] = lead
		}
	}
	var keys []ids.ActivityID
	for _, f := range in.Facts {
		if f.Kind == leadKind {
			for _, id := range links[f.Record].ActivityIDs {
				keys = append(keys, ids.From[ids.ActivityKind](id))
			}
		}
	}
	if len(keys) == 0 {
		return nil
	}
	touches, err := readTouches(ctx, tx, in, keys, now)
	if err != nil {
		return err
	}
	for i := range in.Facts {
		if f := &in.Facts[i]; f.Kind == leadKind {
			addLeadEntries(f, links[f.Record], touches, now, openTasks)
		}
	}
	return nil
}

// readTouches reads the cited touches in pages and names each as a subject.
func readTouches(ctx context.Context, tx pgx.Tx, in *homereview.Input, keys []ids.ActivityID, now time.Time) (map[ids.UUID]commonapi.Activity, error) {
	touches := make(map[ids.UUID]commonapi.Activity)
	for len(keys) > 0 {
		count := min(200, len(keys))
		rows, _, err := activities.ListActivitiesTx(ctx, tx, activities.ListActivitiesInput{IDs: keys[:count], Limit: &count, AsOf: &now, FactsOnly: true})
		if err != nil {
			return nil, err
		}
		for _, a := range rows {
			id := ids.UUID(a.Id)
			touches[id] = a
			in.Subjects.Activities = append(in.Subjects.Activities, id)
		}
		keys = keys[count:]
	}
	return touches, nil
}

// addLeadEntries gives a lead fact its touches, the buyer's own words as evidence.
func addLeadEntries(f *homereview.Fact, lead contacts.HomeLead, touches map[ids.UUID]commonapi.Activity, now time.Time, openTasks map[string]bool) {
	for _, id := range lead.ActivityIDs {
		a, ok := touches[id]
		if !ok {
			continue
		}
		role := touchText
		// The first buyer excerpt must be current. Older mail cannot
		// establish a refusal if the latest arrived without readable text.
		if slices.Contains(lead.InboundIDs, id) && (id == lead.InboundIDs[0] || len(f.BuyerEvidence) > 0) {
			role = touchBuyer
		}
		booking := lead.UpcomingMeeting != nil && id == *lead.UpcomingMeeting
		if booking {
			a.Body = bookingDescription(a.Body)
		}
		entry := touchEntry(f, a, roleIn(openTasks, a, role), now.Location())
		entry.Open = justHeld(a, now)
		if booking {
			entry.Head += ", upcoming booking only"
		}
		f.Entries = append(f.Entries, entry)
	}
}

// Calendar headers use the excerpt budget for addresses instead of the agenda.
func bookingDescription(body *string) *string {
	if body == nil || !strings.HasPrefix(*body, "Organizer:") {
		return body
	}
	_, description, ok := strings.Cut(strings.ReplaceAll(*body, "\r\n", "\n"), "\n\n")
	if !ok {
		return nil
	}
	return &description
}

// LeadOrderTx evaluates the same owned portfolio before the list cuts a page.
// Unassigned leads are outside the personal filter.
func LeadOrderTx(ctx context.Context, tx pgx.Tx, reader ids.UUID, now time.Time) ([]ids.UUID, error) {
	day, err := reviewDayTx(ctx, tx, ids.From[ids.UserKind](reader), now)
	if err != nil {
		return nil, err
	}
	leads, err := contacts.PersonalLeadsTx(ctx, tx, reader, now)
	if err != nil {
		return nil, err
	}
	review, err := HomeReviewTx(ctx, tx, now)
	if err != nil {
		return nil, err
	}
	result, found, err := review.Display(ctx, tx)
	if err != nil {
		return nil, err
	}
	priorities := attention.PersonalPriorities(result, found)
	return attention.LeadOrder(leads, day.local, &priorities.Review), nil
}

type leadEvidenceKey struct{}

// WithoutLeadAdvice keeps a review's own output out of the records it reads and replays.
func WithoutLeadAdvice(ctx context.Context) context.Context {
	return context.WithValue(ctx, leadEvidenceKey{}, true)
}

// LeadReviewTx uses the same reader, grant and access checks as Home.
func LeadReviewTx(ctx context.Context, tx pgx.Tx, leads []commonapi.Lead) error {
	actor, ok := principal.Actor(ctx)
	if !ok || ctx.Value(leadEvidenceKey{}) != nil || !slices.ContainsFunc(leads, func(l commonapi.Lead) bool {
		return canShowLeadAdvice(&l, actor.UserID.String())
	}) {
		return nil
	}
	err := database.WithDegradableSavepoint(ctx, tx, time.Second, func(tx pgx.Tx) error {
		return applyLeadReview(ctx, tx, leads)
	})
	if err != nil {
		slog.WarnContext(ctx, "lead review unavailable", "error", err)
	}
	return ctx.Err()
}

func canShowLeadAdvice(l *commonapi.Lead, reader string) bool {
	return l.ArchivedAt == nil && l.OwnerId != nil && l.OwnerId.String() == reader && l.AssessmentStatus != nil && *l.AssessmentStatus != commonapi.LeadAssessmentStatusDormant && !contacts.LeadNotice(*l.AssessmentStatus)
}

func applyLeadReview(ctx context.Context, tx pgx.Tx, leads []commonapi.Lead) error {
	read, err := HomeReviewTx(ctx, tx, time.Now())
	if err != nil {
		return err
	}
	result, ok, err := read.Result()
	if err != nil || !ok {
		return err
	}
	reasons := make(map[string]homereview.Decision)
	for _, d := range result.Decisions {
		if key, ok := strings.CutPrefix(d.ID, "lead:"); ok {
			reasons[key] = d
		}
	}
	var candidates []ids.UUID
	for _, l := range leads {
		if _, found := reasons[l.Id.String()]; found {
			candidates = append(candidates, ids.UUID(l.Id))
		}
	}
	changed, err := contacts.LeadEvidenceChangedTx(ctx, tx, candidates, result.At)
	if err != nil {
		return err
	}
	for i := range leads {
		l := &leads[i]
		if !canShowLeadAdvice(l, result.Reader) {
			continue
		}
		if d, found := reasons[l.Id.String()]; found && !changed[ids.UUID(l.Id)] {
			attention.ApplyLeadAdvice(l, d)
		}
	}
	return nil
}
