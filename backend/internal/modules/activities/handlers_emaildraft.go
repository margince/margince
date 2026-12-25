// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

// The draft half of the email surface: the seams a compose path plugs into,
// the provenance a served draft carries, and the endpoint that returns one.
// Sending lives in handlers_email.go — drafting only proposes text and the
// send endpoint remains a separate consent-gated operation.

import (
	"context"
	"net/http"

	openapi_types "github.com/oapi-codegen/runtime/types"

	activitiesapi "github.com/margince/margince/backend/internal/contracts/activities"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/draftfloor"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/textlang"
	"github.com/margince/margince/backend/internal/shared/ports/commsauthz"
)

// WithEmailDrafter returns handlers whose draft endpoint uses the injected
// compose path.
func (h Handlers) WithEmailDrafter(drafter EmailDrafter) Handlers {
	h.emailDrafter = drafter
	return h
}

// DraftResult is one prepared draft with its provenance: whether a model
// produced it (the AI provenance notice) and which Voice DNA version styled it.
type DraftResult struct {
	Subject             string
	Body                string
	AIGenerated         bool
	AIProvenanceNotice  *string
	VoiceProfileVersion *int
	// DraftRef identifies this served voice draft for learning feedback
	// (rejectVoiceDraft); nil when no voice profile styled it.
	DraftRef *string
	// VoiceDegraded says the sender's voice could not even be looked up, so
	// nobody knows whether a profile should have styled this draft. It is
	// distinct from a nil VoiceProfileVersion, which also covers the ordinary
	// no-profile case, and it is the one state the sender cannot detect by
	// reading the text.
	VoiceDegraded bool
	Language      textlang.Lang
	// Context and Evidence are what the instruction says the message is
	// (draftedReason); empty when it says nothing the send check can use.
	Context  commsauthz.Category
	Evidence commsauthz.Evidence
}

// ProvenanceEmailDrafter is the richer drafting seam: same draft, plus the
// provenance the HTTP response stamps. A drafter that implements it is
// preferred over the plain EmailDrafter shape; the plain seam stays for
// consumers (agents, automation) whose surfaces carry text only.
type ProvenanceEmailDrafter interface {
	DraftEmailWithProvenance(ctx context.Context, anchor ids.UUID, steering draftfloor.Steering) (DraftResult, error)
}

// DraftEmail serves a reply draft for the anchored activity, with its
// provenance: the AI provenance notice, the voice version that styled it, and
// whether the sender's voice was lost on the way (voice_degraded). Drafting
// never sends; the send endpoint stays a separate consent-gated operation.
func (h Handlers) DraftEmail(w http.ResponseWriter, r *http.Request, id commonapi.Id) {
	var req activitiesapi.DraftEmailJSONRequestBody
	if r.ContentLength > 0 && !httperr.Decode(w, r, &req) {
		return
	}
	ctx := r.Context()
	steering, err := draftfloor.NewSteering(req.Intent, req.RewriteOf, req.Subject, (*string)(req.Language))
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	anchor := ids.From[ids.ActivityKind](ids.UUID(id))
	var to *[]openapi_types.Email
	if req.FollowUpGuard != nil {
		address, err := h.replyAddress(ctx, anchor)
		if err != nil {
			writeStoreErr(w, r, err)
			return
		}
		if address == "" {
			writeStoreErr(w, r, apperrors.ErrConflict)
			return
		}
		if err := h.store.checkFollowUp(ctx, ids.UUID(id), req.FollowUpGuard, address); err != nil {
			writeStoreErr(w, r, err)
			return
		}
		to = &[]openapi_types.Email{openapi_types.Email(address)}
	}
	result, err := h.prepareEmailDraft(ctx, ids.UUID(id), steering)
	if err != nil {
		writeStoreErr(w, r, err)
		return
	}

	if to == nil {
		to = h.replyAddresses(ctx, anchor)
	}
	replyTo := openapi_types.UUID(ids.UUID(id))
	httperr.WriteJSON(w, http.StatusOK, activitiesapi.EmailDraft{
		Subject:              result.Subject,
		Body:                 result.Body,
		To:                   to,
		InReplyToActivityId:  &replyTo,
		AiGenerated:          &result.AIGenerated,
		AiDisclosure:         result.AIProvenanceNotice,
		VoiceProfileVersion:  result.VoiceProfileVersion,
		DraftRef:             result.DraftRef,
		VoiceDegraded:        &result.VoiceDegraded,
		Language:             draftfloor.Reported[activitiesapi.EmailDraftLanguage](result.Language),
		CommunicationContext: draftedContext(result.Context),
		Evidence:             draftedEvidence(result.Evidence),
	})
}

// draftedContext and draftedEvidence put the drafted reason on the wire, absent
// when the instruction named none.
func draftedContext(category commsauthz.Category) *commonapi.CommunicationContext {
	if category == "" {
		return nil
	}
	wire := commonapi.CommunicationContext(category)
	return &wire
}

func draftedEvidence(evidence commsauthz.Evidence) *commonapi.CommunicationEvidence {
	if evidence.ActivityID.IsZero() {
		return nil
	}
	meeting := openapi_types.UUID(evidence.ActivityID)
	return &commonapi.CommunicationEvidence{ActivityId: &meeting}
}

func (h Handlers) prepareEmailDraft(ctx context.Context, anchor ids.UUID, steering draftfloor.Steering) (DraftResult, error) {
	activity, err := h.store.GetActivityContent(ctx, ids.From[ids.ActivityKind](anchor), storekit.LiveOnly)
	if err != nil {
		return DraftResult{}, err
	}
	result, err := h.draftForActivity(ctx, anchor, activity, steering)
	if err != nil {
		return DraftResult{}, err
	}
	topic := ""
	if activity.Subject != nil {
		topic = *activity.Subject
	}
	result.Subject = ReplySubject(activity.Kind, topic, result.Subject)
	result.Context, result.Evidence = draftedReason(steering.Intent, anchor, activity.Kind)
	return result, nil
}

func (h Handlers) draftForActivity(ctx context.Context, anchor ids.UUID, activity commonapi.Activity, steering draftfloor.Steering) (DraftResult, error) {
	if provenance, ok := h.emailDrafter.(ProvenanceEmailDrafter); ok {
		return provenance.DraftEmailWithProvenance(ctx, anchor, steering)
	}
	if h.emailDrafter != nil {
		subject, body, err := h.emailDrafter.DraftEmail(ctx, anchor, steering.Intent)
		return DraftResult{Subject: subject, Body: body}, err
	}
	covers, err := h.ownAddress(ctx)
	if err != nil {
		return DraftResult{}, err
	}
	subject, body, lang := h.store.FloorDraft(ctx, anchor, activity, steering.Language, covers)
	return DraftResult{Subject: subject, Body: body, Language: lang}, nil
}
