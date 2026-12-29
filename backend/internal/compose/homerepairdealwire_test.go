// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build !integration

package compose

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	identityapi "github.com/margince/margince/backend/internal/contracts/identity"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/ai"
	"github.com/margince/margince/backend/internal/platform/datatask"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

type failingConfiguration struct{}

func (failingConfiguration) ConfigurationFor(context.Context, ai.Task) (reviewConfiguration, error) {
	return reviewConfiguration{}, errors.New("configuration store down")
}

func reviewOf(t *testing.T, scope homeRepairScope, token string) datatask.ReviewRequest {
	t.Helper()
	encoded, err := json.Marshal(scope)
	if err != nil {
		t.Fatal(err)
	}
	return datatask.ReviewRequest{Scope: encoded, Digest: "d", Limit: 25, RuleVersion: "r", PreviewToken: token, AsOf: time.Date(2027, 1, 2, 3, 4, 5, 0, time.UTC)}
}

func TestTheReviewWireCountsEveryActionAndCarriesTheConfigurationAndPlan(t *testing.T) {
	plan, err := json.Marshal(reviewedDealPlan{Changes: []dealPlanChange{planChangeOf(*dealDecision("deal_close_date").Change)}})
	if err != nil {
		t.Fatal(err)
	}
	actions := []homeRepairAction{
		repairCorrectDeal, repairHumanReview, repairLeaveCurrent, repairReclassifyMessage, repairNormalizeTask,
		repairArchiveReminder, repairWithdrawProposal, repairSupersedeSuggestion, repairRevalidateSettlement,
	}
	scope := homeRepairScope{Configuration: &reviewConfiguration{Name: "core", Version: "v1"}}
	for _, action := range actions {
		scope.Tasks = append(scope.Tasks, homeRepairTaskRef{ID: ids.NewV7(), Version: 2, Action: action, Source: repairSourceDeal, Snapshot: "s", Plan: string(plan)})
	}
	wire, err := homeRepairReviewWire(reviewOf(t, scope, "token"))
	if err != nil {
		t.Fatal(err)
	}
	if wire.Configuration == nil || wire.Configuration.Name != "core" || wire.PreviewToken == nil || *wire.PreviewToken != "token" {
		t.Fatalf("configuration or token lost: %+v", wire)
	}
	counts := wire.Counts
	if counts.Correct == nil || *counts.Correct != 1 || counts.Review != 1 || counts.Keep != 1 || counts.Reclassify != 1 || counts.Archive != 1 || counts.Withdraw != 1 || counts.Supersede != 1 {
		t.Fatalf("counts %+v", counts)
	}
	if wire.RequiresActionReview == nil || wire.Tasks[0].Corrections == nil || wire.Tasks[0].Plan == nil || wire.Tasks[0].Snapshot == nil {
		t.Fatalf("task detail lost: %+v", wire.Tasks[0])
	}
	back, err := homeRepairReviewInput(wire)
	if err != nil {
		t.Fatal(err)
	}
	var again homeRepairScope
	if err := json.Unmarshal(back.Scope, &again); err != nil || again.Configuration == nil || again.Configuration.Version != "v1" || len(again.Tasks) != len(actions) || again.Tasks[0].Plan == "" {
		t.Fatalf("round trip lost the configuration or plan: %+v %v", again, err)
	}
}

func TestTheReviewWireRefusesAnUnknownAction(t *testing.T) {
	scope := homeRepairScope{Tasks: []homeRepairTaskRef{{ID: ids.NewV7(), Action: "invented"}}}
	if _, err := homeRepairReviewWire(reviewOf(t, scope, "")); !errors.Is(err, apperrors.ErrInvalidArgument) {
		t.Fatalf("an unknown action answered %v, want invalid argument", err)
	}
	if _, err := homeRepairReviewWire(datatask.ReviewRequest{Scope: []byte("{")}); err == nil {
		t.Fatal("an unreadable scope was accepted")
	}
}

func TestTheConfigurationOptionsInstallTheirSeams(t *testing.T) {
	var s Server
	WithAIConfigurationReader(failingConfiguration{})(&s, nil)
	WithHomeRepairDealClassifier(replyReviewBrain{})(&s, nil)
	if s.configuration == nil || s.dealBrain == nil {
		t.Fatalf("the options left the seams empty: %+v", s.dataTaskHandlers)
	}
}

func TestTheDealPreviewRefusesBeforeReadingAnything(t *testing.T) {
	member := principal.Principal{Type: principal.PrincipalHuman, UserID: ids.NewV7()}
	ctx := principal.WithActor(context.Background(), member)
	scope := activities.OwedReviewScope{IDs: []ids.UUID{ids.NewV7()}}
	h := dataTaskHandlers{clock: func() time.Time { return time.Date(2027, 1, 2, 3, 4, 5, 0, time.UTC) }}
	if _, err := h.previewDeals(context.Background(), ids.Nil, scope, 25); !errors.Is(err, apperrors.ErrPermissionDenied) {
		t.Fatalf("no acting member answered %v, want permission denied", err)
	}
	if _, err := h.previewDeals(ctx, ids.Nil, scope, 0); !errors.Is(err, apperrors.ErrInvalidArgument) {
		t.Fatalf("a zero limit answered %v, want invalid argument", err)
	}
	h.configuration = failingConfiguration{}
	if _, err := h.previewDeals(ctx, ids.Nil, scope, 25); err == nil || errors.Is(err, apperrors.ErrInvalidArgument) {
		t.Fatalf("a failing configuration answered %v, want its own error", err)
	}
	review := identityapi.HomeRepairReview{Configuration: &struct {
		Name    string `json:"name"`
		Version string `json:"version"`
	}{Name: "core", Version: "v1"}}
	if err := h.configurationHolds(ctx, review); err == nil {
		t.Fatal("a failing configuration let the review pass")
	}
	if err := h.configurationHolds(ctx, identityapi.HomeRepairReview{}); err != nil {
		t.Fatalf("a review with no configuration answered %v", err)
	}
}

func TestADealPlanThatCannotBeReadShowsNoCorrections(t *testing.T) {
	if got := dealCorrectionsWire(homeRepairTaskRef{Source: repairSourceDeal, Plan: "{"}); got != nil {
		t.Fatalf("an unreadable plan showed %+v", got)
	}
}
