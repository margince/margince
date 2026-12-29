// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build !integration

package compose

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"testing"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	signalsapi "github.com/margince/margince/backend/internal/contracts/signals"
	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/apperrors"
)

func TestMalformedCommercialPayloadHasAnExplicitIncompletePreview(t *testing.T) {
	for _, payload := range []string{`{"operation":"updateCompany","body":"not fields"}`, `{"fields":["owner_id"]}`} {
		var args map[string]any
		if err := json.Unmarshal([]byte(payload), &args); err != nil {
			t.Fatal(err)
		}
		preview, err := (approvalPreviewReader{}).read(context.Background(), commonapi.Approval{Status: "pending", Kind: "update_record", ProposedChange: &args})
		if err != nil {
			t.Fatal(err)
		}
		if preview == nil || preview.State != "incomplete" || preview.Changes == nil || len(preview.Changes) != 0 {
			t.Fatalf("preview=%+v", preview)
		}
	}
}

func TestAnOwnerAssignmentWithoutAnOwnerHasNoDecidablePreview(t *testing.T) {
	change := map[string]any{"note": "No owner was selected"}
	preview, err := (approvalPreviewReader{}).read(context.Background(), commonapi.Approval{Status: "pending", Kind: "assign_owner", ProposedChange: &change})
	if err != nil {
		t.Fatal(err)
	}
	if preview == nil || preview.State != "incomplete" || len(preview.Changes) != 0 {
		t.Fatalf("missing owner is actionable: %+v", preview)
	}
}

func TestCommercialPreviewNormalizesTheStagedEffect(t *testing.T) {
	cases := []struct{ name, kind, payload, field, want string }{
		{"tool title", "update_record", `{"id":"record","fields":{"title":"Head of sales"}}`, "title", `"Head of sales"`},
		{"REST title", "update_record", `{"operation":"updateContact","path":"/v1/contacts/record","body":{"title":"Head of sales"}}`, "title", `"Head of sales"`},
		{"tool owner", "update_record", `{"id":"record","fields":{"owner_id":"next"}}`, "owner_id", `"next"`},
		{"REST owner", "update_record", `{"operation":"updateDeal","path":"/v1/deals/record","body":{"owner_id":"next"}}`, "owner_id", `"next"`},
		{"automation owner", "assign_owner", `{"owner_id":"next"}`, "owner_id", `"next"`},
		{"tool stage", "advance_deal", `{"deal_id":"record","to_stage_id":"next"}`, "stage_id", `"next"`},
		{"REST stage", "advance_deal", `{"operation":"advanceDeal","path":"/v1/deals/record/advance","body":{"to_stage_id":"next"}}`, "stage_id", `"next"`},
		{"lifecycle", "lifecycle_change", `{"company_id":"record","current_lifecycle":"customer","proposed_lifecycle":"former_customer"}`, "status", `"former_customer"`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var args map[string]any
			if err := json.Unmarshal([]byte(tc.payload), &args); err != nil {
				t.Fatal(err)
			}
			changes, covered, err := commercialChanges(commonapi.Approval{Kind: tc.kind, ProposedChange: &args})
			if err != nil {
				t.Fatal(err)
			}
			if !covered || len(changes) != 1 || string(changes[tc.field]) != tc.want {
				t.Fatalf("changes=%s, covered=%v", changes, covered)
			}
		})
	}
}

func TestCommercialPreviewKeepsAdditionalEffects(t *testing.T) {
	var args map[string]any
	if err := json.Unmarshal([]byte(`{"deal_id":"record","to_stage_id":"next","note":"Call the buyer","lost_reason":"No budget"}`), &args); err != nil {
		t.Fatal(err)
	}
	changes, covered, err := commercialChanges(commonapi.Approval{Kind: "progress_deal", ProposedChange: &args})
	if err != nil {
		t.Fatal(err)
	}
	if !covered || len(changes) != 3 || string(changes["note"]) != `"Call the buyer"` || string(changes["lost_reason"]) != `"No budget"` {
		t.Fatalf("changes=%s, covered=%v", changes, covered)
	}
}

