// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build !integration

package compose

import (
	"testing"
	"time"

	companiesapi "github.com/margince/margince/backend/internal/contracts/companies"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

func TestDeferredSiteReadMetadataReachesBothWireShapes(t *testing.T) {
	nextAttempt := time.Date(2026, time.August, 1, 0, 0, 0, 0, time.UTC)
	statusCode := "budget_deferred"
	statusDetail := "AI budget reached its current limit. This website read will resume automatically."
	companyID := ids.New[ids.CompanyKind]()
	read := contacts.SiteRead{
		ID:            ids.NewV7(),
		CompanyID:     &companyID,
		TargetKind:    "company",
		SeedURL:       "https://acme.example",
		Status:        siteReadStatusDeferred,
		StatusCode:    &statusCode,
		StatusDetail:  &statusDetail,
		NextAttemptAt: &nextAttempt,
	}

	report := siteReadReport(read)
	if report.Status != companiesapi.SiteReadReportStatusDeferred ||
		report.StatusCode == nil || *report.StatusCode != companiesapi.SiteReadReportStatusCodeBudgetDeferred ||
		report.DeferralReason == nil || *report.DeferralReason != "budget" ||
		report.StatusDetail == nil || *report.StatusDetail != statusDetail ||
		report.NextAttemptAt == nil || !report.NextAttemptAt.Equal(nextAttempt) {
		t.Fatalf("deferred company report lost scheduling metadata: %+v", report)
	}

	company := companySiteRead(read, nil, nil)
	if company.Status != companiesapi.CompanySiteReadStatusDeferred ||
		company.StatusCode == nil || *company.StatusCode != companiesapi.CompanySiteReadStatusCodeBudgetDeferred ||
		company.DeferralReason == nil || *company.DeferralReason != "budget" ||
		company.StatusDetail == nil || *company.StatusDetail != statusDetail ||
		company.NextAttemptAt == nil || !company.NextAttemptAt.Equal(nextAttempt) {
		t.Fatalf("deferred onboarding report lost scheduling metadata: %+v", company)
	}
}
