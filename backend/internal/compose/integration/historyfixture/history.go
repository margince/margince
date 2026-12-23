// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

// Package historyfixture reads the audit trail through the record history API.
package historyfixture

import (
	"testing"

	"github.com/margince/margince/backend/internal/compose/integration/testworkspace"
	"github.com/margince/margince/backend/internal/modules/privacy"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// RecordHistory reads the contact history as the workspace administrator.
func RecordHistory(t *testing.T, e *testworkspace.Fixture, contact ids.UUID) privacy.RecordHistoryPage {
	t.Helper()
	page, err := privacy.ListRecordHistory(e.Admin(), e.DB(), privacy.RecordHistoryFilter{
		EntityType: "contact", EntityID: contact,
	})
	if err != nil {
		t.Fatalf("reading the record history: %v", err)
	}
	return page
}
