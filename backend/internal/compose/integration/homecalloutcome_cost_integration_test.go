// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration

// What one call outcome costs the database, counted on the statement meter.

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/margince/margince/backend/internal/compose"
	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// asSeller is a context for the signed-in seller, with the admin grants, so the
// service can be metered without the HTTP door.
func (a *outcomeApp) asSeller() context.Context {
	a.t.Helper()
	var me crmcontracts.MeResponse
	if status := a.e.Call(a.t, "GET", "/v1/me", nil, nil, &me); status != 200 {
		a.t.Fatalf("GET /v1/me = %d", status)
	}
	user := ids.UUID(uuid.UUID(me.User.Id))
	ctx := principal.WithCorrelationID(a.e.Ctx(context.Background()), ids.NewV7())
	return principal.WithActor(ctx, principal.Principal{
		Type: principal.PrincipalHuman, ID: "human:" + user.String(), UserID: user, Permissions: AdminPerms,
	})
}

// A recorded outcome costs this many statements once the deal's standing is
// stored. The first outcome of a fresh app also brings the standing up to date,
// which the ceiling for a cold call allows for. Before the narrow recompute, the
// lean row and the single COUNT, the cold call cost 302 statements. It then had
// no admission step, which now costs 75 of the cold 286 and 24 of the warm 234.
const (
	warmOutcomeStatements = 234
	coldOutcomeStatements = 286
)

func TestAnOutcomeWriteStaysUnderItsStatementCeiling(t *testing.T) {
	t.Parallel()
	a := newOutcomeApp(t)
	a.clock.set(utc(2027, time.January, 6, 9, 0))
	svc := compose.CallOutcomeServiceForTest(a.e.Pool, a.clock.now)
	run := func() database.StatementCost {
		ctx, meter := database.WithStatementMeter(a.asSeller())
		body := crmcontracts.RecordCallOutcomeRequest{
			Outcome: crmcontracts.RecordCallOutcomeRequestOutcomeNoAnswer,
			Item:    crmcontracts.CallOutcomeItem{Id: mustUUID(a.deal), Kind: crmcontracts.CallOutcomeItemKindDeal},
			TaskId:  new(mustUUID(a.task)),
		}
		if _, err := svc.RecordRequest(ctx, body); err != nil {
			t.Fatal(err)
		}
		return meter.Cost()
	}
	cold := run()
	a.clock.set(utc(2027, time.January, 6, 13, 30))
	warm := run()
	t.Logf("COST cold=%d warm=%d transactions=%d acquires=%d", cold.Statements, warm.Statements, warm.Transactions, warm.Acquires)
	if cold.Statements > coldOutcomeStatements {
		t.Errorf("a cold outcome cost %d statements, ceiling %d", cold.Statements, coldOutcomeStatements)
	}
	if warm.Statements > warmOutcomeStatements {
		t.Errorf("a warm outcome cost %d statements, ceiling %d", warm.Statements, warmOutcomeStatements)
	}
	if warm.Transactions != 1 || warm.Acquires != 1 {
		t.Errorf("an outcome opened %d transactions on %d pool checkouts, want 1 on 1", warm.Transactions, warm.Acquires)
	}
}

func mustUUID(s string) openapi_types.UUID { return openapi_types.UUID(uuid.MustParse(s)) }
