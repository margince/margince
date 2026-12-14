// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package compose

import (
	"context"
	"fmt"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/integration"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/kernel/buyerreadiness"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

func TestAMessageAlreadyOnTwoOpenDealsAtFirstWriteGivesNoReadinessSignal(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	pipeline, open, _ := integration.DealFixture(t, e)
	company := e.SeedCompany(t, "Readiness Buyer", &e.Rep1)
	first, second := e.SeedDeal(t, "First", pipeline, open, &e.Rep1), e.SeedDeal(t, "Second", pipeline, open, &e.Rep1)
	inbound, subject := "inbound", "Contract terms"
	file := func(deals ...ids.UUID) ids.UUID {
		var links []activities.ActivityLinkInput
		for _, deal := range deals {
			links = append(links, activities.ActivityLinkInput{EntityType: "deal", EntityID: deal})
		}
		message, _, err := e.Activities.LogActivity(e.Admin(), activities.LogActivityInput{
			Kind: "email", Subject: &subject, Direction: &inbound, ThreadKey: fmt.Sprintf("%s-%d", subject, len(deals)),
			Source: "manual", Links: links,
		})
		if err != nil {
			t.Fatal(err)
		}
		return ids.UUID(message.Id)
	}
	record := func(message ids.UUID) bool {
		ctx := principal.SystemActing(context.Background(), "agent:signal-scan")
		var raised bool
		err := database.WithTx(ctx, e.Pool, func(tx pgx.Tx) error {
			var err error
			raised, err = recordReadinessSignal(ctx, tx, settledThread{CompanyID: company, Key: "thread"}, extractedEvent{
				Kind: extractKindReadiness, ReadinessKind: buyerreadiness.BudgetConfirmed, Quote: "Budget is approved.", Summary: "Budget approved",
			}, message, clocktest.Now(t))
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
		return raised
	}
	if record(file(first, second)) {
		t.Error("a message on two open deals wrote a readiness signal")
	}
	if !record(file(first)) {
		t.Error("a message on one open deal wrote no readiness signal")
	}
}
