// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration

// Which deal a meeting speaks for, and what follows when that changes. A
// meeting logged on one deal, or booked on a booking page, says nothing about
// another deal. Standing evidence, the stored clock, the stage-evidence reading
// and the quiet reminder all follow the same rule.

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/ports/datasource"
)

// secondDeal is another open deal of the same company, with the same rep.
func (w dealEvidenceWorld) secondDeal(t *testing.T) dealEvidenceWorld {
	t.Helper()
	first, err := w.e.Deals.GetDeal(w.e.Admin(), w.deal, storekit.LiveOnly)
	if err != nil {
		t.Fatal(err)
	}
	company, owner := ids.From[ids.CompanyKind](ids.UUID(*first.CompanyId)), ids.From[ids.UserKind](w.e.Rep1)
	deal, err := w.e.Deals.CreateDeal(w.e.Admin(), deals.CreateDealInput{
		Name: "Support renewal", PipelineID: ids.From[ids.PipelineKind](ids.UUID(*first.PipelineId)),
		StageID: ids.From[ids.StageKind](ids.UUID(*first.StageId)), CompanyID: &company, OwnerID: &owner, Source: "manual",
	})
	if err != nil {
		t.Fatalf("creating the second deal: %v", err)
	}
	second := w
	second.deal = ids.From[ids.DealKind](ids.UUID(deal.Id))
	return second
}

// logMeeting logs a meeting through the writer a colleague and the booking
// page both use, as the actor ctx carries.
func (w dealEvidenceWorld) logMeeting(ctx context.Context, t *testing.T, at time.Time, links ...activities.ActivityLinkInput) {
	t.Helper()
	subject := "Office hours"
	_, _, err := w.e.Activities.LogActivity(ctx, activities.LogActivityInput{
		Kind: "meeting", Subject: &subject, OccurredAt: &at, Source: "manual", Links: links,
	})
	if err != nil {
		t.Fatalf("logging the meeting: %v", err)
	}
}

// contactMeeting is an unjudged calendar meeting filed on the contact alone.
func (w dealEvidenceWorld) contactMeeting(t *testing.T, at time.Time) ids.UUID {
	t.Helper()
	entry := w.entry(at, nil)
	entry.Links = []datasource.EntityRef{{Type: datasource.EntityContact, ID: w.contact}}
	return entry.Capture(t, w.e)
}

func (w dealEvidenceWorld) file(ctx context.Context, t *testing.T, activity ids.UUID, in activities.RelinkActivityInput) {
	t.Helper()
	if _, err := w.e.Activities.RelinkActivity(ctx, ids.From[ids.ActivityKind](activity), in); err != nil {
		t.Fatalf("filing %s on a %s: %v", activity, in.EntityType, err)
	}
}

func TestAMeetingLoggedOnOneDealSaysNothingAboutAnother(t *testing.T) {
	t.Parallel()
	first := newDealEvidenceWorld(t)
	second := first.secondDeal(t)
	first.seat(t)
	second.seat(t)
	at := first.now.AddDate(0, 0, -2)
	first.logMeeting(first.e.Admin(), t, at,
		activities.ActivityLinkInput{EntityType: "deal", EntityID: first.deal.UUID},
		activities.ActivityLinkInput{EntityType: "contact", EntityID: first.contact})

	if touch := first.seatTouch(t); touch == nil || !touch.Equal(at) {
		t.Errorf("the deal it was logged on reads seat touch %v, want %v", touch, at)
	}
	if touch := second.seatTouch(t); touch != nil {
		t.Errorf("the other deal reads seat touch %v from a meeting logged on the first", touch)
	}
}

func TestOnlyAMeetingLoggedByHandOnNoDealCountsThroughTheContact(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		actor  string
		counts bool
	}{
		"logged by a colleague":      {counts: true},
		"booked on the booking page": {actor: "system:public_booking"},
	} {
		t.Run(name, func(t *testing.T) {
			w := newDealEvidenceWorld(t)
			w.seat(t)
			ctx := w.e.Admin()
			if c.actor != "" {
				ctx = principal.SystemActing(ctx, c.actor)
			}
			w.logMeeting(ctx, t, w.now.AddDate(0, 0, -2),
				activities.ActivityLinkInput{EntityType: "contact", EntityID: w.contact})
			if touch := w.seatTouch(t); (touch != nil) != c.counts {
				t.Errorf("seat touch = %v, want counted=%v", touch, c.counts)
			}
		})
	}
}

