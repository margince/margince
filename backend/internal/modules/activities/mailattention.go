// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"

	activitiesapi "github.com/margince/margince/backend/internal/contracts/activities"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/config"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// ShowMailAttention gates both review and the private waiting-list filter.
var ShowMailAttention = config.Define(config.Spec[bool]{
	Key: "activities.mail_attention", Env: "MARGINCE_ACTIVITIES_MAIL_ATTENTION",
	Roles: []config.Role{config.RoleAPI, config.RoleWorker}, Type: config.Bool, Default: config.Some(false),
	Doc: "Show private email categories and allow changes for the importing reader.",
})

// ShowMailSuggestions requires the category view and never starts task creation.
var ShowMailSuggestions = config.Define(config.Spec[bool]{
	Key: "activities.mail_suggestions", Env: "MARGINCE_ACTIVITIES_MAIL_SUGGESTIONS",
	Roles: []config.Role{config.RoleAPI, config.RoleWorker}, Type: config.Bool, Default: config.Some(false),
	Doc: "Show reviewed open request and promise counts with private email categories. Creates no tasks.",
})

// SetMailAttention uses the same revision check for the drawer and delegated tools.
func (h Handlers) SetMailAttention(w http.ResponseWriter, r *http.Request, id commonapi.Id) {
	if !config.Enabled(r.Context(), ShowMailAttention) {
		writeStoreErr(w, r, apperrors.ErrNotFound)
		return
	}
	var req activitiesapi.SetMailAttentionRequest
	if !httperr.Decode(w, r, &req) {
		return
	}
	var category *string
	if req.Category != "clear" {
		category = new(string(req.Category))
	}
	key := MailDecisionKey{Digest: req.Digest, Version: req.Version}
	if err := h.store.CorrectMailWork(r.Context(), pathID[ids.ActivityKind](id).UUID, key, category); err != nil {
		writeStoreErr(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Store) privateMailAttention(ctx context.Context, tx pgx.Tx, id ids.UUID, asOf time.Time, presentation *activitiesapi.EmailPresentation) error {
	if !config.Enabled(ctx, ShowMailAttention) {
		return nil
	}
	reader, err := mailAssessmentReader(ctx)
	if errors.Is(err, apperrors.ErrPermissionDenied) {
		return nil
	}
	if err != nil {
		return err
	}
	mail, err := s.assessedMailTx(ctx, tx, id, reader, false)
	if errors.Is(err, apperrors.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	d := mail.Decision
	if mail.needsLocalAssessment() {
		d = mail.LocalAssessment(asOf)
	}
	out := mailAttentionOf(mail, d)
	if !mail.suggestionsPaused && config.Enabled(ctx, ShowMailSuggestions) && d.Fresh && mail.canShowMailSuggestions(asOf) {
		out.Requests = d.Suggestions.Requests
		out.Promises = d.Suggestions.Promises
	}
	if err := auth.Require(ctx, "activity", principal.ActionUpdate); err == nil {
		err = auth.EnsureActivityWritable(ctx, tx, id)
		if err != nil && !errors.Is(err, apperrors.ErrNotFound) && !errors.Is(err, apperrors.ErrPermissionDenied) {
			return err
		}
		out.CanCorrect = err == nil
	}
	presentation.MailAttention = out
	return nil
}

// mailAttentionOf shows a decision about mail, with the instructions it was made under.
func mailAttentionOf(mail MailSnapshot, d MailAssessment) *activitiesapi.MailAttention {
	out := &activitiesapi.MailAttention{
		Category: activitiesapi.MailAttentionCategory(d.Work), Reason: activitiesapi.MailAttentionReason(d.Reason),
		Origin: activitiesapi.MailAttentionOrigin(d.Origin), Fresh: d.Fresh, Digest: mail.Evidence.Digest, Version: mail.Version,
	}
	if d.InstructionsChanged {
		out.InstructionsChanged = &d.InstructionsChanged
	}
	if d.Origin == mailMachine && len(d.Layers) > 0 {
		layers := make([]activitiesapi.MailAttentionLayers, len(d.Layers))
		for i, name := range d.Layers {
			layers[i] = activitiesapi.MailAttentionLayers(name)
		}
		out.Layers = &layers
		out.Configuration = &d.Configuration
	}
	return out
}

func (s MailSnapshot) canShowMailSuggestions(asOf time.Time) bool {
	return s.ProposalsAllowed() && AdmitAutomaticCommitment(s.Admission, asOf, time.UTC, nil) == CommitmentCurrent
}

func (e MailEvidence) localAssessment() MailAssessment {
	work := e.deterministicWork()
	if work == "" {
		return MailAssessment{Work: mailUnresolved, Origin: mailUnknown, Reason: mailUncertain, Fresh: true}
	}
	reason := "notice"
	if work == "noise" {
		reason = "acknowledgment"
	}
	return MailAssessment{Work: work, Origin: mailMachine, Reason: reason, Confidence: 100, Fresh: true}
}

// Recheck the complete body at read time so even an edit before the worker runs restores the row.
const pureMailNoticeSQL = `btrim(a.body,E' \t\n\r') ~ '` + shareNotice + `'`

// Private categories can narrow only this reader's queue. An accepted request stays visible.
func mailAttentionScope(ctx context.Context, scope string, reader int) string {
	if !config.Enabled(ctx, ShowMailAttention) {
		return scope
	}
	return fmt.Sprintf(`(%s) AND (a.kind <> 'email' OR (%s) OR NOT EXISTS(
 SELECT 1 FROM activity_mail_assessment choice
 WHERE choice.activity_id=a.id AND choice.reader_id=$%d
 AND ((choice.work_origin='human' AND choice.work IN ('personal','automation','marketing','spam','noise'))
 OR (choice.work_origin='machine' AND choice.reason='notice' AND choice.work IN ('automation','marketing')
 AND a.sender_is_machine AND a.body_completeness='complete' AND %s
 AND coalesce(a.owed_verdict,'') <> '%s' AND coalesce(a.capture_label,'') <> 'commitment'
 AND NOT EXISTS(SELECT 1 FROM attachment f WHERE f.entity_type='activity' AND f.entity_id=a.id)))))`, scope, acceptedRequestSQL, reader, pureMailNoticeSQL, OwedVerdictAsksUs)
}

func (s MailSnapshot) needsLocalAssessment() bool {
	return s.Version == 0 || s.Decision.Origin == mailMachine && !s.Decision.Fresh
}