func TestCommercialPreviewPreservesScalarValues(t *testing.T) {
	for _, tc := range []struct{ raw, kind, text string }{
		{`12345678901234567890`, "number", "12345678901234567890"},
		{`false`, "boolean", "false"},
		{`null`, "empty", ""},
		{`"Budget approved"`, "text", "Budget approved"},
		{`{"city": "Berlin"}`, "structured", `{"city":"Berlin"}`},
		{`["example.test"]`, "structured", `["example.test"]`},
	} {
		t.Run(tc.raw, func(t *testing.T) {
			value, err := (approvalPreviewReader{}).value(context.Background(), "description", json.RawMessage(tc.raw))
			if err != nil {
				t.Fatal(err)
			}
			if value.Kind != tc.kind || value.Text != tc.text {
				t.Fatalf("value=%+v", value)
			}
		})
	}
}

func TestInvalidTransitionIsIncompleteRatherThanAnInboxFailure(t *testing.T) {
	for _, err := range []error{&httperr.DetailedError{Status: http.StatusConflict, Code: "offer_accepted"}, httperr.Validation("name", "required", "Name is required"), &deals.LostReasonRequiredError{}, &deals.StagePipelineMismatchError{}, &deals.MissingFxRateError{From: "EUR", To: "USD"}} {
		if !previewUnavailable(err) {
			t.Fatalf("validation became an inbox error: %v", err)
		}
	}
	if previewUnavailable(&httperr.DetailedError{Status: http.StatusServiceUnavailable, Code: "storage_unavailable"}) {
		t.Fatal("service failure hidden as missing review context")
	}
	if previewUnavailable(errors.New("database disconnected")) {
		t.Fatal("infrastructure failure was hidden")
	}
}

func TestDecidedApprovalsDoNotAskForAnotherDecision(t *testing.T) {
	for _, status := range []commonapi.ApprovalStatus{"approved", "rejected", "expired"} {
		preview, err := (approvalPreviewReader{}).read(context.Background(), commonapi.Approval{Kind: "advance_deal", Status: status})
		if err != nil || preview != nil {
			t.Fatalf("decided preview: %+v, %v", preview, err)
		}
	}
}

func TestUnsupportedSignalCitationsCannotDisappearFromAReadyPreview(t *testing.T) {
	for _, source := range []string{"document", "unknown", "activity"} {
		t.Run(source, func(t *testing.T) {
			citation := signalsapi.SignalEvidence{SourceType: new(signalsapi.SignalEvidenceSourceType(source))}
			if source != "activity" {
				citation.SourceId = new("01900000-0000-7000-8000-000000000001")
			}
			evidence, err := (approvalPreviewReader{}).signalActivityEvidence(context.Background(), signalsapi.Signal{Evidence: []signalsapi.SignalEvidence{citation}})
			if !errors.Is(err, apperrors.ErrInvalidArgument) || len(evidence) != 0 {
				t.Fatalf("incomplete citation: %+v, %v", evidence, err)
			}
		})
	}
}

func TestPreviewDatesAreTypedAndValidated(t *testing.T) {
	for _, field := range []string{"closed_at", "fx_rate_date", "expected_close_date"} {
		value, err := (approvalPreviewReader{}).value(context.Background(), field, json.RawMessage(`"2026-09-15"`))
		if err != nil || value.Kind != "date" || value.Text != "2026-09-15" {
			t.Fatalf("%s: %+v, %v", field, value, err)
		}
		if _, err := (approvalPreviewReader{}).value(context.Background(), field, json.RawMessage(`"not a date"`)); !errors.Is(err, apperrors.ErrInvalidArgument) {
			t.Fatalf("invalid %s: %v", field, err)
		}
	}
}

func TestOnlyACompanyStatusReadsAsAFunnelPosition(t *testing.T) {
	for _, tc := range []struct {
		recordType, field, want string
	}{
		{"company", "status", "lifecycle"},
		{"deal", "status", "text"},
		{"lead", "status", "text"},
		{"company", "industry", "text"},
	} {
		value := commonapi.ApprovalPreviewValue{Kind: "text", Text: "customer"}
		markCompanyStatus(tc.recordType, tc.field, &value)
		if value.Kind != tc.want {
			t.Errorf("%s.%s reads as %q, want %q", tc.recordType, tc.field, value.Kind, tc.want)
		}
	}
}
