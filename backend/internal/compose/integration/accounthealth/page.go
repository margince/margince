// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

// Package accounthealth checks how customer activity shapes the company page.
package accounthealth

import (
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/compose/company360"
	"github.com/margince/margince/backend/internal/compose/integration"
	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/approvals"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// PageOf assembles a company page at the instant used to date its activity.
func PageOf(t *testing.T, e *integration.Env, company ids.CompanyID, now time.Time) crmcontracts.Company360 {
	t.Helper()
	page, err := company360.NewService(e.Pool, e.Contacts, e.Deals, e.Projects,
		approvals.NewService(database.ForInstallation(e.Pool)), func() time.Time { return now }).
		Assemble(e.Admin(), company)
	if err != nil {
		t.Fatalf("assembling the account page: %v", err)
	}
	return page
}
