// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package attention

import (
	"testing"
	"time"

	openapi_types "github.com/oapi-codegen/runtime/types"

	briefapi "github.com/margince/margince/backend/internal/contracts/brief"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// These are the context surfaces exercised by the frontend's generated-source census.
// gatekit:fixture expected surfaces for the assembled attention producers
var contextSurfaceBySource = map[briefapi.WorklistItemSource]string{
	"recipient_suggestion": "activity",
	"task":                 "activity", "meeting": "activity", "meeting_outcome": "activity",
	"conversation_claim": "source", "awaiting_reply": "source", "meeting_follow_up": "source",
	"customer_waiting": "record", "lead_response": "record", "brief_item": "record",
	"deal_at_risk": "record", "relationship_decay": "record", "bounce": "record",
	"undelivered": "record", "notice_case": "record", "introduction_request": "record",
	"approval": "inline", "dedupe_candidate": "inline", "contact_case": "inline", "deal_suggestion": "inline",
	"tag_suggestion": "inline", "failed_approval": "inline", "domain_question": "inline",
	"notice": "inline", "weekly_commitment": "inline",
	"dsr": "queue", "capture_health": "queue", "booking_health": "queue", "ai_work_health": "queue", "automation_run": "queue",
	"batch": "group",
}

func TestProducedWorklistSourcesKeepTheirContext(t *testing.T) {
	day := aDayWithEveryLaneCarryingARow(t)
	rows := classifyDay(day, day.AsOf, dayMoney{})
	rows = append(rows, relationshipCandidates(day)...)
	contact, activity := ids.NewV7(), ids.NewV7()
	rows = append(rows, websiteReply(commonapi.Lead{Id: openapi_types.UUID(ids.NewV7())}, day.AsOf))
	rows = append(rows, classifyWaiting(WaitingCustomer{ActivityID: activity, ContactID: contact, Since: day.AsOf}, day.AsOf))
	awaited := AwaitedReply{ActivityID: activity, ContactID: contact, SentAt: day.AsOf}
	rows = append(rows, classifyAwaiting(awaited, day.AsOf, time.UTC))
	rows = append(rows, planRowsOf([]PlanWork{{ID: ids.NewV7(), Label: "Confirm scope", DueAt: day.AsOf}}, day.AsOf)...)
	rows = append(rows, batchRow("uncertain_contact", "", rows[:1], false))
	reached := map[briefapi.WorklistItemSource]bool{}
	for _, produced := range rows {
		row := produced.item
		reached[row.Source] = true
		surface, known := contextSurfaceBySource[row.Source]
		if !known {
			t.Errorf("source %s has no context surface", row.Source)
			continue
		}
		switch surface {
		case "activity":
			if id, err := ids.Parse(row.Id); err != nil || id.IsZero() {
				t.Errorf("%s lost its activity id: %s", row.Source, row.Id)
			}
		case "source":
			if row.SourceRecord == nil || row.SourceRecord.Type != "activity" || ids.UUID(row.SourceRecord.Id).IsZero() {
				t.Errorf("%s lost its source: %+v", row.Source, row.SourceRecord)
			}
		case "record":
			if row.Subject == nil || ids.UUID(row.Subject.Id).IsZero() {
				t.Errorf("%s lost its record: %+v", row.Source, row.Subject)
			}
		case "group":
			if row.Batch == nil {
				t.Error("batch lost its group context")
			}
		}
	}
	declared := declaredWorklistSources(t)
	if len(contextSurfaceBySource) != len(declared) {
		t.Fatalf("context census has %d sources; contract has %d", len(contextSurfaceBySource), len(declared))
	}
	for _, source := range declared {
		if _, known := contextSurfaceBySource[source]; !known {
			t.Errorf("contract source %s is missing", source)
		}
		if !retiredSource(source) && !reached[source] {
			t.Errorf("no production renderer exercised for %s", source)
		}
	}
}

// Saved snapshots keep their public source even when the calendar no longer creates work.
func retiredSource(source briefapi.WorklistItemSource) bool {
	return source == sourceMeetingOutcome || source == sourceMeetingFollowUp
}