// A move to another deal ends the choice of the first, so an automatic filing
// back onto it does not revive the choice.
func TestMovingAMeetingToAnotherDealEndsTheEarlierChoice(t *testing.T) {
	t.Parallel()
	first := newDealEvidenceWorld(t)
	second := first.secondDeal(t)
	id := first.contactMeeting(t, first.now.AddDate(0, 0, -2))
	first.file(first.e.Admin(), t, id, activities.RelinkActivityInput{EntityType: "deal", EntityID: first.deal.UUID})
	if first.dealClock(t) == nil {
		t.Fatal("the filed meeting moves no clock, so the move proves nothing")
	}
	first.file(first.e.Admin(), t, id, activities.RelinkActivityInput{
		EntityType: "deal", EntityID: second.deal.UUID, ReplaceExistingOfType: true,
	})
	first.file(principal.SystemActing(first.e.Admin(), "system:dealevidence-test"), t, id,
		activities.RelinkActivityInput{EntityType: "deal", EntityID: first.deal.UUID})

	if clock := first.dealClock(t); clock != nil {
		t.Errorf("deal last_activity_at = %v from a choice the colleague replaced, want none", clock)
	}
}

// Setting, changing or clearing the deal's project moves its clock with it.
func TestChangingTheDealsProjectRefoldsItsClock(t *testing.T) {
	t.Parallel()
	w := newDealEvidenceWorld(t)
	company := ids.MustParse(w.e.WsScalar(t, `SELECT company_id::text FROM deal WHERE id = $1`, w.deal.UUID))
	project := seedProject(w.e.Admin(), t, w.e, "Rollout", company, &w.e.Rep1).ID
	past := w.now.AddDate(0, 0, -2)
	id := w.meeting(t, "kickoff", past, false)
	w.file(w.e.Admin(), t, id, activities.RelinkActivityInput{EntityType: "project", EntityID: project.UUID})
	if clock := w.dealClock(t); clock != nil {
		t.Fatalf("deal last_activity_at = %v before the deal has the project, want none", clock)
	}

	if _, err := w.e.Deals.UpdateDeal(w.e.Admin(), w.deal, deals.UpdateDealInput{ProjectID: &project}); err != nil {
		t.Fatal(err)
	}
	w.wantClock(t, past, "after the deal took the project")
	if _, err := w.e.Deals.UpdateDeal(w.e.Admin(), w.deal, deals.UpdateDealInput{Clear: []string{"project_id"}}); err != nil {
		t.Fatal(err)
	}
	if clock := w.dealClock(t); clock != nil {
		t.Errorf("deal last_activity_at = %v after the project was cleared, want none", clock)
	}
}

// A project filing writes no deal link, so the relink itself refreshes the clock.
func TestFilingAMeetingUnderTheDealsProjectRefreshesTheClock(t *testing.T) {
	t.Parallel()
	w := newDealEvidenceWorld(t)
	company := ids.MustParse(w.e.WsScalar(t, `SELECT company_id::text FROM deal WHERE id = $1`, w.deal.UUID))
	project := seedProject(w.e.Admin(), t, w.e, "Rollout", company, &w.e.Rep1).ID
	if _, err := w.e.Deals.UpdateDeal(w.e.Admin(), w.deal, deals.UpdateDealInput{ProjectID: &project}); err != nil {
		t.Fatal(err)
	}
	past := w.now.AddDate(0, 0, -2)
	id := w.meeting(t, "kickoff", past, false)
	if clock := w.dealClock(t); clock != nil {
		t.Fatalf("deal last_activity_at = %v before the filing, want none", clock)
	}
	w.file(w.e.Admin(), t, id, activities.RelinkActivityInput{EntityType: "project", EntityID: project.UUID})
	w.wantClock(t, past, "after the meeting was filed under the project")
	if _, err := w.e.Activities.UndoProjectFiling(w.e.Admin(), ids.From[ids.ActivityKind](id), undoReason); err != nil {
		t.Fatal(err)
	}
	if clock := w.dealClock(t); clock != nil {
		t.Errorf("deal last_activity_at = %v after the filing was undone, want none", clock)
	}
}

