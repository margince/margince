// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/margince/margince/backend/internal/compose/costestimate"
	identityapi "github.com/margince/margince/backend/internal/contracts/identity"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

func TestPreviewRefusesAScopeItCannotHonour(t *testing.T) {
	t.Parallel()
	operator := principal.WithActor(context.Background(), principal.Principal{
		Type:        principal.PrincipalHuman,
		Permissions: principal.Permissions{RoleKeys: []string{"admin"}, Objects: map[string]principal.ObjectGrant{"data_task": {Read: true}}},
	})
	oneID := `"` + ids.NewV7().String() + `"`
	tooMany := strings.TrimSuffix(strings.Repeat(oneID+",", maxPreviewActivityIDs+1), ",")
	for name, body := range map[string]string{
		"a narrowed scope on another source": `{"source":"task","limit":25,"activity_ids":[` + oneID + `]}`,
		"an estimate on another source":      `{"source":"task","limit":25,"estimate_only":true}`,
		"an estimate on the label source":    `{"source":"label","limit":25,"estimate_only":true,"reader_id":"` + ids.NewV7().String() + `"}`,
		"an estimate on the deal source":     `{"source":"deal","limit":25,"estimate_only":true,"activity_ids":[` + oneID + `]}`,
		"an unbounded reply estimate":        `{"source":"reply","limit":25,"estimate_only":true}`,
		"a reader on another source":         `{"source":"task","limit":25,"reader_id":"` + ids.NewV7().String() + `"}`,
		"an empty id list":                   `{"source":"verdict","limit":25,"activity_ids":[]}`,
		"more ids than one page":             `{"source":"verdict","limit":25,"activity_ids":[` + tooMany + `]}`,
	} {
		response := httptest.NewRecorder()
		dataTaskHandlers{}.PreviewHomeRepair(response, httptest.NewRequest(http.MethodPost, "/v1/admin/home-repair/preview", bytes.NewBufferString(body)).WithContext(operator))
		if response.Code != http.StatusBadRequest {
			t.Errorf("%s: status %d, want 400: %s", name, response.Code, response.Body.String())
		}
	}
}

type fakeOwedEstimator struct {
	cost costestimate.BackfillCost
	err  error
	// asked holds the last call shape priced, when set.
	asked *costestimate.ReviewCall
}

func (f fakeOwedEstimator) EstimateReview(_ context.Context, call costestimate.ReviewCall, _ int64) (costestimate.BackfillCost, error) {
	if f.asked != nil {
		*f.asked = call
	}
	return f.cost, f.err
}

func TestHomeRepairEstimateAddsThePriceToTheCount(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	if got := homeRepairEstimate(ctx, nil, costestimate.ReviewCall{}, 7); got.Activities != 7 || got.EstimatedCostMinor != nil {
		t.Errorf("without an estimator: %+v, want the count alone", got)
	}
	if got := homeRepairEstimate(ctx, fakeOwedEstimator{err: errors.New("read fault")}, costestimate.ReviewCall{}, 7); got.Activities != 7 || got.EstimatedCostMinor != nil {
		t.Errorf("on a fault: %+v, want the count alone", got)
	}
	priced := fakeOwedEstimator{cost: costestimate.BackfillCost{CostMinor: 42, Currency: "USD", HasCost: true, InputTokens: 900, Quality: costestimate.QualityHeuristic}}
	got := homeRepairEstimate(ctx, priced, costestimate.ReviewCall{}, 7)
	if got.Activities != 7 || *got.EstimatedCostMinor != 42 || *got.Currency != "USD" || *got.EstimatedAiTokens != 900 || string(*got.EstimateQuality) != "heuristic" {
		t.Errorf("priced: %+v", got)
	}
	unpriced := fakeOwedEstimator{cost: costestimate.BackfillCost{InputTokens: 900, Quality: costestimate.QualityHeuristic}}
	if got := homeRepairEstimate(ctx, unpriced, costestimate.ReviewCall{}, 7); got.EstimatedCostMinor != nil || got.Currency != nil || *got.EstimatedAiTokens != 900 {
		t.Errorf("unpriced: %+v, want tokens and no cost", got)
	}
}

func TestPreviewReviewScopeCarriesTheReader(t *testing.T) {
	t.Parallel()
	reader := ids.NewV7()
	scope, err := previewReviewScope(identityapi.PreviewHomeRepairJSONBody{ReaderId: new(openapi_types.UUID(reader))})
	if err != nil || scope.ReaderID == nil || *scope.ReaderID != reader || !scope.Narrowed() {
		t.Fatalf("scope %+v, %v: want the reader named and the scope narrowed", scope, err)
	}
}
