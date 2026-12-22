// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration

import (
	"testing"

	"github.com/margince/margince/backend/internal/compose/integration/testworkspace"
	"github.com/margince/margince/backend/internal/modules/search"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// Keep suite-specific methods here so the shared fixture imports no feature stores.
type teamEnv struct{ *testworkspace.TwoTeams }

func setupTeams(t *testing.T) *teamEnv {
	t.Helper()
	return &teamEnv{testworkspace.SetupTwoTeams(t)}
}

type SearchEnv struct {
	*teamEnv
	Store *search.Store
}

func SetupSearch(t *testing.T) *SearchEnv {
	t.Helper()
	teams := setupTeams(t)
	return &SearchEnv{teamEnv: teams, Store: search.NewStore(teams.DB())}
}

func searchReadGrants() map[string]principal.ObjectGrant { return testworkspace.TeamReadGrants() }
