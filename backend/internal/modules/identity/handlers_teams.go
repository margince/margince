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

// CreateTeam implements POST /teams.
func (h Handlers) CreateTeam(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.actingFor(w, r)
	if !ok {
		return
	}
	var req identityapi.CreateTeamRequest
	if !httperr.Decode(w, r, &req) {
		return
	}
	team, err := h.svc.CreateTeam(r.Context(), actor, req.Name)
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusCreated, wireAdminTeam(team))
}

// UpdateTeam implements PATCH /teams/{id}.
func (h Handlers) UpdateTeam(w http.ResponseWriter, r *http.Request, id commonapi.Id) {
	actor, ok := h.actingFor(w, r)
	if !ok {
		return
	}
	var req identityapi.UpdateTeamRequest
	if !httperr.Decode(w, r, &req) {
		return
	}
	team, err := h.svc.UpdateTeam(r.Context(), actor, ids.UUID(id), UpdateTeamInput{Name: req.Name, Archived: req.Archived})
	if err != nil {
		httperr.Write(w, r, teamMembershipRefusal(err))
		return
	}
	httperr.WriteJSON(w, http.StatusOK, wireAdminTeam(team))
}

// AddTeamMember implements PUT /teams/{id}/members/{userId}.
func (h Handlers) AddTeamMember(w http.ResponseWriter, r *http.Request, id commonapi.Id, userID openapi_types.UUID) {
	h.setTeamMember(w, r, id, userID, true)
}

// RemoveTeamMember implements DELETE /teams/{id}/members/{userId}.
func (h Handlers) RemoveTeamMember(w http.ResponseWriter, r *http.Request, id commonapi.Id, userID openapi_types.UUID) {
	h.setTeamMember(w, r, id, userID, false)
}

func (h Handlers) setTeamMember(w http.ResponseWriter, r *http.Request, id commonapi.Id, userID openapi_types.UUID, on bool) {
	actor, ok := h.actingFor(w, r)
	if !ok {
		return
	}
	if err := h.svc.SetTeamMember(r.Context(), actor, ids.UUID(id), ids.UUID(userID), on); err != nil {
		httperr.Write(w, r, teamMembershipRefusal(err))
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// PreviewAccess answers what a seat with this role and these teams would see.
//
// A GET, and the method carries meaning: the seat ceiling is method-based, so a
// read wearing POST was refused to a read-seat admin — a read, denied to the
// seat whose whole purpose is reading. The role and teams ride the query for
// that reason rather than a body.
func (h Handlers) PreviewAccess(w http.ResponseWriter, r *http.Request, params identityapi.PreviewAccessParams) {
	actor, ok := h.actor(w, r)
	if !ok {
		return
	}
	var teams []ids.UUID
	if params.TeamIds != nil {
		for _, t := range *params.TeamIds {
			teams = append(teams, ids.UUID(t))
		}
	}
	access, err := h.svc.PreviewAccess(r.Context(), actor, string(params.Role), teams)
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, wireAccess(access))
}

// GetUserAccess implements GET /users/{id}/access.
func (h Handlers) GetUserAccess(w http.ResponseWriter, r *http.Request, id commonapi.Id) {
	actor, ok := h.actor(w, r)
	if !ok {
		return
	}
	access, err := h.svc.UserAccess(r.Context(), actor, ids.From[ids.UserKind](ids.UUID(id)))
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, wireAccess(access))
}

// wireAdminTeam maps a team the admin surface wrote; archived_at rides along
// because the admin list is the one place an archived team is still shown.
func wireAdminTeam(t Team) identityapi.Team {
	out := identityapi.Team{Id: openapi_types.UUID(t.ID), Name: t.Name}
	if t.ArchivedAt != nil {
		out.ArchivedAt = t.ArchivedAt
	}
	return out
}

// wireAccess maps the evaluated policy onto the contract. identity_read is
// the one fact the role document does not carry: customer identity is
// workspace-readable for every seat (platform/auth/tableclass.go).
func wireAccess(a Access) identityapi.AccessPreview {
	objects := make(map[string]struct {
		Create bool `json:"create"`
		Delete bool `json:"delete"`
		Read   bool `json:"read"`
		Update bool `json:"update"`
	}, len(a.Permissions.Objects))
	for object, g := range a.Permissions.Objects {
		objects[object] = struct {
			Create bool `json:"create"`
			Delete bool `json:"delete"`
			Read   bool `json:"read"`
			Update bool `json:"update"`
		}{Create: g.Create, Delete: g.Delete, Read: g.Read, Update: g.Update}
	}
	masks := make([]struct {
		Condition identityapi.AccessPreviewFieldMasksCondition `json:"condition"`
		Field     string                                       `json:"field"`
		Object    string                                       `json:"object"`
	}, 0, len(a.Permissions.FieldMasks))
	for _, m := range a.Permissions.FieldMasks {
		masks = append(masks, struct {
			Condition identityapi.AccessPreviewFieldMasksCondition `json:"condition"`
			Field     string                                       `json:"field"`
			Object    string                                       `json:"object"`
		}{Condition: identityapi.AccessPreviewFieldMasksCondition(m.Condition), Field: m.Field, Object: m.Object})
	}
	teams := make([]identityapi.Team, 0, len(a.Teams))
	for _, t := range a.Teams {
		teams = append(teams, wireTeam(t))
	}
	identityRead := identityapi.AccessPreviewIdentityReadWorkspace
	var memberStatus *identityapi.AccessPreviewMemberStatus
	if a.MemberStatus != "" {
		status := identityapi.AccessPreviewMemberStatus(a.MemberStatus)
		memberStatus = &status
	}
	return identityapi.AccessPreview{
		Role:         a.Role,
		MemberStatus: memberStatus,
		RowScope:     accessPreviewRowScope(a.Permissions.RowScope),
		IdentityRead: &identityRead,
		Objects:      objects,
		FieldMasks:   masks,
		Teams:        teams,
	}
}

// teamMembershipRefusal names the refusal a non-admin gets for changing who is
// on a team, so a client can say why the grant they hold was not enough.
func teamMembershipRefusal(err error) error {
	return refuseAs(err, errTeamMembershipRequiresAdmin, http.StatusForbidden, "team_membership_requires_admin",
		"only an admin changes who is on a team, or archives or restores one; you may create and rename teams")
}
