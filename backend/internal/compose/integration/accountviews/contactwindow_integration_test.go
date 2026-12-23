// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package accountviews

import (
	"context"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/compose/contact360"
	"github.com/margince/margince/backend/internal/compose/integration"
	"github.com/margince/margince/backend/internal/compose/integration/testworkspace"
	"github.com/margince/margince/backend/internal/compose/integration/viewfixture"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

func TestDraftAndVisitCountPastAWindowOfLimitedMessages(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	author := e.As(e.Rep1, []ids.UUID{e.Team1}, testworkspace.ActivityLifecyclePerms)
	reader := e.As(e.Rep3, []ids.UUID{e.Team2}, testworkspace.ActivityLifecyclePerms)
	contact := e.SeedContact(t, "Avery Quinn", &e.Rep1)
	log := func(at time.Time) ids.ActivityID {
		row, _, err := e.Activities.LogActivity(author, activities.LogActivityInput{
			Kind: "email", Direction: new("outbound"), Subject: new("Site plan"), Body: new("Can we meet on Friday?"), OccurredAt: &at,
			Links: []activities.ActivityLinkInput{{EntityType: "contact", EntityID: contact}},
		})
		if err != nil {
			t.Fatal(err)
		}
		return ids.From[ids.ActivityKind](ids.UUID(row.Id))
	}
	at := viewfixture.FixedNow.Add(-time.Hour)
	visible := log(at.Add(-time.Hour))
	// Outlast both candidate windows and the visit counter’s in-memory batch.
	for i := range 520 {
		id := log(at.Add(time.Duration(i) * time.Second))
		if _, err := e.Activities.SetAudience(author, id, activities.SetAudienceInput{Audience: "participants"}); err != nil {
			t.Fatal(err)
		}
	}
	svc := viewfixture.Contact(&e.Env)
	check := func(ctx context.Context) error {
		t.Helper()
		page, err := svc.AssembleScoped(ctx, integration.ContactIDOf(contact), contact360.AssembleOptions{WrittenByHumanOnly: true})
		if err != nil {
			return err
		}
		if page.Activities == nil || len(page.Activities.Data) != 1 || ids.UUID(page.Activities.Data[0].Id) != visible.UUID || page.Activities.Page.HasMore {
			t.Fatal("the draft must contain just the older readable mail")
		}
		if page.SinceLastVisit == nil || page.SinceLastVisit.NewActivities != 1 || page.LastOutboundActivityId == nil || ids.UUID(*page.LastOutboundActivityId) != visible.UUID {
			t.Fatal("the visit and last touch must count only the readable mail")
		}
		return nil
	}
	if err := check(reader); err != nil {
		t.Fatal(err)
	}
	if err := database.WithSnapshot(reader, e.Pool, check); err != nil {
		t.Fatal(err)
	}
	if err := database.WithWriteTx(reader, e.Pool, check); err != nil {
		t.Fatal(err)
	}
}