// A held event stays met only while its meeting is about the deal.
func TestAHeldEventStopsCountingWhenTheMeetingLosesItsScope(t *testing.T) {
	t.Parallel()
	w := newDealEvidenceWorld(t)
	stage := ids.MustParse(w.e.WsScalar(t, `SELECT stage_id::text FROM deal WHERE id = $1`, w.deal.UUID))
	if _, err := w.e.Deals.CreateStageExitCriterion(w.e.Admin(), deals.CreateCriterionInput{
		StageID: ids.From[ids.StageKind](stage), Key: "discovery_held", Label: "Discovery meeting held",
		Kind: string(deals.CriterionEventHeld),
	}); err != nil {
		t.Fatalf("seeding the discovery criterion: %v", err)
	}
	at := w.now.AddDate(0, 0, -2)
	meeting := w.meeting(t, "discovery", at, false)
	w.e.RecordHeld(t, meeting)
	w.mark(t, meeting, "relevant")
	system := principal.SystemActing(w.e.Admin(), "system:dealevidence-test")
	if _, err := w.e.Deals.RecordDeterministicEvidence(system, deals.DeterministicClaim{
		DealID: w.deal, Kind: deals.CriterionEventHeld, SourceType: deals.SourceActivity, SourceID: meeting,
		AuthorSide: deals.AuthorUnknown, ObservedAt: at,
	}); err != nil {
		t.Fatalf("settling from the meeting: %v", err)
	}
	standing := func() (met bool, unmet int) {
		evidence, err := w.e.Deals.ListStageEvidence(w.e.Admin(), w.deal)
		if err != nil || len(evidence) != 1 {
			t.Fatalf("listing the evidence: %d rows, %v", len(evidence), err)
		}
		if err := database.WithTx(w.e.Admin(), w.e.Pool, func(tx pgx.Tx) error {
			subjects, err := compose.AssuranceSubjects(w.e.Admin(), tx, w.now, nil)
			for _, s := range subjects {
				if s.DealID == w.deal.String() {
					unmet = s.UnmetExitCriteria
				}
			}
			return err
		}); err != nil {
			t.Fatal(err)
		}
		return evidence[0].Met, unmet
	}
	if met, unmet := standing(); !met || unmet != 0 {
		t.Fatalf("a relevant held meeting reads met=%v with %d unmet, want met and none", met, unmet)
	}
	w.mark(t, meeting, "unrelated")
	if met, unmet := standing(); met || unmet != 1 {
		t.Errorf("after the meeting lost its scope it reads met=%v with %d unmet, want not met and one", met, unmet)
	}
}

// The stage reading takes the deal the meeting may speak for, whichever id is
// lower, and reads no deal when it may speak for none.
func TestTheStageReadingTakesOnlyADealTheMeetingMaySpeakFor(t *testing.T) {
	t.Parallel()
	first := newDealEvidenceWorld(t)
	second := first.secondDeal(t)
	entry := first.entry(first.now.AddDate(0, 0, -2), nil)
	entry.Links = append(entry.Links, datasource.EntityRef{Type: datasource.EntityDeal, ID: second.deal.UUID})
	id := entry.Capture(t, first.e)
	read := func() (deals.ActivityAuthorship, error) {
		system := principal.SystemActing(first.e.Admin(), "system:dealevidence-test")
		var out deals.ActivityAuthorship
		err := database.WithTx(system, first.e.Pool, func(tx pgx.Tx) error {
			var err error
			out, err = deals.ReadActivityAuthorship(system, tx, id, compose.StageEvidenceDomains(first.e.Pool))
			return err
		})
		return out, err
	}
	if out, err := read(); !errors.Is(err, apperrors.ErrNotFound) {
		t.Fatalf("an unjudged meeting is read for deal %s (%v), want none", out.DealID, err)
	}
	second.mark(t, id, "relevant")
	if out, err := read(); err != nil || out.DealID != second.deal {
		t.Errorf("the reading takes deal %s (%v), want %s, the one it is about", out.DealID, err, second.deal)
	}
}

// A newer meeting about something else does not end a deal's silence.
func TestTheQuietReminderSkipsAMeetingNobodyJudged(t *testing.T) {
	t.Parallel()
	w := newDealEvidenceWorld(t)
	w.e.WsExec(t, `UPDATE deal SET created_at = $2 WHERE id = $1`, w.deal.UUID, w.now.AddDate(0, 0, -90))
	call, subject := w.now.AddDate(0, 0, -60), "Kickoff call"
	if _, _, err := w.e.Activities.LogActivity(w.e.Admin(), activities.LogActivityInput{
		Kind: "call", Subject: &subject, OccurredAt: &call, Source: "manual",
		Links: []activities.ActivityLinkInput{{EntityType: "deal", EntityID: w.deal.UUID}},
	}); err != nil {
		t.Fatal(err)
	}
	w.meeting(t, "roundtable", w.now.AddDate(0, 0, -2), false)

	candidates, err := w.e.Activities.LastTouchBefore(w.e.Admin(), w.now.AddDate(0, 0, -30), 50, "no_activity_reminder")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range candidates {
		if c.EntityType == "deal" && c.EntityID == w.deal.UUID {
			if !c.LastTouch.Equal(call) {
				t.Errorf("the deal's last touch = %v, want the call at %v", c.LastTouch, call)
			}
			return
		}
	}
	t.Errorf("the quiet deal is not among %d candidates", len(candidates))
}
