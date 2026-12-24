// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package identity

import (
	"net/http"

	openapi_types "github.com/oapi-codegen/runtime/types"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	identityapi "github.com/margince/margince/backend/internal/contracts/identity"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// ListUserSessions implements GET /users/{id}/sessions — a user_admin holder's
// view of another member's live sessions. The service carries the object gate
// and the not-found for an out-of-scope target, so this handler only resolves
// the actor and the id.
func (h Handlers) ListUserSessions(w http.ResponseWriter, r *http.Request, id commonapi.Id) {
	actor, ok := h.actor(w, r)
	if !ok {
		return
	}
	sessions, err := h.svc.ListUserSessions(r.Context(), actor, ids.UserID{UUID: ids.UUID(id)})
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, userSessionList(sessions))
}

// RevokeUserSession implements DELETE /users/{id}/sessions/{sessionId} — a
// user_admin holder ending one of another member's sessions.
func (h Handlers) RevokeUserSession(w http.ResponseWriter, r *http.Request, id commonapi.Id, sessionID openapi_types.UUID) {
	actor, ok := h.actor(w, r)
	if !ok {
		return
	}
	if err := h.svc.RevokeUserSession(r.Context(), actor, ids.UserID{UUID: ids.UUID(id)}, ids.UUID(sessionID)); err != nil {
		httperr.Write(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// RemoveUserMfa implements DELETE /users/{id}/mfa: a user_admin holder
// removing a locked-out member's second factor.
func (h Handlers) RemoveUserMfa(w http.ResponseWriter, r *http.Request, id commonapi.Id) {
	actor, ok := h.actor(w, r)
	if !ok {
		return
	}
	if err := h.svc.RemoveMemberMFA(r.Context(), actor, ids.UserID{UUID: ids.UUID(id)}); err != nil {
		httperr.Write(w, r, archivedRoleRefusal(err))
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func userSessionList(sessions []UserSession) identityapi.UserSessionList {
	out := identityapi.UserSessionList{Sessions: make([]identityapi.UserSession, 0, len(sessions))}
	for _, s := range sessions {
		out.Sessions = append(out.Sessions, identityapi.UserSession{
			Id:           openapi_types.UUID(s.ID),
			UserAgent:    s.UserAgent,
			SignedInAt:   s.SignedInAt,
			LastActiveAt: s.LastActiveAt,
		})
	}
	return out
}
