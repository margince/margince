// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package attention

// The System issues of GET /home/deals. The day's rows that belong to System
// health are sorted out once. The list and the count are both made from that one
// slice, so they cannot disagree. No statement is added: the rows are already in
// the day that Home reads.

import (
	"context"
	"strings"

	openapi_types "github.com/oapi-codegen/runtime/types"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// systemHealthObject is the right that shows System issues: the object the System
// health page reads its first source under.
const systemHealthObject = "job_health"

// The producers of System health rows, as the first part of a cause reference.
const (
	causeCapture    = "capture_health"
	causeBooking    = "booking_health"
	causeAIWork     = "ai_work_health"
	causeAutomation = "automation_run"
)

// mayReadSystemIssues says the reader may see the workspace-wide System issues.
func mayReadSystemIssues(ctx context.Context) bool {
	return auth.Allows(ctx, systemHealthObject, principal.ActionRead)
}

// isSystemRow says a ranked row belongs to System health, not to the day's work.
func isSystemRow(item crmcontracts.WorklistItem) bool {
	return item.Destination != nil && *item.Destination == destinationSystemHealth
}

// systemIssuesOf answers the System tab. Every reader gets the capture and
// booking issues of their own connections. A reader who may read job health also
// gets the workspace-wide rows. The tab can hold an issue for every reader.
// So the tab is always visible, and the count is the length of its list.
func systemIssuesOf(rows []crmcontracts.WorklistItem, workspaceWide bool) crmcontracts.HomeSystemIssues {
	out := crmcontracts.HomeSystemIssues{Visible: true, Issues: []crmcontracts.HomeSystemIssue{}}
	for _, item := range rows {
		if _, producer := causeOf(item); workspaceWide || producer == causeCapture || producer == causeBooking {
			out.Issues = append(out.Issues, systemIssueOf(item))
		}
	}
	return out
}

func systemIssueOf(item crmcontracts.WorklistItem) crmcontracts.HomeSystemIssue {
	cause, producer := causeOf(item)
	kind, screen := crmcontracts.HomeSystemIssueKindOther, crmcontracts.HomeSystemFixScreenSystemHealth
	switch producer {
	case causeCapture:
		kind, screen = crmcontracts.HomeSystemIssueKindCapture, crmcontracts.HomeSystemFixScreenCaptureSettings
	case causeBooking:
		kind, screen = crmcontracts.HomeSystemIssueKindBooking, crmcontracts.HomeSystemFixScreenBookingSettings
	case causeAIWork:
		kind, screen = crmcontracts.HomeSystemIssueKindAiWork, crmcontracts.HomeSystemFixScreenAiActivity
	case causeAutomation:
		kind, screen = crmcontracts.HomeSystemIssueKindAutomation, crmcontracts.HomeSystemFixScreenAutomation
	}
	issue := crmcontracts.HomeSystemIssue{
		Id: item.Id, Kind: kind, Title: systemTitleOf(item), OccurredAt: item.OccurredAt, Occurrences: 1,
		Fix: crmcontracts.HomeSystemFix{Screen: screen, RecordId: systemRecordOf(item, cause, producer)},
	}
	if item.Batch != nil {
		issue.Occurrences = max(1, item.Batch.Count)
	}
	if producer == causeCapture && isChatSeatRow(item) {
		issue.Kind = crmcontracts.HomeSystemIssueKindMessaging
		issue.Fix = crmcontracts.HomeSystemFix{Screen: crmcontracts.HomeSystemFixScreenMessagingAccounts}
	}
	return issue
}

// isChatSeatRow says a capture row is about the seat a messaging account files
// through. The seat is no row on the Messaging accounts page, so its account is
// named by ownMessagingIssues.
func isChatSeatRow(item crmcontracts.WorklistItem) bool {
	return item.Connection != nil && capture.IsChatSeatProvider(item.Connection.Provider)
}

// causeOf is the condition a row reports and the producer in front of it. A folded
// row keeps the cause of its members. A row with no cause is told by its source.
func causeOf(item crmcontracts.WorklistItem) (cause, producer string) {
	switch {
	case item.Batch != nil && item.Batch.Cause != nil:
		cause = *item.Batch.Cause
	case item.CauseRef != nil:
		cause = *item.CauseRef
	}
	if before, _, found := strings.Cut(cause, ":"); found {
		return cause, before
	}
	return cause, string(item.Source)
}

// systemTitleOf names the thing that stopped, from the words its lane gave it.
func systemTitleOf(item crmcontracts.WorklistItem) *string {
	for _, words := range []*string{labelOfBatch(item), item.CauseLabel, item.Title} {
		if words != nil && *words != "" {
			return words
		}
	}
	return nil
}

func labelOfBatch(item crmcontracts.WorklistItem) *string {
	if item.Batch == nil {
		return nil
	}
	return item.Batch.Label
}

// systemRecordOf is the record to open on the fix screen, where there is one.
// A mailbox connection is the row's own id. A booking row's id is the page and its
// blocker. A rule is named by its cause. A folded row names only a rule.
func systemRecordOf(item crmcontracts.WorklistItem, cause, producer string) *openapi_types.UUID {
	var text string
	switch {
	case producer == causeAutomation:
		_, text, _ = strings.Cut(cause, ":")
	case item.Batch != nil:
		return nil
	case producer == causeCapture:
		text = item.Id
	case producer == causeBooking:
		text, _, _ = strings.Cut(item.Id, ":")
	}
	id, err := ids.Parse(text)
	if err != nil {
		return nil
	}
	return new(openapi_types.UUID(id))
}
