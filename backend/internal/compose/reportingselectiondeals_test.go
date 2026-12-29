// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build !integration

package compose

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	openapi_types "github.com/oapi-codegen/runtime/types"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	reportsapi "github.com/margince/margince/backend/internal/contracts/reports"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// A selection narrows when it names a set smaller than the reader's whole list.
func TestWhatNarrowsAReviewSelection(t *testing.T) {
	t.Parallel()
	id := openapi_types.UUID(ids.NewV7())
	country := "DE"
	for name, c := range map[string]struct {
		selection commonapi.ReportingSelection
		want      bool
	}{
		"nothing":        {commonapi.ReportingSelection{}, false},
		"the workspace":  {commonapi.ReportingSelection{Scope: commonapi.ReportingScope{Kind: commonapi.ReportingScopeKindWorkspace}}, false},
		"an owner":       {commonapi.ReportingSelection{Scope: commonapi.ReportingScope{Kind: "owner", Id: &id}}, true},
		"a pipeline":     {commonapi.ReportingSelection{PipelineId: &id}, true},
		"a country":      {commonapi.ReportingSelection{Country: &country}, true},
		"the workspace+": {commonapi.ReportingSelection{Scope: commonapi.ReportingScope{Kind: commonapi.ReportingScopeKindWorkspace}, Country: &country}, true},
	} {
		if got := reportingSelectionNarrows(c.selection); got != c.want {
			t.Errorf("%s: narrows = %v, want %v", name, got, c.want)
		}
	}
}

// The grant is asked before any statement: refusingTx panics if one is sent.
func TestASelectionWithNoDealGrantIsRefusedBeforeAnyQuery(t *testing.T) {
	t.Parallel()
	ctx := principal.WithActor(context.Background(), principal.Principal{Type: principal.PrincipalHuman, ID: "human:test"})
	_, err := reportingSelectionDeals(ctx, refusingTx{}, nil, commonapi.ReportingSelection{})
	if !errors.Is(err, apperrors.ErrPermissionDenied) {
		t.Errorf("answered %v, want permission denied", err)
	}
}

// A scope id with no kind is refused rather than dropped, which would answer
// the whole list as though it had narrowed.
func TestAScopeIDWithoutAKindIsRefused(t *testing.T) {
	t.Parallel()
	id := openapi_types.UUID(ids.NewV7())
	w := httptest.NewRecorder()
	r := httptest.NewRequest(http.MethodGet, "/v1/analytics/decisions", nil)
	salesDecisionHandlers{}.ListSalesDecisions(w, r, reportsapi.ListSalesDecisionsParams{ScopeId: &id})
	if w.Code != http.StatusUnprocessableEntity {
		t.Errorf("status %d: %s", w.Code, w.Body.String())
	}
}
