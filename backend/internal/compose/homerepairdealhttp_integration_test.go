// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package compose

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	identityapi "github.com/margince/margince/backend/internal/contracts/identity"
	"github.com/margince/margince/backend/internal/modules/ai"
)

// movedConfiguration is a configuration reader whose instructions changed after the review.
type movedConfiguration struct{}

func (movedConfiguration) ConfigurationFor(context.Context, ai.Task) (reviewConfiguration, error) {
	return reviewConfiguration{Name: "core", Version: "changed-after-review"}, nil
}

// handlers answers the reviewed re-run routes on the fixture's own clock, so
// the model lane and the stored mail agree on what day it is.
func (r *dealReview) handlers(configuration aiConfigurationReader) dataTaskHandlers {
	now := r.pass.now()
	return dataTaskHandlers{pool: r.Pool, clock: func() time.Time { return now }, dealBrain: r.pass.brain, replyBrain: r.pass.topics, configuration: configuration}
}

func (r *dealReview) previewOverHTTP(t *testing.T, h dataTaskHandlers) identityapi.HomeRepairReview {
	t.Helper()
	body := fmt.Sprintf(`{"source":"deal","limit":25,"activity_ids":[%q]}`, r.note)
	response := httptest.NewRecorder()
	h.PreviewHomeRepair(response, httptest.NewRequest(http.MethodPost, "/v1/admin/home-repair/preview", bytes.NewBufferString(body)).WithContext(r.operator))
	if response.Code != http.StatusOK {
		t.Fatalf("preview answered %d %s", response.Code, response.Body.String())
	}
	var wire identityapi.HomeRepairReview
	if err := json.Unmarshal(response.Body.Bytes(), &wire); err != nil {
		t.Fatal(err)
	}
	return wire
}

func (r *dealReview) activateOverHTTP(t *testing.T, h dataTaskHandlers, wire identityapi.HomeRepairReview) int {
	t.Helper()
	body, err := json.Marshal(identityapi.ActivateHomeRepairJSONBody{
		Version: 1, Review: wire, ReviewedActions: &[]string{string(wire.Tasks[0].Action)},
	})
	if err != nil {
		t.Fatal(err)
	}
	response := httptest.NewRecorder()
	h.ActivateHomeRepair(response, httptest.NewRequest(http.MethodPost, "/v1/admin/home-repair/activate", bytes.NewReader(body)).WithContext(r.operator))
	return response.Code
}

func TestTheDealSourceOfTheReviewedRerunAnswersWithPlanCorrectionsAndConfiguration(t *testing.T) {
	t.Parallel()
	r := setupDealReview(t)
	h := r.handlers(nil)
	wire := r.previewOverHTTP(t, h)
	if wire.Configuration == nil || wire.Configuration.Name != "core" || wire.Configuration.Version == "" || wire.PreviewToken == nil {
		t.Fatalf("the review names no configuration or token: %+v", wire)
	}
	if len(wire.Tasks) != 1 || wire.Tasks[0].Action != identityapi.HomeRepairTaskActionApplyDealCorrections || wire.Tasks[0].Plan == nil || wire.Tasks[0].Corrections == nil {
		t.Fatalf("tasks %+v, want one deal with a plan and corrections", wire.Tasks)
	}
	if wire.Counts.Correct == nil || *wire.Counts.Correct != 1 {
		t.Fatalf("counts %+v, want one deal to correct", wire.Counts)
	}
	applies := map[string]bool{}
	for _, c := range *wire.Tasks[0].Corrections {
		applies[string(c.Correction)] = c.Applies
	}
	if !applies["deal_close_date"] || !applies["deal_probability"] || applies["deal_amount"] {
		t.Fatalf("corrections %v: dates and probability apply, the amount is only shown", applies)
	}
	if got := r.field(t, "expected_close_date"); got != "" {
		t.Fatalf("a preview wrote the close date %q", got)
	}
}

func TestTheDealSourceOfTheReviewedRerunWritesOnlyWhatTheReviewShowedOverTheRoute(t *testing.T) {
	t.Parallel()
	r := setupDealReview(t)
	h := r.handlers(nil)
	wire := r.previewOverHTTP(t, h)
	if code := r.activateOverHTTP(t, h, wire); code != http.StatusNoContent {
		t.Fatalf("activation answered %d", code)
	}
	if _, err := r.engine.Execute(r.system); err != nil {
		t.Fatal(err)
	}
	if got := r.field(t, "expected_close_date"); got != r.lane.date {
		t.Fatalf("close date %q, want %s", got, r.lane.date)
	}
	if got := r.field(t, "amount_minor"); got != "4000000" {
		t.Fatalf("amount %s: the review must not write money", got)
	}
}

func TestTheDealSourceOfTheReviewedRerunRefusesAReviewMadeUnderOtherInstructions(t *testing.T) {
	t.Parallel()
	r := setupDealReview(t)
	wire := r.previewOverHTTP(t, r.handlers(nil))
	if code := r.activateOverHTTP(t, r.handlers(movedConfiguration{}), wire); code != http.StatusConflict {
		t.Fatalf("activation under changed instructions answered %d, want 409", code)
	}
	if got := r.field(t, "expected_close_date"); got != "" {
		t.Fatalf("a refused review wrote the close date %q", got)
	}
}
