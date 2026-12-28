// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"testing"
	"time"

	openapi_types "github.com/oapi-codegen/runtime/types"

	identityapi "github.com/margince/margince/backend/internal/contracts/identity"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/ai"
	"github.com/margince/margince/backend/internal/platform/datatask"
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

// echoBrain answers every ref the request's schema names, so each batch gets
// the ids it asked about.
type echoBrain struct{ answer string }

func (b echoBrain) Complete(_ context.Context, req model.Request) (model.Response, error) {
	seen := map[string]bool{}
	var results []string
	for _, ref := range regexp.MustCompile(`"m\d+"`).FindAllString(string(req.ResponseSchema), -1) {
		if !seen[ref] {
			seen[ref] = true
			results = append(results, fmt.Sprintf(`{"id":%s,%s}`, ref, b.answer))
		}
	}
	return model.Response{Text: `{"results":[` + strings.Join(results, ",") + `]}`, ServedModel: "test"}, nil
}

func TestReplyReviewPredictionsReadLargePagesInBatchesOfTen(t *testing.T) {
	candidates := make([]activities.ReplyReviewCandidate, 12)
	for i := range candidates {
		candidates[i] = replyCandidate()
	}
	got, err := reviewedReplyPredictions(context.Background(), echoBrain{`"label":"other","confidence":0.9,"reply":"negative"`}, candidates)
	if err != nil || len(got) != 12 {
		t.Fatalf("predictions=%v err=%v", got, err)
	}
	for _, candidate := range candidates {
		if got[candidate.Message.ID] != activities.ReplyVerdictNegative {
			t.Fatalf("a message of the second batch was not read: %v", got)
		}
	}
}

func TestReplyReviewPredictionsStopOrDegradeOnModelErrors(t *testing.T) {
	candidates := []activities.ReplyReviewCandidate{replyCandidate()}
	id := candidates[0].Message.ID
	got, err := reviewedReplyPredictions(context.Background(), replyReviewBrain{err: ai.ErrUnconfiguredModel}, candidates)
	if err != nil || got[id] != "" {
		t.Fatalf("an unbound lane must leave the message unattempted: %v %v", got, err)
	}
	got, err = reviewedReplyPredictions(context.Background(), replyReviewBrain{err: errors.New("provider fault")}, candidates)
	if err != nil || got[id] != reviewPredictionDeclined {
		t.Fatalf("a failed call must mark the message declined: %v %v", got, err)
	}
	// A reply naming a message that was not asked about is refused, not trusted.
	_, err = reviewedReplyPredictions(context.Background(), replyReviewBrain{text: `{"results":[{"id":"m1","label":"other","confidence":0.9,"reply":"positive"},{"id":"m9","label":"other","confidence":0.9}]}`}, candidates)
	if err == nil {
		t.Fatal("an answer with an extra id was accepted")
	}
	_, err = reviewedReplyPredictions(context.Background(), replyReviewBrain{text: "not json"}, candidates)
	if err == nil {
		t.Fatal("an unreadable answer was accepted")
	}
}

func TestReplyReviewScopeRefusesAnEmptyOrOversizedIdList(t *testing.T) {
	empty := []openapi_types.UUID{}
	if _, err := previewReviewScope(identityapi.PreviewHomeRepairJSONBody{ActivityIds: &empty}); !errors.Is(err, apperrors.ErrInvalidArgument) {
		t.Fatalf("empty list: %v", err)
	}
	many := make([]openapi_types.UUID, maxPreviewActivityIDs+1)
	if _, err := previewReviewScope(identityapi.PreviewHomeRepairJSONBody{ActivityIds: &many}); !errors.Is(err, apperrors.ErrInvalidArgument) {
		t.Fatalf("oversized list: %v", err)
	}
	one := []openapi_types.UUID{openapi_types.UUID(ids.NewV7())}
	scope, err := previewReviewScope(identityapi.PreviewHomeRepairJSONBody{ActivityIds: &one})
	if err != nil || len(scope.IDs) != 1 || !scope.Narrowed() {
		t.Fatalf("one id: %+v %v", scope, err)
	}
	if scope, err = previewReviewScope(identityapi.PreviewHomeRepairJSONBody{}); err != nil || scope.Narrowed() {
		t.Fatalf("no scope: %+v %v", scope, err)
	}
}

func TestReplyReviewVerdictsTravelInTheirOwnWireFields(t *testing.T) {
	id := ids.NewV7()
	reply := homeRepairTaskRef{ID: id, Source: repairSourceReply, BeforeVerdict: "neutral", AfterVerdict: "positive", Action: repairReclassifyMessage, Reason: "classification_changed"}
	owed := homeRepairTaskRef{ID: id, Source: repairSourceVerdict, BeforeVerdict: "asks_us", AfterVerdict: "informs_us", Action: repairReclassifyMessage, Reason: "classification_changed"}
	for _, task := range []homeRepairTaskRef{reply, owed} {
		scope, err := json.Marshal(homeRepairScope{Tasks: []homeRepairTaskRef{task}})
		if err != nil {
			t.Fatal(err)
		}
		wire, err := homeRepairReviewWire(datatask.ReviewRequest{Scope: scope, Limit: 1})
		if err != nil {
			t.Fatal(err)
		}
		item := wire.Tasks[0]
		if (task.Source == repairSourceReply) != (item.BeforeReply != nil && item.AfterReply != nil && item.BeforeVerdict == nil && item.AfterVerdict == nil) {
			t.Fatalf("%s verdicts are in the wrong wire fields: %+v", task.Source, item)
		}
		back, err := homeRepairReviewInput(wire)
		if err != nil {
			t.Fatal(err)
		}
		var scoped homeRepairScope
		if err := json.Unmarshal(back.Scope, &scoped); err != nil || scoped.Tasks[0] != task {
			t.Fatalf("round trip changed the task: %+v %v", scoped, err)
		}
	}
}

func TestReplyReviewRefusesBeforeTouchingTheDatabase(t *testing.T) {
	ctx := context.Background()
	ref := homeRepairTaskRef{Source: repairSourceReply}
	if _, err := previewHomeRepairReplies(ctx, nil, nil, ids.Nil, activities.OwedReviewScope{}, 0, time.Time{}, nil); !errors.Is(err, apperrors.ErrInvalidArgument) {
		t.Fatalf("limit 0 = %v", err)
	}
	if _, err := activities.ReplyReviewPageTx(ctx, nil, ids.Nil, activities.OwedReviewScope{}, 1, 10); err == nil {
		t.Fatal("a caller without a grant must not read")
	}
	if _, err := activities.ReplyReviewTx(ctx, nil, ids.Nil, 10); err == nil {
		t.Fatal("a caller without a grant must not reread")
	}
	if err := validateHomeRepairReplyTx(ctx, nil, ref); err == nil {
		t.Fatal("a caller without a grant must not validate")
	}
	if _, err := activities.ApplyReviewedReplyVerdictTx(ctx, nil, replyCandidate(), "asks_us", "r", ids.Nil, 10); !errors.Is(err, apperrors.ErrPermissionDenied) {
		t.Fatalf("no actor = %v", err)
	}
}
