// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration

import (
	"context"
	"log/slog"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/privacy"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/ports/jurisdiction"
)

func TestAPurgeKeepsAMessageLinkedToAHeldRecord(t *testing.T) {
	t.Parallel()
	e := Setup(t)
	held := e.SeedCompany(t, "Held Buyer GmbH", nil)
	free := e.SeedCompany(t, "Free Buyer GmbH", nil)
	log := func(company ids.UUID) ids.UUID {
		mail, _, err := e.Activities.LogActivity(e.Admin(), activities.LogActivityInput{
			Kind: "email", Subject: new("Private note"), Body: new("The original message."), Source: "manual", Direction: new("inbound"),
			Links: []activities.ActivityLinkInput{{EntityType: "company", EntityID: company}},
		})
		if err != nil {
			t.Fatal(err)
		}
		return ids.UUID(mail.Id)
	}
	kept, gone := log(held), log(free)
	e.WsExec(t, `UPDATE company SET legal_hold = true WHERE id = $1`, held)
	// No floor, so only the hold can keep the message.
	retention := compose.NewRetentionServiceFor(e.DB(), nil, slog.Default()).WithCountry(func(context.Context, pgx.Tx) (jurisdiction.Code, error) { return "zk", nil })

	count, err := retention.PurgeActivities(e.Admin(), []ids.UUID{kept, gone}, privacy.PurgeOwnerRule)
	if err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("purged %d messages, want only the unheld one", count)
	}
	if e.WsCount(t, `SELECT count(*) FROM activity WHERE id=$1 AND body=$2`, kept, "The original message.") != 1 {
		t.Error("purge destroyed a message on a held company")
	}
	if e.WsCount(t, `SELECT count(*) FROM activity WHERE id=$1 AND body IS NULL`, gone) != 1 {
		t.Error("purge left the unheld message in place")
	}
}
