// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package identity

// The three /passports operations, split out of handlers.go when it outgrew the
// file cap: mint, list, revoke — one credential's whole HTTP lifecycle, and the
// only handlers in this module that speak about passports rather than sessions.

import (
	"errors"
	"net/http"
	"time"

	openapi_types "github.com/oapi-codegen/runtime/types"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	identityapi "github.com/margince/margince/backend/internal/contracts/identity"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// IssuePassport implements (POST /passports): the session user mints an
// agent bearer token bound to their OWN identity — on_behalf_of is never
// a request field, so a passport cannot outreach its issuer by
// construction.
func (h Handlers) IssuePassport(w http.ResponseWriter, r *http.Request) {
	id, ok := identityFrom(r.Context())
	if !ok {
		httperr.Unauthorized(w, r, "passports are minted by a signed-in human, not an agent")
		return
	}
	var req identityapi.IssuePassportRequest
	if !httperr.Decode(w, r, &req) {
		return
	}

	in := IssuePassportInput{Label: req.Label}
	if req.Areas != nil {
		areas, err := h.requestedAreas(r.Context(), *req.Areas)
		if err != nil {
			writePassportRefusal(w, r, err)
			return
		}
		in.Areas = areas
	}
	for _, sc := range req.Scopes {
		in.Scopes = append(in.Scopes, string(sc))
	}
	if req.TtlHours != nil {
		ttl := time.Duration(*req.TtlHours) * time.Hour
		in.TTL = &ttl
	}

	issued, err := h.svc.IssuePassport(r.Context(), id, in)
	if errors.Is(err, errMintingSessionEnded) {
		httperr.Unauthorized(w, r, "your session ended before the passport was saved; sign in again")
		return
	}
	if err != nil {
		if badScope, ok := errors.AsType[*InvalidScopeError](err); ok {
			httperr.Write(w, r, httperr.Validation("scopes", "invalid_scope", badScope.Error()))
			return
		}
		if badField, ok := errors.AsType[*InvalidPassportFieldError](err); ok {
			httperr.Write(w, r, httperr.Validation(badField.Field, badField.Code, badField.Message))
			return
		}
		httperr.Write(w, r, archivedRoleRefusal(err))
		return
	}
	httperr.WriteJSON(w, http.StatusCreated, identityapi.IssuePassportResponse{
		PassportId: openapi_types.UUID(issued.ID.UUID),
		Token:      issued.Token,
		Scopes:     issued.Scopes,
		OnBehalfOf: openapi_types.UUID(id.UserID.UUID),
		ExpiresAt:  issued.ExpiresAt,
	})
}

// ListPassports implements (GET /passports): passport metadata for the
// Settings list. Tokens are never re-disclosed. agent_id answers as absent
// because nothing stores it (the A1/local path has no agent-connection table).
//
// `connection` is the field that tells the two kinds of row apart — a passport
// the human minted directly, and the credential a client received after the
// human granted it consent — and it is absent, not empty, on the former.
// Settings reads its presence
// rather than the `oauth:` label prefix, which is display text a human could
// equally type.
func (h Handlers) ListPassports(w http.ResponseWriter, r *http.Request) {
	identity, ok := identityFrom(r.Context())
	if !ok {
		httperr.Unauthorized(w, r, "passports are listed by a signed-in human")
		return
	}
	rows, err := h.svc.ListPassports(r.Context(), identity)
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	now := time.Now()
	usage := h.liveUsage(r.Context(), rows, identity.Roles, now)
	data := make([]identityapi.PassportSummary, 0, len(rows))
	for _, p := range rows {
		summary := passportSummary(p)
		if u, ok := usage[p.UsageSubject()]; ok && p.live(now) {
			wire := toAgentUsage(u)
			summary.Usage = &wire
		}
		data = append(data, summary)
	}
	apiBase := ""
	if h.agentAPIBase != nil {
		apiBase = h.agentAPIBase(r)
	}
	// api_base_url may be this request's own Host, which a shared cache must not replay.
	w.Header().Set("Cache-Control", "no-store")
	httperr.WriteJSON(w, http.StatusOK, struct {
		Data           []identityapi.PassportSummary `json:"data"`
		APIBaseURL     string                        `json:"api_base_url"`
		ReachableAreas []identityapi.WorkArea        `json:"reachable_areas"`
	}{Data: data, APIBaseURL: apiBase, ReachableAreas: h.reachable(r.Context())})
}

// passportSummary is the store row as the wire carries it. A function rather
// than a loop body because every one of its branches is a decision the contract
// takes a position on — an absent label reads as "", an absent connection is
// OMITTED rather than null, and a connection with no recorded provenance omits
// that too instead of naming a zero uuid — and each is worth stating as its own
// case rather than proving through a database.
func passportSummary(p PassportRow) identityapi.PassportSummary {
	grantedBy := openapi_types.UUID(p.GrantedBy.UUID)
	summary := identityapi.PassportSummary{
		Id:         openapi_types.UUID(p.ID.UUID),
		Scopes:     p.Scopes,
		Areas:      areasToWire(p.Areas),
		CreatedAt:  p.CreatedAt,
		GrantedBy:  &grantedBy,
		ExpiresAt:  &p.ExpiresAt,
		RevokedAt:  p.RevokedAt,
		AppBound:   &p.AppBound,
		LastUsedAt: p.LastUsedAt,
	}
	// A passport may carry no label at all (the column is nullable); the wire
	// field is a required string, so NULL becomes "" rather than failing.
	if p.Label != nil {
		summary.Label = *p.Label
	}
	c := p.Connection
	if c == nil {
		return summary
	}
	summary.Connection = &identityapi.PassportConnection{
		ClientId:    c.ClientID,
		ClientName:  c.ClientName,
		ConnectedAt: c.ConnectedAt,
		Renewable:   c.Renewable,
	}
	return summary
}

// RevokePassport implements (DELETE /passports/{id}): the kill switch.
func (h Handlers) RevokePassport(w http.ResponseWriter, r *http.Request, id commonapi.Id) {
	identity, ok := identityFrom(r.Context())
	if !ok {
		httperr.Unauthorized(w, r, "passports are revoked by a signed-in human")
		return
	}
	if err := h.svc.RevokePassport(r.Context(), identity, ids.From[ids.PassportKind](ids.UUID(id))); err != nil {
		httperr.Write(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ReleasePassportAppBinding implements (DELETE /passports/{id}/app-binding).
func (h Handlers) ReleasePassportAppBinding(w http.ResponseWriter, r *http.Request, id commonapi.Id) {
	identity, ok := identityFrom(r.Context())
	if !ok {
		httperr.Unauthorized(w, r, "an app binding is released by a signed-in human")
		return
	}
	err := h.svc.ReleaseAppBinding(r.Context(), identity, ids.From[ids.PassportKind](ids.UUID(id)))
	if errors.Is(err, ErrAppBindingLive) {
		httperr.Write(w, r, &httperr.DetailedError{
			Status: http.StatusConflict,
			Code:   "passport_still_live",
			Detail: "This passport is still live. Revoke it first.",
		})
		return
	}
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
