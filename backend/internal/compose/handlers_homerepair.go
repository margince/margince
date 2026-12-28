// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/margince/margince/backend/internal/compose/adminadmit"
	"github.com/margince/margince/backend/internal/compose/modelfailure"
	identityapi "github.com/margince/margince/backend/internal/contracts/identity"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/platform/datatask"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/buildinfo"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

func (h dataTaskHandlers) PreviewHomeRepair(w http.ResponseWriter, r *http.Request) {
	if !adminadmit.Operator(w, r, "data_task", principal.ActionRead) {
		return
	}
	var in identityapi.PreviewHomeRepairJSONBody
	if !httperr.Decode(w, r, &in) {
		return
	}
	timeout := adminadmit.ReadTimeout
	if in.Source != nil && reviewsClassification(string(*in.Source)) {
		timeout = 2 * time.Minute
	}
	ctx, cancel := context.WithTimeout(r.Context(), timeout)
	defer cancel()
	after := ids.Nil
	if in.After != nil {
		after = ids.UUID(*in.After)
	}
	source := repairSourceTask
	if in.Source != nil {
		source = string(*in.Source)
	}
	scope, err := previewReviewScope(in)
	// The reply and label repairs re-judge only chosen mail, never every judged message.
	scoped := reviewsClassification(source)
	estimateOnly := in.EstimateOnly != nil && *in.EstimateOnly
	estimate, estimable := reviewEstimateFor(source)
	if err != nil || (!scoped && scope.Narrowed()) || (source != repairSourceVerdict && scoped && !scope.Narrowed()) || (estimateOnly && !estimable) || (source == repairSourceDeal && scope.ReaderID != nil) {
		httperr.Write(w, r, apperrors.ErrInvalidArgument)
		return
	}
	if estimateOnly {
		h.writeReviewEstimate(ctx, w, r, scope, estimate)
		return
	}
	var review datatask.ReviewRequest
	if scoped {
		review, err = h.previewClassification(ctx, source, after, scope, in.Limit)
	} else {
		err = InstallationDB(h.pool).Tx(ctx, func(tx pgx.Tx) error {
			var err error
			review, err = previewHomeRepairSourceTx(ctx, tx, source, after, in.Limit, h.now())
			return err
		})
	}

	if err != nil {
		modelfailure.Write(w, r, err)
		return
	}
	out, err := homeRepairReviewWire(review)
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, out)
}

// maxPreviewActivityIDs is one classification page, the most a review reads.
const maxPreviewActivityIDs = 25

// previewReviewScope keeps an absent id list (every candidate) apart from an
// empty one, which selects nothing and is refused rather than widened.
func previewReviewScope(in identityapi.PreviewHomeRepairJSONBody) (activities.OwedReviewScope, error) {
	scope := activities.OwedReviewScope{From: in.OccurredFrom, To: in.OccurredTo}
	if in.ReaderId != nil {
		scope.ReaderID = new(ids.UUID(*in.ReaderId))
	}
	if in.ActivityIds == nil {
		return scope, nil
	}
	if len(*in.ActivityIds) == 0 || len(*in.ActivityIds) > maxPreviewActivityIDs {
		return scope, apperrors.ErrInvalidArgument
	}
	for _, id := range *in.ActivityIds {
		scope.IDs = append(scope.IDs, ids.UUID(id))
	}
	return scope, nil
}

