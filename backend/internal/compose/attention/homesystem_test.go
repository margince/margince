// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package attention

import (
	"testing"
	"time"

	briefapi "github.com/margince/margince/backend/internal/contracts/brief"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

func systemRow(id string, source briefapi.WorklistItemSource, mutate func(*briefapi.WorklistItem)) briefapi.WorklistItem {
	system := destinationSystemHealth
	item := briefapi.WorklistItem{Id: id, Source: source, Destination: &system}
	if mutate != nil {
		mutate(&item)
	}
	return item
}

func TestEachHealthProducerGetsItsFixedKindAndFixScreen(t *testing.T) {
	t.Parallel()
	conn, page, rule := ids.NewV7(), ids.NewV7(), ids.NewV7()
	started := time.Date(2026, 12, 13, 8, 0, 0, 0, time.UTC)
	label := func(text string) func(*briefapi.WorklistItem) {
		return func(item *briefapi.WorklistItem) { item.CauseLabel = &text }
	}
	cause := func(text string) *string { return &text }
	capture := systemRow(conn.String(), briefapi.WorklistItemSourceCaptureHealth, func(item *briefapi.WorklistItem) {
		item.CauseRef, item.OccurredAt = cause("capture_health:sync:mailbox:a@example.test"), &started
		label("a@example.test")(item)
	})
	booking := systemRow(page.String()+":no_calendar", briefapi.WorklistItemSourceBookingHealth, nil)
	aiWork := systemRow("run", briefapi.WorklistItemSourceAiWorkHealth, label("Mail summary"))
	automation := systemRow("run-2", briefapi.WorklistItemSourceAutomationRun, func(item *briefapi.WorklistItem) {
		item.CauseRef, item.Title = cause("automation_run:"+rule.String()), new("Weekly recap")
	})
	got := systemIssuesOf([]briefapi.WorklistItem{capture, booking, aiWork, automation}, true).Issues

	want := []struct {
		kind   briefapi.HomeSystemIssueKind
		screen briefapi.HomeSystemFixScreen
		record *ids.UUID
		title  string
	}{
		{briefapi.HomeSystemIssueKindCapture, briefapi.HomeSystemFixScreenCaptureSettings, &conn, "a@example.test"},
		{briefapi.HomeSystemIssueKindBooking, briefapi.HomeSystemFixScreenBookingSettings, &page, ""},
		{briefapi.HomeSystemIssueKindAiWork, briefapi.HomeSystemFixScreenAiActivity, nil, "Mail summary"},
		{briefapi.HomeSystemIssueKindAutomation, briefapi.HomeSystemFixScreenAutomation, &rule, "Weekly recap"},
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
	folded := systemRow("batch:system_incident", "batch", func(item *briefapi.WorklistItem) {
		item.Batch = &briefapi.WorklistBatch{Key: "system_incident", Count: 8, Cause: &cause, Label: &label}
	})
	issues := systemIssuesOf([]briefapi.WorklistItem{folded}, true).Issues
	if len(issues) != 1 || issues[0].Occurrences != 8 || issues[0].Kind != briefapi.HomeSystemIssueKindAutomation {
		t.Fatalf("issues = %+v, want one automation issue standing for 8 failures", issues)
	}
	if issues[0].Title == nil || *issues[0].Title != label || issues[0].Fix.RecordId == nil || ids.UUID(*issues[0].Fix.RecordId) != rule {
		t.Errorf("the folded issue lost its rule name or the rule to open: %+v", issues[0])
	}
}

func TestAReaderWithoutTheRightKeepsOnlyTheirCaptureAndBookingIssues(t *testing.T) {
	t.Parallel()
	rows := []briefapi.WorklistItem{
		systemRow("a", briefapi.WorklistItemSourceCaptureHealth, nil),
		systemRow("b", briefapi.WorklistItemSourceAiWorkHealth, nil),
	}
	narrow := systemIssuesOf(rows, false)
	if !narrow.Visible || len(narrow.Issues) != 1 || narrow.Issues[0].Kind != briefapi.HomeSystemIssueKindCapture {
		t.Fatalf("a reader without the right got %+v, want only the capture issue", narrow)
	}
	if wide := systemIssuesOf(rows, true); !wide.Visible || len(wide.Issues) != 2 {
		t.Fatalf("a reader with the right got %+v, want both issues", wide)
	}
}

func TestAFailedLaneReachesSourcesUnavailableOfTheWorklist(t *testing.T) {
	t.Parallel()
	failed := []briefapi.AttentionLanesFailed{briefapi.AttentionLanesFailedBookingHealth, briefapi.AttentionLanesFailedAutomationHealth}
	got := unavailable(t.Context(), briefapi.Attention{LanesFailed: &failed})
	want := map[string]bool{"booking_health": true, string(briefapi.WorklistItemSourceAutomationRun): true}
	if len(got) != 2 {
		t.Fatalf("sources_unavailable = %+v, want the two failed lanes", got)
	}
	for _, source := range got {
		if !want[source.Source] || source.Reason != briefapi.WorklistSourceUnavailableReasonFailed {
			t.Errorf("source %+v, want a failed source from %v", source, want)
		}
	}
}

func TestAChatSeatRowIsAMessagingIssueFixedUnderMessagingAccounts(t *testing.T) {
	t.Parallel()
	seat := ids.NewV7()
	row := systemRow(seat.String(), briefapi.WorklistItemSourceCaptureHealth, func(item *briefapi.WorklistItem) {
		item.CauseRef = new("capture_health:sync_failing:" + seat.String())
		item.Connection = &briefapi.AttentionConnectionFacts{Provider: "whatsapp", Medium: briefapi.AttentionConnectionFactsMediumMailbox}
	})

	issue := systemIssuesOf([]briefapi.WorklistItem{row}, false).Issues[0]

	if issue.Kind != briefapi.HomeSystemIssueKindMessaging || issue.Fix.Screen != briefapi.HomeSystemFixScreenMessagingAccounts {
		t.Errorf("kind %q screen %q, want a messaging issue fixed under Messaging accounts", issue.Kind, issue.Fix.Screen)
	}
	if issue.Fix.RecordId != nil {
		t.Errorf("record %v, want none: the seat is no row on that page", issue.Fix.RecordId)
	}
}
