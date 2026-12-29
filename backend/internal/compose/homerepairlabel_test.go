// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build !integration

package compose

import (
	"context"
	"errors"
	"testing"
	"time"

	identityapi "github.com/margince/margince/backend/internal/contracts/identity"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

func labelCandidate() activities.LabelReviewCandidate {
	return activities.LabelReviewCandidate{
		Message: activities.UnlabeledMessage{ID: ids.NewV7(), Kind: "email", Body: "Can we talk on Tuesday?", Version: 2},
		Label:   "other", Pristine: true, EvidenceComplete: true, Snapshot: "snap",
	}
}

func TestLabelReviewRefProtectsWhatItCannotProve(t *testing.T) {
	for _, test := range []struct {
		name, prediction, reason string
		edit                     func(*activities.LabelReviewCandidate)
		action                   homeRepairAction
	}{
		{"no record", "meeting", "human_changed_or_provenance_missing", func(c *activities.LabelReviewCandidate) { c.Pristine = false }, repairHumanReview},
		{"incomplete", "meeting", "classification_evidence_incomplete", func(c *activities.LabelReviewCandidate) { c.EvidenceComplete = false }, repairHumanReview},
		{"not attempted", "", "classification_not_attempted", nil, repairHumanReview},
		{"declined", reviewPredictionDeclined, "classification_declined", nil, repairHumanReview},
		{"uncertain", reviewPredictionUncertain, "classification_uncertain", nil, repairHumanReview},
		{"current", "other", "classification_current", nil, repairLeaveCurrent},
		{"legacy name reads as current", "other", "classification_current", func(c *activities.LabelReviewCandidate) { c.Label = "noise" }, repairLeaveCurrent},
		{"changed", "meeting", "classification_changed", nil, repairReclassifyMessage},
	} {
		t.Run(test.name, func(t *testing.T) {
			candidate := labelCandidate()
			if test.edit != nil {
				test.edit(&candidate)
			}
			ref := homeRepairLabelRef(candidate, test.prediction)
			if ref.Action != test.action || ref.Reason != test.reason || ref.Source != repairSourceLabel {
				t.Fatalf("ref=%+v", ref)
			}
			if test.action == repairHumanReview && ref.AfterVerdict != "" {
				t.Fatal("an unresolved item carries an accepted label")
			}
		})
	}
}

func TestLabelReviewPredictionsKeepOnlyConfidentAnswers(t *testing.T) {
	sure, unsure, held := labelCandidate(), labelCandidate(), labelCandidate()
	held.Pristine = false
	candidates := []activities.LabelReviewCandidate{sure, unsure, held}
	brain := replyReviewBrain{text: `{"results":[{"id":"m1","label":"meeting","confidence":0.95},{"id":"m2","label":"commitment","confidence":0.4}]}`}
	got, err := reviewedLabelPredictions(context.Background(), brain, candidates)
	if err != nil {
		t.Fatal(err)
	}
	if got[sure.Message.ID] != "meeting" || got[unsure.Message.ID] != reviewPredictionUncertain {
		t.Fatalf("predictions=%v", got)
	}
	if got[held.Message.ID] != "" {
		t.Fatal("a protected message was sent to the model")
	}
	if none, err := reviewedLabelPredictions(context.Background(), nil, candidates); err != nil || len(none) != 0 {
		t.Fatalf("no model must attempt nothing: %v %v", none, err)
	}
}

func TestReviewedPredictionRestoresWhatThePreviewKept(t *testing.T) {
	for _, test := range []struct {
		ref  homeRepairTaskRef
		want string
	}{
		{homeRepairTaskRef{AfterVerdict: "meeting"}, "meeting"},
		{homeRepairTaskRef{Reason: reasonClassificationUncertain}, reviewPredictionUncertain},
		{homeRepairTaskRef{Reason: reasonClassificationDeclined}, reviewPredictionDeclined},
		{homeRepairTaskRef{Reason: "classification_not_attempted"}, ""},
	} {
		if got := reviewedPrediction(test.ref); got != test.want {
			t.Fatalf("%+v restored %q, want %q", test.ref, got, test.want)
		}
	}
}

func TestLabelReviewUsesItsOwnWireFields(t *testing.T) {
	task := homeRepairTaskRef{Source: repairSourceLabel, BeforeVerdict: "other", AfterVerdict: "meeting"}
	var wire identityapi.HomeRepairTask
	setReviewedVerdicts(&wire, task)
	if wire.BeforeLabel == nil || *wire.BeforeLabel != "other" || wire.AfterLabel == nil || *wire.AfterLabel != "meeting" || wire.BeforeReply != nil || wire.BeforeVerdict != nil {
		t.Fatalf("wire=%+v", wire)
	}
	before, after := reviewedVerdicts(wire)
	if before != "other" || after != "meeting" {
		t.Fatalf("round trip %q %q", before, after)
	}
	if !reviewsClassification(repairSourceLabel) || reviewsClassification(repairSourceTask) {
		t.Fatal("only the classification sources are narrowed")
	}
}

func TestLabelRepairRefusesBeforeTouchingTheDatabase(t *testing.T) {
	ctx := context.Background()
	if _, err := previewHomeRepairLabels(ctx, nil, nil, ids.Nil, activities.OwedReviewScope{}, 0, time.Time{}, func() time.Time { return time.Time{} }); !errors.Is(err, apperrors.ErrInvalidArgument) {
		t.Fatalf("a page of no size is refused, got %v", err)
	}
	expected := homeRepairClassifyRef(repairSourceLabel, labelCandidate().Message, "snap", "other", classifyEvidence{Pristine: true, Complete: true}, "meeting")
	if err := validateHomeRepairLabelTx(ctx, nil, expected); err == nil {
		t.Fatal("a caller without the update grant must be refused")
	}
}
