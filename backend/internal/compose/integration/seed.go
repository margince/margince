// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration

import (
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/integration/recordfixture"
	"github.com/margince/margince/backend/internal/compose/integration/testworkspace"
	"github.com/margince/margince/backend/internal/platform/testdb"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

func DealFixture(t *testing.T, e *Env) (pipeline ids.PipelineID, open, won ids.StageID) {
	t.Helper()
	return recordfixture.DealFixture(t, &e.Env)
}

func SeedStakeholder(t *testing.T, e *Env, owner *pgx.Conn, deal ids.UUID, directions ...string) ids.UUID {
	t.Helper()
	return recordfixture.SeedStakeholder(t, &e.Env, owner, deal, directions...)
}

func LinkActivity(t *testing.T, owner *pgx.Conn, activity ids.UUID, entityType string, entity ids.UUID) {
	t.Helper()
	recordfixture.LinkActivity(t, owner, activity, entityType, entity)
}

func LinkActivitySender(t *testing.T, owner *pgx.Conn, activity, contact ids.UUID) {
	t.Helper()
	recordfixture.LinkActivitySender(t, owner, activity, contact)
}

func SeedRow(t *testing.T, owner *pgx.Conn, sql string, ws ids.UUID, args ...any) ids.UUID {
	t.Helper()
	return recordfixture.SeedRow(t, owner, sql, ws, args...)
}

func SeedIDRow(t *testing.T, owner *pgx.Conn, sql string, args ...any) ids.UUID {
	t.Helper()
	return testworkspace.SeedIDRow(t, owner, sql, args...)
}

func LinkToCompany(t *testing.T, e *Env, activity, company ids.UUID) {
	t.Helper()
	recordfixture.LinkToCompany(t, &e.Env, activity, company)
}

func AccountMailDirectedAt(t *testing.T, owner *pgx.Conn, ws ids.UUID, subject, direction string, at time.Time) ids.UUID {
	t.Helper()
	return recordfixture.AccountMailDirectedAt(t, owner, ws, subject, direction, at)
}

// WonByImport is the fixture evidence for a win with no contract.
func WonByImport() *string { return recordfixture.WonByImport() }

// SeedBeforeSourceCheck is testdb.SeedBeforeSourceCheck, kept here beside the
// other seeds this harness offers.
func SeedBeforeSourceCheck(t *testing.T, owner *pgx.Conn, table, sql string, args ...any) ids.UUID {
	t.Helper()
	return testdb.SeedBeforeSourceCheck(t, owner, table, sql, args...)
}