func (h dataTaskHandlers) ActivateHomeRepair(w http.ResponseWriter, r *http.Request) {
	if !adminadmit.Operator(w, r, "data_task", principal.ActionUpdate) {
		return
	}
	var in identityapi.ActivateHomeRepairJSONBody
	if !httperr.Decode(w, r, &in) {
		return
	}
	if err := admitReviewedRepairActions(in); err != nil {
		httperr.Write(w, r, err)
		return
	}
	if err := h.configurationHolds(r.Context(), in.Review); err != nil {
		httperr.Write(w, r, err)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), adminadmit.ReadTimeout)
	defer cancel()
	review, err := homeRepairReviewInput(in.Review)
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	engine, err := newDataTaskEngine(h.pool, buildinfo.ReleaseVersion, h.now)
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	if err := engine.Activate(ctx, homeRepairTaskID, "reviewed_tasks", in.Version, review); err != nil {
		httperr.Write(w, r, err)
		return
	}
	if err := enqueueDataTaskReconcile(ctx, h.pool); err != nil {
		httperr.Write(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// reviewsClassification says whether a source re-asks a classifier about mail.
func reviewsClassification(source string) bool {
	return source == repairSourceVerdict || source == repairSourceReply || source == repairSourceLabel || source == repairSourceDeal
}

func (h dataTaskHandlers) previewClassification(ctx context.Context, source string, after ids.UUID, scope activities.OwedReviewScope, limit int) (datatask.ReviewRequest, error) {
	switch source {
	case repairSourceDeal:
		return h.previewDeals(ctx, after, scope, limit)
	case repairSourceReply:
		return previewHomeRepairReplies(ctx, h.pool, h.replyBrain, after, scope, limit, h.now(), h.now)
	case repairSourceLabel:
		return previewHomeRepairLabels(ctx, h.pool, h.replyBrain, after, scope, limit, h.now(), h.now)
	}
	classifier := h.classifier
	if classifier == nil {
		classifier = NewOwedClassifier(h.pool, nil, h.now, slog.Default())
	}
	return classifier.previewHomeRepairVerdicts(ctx, after, scope, limit, h.now())
}

func homeRepairReviewWire(review datatask.ReviewRequest) (identityapi.HomeRepairReview, error) {
	var scope homeRepairScope
	if err := json.Unmarshal(review.Scope, &scope); err != nil {
		return identityapi.HomeRepairReview{}, err
	}
	out := identityapi.HomeRepairReview{AsOf: review.AsOf, Digest: review.Digest, Limit: review.Limit, RuleVersion: review.RuleVersion, Tasks: make([]identityapi.HomeRepairTask, 0, len(scope.Tasks))}
	if review.PreviewToken != "" {
		out.PreviewToken = &review.PreviewToken
	}
	if scope.Configuration != nil {
		out.Configuration = &struct {
			Name    string `json:"name"`
			Version string `json:"version"`
		}{Name: scope.Configuration.Name, Version: scope.Configuration.Version}
	}
	for _, task := range scope.Tasks {
		item := homeRepairTaskWire(task)
		item.Reason = task.Reason
		out.Tasks = append(out.Tasks, item)
		if !legacyHomeRepairAction(task.Action) {
			out.RequiresActionReview = new(true)
		}
	}
	counts, err := homeRepairCounts(scope.Tasks)
	if err != nil {
		return identityapi.HomeRepairReview{}, err
	}
	out.Counts = counts
	return out, nil
}

func homeRepairTaskWire(task homeRepairTaskRef) identityapi.HomeRepairTask {
	item := identityapi.HomeRepairTask{Id: openapi_types.UUID(task.ID), Version: task.Version, Action: identityapi.HomeRepairTaskAction(task.Action)}
	setReviewedVerdicts(&item, task)
	item.Corrections = dealCorrectionsWire(task)
	if task.Source != "" {
		item.Source = new(identityapi.HomeRepairTaskSource(task.Source))
	}
	if task.Snapshot != "" {
		item.Snapshot = &task.Snapshot
	}
	if task.Plan != "" {
		item.Plan = &task.Plan
	}
	return item
}

// homeRepairCounts tallies the reviewed tasks by action. A count the contract
// makes optional stays absent at zero.
func homeRepairCounts(tasks []homeRepairTaskRef) (identityapi.HomeRepairCounts, error) {
	var counts identityapi.HomeRepairCounts
	revalidate, normalize, correct := 0, 0, 0
	for _, task := range tasks {
		switch task.Action {
		case repairReclassifyMessage:
			counts.Reclassify++
		case repairNormalizeTask:
			normalize++
		case repairArchiveReminder:
			counts.Archive++
		case repairWithdrawProposal:
			counts.Withdraw++
		case repairSupersedeSuggestion:
			counts.Supersede++
		case repairCorrectDeal:
			correct++
		case repairHumanReview:
			counts.Review++
		case repairLeaveCurrent:
			counts.Keep++
		case repairRevalidateSettlement:
			revalidate++
		default:
			return identityapi.HomeRepairCounts{}, apperrors.ErrInvalidArgument
		}
	}
	if normalize > 0 {
		counts.Normalize = &normalize
	}
	if correct > 0 {
		counts.Correct = &correct
	}
	if revalidate > 0 {
		counts.Revalidate = &revalidate
	}
	return counts, nil
}

func homeRepairReviewInput(in identityapi.HomeRepairReview) (datatask.ReviewRequest, error) {
	scope := homeRepairScope{Tasks: make([]homeRepairTaskRef, 0, len(in.Tasks))}
	for _, task := range in.Tasks {
		item := homeRepairTaskRef{ID: ids.UUID(task.Id), Version: task.Version, Action: homeRepairAction(task.Action), Reason: task.Reason}
		item.BeforeVerdict, item.AfterVerdict = reviewedVerdicts(task)
		if task.Source != nil {
			item.Source = string(*task.Source)
		}
		if task.Snapshot != nil {
			item.Snapshot = *task.Snapshot
		}
		if task.Plan != nil {
			item.Plan = *task.Plan
		}
		scope.Tasks = append(scope.Tasks, item)
	}
	if in.Configuration != nil {
		scope.Configuration = &reviewConfiguration{Name: in.Configuration.Name, Version: in.Configuration.Version}
	}
	encoded, err := json.Marshal(scope)
	review := datatask.ReviewRequest{Scope: encoded, Digest: in.Digest, Limit: in.Limit, RuleVersion: in.RuleVersion, AsOf: in.AsOf}
	if in.PreviewToken != nil {
		review.PreviewToken = *in.PreviewToken
	}
	return review, err
}

// setReviewedVerdicts puts a reply review's verdicts in their own wire fields,
// because the owed verdict's enum is a different vocabulary.
func setReviewedVerdicts(item *identityapi.HomeRepairTask, task homeRepairTaskRef) {
	before, after := &item.BeforeVerdict, &item.AfterVerdict
	if task.Source == repairSourceReply || task.Source == repairSourceLabel {
		beforeText, afterText := &item.BeforeReply, &item.AfterReply
		if task.Source == repairSourceLabel {
			beforeText, afterText = &item.BeforeLabel, &item.AfterLabel
		}
		if task.BeforeVerdict != "" {
			*beforeText = &task.BeforeVerdict
		}
		if task.AfterVerdict != "" {
			*afterText = &task.AfterVerdict
		}
		return
	}
	if task.BeforeVerdict != "" {
		*before = new(identityapi.HomeRepairTaskBeforeVerdict(task.BeforeVerdict))
	}
	if task.AfterVerdict != "" {
		*after = new(identityapi.HomeRepairTaskAfterVerdict(task.AfterVerdict))
	}
}

func reviewedVerdicts(task identityapi.HomeRepairTask) (before, after string) {
	for _, text := range []*string{task.BeforeReply, task.BeforeLabel} {
		if text != nil {
			before = *text
		}
	}
	for _, text := range []*string{task.AfterReply, task.AfterLabel} {
		if text != nil {
			after = *text
		}
	}
	if task.BeforeVerdict != nil {
		before = string(*task.BeforeVerdict)
	}
	if task.AfterVerdict != nil {
		after = string(*task.AfterVerdict)
	}
	return before, after
}
