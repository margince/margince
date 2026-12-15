// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package attention

import (
	"testing"
	"time"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

func systemRow(id string, source crmcontracts.WorklistItemSource, mutate func(*crmcontracts.WorklistItem)) crmcontracts.WorklistItem {
	system := destinationSystemHealth
	item := crmcontracts.WorklistItem{Id: id, Source: source, Destination: &system}
	if mutate != nil {
		mutate(&item)
	}
	return item
}

func TestEachHealthProducerGetsItsFixedKindAndFixScreen(t *testing.T) {
	t.Parallel()
	conn, page, rule := ids.NewV7(), ids.NewV7(), ids.NewV7()
	started := time.Date(2026, 12, 13, 8, 0, 0, 0, time.UTC)
	label := func(text string) func(*crmcontracts.WorklistItem) {
		return func(item *crmcontracts.WorklistItem) { item.CauseLabel = &text }
	}
	cause := func(text string) *string { return &text }
	capture := systemRow(conn.String(), crmcontracts.WorklistItemSourceCaptureHealth, func(item *crmcontracts.WorklistItem) {
		item.CauseRef, item.OccurredAt = cause("capture_health:sync:mailbox:a@example.test"), &started
		label("a@example.test")(item)
	})
	booking := systemRow(page.String()+":no_calendar", crmcontracts.WorklistItemSourceBookingHealth, nil)
	aiWork := systemRow("run", crmcontracts.WorklistItemSourceAiWorkHealth, label("Mail summary"))
	automation := systemRow("run-2", crmcontracts.WorklistItemSourceAutomationRun, func(item *crmcontracts.WorklistItem) {
		item.CauseRef, item.Title = cause("automation_run:"+rule.String()), new("Weekly recap")
	})
	got := systemIssuesOf([]crmcontracts.WorklistItem{capture, booking, aiWork, automation}, true).Issues

	want := []struct {
		kind   crmcontracts.HomeSystemIssueKind
		screen crmcontracts.HomeSystemFixScreen
		record *ids.UUID
		title  string
	}{
		{crmcontracts.HomeSystemIssueKindCapture, crmcontracts.HomeSystemFixScreenCaptureSettings, &conn, "a@example.test"},
		{crmcontracts.HomeSystemIssueKindBooking, crmcontracts.HomeSystemFixScreenBookingSettings, &page, ""},
		{crmcontracts.HomeSystemIssueKindAiWork, crmcontracts.HomeSystemFixScreenAiActivity, nil, "Mail summary"},
		{crmcontracts.HomeSystemIssueKindAutomation, crmcontracts.HomeSystemFixScreenAutomation, &rule, "Weekly recap"},
	}
	if len(got) != len(want) {
		t.Fatalf("%d issues, want %d", len(got), len(want))
	}
	for i, w := range want {
		issue := got[i]
		if issue.Kind != w.kind || issue.Fix.Screen != w.screen {
			t.Errorf("issue %d: kind %q screen %q, want %q %q", i, issue.Kind, issue.Fix.Screen, w.kind, w.screen)
		}
		if (issue.Fix.RecordId == nil) != (w.record == nil) || (w.record != nil && ids.UUID(*issue.Fix.RecordId) != *w.record) {
			t.Errorf("issue %d: record %v, want %v", i, issue.Fix.RecordId, w.record)
		}
		if (issue.Title == nil && w.title != "") || (issue.Title != nil && *issue.Title != w.title) {
			t.Errorf("issue %d: title %v, want %q", i, issue.Title, w.title)
		}
		if issue.Occurrences != 1 {
			t.Errorf("issue %d: %d occurrences, want 1", i, issue.Occurrences)
		}
	}
	if got[0].OccurredAt == nil || !got[0].OccurredAt.Equal(started) {
		t.Errorf("the capture issue lost its start time: %v", got[0].OccurredAt)
	}
}

func TestAFoldedIncidentIsOneIssueWithItsCountAndNoSingleRecord(t *testing.T) {
	t.Parallel()
	rule := ids.NewV7()
	cause, label := "automation_run:"+rule.String(), "Weekly recap"
	folded := systemRow("batch:system_incident", "batch", func(item *crmcontracts.WorklistItem) {
		item.Batch = &crmcontracts.WorklistBatch{Key: "system_incident", Count: 8, Cause: &cause, Label: &label}
	})
	issues := systemIssuesOf([]crmcontracts.WorklistItem{folded}, true).Issues
	if len(issues) != 1 || issues[0].Occurrences != 8 || issues[0].Kind != crmcontracts.HomeSystemIssueKindAutomation {
		t.Fatalf("issues = %+v, want one automation issue standing for 8 failures", issues)
	}
	if issues[0].Title == nil || *issues[0].Title != label || issues[0].Fix.RecordId == nil || ids.UUID(*issues[0].Fix.RecordId) != rule {
		t.Errorf("the folded issue lost its rule name or the rule to open: %+v", issues[0])
	}
}

func TestAReaderWithoutTheRightKeepsOnlyTheirCaptureAndBookingIssues(t *testing.T) {
	t.Parallel()
	rows := []crmcontracts.WorklistItem{
		systemRow("a", crmcontracts.WorklistItemSourceCaptureHealth, nil),
		systemRow("b", crmcontracts.WorklistItemSourceAiWorkHealth, nil),
	}
	narrow := systemIssuesOf(rows, false)
	if !narrow.Visible || len(narrow.Issues) != 1 || narrow.Issues[0].Kind != crmcontracts.HomeSystemIssueKindCapture {
		t.Fatalf("a reader without the right got %+v, want only the capture issue", narrow)
	}
	if wide := systemIssuesOf(rows, true); !wide.Visible || len(wide.Issues) != 2 {
		t.Fatalf("a reader with the right got %+v, want both issues", wide)
	}
}

func TestAFailedLaneReachesSourcesUnavailableOfTheWorklist(t *testing.T) {
	t.Parallel()
	failed := []crmcontracts.AttentionLanesFailed{crmcontracts.AttentionLanesFailedBookingHealth, crmcontracts.AttentionLanesFailedAutomationHealth}
	got := unavailable(t.Context(), crmcontracts.Attention{LanesFailed: &failed})
	want := map[string]bool{"booking_health": true, string(crmcontracts.WorklistItemSourceAutomationRun): true}
	if len(got) != 2 {
		t.Fatalf("sources_unavailable = %+v, want the two failed lanes", got)
	}
	for _, source := range got {
		if !want[source.Source] || source.Reason != crmcontracts.WorklistSourceUnavailableReasonFailed {
			t.Errorf("source %+v, want a failed source from %v", source, want)
		}
	}
}

func TestAChatSeatRowIsAMessagingIssueFixedUnderMessagingAccounts(t *testing.T) {
	t.Parallel()
	seat := ids.NewV7()
	row := systemRow(seat.String(), crmcontracts.WorklistItemSourceCaptureHealth, func(item *crmcontracts.WorklistItem) {
		item.CauseRef = new("capture_health:sync_failing:" + seat.String())
		item.Connection = &crmcontracts.AttentionConnectionFacts{Provider: "whatsapp", Medium: crmcontracts.AttentionConnectionFactsMediumMailbox}
	})

	issue := systemIssuesOf([]crmcontracts.WorklistItem{row}, false).Issues[0]

	if issue.Kind != crmcontracts.HomeSystemIssueKindMessaging || issue.Fix.Screen != crmcontracts.HomeSystemFixScreenMessagingAccounts {
		t.Errorf("kind %q screen %q, want a messaging issue fixed under Messaging accounts", issue.Kind, issue.Fix.Screen)
	}
	if issue.Fix.RecordId != nil {
		t.Errorf("record %v, want none: the seat is no row on that page", issue.Fix.RecordId)
	}
}
