// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package projects

// The project transport: wire concerns only — decode, map to a store
// input, map the store's typed errors onto the codes the contract names.

import (
	"net/http"
	"strings"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	projectsapi "github.com/margince/margince/backend/internal/contracts/projects"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/provenance"
	"github.com/margince/margince/backend/internal/shared/kernel/values"
)

// ListProjects serves the cursor-paginated project list.
func (h Handlers) ListProjects(w http.ResponseWriter, r *http.Request, params projectsapi.ListProjectsParams) {
	in := ListProjectsInput{
		Cursor:          params.Cursor,
		Offset:          params.Offset,
		Limit:           params.Limit,
		Query:           params.Q,
		Key:             params.Key,
		IncludeArchived: params.IncludeArchived != nil && *params.IncludeArchived,
		Sort:            params.Sort,
		CustomFilters:   httperr.CustomFieldFilters(r),
	}
	in.CompanyID = idArg[ids.CompanyKind](params.CompanyId)
	in.OwnerID = idArg[ids.UserKind](params.OwnerId)
	in.OwnerTeamID = idArg[ids.TeamKind](params.OwnerTeamId)
	in.Unassigned = params.Unassigned
	if params.Phase != nil {
		phase := string(*params.Phase)
		in.Phase = &phase
	}

	projects, page, err := h.store.ListProjects(r.Context(), in)
	if err != nil {
		writeStoreErr(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, projectsapi.ProjectListResponse{Data: projects, Page: page.PageInfo()})
}

// CreateProject opens a body of work on a company.
func (h Handlers) CreateProject(w http.ResponseWriter, r *http.Request, _ projectsapi.CreateProjectParams) {
	var req projectsapi.CreateProjectRequest
	if !httperr.Decode(w, r, &req) {
		return
	}
	// A declared importer (auth.DeclaredImporter) may stamp the reserved
	// mirror: namespace; everyone else, an agent carrying that human's
	// grants included, gets the closed door.
	mapInput := ProjectCreationInput
	if auth.DeclaredImporter(r.Context()) {
		mapInput = projectCreateInputFromImporter
	}
	in, err := mapInput(req)
	if err != nil {
		writeStoreErr(w, r, err)
		return
	}

	project, err := h.store.CreateProject(r.Context(), in)
	if err != nil {
		writeStoreErr(w, r, err)
		return
	}
	w.Header().Set("Location", "/v1/projects/"+project.Id.String())
	httperr.WriteJSON(w, http.StatusCreated, project)
}

// GetProject serves one project, archived rows included.
func (h Handlers) GetProject(w http.ResponseWriter, r *http.Request, id commonapi.Id) {
	project, err := h.store.GetProject(r.Context(), pathID[ids.ProjectKind](id), storekit.IncludeArchived)
	if err != nil {
		writeStoreErr(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, project)
}

// UpdateProject applies a partial update behind If-Match. Phase is not
// settable here — see AdvanceProjectPhase.
func (h Handlers) UpdateProject(w http.ResponseWriter, r *http.Request, id commonapi.Id, _ projectsapi.UpdateProjectParams) {
	ifVersion, ok := httperr.IfMatchVersion(w, r)
	if !ok {
		return
	}
	var req projectsapi.UpdateProjectRequest
	if !httperr.DecodeClaiming(w, r, &req, claimCallerChosenKey) {
		return
	}

	in, err := projectUpdateInput(req, ifVersion)
	if err != nil {
		writeStoreErr(w, r, err)
		return
	}
	in.Clear = httperr.ClearedFields(r)

	project, err := h.store.UpdateProject(r.Context(), pathID[ids.ProjectKind](id), in)
	if err != nil {
		writeStoreErr(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, project)
}

// AdvanceProjectPhase is the phase-move verb. It is a separate operation
// from update precisely so the transition, its history row and its
// first-class event are written together.
func (h Handlers) AdvanceProjectPhase(w http.ResponseWriter, r *http.Request, id commonapi.Id, _ projectsapi.AdvanceProjectPhaseParams) {
	ifVersion, ok := httperr.IfMatchVersion(w, r)
	if !ok {
		return
	}
	var req projectsapi.AdvanceProjectPhaseRequest
	if !httperr.Decode(w, r, &req) {
		return
	}

	project, err := h.store.AdvanceProjectPhase(r.Context(), pathID[ids.ProjectKind](id), AdvanceProjectPhaseInput{
		ToPhase:   string(req.ToPhase),
		Reason:    req.Reason,
		IfVersion: ifVersion,
	})
	if err != nil {
		writeStoreErr(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, project)
}

// TransferProjectOwnership is the bulk owner handover. The store answers a
// count and nothing else, so the wire carries a count and nothing else: a
// caller is never told which of the from-owner's projects were outside
// their write authority.
func (h Handlers) TransferProjectOwnership(w http.ResponseWriter, r *http.Request, _ projectsapi.TransferProjectOwnershipParams) {
	var req projectsapi.TransferProjectOwnershipRequest
	if !httperr.Decode(w, r, &req) {
		return
	}
	in, err := projectTransferInput(req)
	if err != nil {
		writeStoreErr(w, r, err)
		return
	}
	moved, err := h.store.TransferProjectOwnership(r.Context(), in)
	if err != nil {
		writeStoreErr(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, projectsapi.TransferProjectOwnershipResult{Transferred: moved})
}

// projectTransferInput maps the handover body onto the store input. Both ids
// are required: an omitted one decodes to the zero UUID, which would read as
// "no such user" instead of "you named none".
func projectTransferInput(req projectsapi.TransferProjectOwnershipRequest) (TransferProjectOwnershipInput, error) {
	if err := requireBodyID("from_owner_id", req.FromOwnerId); err != nil {
		return TransferProjectOwnershipInput{}, err
	}
	if err := requireBodyID("to_owner_id", req.ToOwnerId); err != nil {
		return TransferProjectOwnershipInput{}, err
	}
	return TransferProjectOwnershipInput{
		FromOwnerID: ids.From[ids.UserKind](ids.UUID(req.FromOwnerId)),
		ToOwnerID:   ids.From[ids.UserKind](ids.UUID(req.ToOwnerId)),
	}, nil
}

// ArchiveProject ends the grouping without ending what it grouped.
func (h Handlers) ArchiveProject(w http.ResponseWriter, r *http.Request, id commonapi.Id, _ projectsapi.ArchiveProjectParams) {
	ifVersion, ok := httperr.IfMatchVersion(w, r)
	if !ok {
		return
	}
	if _, err := h.store.ArchiveProject(r.Context(), pathID[ids.ProjectKind](id), ifVersion); err != nil {
		writeStoreErr(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ProjectCreationInput keeps ordinary requests from claiming reserved importer source namespaces.
func ProjectCreationInput(req projectsapi.CreateProjectRequest) (CreateProjectInput, error) {
	return projectCreateInputAdmitting(req, false)
}

// Only declared human importers may stamp reserved source namespaces.
// The provider uses the ordinary mapper even when acting for an importer.
func projectCreateInputFromImporter(req projectsapi.CreateProjectRequest) (CreateProjectInput, error) {
	return projectCreateInputAdmitting(req, true)
}

func projectCreateInputAdmitting(req projectsapi.CreateProjectRequest, importer bool) (CreateProjectInput, error) {
	name, err := projectName(req.Name)
	if err != nil {
		return CreateProjectInput{}, err
	}
	// A project belongs to a company, and the contract makes company_id
	// required — but an absent key decodes to the zero UUID, which reaches
	// EnsureLinkTarget and comes back as a bare not-found naming no argument.
	if err := requireBodyID("company_id", req.CompanyId); err != nil {
		return CreateProjectInput{}, err
	}
	// The other three record wires have refused a forged provenance since the
	// namespace existed; this one never did, so a caller could spell the
	// importer's namespace on a project and have the trust ladder read it back
	// as captured history.
	source, err := httperr.RequireNonBlank("source", req.Source)
	if err != nil {
		return CreateProjectInput{}, err
	}
	req.Source = source
	if err := provenance.RefuseWireAdmitting(req.Source, req.SourceSystem, importer); err != nil {
		return CreateProjectInput{}, err
	}
	if err := provenance.AdmitRecordSource(req.Source); err != nil {
		return CreateProjectInput{}, err
	}
	author, err := storekit.AdmitSourceAuthor(req.SourceAuthorId, req.SourceAuthorName, req.SourceSystem, importer)
	if err != nil {
		return CreateProjectInput{}, err
	}
	if err := provenance.AdmitSourceID(req.SourceSystem, req.SourceId); err != nil {
		return CreateProjectInput{}, err
	}
	in := CreateProjectInput{
		Name:         name,
		CompanyID:    pathID[ids.CompanyKind](req.CompanyId),
		OwnerID:      idArg[ids.UserKind](req.OwnerId),
		Key:          req.Key,
		DealID:       idArg[ids.DealKind](req.DealId),
		Description:  req.Description,
		Source:       req.Source,
		SourceSystem: req.SourceSystem,
		SourceID:     req.SourceId,
		Author:       author,
		CustomFields: req.AdditionalProperties,
	}
	if req.StartedAt != nil {
		in.StartedAt = &req.StartedAt.Time
	}
	if req.TargetEndDate != nil {
		in.TargetEndDate = &req.TargetEndDate.Time
	}
	if req.Phase != nil {
		in.Phase = string(*req.Phase)
	}
	return in, nil
}

// GetProjectKeyPreview answers the key a create of this name would mint.
func (h Handlers) GetProjectKeyPreview(w http.ResponseWriter, r *http.Request, params projectsapi.GetProjectKeyPreviewParams) {
	name, err := projectName(params.Name)
	if err != nil {
		writeStoreErr(w, r, err)
		return
	}
	key, err := h.store.PreviewProjectKey(r.Context(), name)
	if err != nil {
		writeStoreErr(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, projectsapi.ProjectKeyPreview{Key: key})
}

// projectName is the rule both write paths carry: a name of spaces is not a
// name. It satisfies "required" on the wire and then reads as blank on every
// screen that shows it. The column is a bare NOT NULL, so nothing below this
// catches it. Stored trimmed, so what was accepted is what is shown. The
// length is the column's label limit, refused here so it is not a write fault.
func projectName(raw string) (string, error) {
	name := strings.TrimSpace(raw)
	if name == "" {
		return "", &RequiredFieldError{Field: projectNameField}
	}
	if err := httperr.RequireWithin(projectNameField, name, values.TextLabelCharacters); err != nil {
		return "", err
	}
	return name, nil
}

func projectUpdateInput(req projectsapi.UpdateProjectRequest, ifVersion *int64) (UpdateProjectInput, error) {
	// A PATCH that omits the name leaves it alone; one that sends a name is
	// held to the same rule create is, or the refusal would depend on which
	// verb happened to write the blank.
	if req.Name != nil {
		name, err := projectName(*req.Name)
		if err != nil {
			return UpdateProjectInput{}, err
		}
		req.Name = &name
	}
	if err := refuseCallerChosenKey(req.AdditionalProperties); err != nil {
		return UpdateProjectInput{}, err
	}
	in := UpdateProjectInput{
		Name:         req.Name,
		Description:  req.Description,
		OwnerID:      idArg[ids.UserKind](req.OwnerId),
		IfVersion:    ifVersion,
		CustomFields: req.AdditionalProperties,
	}
	if req.StartedAt != nil {
		in.StartedAt = &req.StartedAt.Time
	}
	if req.TargetEndDate != nil {
		in.TargetEndDate = &req.TargetEndDate.Time
	}
	if req.EndedAt != nil {
		in.EndedAt = &req.EndedAt.Time
	}
	return in, nil
}

// claimCallerChosenKey answers 422 read_only to a `key` on update, in place of
// the unknown-field refusal any other stranger to the contract gets. The key is
// chosen on create only, so mail already sent with it keeps filing.
func claimCallerChosenKey(key string) error {
	if key != projectKeyField {
		return nil
	}
	return httperr.Validation(projectKeyField, "read_only",
		"a project's key is set when the project is created and cannot be changed")
}

// refuseCallerChosenKey is claimCallerChosenKey for an update body that was
// decoded without the claim.
func refuseCallerChosenKey(extra map[string]any) error {
	if _, sent := extra[projectKeyField]; !sent {
		return nil
	}
	return claimCallerChosenKey(projectKeyField)
}
