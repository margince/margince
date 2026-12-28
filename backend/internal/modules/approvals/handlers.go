// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package approvals

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	openapi_types "github.com/oapi-codegen/runtime/types"

	approvalsapi "github.com/margince/margince/backend/internal/contracts/approvals"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/platform/config"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/kernel/diffhash"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/systemtext"
)

// Handlers is the module's transport surface: the /approvals inbox ops.
type Handlers struct {
	svc *Service
	// settings holds the installation switch; nil answers 501 on its route.
	settings *config.Config
	// locks reports the settings a boot source sets on the switch's response.
	locks func(ctx context.Context, surface []config.Any) *[]commonapi.SettingLock
}

func NewHandlers(svc *Service) Handlers { return Handlers{svc: svc} }

// WithLateEffects hands this surface's service to a caller that registers
// follow-on executors on it, after the handlers are already built.
//
// It exists for effects whose DEPENDENCIES are not knowable at construction
// time. The held-draft release sends through the configured activities store,
// and that store is assembled from server options applied after this surface is
// built — registering it early would bind a bare one and quietly send mail with
// no signature and no unsubscribe header. A wiring that looks present and is
// under-configured is worse than one that is absent, because nothing fails.
//
// It takes an APPLIER rather than one kind at a time because the same set has to
// reach a second service: the governed tool surface decides through its own
// engine, and a kind registered on one of the two is a decision the other marks
// approved and never performs. One function, called with either service.
//
// Effects whose dependencies ARE available at construction time keep using
// Service.WithEffect at the registration list; this is not a second way to do
// the same thing.
func (h Handlers) WithLateEffects(apply func(*Service)) Handlers {
	apply(h.svc)
	return h
}

// pathID asserts a contract path id as entity K's id — the widening
// point between the wire and the typed service surface (the route already
// names the entity, so the assertion lives here, not in the service).
func pathID[K ids.EntityKind](id commonapi.Id) ids.ID[K] {
	return ids.From[K](ids.UUID(id))
}

// ListApprovals implements GET /approvals.
func (h Handlers) ListApprovals(w http.ResponseWriter, r *http.Request, params approvalsapi.ListApprovalsParams) {
	in, invalid := listInput(params)
	if invalid != nil {
		httperr.Write(w, r, invalid)
		return
	}
	data, page, err := h.svc.ListWire(r.Context(), in)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, approvalsapi.ApprovalListResponse{
		Data: data,
		Page: pageInfo(page),
	})
}

