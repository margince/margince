// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"context"
	"errors"
	"testing"

	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/ports/model"
)

func replyCandidate() activities.ReplyReviewCandidate {
	return activities.ReplyReviewCandidate{
		Message: activities.UnlabeledMessage{ID: ids.NewV7(), Kind: "email", Body: "Sounds good, thanks.", Inbound: true, Version: 3},
		Verdict: activities.ReplyVerdictNeutral, Pristine: true, EvidenceComplete: true, Snapshot: "snap",
	}
}

func TestReplyReviewRefProtectsWhatItCannotProve(t *testing.T) {
	for _, test := range []struct {
		name, prediction, reason string
		edit                     func(*activities.ReplyReviewCandidate)
		action                   homeRepairAction
	}{
		{"edited", activities.ReplyVerdictPositive, "human_changed_or_provenance_missing", func(c *activities.ReplyReviewCandidate) { c.Pristine = false }, repairHumanReview},
		{"incomplete", activities.ReplyVerdictPositive, "classification_evidence_incomplete", func(c *activities.ReplyReviewCandidate) { c.EvidenceComplete = false }, repairHumanReview},
		{"no words", activities.ReplyVerdictPositive, "classification_evidence_incomplete", func(c *activities.ReplyReviewCandidate) { c.Message.Body = "" }, repairHumanReview},
		{"not attempted", "", "classification_not_attempted", nil, repairHumanReview},
		{"declined", reviewPredictionDeclined, "classification_declined", nil, repairHumanReview},
		{"uncertain", reviewPredictionUncertain, "classification_uncertain", nil, repairHumanReview},
		{"current", activities.ReplyVerdictNeutral, "classification_current", nil, repairLeaveCurrent},
		{"changed", activities.ReplyVerdictPositive, "classification_changed", nil, repairReclassifyMessage},
	} {
		t.Run(test.name, func(t *testing.T) {
			candidate := replyCandidate()
			if test.edit != nil {
				test.edit(&candidate)
			}
			ref := homeRepairReplyRef(candidate, test.prediction)
			if ref.Action != test.action || ref.Reason != test.reason || ref.Source != repairSourceReply || ref.BeforeVerdict != candidate.Verdict {
				t.Fatalf("ref=%+v", ref)
			}
			if test.action == repairHumanReview && ref.AfterVerdict != "" {
				t.Fatal("an unresolved item carries an accepted verdict")
			}
		})
	}
}

type replyReviewBrain struct {
	text string
	err  error
}

func (b replyReviewBrain) Complete(context.Context, model.Request) (model.Response, error) {
	return model.Response{Text: b.text, ServedModel: "test"}, b.err
}

func TestReplyReviewPredictionsKeepOnlyConfidentAnswers(t *testing.T) {
	sure, unsure, held, empty := replyCandidate(), replyCandidate(), replyCandidate(), replyCandidate()
	held.Pristine, empty.Message.Body = false, ""
	candidates := []activities.ReplyReviewCandidate{sure, unsure, held, empty}
	// Refs follow the eligible batch order: sure is m1 and unsure is m2.
	brain := replyReviewBrain{text: `{"results":[{"id":"m1","label":"other","confidence":0.95,"reply":"positive"},{"id":"m2","label":"other","confidence":0.4,"reply":"negative"}]}`}
	got, err := reviewedReplyPredictions(context.Background(), brain, candidates)
	if err != nil {
		t.Fatal(err)
	}
	if got[sure.Message.ID] != activities.ReplyVerdictPositive || got[unsure.Message.ID] != reviewPredictionUncertain {
		t.Fatalf("predictions=%v", got)
	}
	if got[held.Message.ID] != "" || got[empty.Message.ID] != "" {
		t.Fatal("a protected or empty message was sent to the model")
	}
	none, err := reviewedReplyPredictions(context.Background(), nil, candidates)
	if err != nil || len(none) != 0 {
		t.Fatalf("no model must attempt nothing: %v %v", none, err)
	}
}

func TestReplyReviewSkipsWhatChangedSinceTheReview(t *testing.T) {
	for _, err := range []error{apperrors.ErrNotFound, apperrors.ErrArchived, apperrors.ErrPermissionDenied, apperrors.ErrConflict} {
		if !replySkippable(err) {
			t.Fatalf("%v must be skipped", err)
		}
	}
	if replySkippable(errors.New("boom")) {
		t.Fatal("an unknown error must fail the run")
	}
}
