// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// Package backfillwire maps what a mail history run reports about its own
// course onto the status the clients read. A restarted or retried scan can then
// be told apart from one that lost its work.
package backfillwire

import (
	openapi_types "github.com/oapi-codegen/runtime/types"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/capture"
)

// Course sets the status fields that describe how the run got to its counts.
// They say whether it can continue, how often its scan began again, and how
// many pages in a row failed.
func Course(st *crmcontracts.BackfillStatus, run *capture.BackfillRun) {
	st.Resumable = &run.Resumable
	st.WindowRestarts = &run.WindowRestarts
	st.RetryAttempts = &run.RetryAttempts
}

// Status maps a run onto the wire status. The caller names the window, whose
// wire form lives with the offered windows.
func Status(run *capture.BackfillRun, window crmcontracts.BackfillStatusWindow) crmcontracts.BackfillStatus {
	id := openapi_types.UUID(run.ID)
	st := crmcontracts.BackfillStatus{
		State:       crmcontracts.BackfillStatusState(run.Status),
		BackfillId:  &id,
		FileName:    run.FileName,
		FileRef:     run.FileRef,
		StartedAt:   run.StartedAt,
		CompletedAt: run.CompletedAt,
		UpdatedAt:   &run.UpdatedAt,
	}
	if run.Estimate != nil {
		st.EstimatedMessages = run.Estimate
		if run.EstimateIsFloor {
			floor := true
			st.EstimateIsFloor = &floor
		}
	}
	// A file import reads no window, so it names none.
	if run.WindowMonths > 0 {
		st.Window = &window
	}
	st.Counts = &struct {
		Captured         *int `json:"captured,omitempty"`
		CompaniesCreated *int `json:"companies_created,omitempty"`
		ContactsCreated  *int `json:"contacts_created,omitempty"`
		Failed           *int `json:"failed,omitempty"`
		MessagesScanned  *int `json:"messages_scanned,omitempty"`
		Skipped          *int `json:"skipped,omitempty"`
	}{
		MessagesScanned: &run.Scanned, Captured: &run.Captured, Skipped: &run.Skipped, Failed: &run.Failed,
		ContactsCreated: &run.Contacts, CompaniesCreated: &run.Companies,
	}
	if run.FileRef != nil {
		st.FolderIds = &run.FolderIDs
	}
	st.LastErrorClass = run.ErrorClass
	Course(&st, run)
	return st
}