// CountPendingApprovals answers how many approvals the caller's pending list holds.
func (h Handlers) CountPendingApprovals(w http.ResponseWriter, r *http.Request) {
	count, err := h.svc.CountPending(r.Context(), ListInput{})
	if err != nil {
		writeErr(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, approvalsapi.ApprovalPendingCount{
		Count:        count.Count,
		NextExpiryAt: count.NextExpiry,
		AsOf:         count.AsOf,
	})
}

// pageInfo puts the store's page on the wire. next_cursor is omitted rather
// than sent empty: an empty token is not a page a caller could ask for.
func pageInfo(p storekit.Page) commonapi.PageInfo {
	info := commonapi.PageInfo{HasMore: p.HasMore}
	if p.NextCursor != "" {
		info.NextCursor = &p.NextCursor
	}
	return info
}

// listInput binds the inbox query parameters. It refuses a record filter that
// names nothing a client could have meant. That is half of the target pair (a
// type alone matches every record of that type), a malformed target, or both.
func listInput(params approvalsapi.ListApprovalsParams) (ListInput, *httperr.DetailedError) {
	in := ListInput{Kind: params.Kind}
	if params.IncludeMuted != nil {
		in.IncludeMuted = *params.IncludeMuted
	}
	if params.Status != nil {
		status := string(*params.Status)
		in.Status = &status
	}
	in.Limit = storekit.ClampLimit(params.Limit)
	if params.Cursor != nil {
		in.Cursor = *params.Cursor
	}
	if err := httperr.RequirePair("target_entity_type", params.TargetEntityType,
		"target_entity_id", params.TargetEntityId); err != nil {
		return ListInput{}, err
	}
	if params.TargetEntityId != nil {
		targetID := ids.UUID(*params.TargetEntityId)
		in.TargetType, in.TargetID = params.TargetEntityType, &targetID
	}
	if params.Target != nil {
		if in.TargetID != nil {
			return ListInput{}, httperr.Validation("target", "conflicts_with_target_entity",
				"target names records on its own: drop target_entity_type and target_entity_id, or drop target")
		}
		targets, invalid := parseTargets(*params.Target)
		if invalid != nil {
			return ListInput{}, invalid
		}
		in.Targets = targets
	}
	if params.BundleId != nil {
		bundleID := ids.UUID(*params.BundleId)
		in.BundleID = &bundleID
	}
	return in, nil
}

// maxTargets bounds one read's target list, as the contract's maxItems does.
const maxTargets = 25

// parseTargets reads each `<entity_type>:<uuid>` item. A malformed item is
// refused rather than skipped, because a skipped record is one whose waiting
// work the caller would then report as absent.
func parseTargets(items []string) ([]ids.Ref, *httperr.DetailedError) {
	if len(items) > maxTargets {
		return nil, httperr.Validation("target", "too_many",
			fmt.Sprintf("name at most %d records per request", maxTargets))
	}
	targets := make([]ids.Ref, 0, len(items))
	for _, item := range items {
		entityType, rawID, found := strings.Cut(item, ":")
		recordID, err := ids.Parse(rawID)
		if !found || entityType == "" || err != nil {
			return nil, httperr.Validation("target", "malformed",
				fmt.Sprintf("target %q is not <entity_type>:<uuid>, e.g. contact:0190f6c2-0000-7000-8000-000000000000", item))
		}
		targets = append(targets, ids.Ref{Type: entityType, ID: recordID})
	}
	return targets, nil
}

// GetApproval implements GET /approvals/{id}.
func (h Handlers) GetApproval(w http.ResponseWriter, r *http.Request, id commonapi.Id) {
	a, err := h.svc.GetWire(r.Context(), pathID[ids.ApprovalKind](id))
	if err != nil {
		writeErr(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, a)
}

// ApproveApproval implements POST /approvals/{id}/approve.
func (h Handlers) ApproveApproval(w http.ResponseWriter, r *http.Request, id commonapi.Id, _ approvalsapi.ApproveApprovalParams) {
	var req approvalsapi.ApproveRequest
	if r.Body != nil && r.ContentLength != 0 {
		if !httperr.Decode(w, r, &req) {
			return
		}
	}
	approvalID := pathID[ids.ApprovalKind](id)
	var a commonapi.Approval
	var err error
	if req.EditedPayload != nil {
		edited, marshalErr := json.Marshal(*req.EditedPayload)
		if marshalErr != nil {
			slog.WarnContext(r.Context(), "re-encoding an edited approval payload", "err", marshalErr)
			httperr.Write(w, r, httperr.Validation("edited_payload", "malformed_json", "edited_payload must be a JSON object"))
			return
		}
		a, err = h.svc.DecideEditedWire(r.Context(), approvalID, edited, req.Reason)
	} else {
		a, err = h.svc.DecideWire(r.Context(), approvalID, true, req.Reason)
	}
	if err != nil {
		writeErr(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, a)
}

// RejectApproval implements POST /approvals/{id}/reject.
func (h Handlers) RejectApproval(w http.ResponseWriter, r *http.Request, id commonapi.Id) {
	var req struct {
		Reason *string `json:"reason"`
	}
	if r.Body != nil && r.ContentLength != 0 {
		if !httperr.Decode(w, r, &req) {
			return
		}
	}
	a, err := h.svc.DecideWire(r.Context(), pathID[ids.ApprovalKind](id), false, req.Reason)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, a)
}

// ApproveApprovalBundle decides every still-pending member of one bundle at
// once. Each member is decided on its own terms, so the response is per member.
// AcknowledgeApprovalFailure takes the caller's failed decision off their Worklist.
func (h Handlers) AcknowledgeApprovalFailure(w http.ResponseWriter, r *http.Request, id commonapi.Id) {
	var req approvalsapi.AcknowledgeApprovalFailureJSONRequestBody
	if !httperr.Decode(w, r, &req) {
		return
	}
	// The contract requires failed_at; a body without it decodes to the zero
	// time, which the service would read as an older failure.
	if req.FailedAt.IsZero() {
		writeErr(w, r, httperr.Validation("failed_at", "required", "failed_at is required: send the time the Worklist row shows for the failure"))
		return
	}
	if err := h.svc.AcknowledgeEffectFailure(r.Context(), pathID[ids.ApprovalKind](id), req.FailedAt); err != nil {
		writeErr(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ApproveApprovalBundle implements POST /approval-bundles/{bundle_id}/approve.
func (h Handlers) ApproveApprovalBundle(w http.ResponseWriter, r *http.Request, bundleID commonapi.BundleId) {
	h.decideBundle(w, r, bundleID, true)
}

// RejectApprovalBundle is the rejecting half, on the same terms: a rejection is
// a decision, so it demands the same authority and is recorded the same way.
func (h Handlers) RejectApprovalBundle(w http.ResponseWriter, r *http.Request, bundleID commonapi.BundleId) {
	h.decideBundle(w, r, bundleID, false)
}

func (h Handlers) decideBundle(w http.ResponseWriter, r *http.Request, bundleID commonapi.BundleId, approve bool) {
	var req approvalsapi.ApprovalBundleDecisionRequest
	// httperr.Decode, not a bare json decode: this body has exactly one member,
	// and the field a client is most likely to send anyway is `edited_payload`
	// — an edit is a judgment about ONE proposed change and there is no such
	// thing as one spanning several. Accepting and ignoring it would approve the
	// agent's original payload while the human believed they had rewritten it.
	if r.Body != nil && r.ContentLength != 0 && !httperr.Decode(w, r, &req) {
		return
	}
	data, err := h.svc.DecideBundleWire(r.Context(), ids.UUID(bundleID), approve, req.Reason)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, approvalsapi.ApprovalBundleDecision{BundleId: bundleID, Data: data})
}

func writeErr(w http.ResponseWriter, r *http.Request, err error) {
	if oversized, ok := errors.AsType[*BundleTooLargeError](err); ok {
		httperr.Write(w, r, httperr.Validation("bundle_id", "bundle_too_large", oversized.Error()))
		return
	}
	if retargeted, ok := errors.AsType[*RetargetedEditError](err); ok {
		httperr.Write(w, r, httperr.Validation("edited_payload", "retargeted", retargeted.Error()))
		return
	}
	if edit, ok := errors.AsType[*InvalidEditError](err); ok {
		httperr.Write(w, r, httperr.Validation("edited_payload", "malformed", edit.Error()))
		return
	}
	httperr.Write(w, r, err)
}

// wire maps the store row onto the contract shape; effectiveStatus folds
// lazy expiry in so a stale pending row never reads as approvable.
func wire(ctx context.Context, a row, now time.Time) commonapi.Approval {
	if a.effectiveStatus(now) == StatusExpired && payloadClearedOnExpiry[a.Kind] {
		// Past its window the sweep has not reached yet: the row already holds
		// the card, and no reader is shown it.
		a.Summary, a.SummaryParts, a.ProposedChange, a.Evidence = nil, nil, nil, nil
	}
	out := commonapi.Approval{
		Id:         openapi_types.UUID(a.ID.UUID),
		Kind:       a.Kind,
		Status:     commonapi.ApprovalStatus(a.effectiveStatus(now)),
		ProposedBy: a.ProposedBy,
		CreatedAt:  a.CreatedAt,
		DiffHash:   &a.DiffHash,
		Summary:    a.Summary,
		ExpiresAt:  &a.ExpiresAt,
		DecidedAt:  a.DecidedAt,
	}
	out.SummaryParts = readSummaryParts(a.SummaryParts)
	out.Why = readWhy(ctx, a.SummaryParts)
	out.SystemDisplay = wireSystemDisplay(ctx, a, out.SummaryParts)
	if recipient := requestedDecider(a); !recipient.IsZero() {
		out.RequestedDeciderId = new(openapi_types.UUID(recipient))
	}
	if a.OnBehalfOf != nil {
		v := openapi_types.UUID(a.OnBehalfOf.UUID)
		out.OnBehalfOf = &v
	}
	if a.DecidedBy != nil {
		v := openapi_types.UUID(a.DecidedBy.UUID)
		out.DecidedBy = &v
	}
	if a.BundleID != nil {
		v := openapi_types.UUID(*a.BundleID)
		out.BundleId = &v
	}
	wireTarget(a, &out)
	if len(a.ProposedChange) > 0 {
		// diffhash's decode, not a plain Unmarshal: a reader shown an amount
		// rounded to the nearest float64 would be shown a change nobody proposed,
		// and this is the value they approve from.
		if change, err := diffhash.DecodeObject(a.ProposedChange); err == nil {
			out.ProposedChange = &change
		}
	}
	out.Evidence = wireEvidence(a.Evidence)
	out.EffectFailedAt = a.EffectFailedAt
	out.EffectFailure = a.EffectFailure
	if unredeemedPastWindow(a, now) {
		// The sweep will record this same outcome. Until it does, the row must
		// not read as done.
		lapsedAt := a.DecidedAt.Add(redemptionTTL)
		sentence := failureLapsed.sentence
		out.EffectFailedAt, out.EffectFailure = &lapsedAt, &sentence
	}
	out.EffectFailureCode = effectFailureCode(out.EffectFailure)
	if awaitsAgent(a, now) {
		out.AwaitingAgent = new(true)
	}
	return out
}

// wireSystemDisplay is the caption in the reader's locale for a summary the
// system wrote, nil when no caption applies.
func wireSystemDisplay(ctx context.Context, a row, parts *commonapi.ApprovalSummaryParts) *commonapi.SystemDisplay {
	sentence := ""
	if parts != nil {
		sentence = parts.Sentence
	} else if a.Summary != nil {
		sentence = *a.Summary
	}
	metadata := SummarySystemText(a.SummaryParts)
	if metadata == nil {
		return nil
	}
	subject, _ := metadata.Displays(sentence, "", systemtext.Locale(ctx))
	if subject == nil {
		return nil
	}
	return &commonapi.SystemDisplay{Locale: commonapi.SystemDisplayLocale(systemtext.Locale(ctx)), Subject: subject, SubjectBySystem: new(systemtext.SubjectBySystem(subject, nil))}
}

// wireTarget copies the record the approval acts on into the contract shape.
func wireTarget(a row, out *commonapi.Approval) {
	if a.TargetType != nil {
		out.TargetEntityType = a.TargetType
	}
	out.TargetLabel = a.TargetLabel
	if a.TargetVersion != nil {
		out.TargetVersion = new(int(*a.TargetVersion))
	}
	if a.TargetID != nil {
		v := openapi_types.UUID(*a.TargetID)
		out.TargetEntityId = &v
	}
}

// unredeemedAgentStaging is an approved agent staging that has neither run nor
// failed on record. The agent either still can come back or the window closed
// without it, and lapsedUnmarkedSQL asks the same question of the table.
func unredeemedAgentStaging(a row) bool {
	return a.Status == approvalStatusApproved && agentRedeems(a) &&
		a.ConsumedAt == nil && a.EffectRanAt == nil && a.EffectFailedAt == nil
}

// unredeemedPastWindow is such a staging whose window closed and which no
// sweep has marked yet. Every reader gives it the failure the sweep will write.
func unredeemedPastWindow(a row, now time.Time) bool {
	return unredeemedAgentStaging(a) && redemptionLapsed(a, now)
}

// awaitsAgent is an approved proposal the staging agent has not redeemed. The
// decision released no effect of its own, so nothing changes until the agent
// comes back inside the redemption window.
func awaitsAgent(a row, now time.Time) bool {
	return unredeemedAgentStaging(a) && !redemptionLapsed(a, now)
}

// wireEvidence maps the persisted evidence array onto the contract shape.
//
// Unreadable evidence yields nil rather than a partial list: evidence exists so
// a human can check a proposal, and half a citation invites confirming against
// material that was never actually read. The proposal itself still reads, and
// its missing evidence is what says "do not confirm this on the citation".
func wireEvidence(raw json.RawMessage) *[]commonapi.ApprovalEvidence {
	if len(raw) == 0 {
		return nil
	}
	var stored []evidenceJSON
	if err := json.Unmarshal(raw, &stored); err != nil {
		return nil
	}
	out := make([]commonapi.ApprovalEvidence, 0, len(stored))
	for _, e := range stored {
		item := commonapi.ApprovalEvidence{EvidenceSnippet: e.Snippet}
		if e.SourceType != nil {
			t := commonapi.ApprovalEvidenceSourceType(*e.SourceType)
			item.SourceType = &t
		}
		if e.SourceID != nil {
			v := openapi_types.UUID(*e.SourceID)
			item.SourceId = &v
		}
		if len(e.SourceLines) > 0 {
			lines := e.SourceLines
			item.SourceLines = &lines
		}
		out = append(out, item)
	}
	return &out
}
