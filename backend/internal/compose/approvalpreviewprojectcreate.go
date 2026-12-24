// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"context"
	"maps"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	projectsapi "github.com/margince/margince/backend/internal/contracts/projects"
	"github.com/margince/margince/backend/internal/modules/agents"
	"github.com/margince/margince/backend/internal/modules/projects"
)

func projectCreationRequest(approval commonapi.Approval) (projects.CreateProjectInput, error) {
	req, tool, err := creationRequest[projectsapi.CreateProjectRequest](approval, string(recordTypeProject))
	if err != nil {
		return projects.CreateProjectInput{}, err
	}
	if tool {
		req.Source = agents.ToolSource
	}
	return projects.ProjectCreationInput(req)
}

func (r approvalPreviewReader) projectCreationPreview(ctx context.Context, approval commonapi.Approval, out *commonapi.ApprovalPreview) (*commonapi.ApprovalPreview, error) {
	in, err := projectCreationRequest(approval)
	if previewUnavailable(err) {
		return out, nil
	}
	if err != nil {
		return nil, err
	}
	creator, err := r.creationAuthority(ctx, approval)
	if previewUnavailable(err) {
		return out, nil
	}
	if err != nil {
		return nil, err
	}
	plan, err := ProjectsStoreOver(r.db).PreviewProjectCreationForActor(ctx, in, creator)
	if previewUnavailable(err) {
		return out, nil
	}
	if err != nil {
		return nil, err
	}
	details, err := r.projectCreationDetails(ctx, plan)
	if previewUnavailable(err) {
		return out, nil
	}
	if err != nil {
		return nil, err
	}
	out.Details, out.Effects, out.State = &details, &[]string{"create_project_record", "assign_project_key"}, previewReadyState
	return out, r.currentEvidence(ctx, approval, out)
}

func (r approvalPreviewReader) projectCreationDetails(ctx context.Context, in projects.CreateProjectInput) ([]commonapi.ApprovalPreviewDetail, error) {
	fields := map[string]any{
		previewFieldName: in.Name, refColCompany: in.CompanyID, bulkParamOwner: in.OwnerID,
		descriptionField: in.Description, previewFieldStartedAt: in.StartedAt, previewFieldTargetEndDate: in.TargetEndDate,
		fieldPhase: in.StartPhase(), fieldSource: in.Source, previewFieldSourceSystem: in.SourceSystem,
		previewFieldSourceAuthorID: in.Author.AuthorID, previewFieldSourceAuthorName: in.Author.AuthorName,
		"key": in.Key, dealIDField: in.DealID,
	}
	maps.Copy(fields, in.CustomFields)
	return r.creationFieldDetails(ctx, string(recordTypeProject), fields)
}
