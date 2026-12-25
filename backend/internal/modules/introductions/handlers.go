// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package introductions

import (
	"net/http"
	"time"

	openapi_types "github.com/oapi-codegen/runtime/types"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	contactsapi "github.com/margince/margince/backend/internal/contracts/contacts"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// listCap bounds the history one contact's page returns. An ask is a rare
// event against one contact, so a page that needs more than this is a defect
// rather than a busy account.
const listCap = 50

// askWindow is how long a colleague has before an unanswered ask goes stale.
// A week is a working week: long enough that a holiday does not kill a route,
// short enough that a requester is not left guessing.
const askWindow = 7 * 24 * time.Hour

// Handlers is the introductions transport.
//
// Five verbs, all of them thin: every rule about who may do what lives in the
// store and the lifecycle, so nothing here decides anything. What this layer
// owns is the shape on the wire and the one refusal a body can earn before it
// reaches a store — a route that names an intermediary it should not.
type Handlers struct {
	store *Store
	now   func() time.Time
}

// NewHandlers binds the transport to its store.
func NewHandlers(store *Store, now func() time.Time) Handlers {
	return Handlers{store: store, now: now}
}

// ListIntroRequests returns the asks about one contact that the caller is
// party to.
func (h Handlers) ListIntroRequests(w http.ResponseWriter, r *http.Request, id commonapi.Id) {
	rows, err := h.store.ForContact(r.Context(), ids.UUID(id), listCap)
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	out := make([]contactsapi.IntroRequest, 0, len(rows))
	for i := range rows {
		out = append(out, wire(&rows[i]))
	}
	httperr.WriteJSON(w, http.StatusOK, contactsapi.IntroRequestListResponse{Data: out})
}

// CreateIntroRequest records one rep's ask that a colleague open a door.
func (h Handlers) CreateIntroRequest(w http.ResponseWriter, r *http.Request, id commonapi.Id) {
	var body contactsapi.IntroRequestInput
	if !httperr.Decode(w, r, &body) {
		return
	}
	req, err := h.requestInput(body, ids.UUID(id))
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	newID, err := h.store.Create(r.Context(), req)
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	h.writeAsk(w, r, newID, http.StatusCreated)
}

// RecordIntroduction records an introduction that already happened.
func (h Handlers) RecordIntroduction(w http.ResponseWriter, r *http.Request, id commonapi.Id) {
	var body contactsapi.RecordIntroductionInput
	if !httperr.Decode(w, r, &body) {
		return
	}
	newID, err := h.store.Record(r.Context(), NewRecorded{
		ContactID:      ids.UUID(id),
		IntroducerUser: ids.UUID(body.IntroducerUserId),
		IntroducedUser: ids.UUID(body.IntroducedUserId),
		On:             body.IntroducedOn.Time,
		Channel:        string(body.Channel),
	})
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	h.writeAsk(w, r, newID, http.StatusCreated)
}

// DecideIntroRequest records the colleague's answer.
func (h Handlers) DecideIntroRequest(w http.ResponseWriter, r *http.Request, id commonapi.Id) {
	var body contactsapi.IntroRequestDecisionInput
	if !httperr.Decode(w, r, &body) {
		return
	}
	if err := h.store.Decide(r.Context(), ids.UUID(id), Status(body.Decision),
		deref(body.Reason), optionalID(body.SuggestedUserId), body.Version); err != nil {
		httperr.Write(w, r, err)
		return
	}
	h.writeAsk(w, r, ids.UUID(id), http.StatusOK)
}

// CompleteIntroRequest records the handshake, or the rep having used a lent
// name. Which one is read from the ask's own state, never from this body.
func (h Handlers) CompleteIntroRequest(w http.ResponseWriter, r *http.Request, id commonapi.Id) {
	var body contactsapi.IntroRequestCompleteInput
	if !httperr.Decode(w, r, &body) {
		return
	}
	if err := h.store.Complete(
		r.Context(), ids.UUID(id), optionalID(body.SourceActivityId), body.Version); err != nil {
		httperr.Write(w, r, err)
		return
	}
	h.writeAsk(w, r, ids.UUID(id), http.StatusOK)
}

// CancelIntroRequest withdraws an ask the caller made.
func (h Handlers) CancelIntroRequest(w http.ResponseWriter, r *http.Request, id commonapi.Id) {
	var body contactsapi.IntroRequestCancelInput
	if !httperr.Decode(w, r, &body) {
		return
	}
	if err := h.store.Cancel(
		r.Context(), ids.UUID(id), deref(body.Reason), body.Version); err != nil {
		httperr.Write(w, r, err)
		return
	}
	h.writeAsk(w, r, ids.UUID(id), http.StatusOK)
}

// writeAsk reads the ask back and puts it on the wire.
//
// Every write returns the row it produced, including its new version: a client
// that has just accepted needs the version to complete, and making it re-fetch
// invites it to complete against the one it sent.
func (h Handlers) writeAsk(w http.ResponseWriter, r *http.Request, id ids.UUID, code int) {
	saved, err := h.store.Get(r.Context(), id)
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	httperr.WriteJSON(w, code, wire(saved))
}

// wire puts one ask on the contract's shape.
func wire(r *Request) contactsapi.IntroRequest {
	out := contactsapi.IntroRequest{
		Id:               openapi_types.UUID(r.ID),
		ContactId:        openapi_types.UUID(r.ContactID),
		RequesterUserId:  openapi_types.UUID(r.RequesterUserID),
		IntroducerUserId: openapi_types.UUID(r.IntroducerUser),
		RouteType:        contactsapi.ContactGraphRouteType(r.RouteType),
		InternalReason:   r.InternalReason,
		Origin:           contactsapi.IntroOrigin(r.Origin),
		Status:           contactsapi.IntroRequestStatus(r.Status),
		NameDropAllowed:  r.NameDropAllowed,
		FallbackPolicy:   contactsapi.IntroFallbackPolicy(r.FallbackPolicy),
		NoteGeneratedBy:  contactsapi.IntroNoteOrigin(r.NoteGeneratedBy),
		NoteAiGenerated:  r.NoteAIGenerated,
		RequestedAt:      r.RequestedAt,
		DueAt:            r.DueAt,
		Version:          r.Version,
		DecidedAt:        r.DecidedAt,
		IntroducedAt:     r.IntroducedAt,
		NameDroppedAt:    r.NameDroppedAt,
		RepliedAt:        r.RepliedAt,
	}
	if r.ValueForTarget != "" {
		out.ValueForTarget = &r.ValueForTarget
	}
	if r.ForwardableNote != "" {
		out.ForwardableNote = &r.ForwardableNote
	}
	if r.RecordedChannel != nil {
		channel := contactsapi.IntroRecordedChannel(*r.RecordedChannel)
		out.RecordedChannel = &channel
	}
	out.ThroughContactId = wireID(r.ThroughContactID)
	out.SuggestedUserId = wireID(r.SuggestedUserID)
	out.SourceActivityId = wireID(r.SourceActivityID)
	out.DecisionReason = r.DecisionReason
	return out
}

func wireID(id *ids.UUID) *openapi_types.UUID {
	if id == nil {
		return nil
	}
	u := openapi_types.UUID(*id)
	return &u
}

func optionalID(id *openapi_types.UUID) *ids.UUID {
	if id == nil {
		return nil
	}
	u := ids.UUID(*id)
	return &u
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// enumOf spells an optional enum as the string the store judges: unstated is
// empty, which the store defaults, and one stated empty is not unstated.
func enumOf[T ~string](v *T, field, allowed string) (string, error) {
	if v == nil {
		return "", nil
	}
	if *v == "" {
		return "", notAllowed(field, allowed)
	}
	return string(*v), nil
}

func (h Handlers) requestInput(body contactsapi.IntroRequestInput, contactID ids.UUID) (NewRequest, error) {
	// Check both route arms so the caller gets a field refusal before the table constraint.
	throughGiven := body.ThroughContactId != nil
	wantsThrough := body.RouteType == contactsapi.ContactGraphRouteTypeContactGraphRouteTypeThroughContact
	if throughGiven != wantsThrough {
		return NewRequest{}, httperr.Validation(
			"through_contact_id", "route_shape",
			"a route through a contact names them, and a direct route does not")
	}

	origin, err := enumOf(body.NoteGeneratedBy, "note_generated_by", "human, model or deterministic")
	if err != nil {
		return NewRequest{}, err
	}
	fallback, err := enumOf(body.FallbackPolicy, "fallback_policy", "none, name_drop or next_route")
	if err != nil {
		return NewRequest{}, err
	}
	return NewRequest{
		ContactID:        contactID,
		IntroducerUser:   ids.UUID(body.IntroducerUserId),
		RouteType:        string(body.RouteType),
		ThroughContactID: optionalID(body.ThroughContactId),
		InternalReason:   body.InternalReason,
		ValueForTarget:   deref(body.ValueForTarget),
		ForwardableNote:  deref(body.ForwardableNote),
		NoteGeneratedBy:  origin,
		NoteAIGenerated:  body.NoteAiGenerated != nil && *body.NoteAiGenerated,
		FallbackPolicy:   fallback,
		NameDropAllowed:  body.NameDropAllowed != nil && *body.NameDropAllowed,
		DueAt:            h.now().Add(askWindow),
	}, nil
}

// ReplaceIntroRequest keeps withdrawal and a fresh ask atomic.
func (h Handlers) ReplaceIntroRequest(w http.ResponseWriter, r *http.Request, id commonapi.Id) {
	var body contactsapi.IntroRequestReplaceInput
	if !httperr.Decode(w, r, &body) {
		return
	}
	req, err := h.requestInput(body.Request, ids.UUID{})
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	replacement, err := h.store.Replace(r.Context(), ids.UUID(id), body.Reason, body.Version, req)
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	h.writeAsk(w, r, replacement, http.StatusCreated)
}
