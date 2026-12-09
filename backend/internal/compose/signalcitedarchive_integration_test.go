// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package compose

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// Archiving the limited mail a signal was drawn from must not widen the signal
// to readers the mail was kept from.
func TestASignalCitingAnArchivedLimitedMailStaysHiddenFromOthers(t *testing.T) {
	t.Parallel()
	e := setupScout(t)
	acme := e.SeedCompany(t, "Acme GmbH", nil)
	rep1, rep3 := e.rep(e.Rep1, e.Team1), e.rep(e.Rep3, e.Team2)
	buyer := e.employee(t, "Mira Buyer", acme)
	e.ShareForWriting(t, "contact", buyer, "user", e.Rep1)
	subject, inbound, at := "Next steps", "inbound", e.daysAgo(6)
	mail, _, err := e.Activities.LogActivity(rep1, activities.LogActivityInput{
		Kind: "email", Subject: &subject, Direction: &inbound, OccurredAt: &at, Source: "manual",
		Links: []activities.ActivityLinkInput{{EntityType: "contact", EntityID: buyer}},
	})
	if err != nil {
		t.Fatalf("logging the mail: %v", err)
	}
	cited := ids.From[ids.ActivityKind](ids.UUID(mail.Id))
	signal := e.signal(t, "commitment_made", acme, ids.UUID(mail.Id), e.daysAgo(2), ids.Nil)
	if !e.signalShown(rep3, t, signal) {
		t.Fatal("before the limit a colleague is not shown the signal")
	}
	if _, err := e.Activities.SetAudience(rep1, cited, activities.SetAudienceInput{Audience: "participants"}); err != nil {
		t.Fatalf("limiting the mail: %v", err)
	}
	if e.signalShown(rep3, t, signal) {
		t.Fatal("a colleague who may not open the cited mail is shown the signal")
	}
	manager := scoutRepPerms()
	grant := manager.Objects["activity"]
	grant.Delete = true
	manager.Objects["activity"] = grant
	if _, err := e.Activities.ArchiveActivity(e.As(e.Rep1, []ids.UUID{e.Team1}, manager), cited, nil); err != nil {
		t.Fatalf("archiving the mail: %v", err)
	}
	if e.signalShown(rep3, t, signal) {
		t.Error("once the limited mail is archived, a colleague is shown the signal drawn from it")
	}
}

func (e *scoutEnv) signalShown(ctx context.Context, t *testing.T, signal ids.UUID) bool {
	t.Helper()
	err := database.WithTx(ctx, e.Pool, func(tx pgx.Tx) error { return auth.EnsureSignalVisible(ctx, tx, signal) })
	if errors.Is(err, apperrors.ErrNotFound) {
		return false
	}
	if err != nil {
		t.Fatalf("reading the signal's visibility: %v", err)
	}
	return true
}
