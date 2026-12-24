// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"context"
	"time"

	"github.com/margince/margince/backend/internal/compose/importrecords"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/modules/migration"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/occurredday"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

func (r approvalPreviewReader) importCreationDetails(ctx, execCtx context.Context, writer *csvWriters, row migration.Row, typed map[string]any, actor principal.Principal) ([]commonapi.ApprovalPreviewDetail, []string, error) {
	fields := textFields(row.Fields)
	switch writer.object {
	case migration.ObjectCompany, migration.ObjectContact, migration.ObjectLead:
		return r.importPartyDetails(ctx, execCtx, writer, row, fields, typed, actor)
	case migration.ObjectDeal:
		return r.importDealDetails(ctx, writer, row, typed, actor)
	case migration.ObjectActivity:
		return r.importActivityDetails(ctx, execCtx, writer, row, typed)
	case migration.ObjectProject:
		in, err := importrecords.ProjectPreview(ctx, ProjectsStoreOver(r.db), writer.cols.records, fields, typed, writer.sourceSystem, actor)
		if err != nil {
			return nil, nil, err
		}
		details, err := r.projectCreationDetails(ctx, in)
		return details, []string{"create_project_record", "assign_project_key"}, err
	case migration.ObjectProduct:
		plan, err := r.deals.PreviewProductCreation(ctx, importrecords.ProductBirth(fields, typed))
		if err != nil {
			return nil, nil, err
		}
		details, err := r.productCreationDetails(ctx, plan)
		return details, []string{"create_product_record"}, err
	default:
		return nil, nil, apperrors.ErrInvalidArgument
	}
}

// importPartyDetails previews an imported company, contact or lead through the
// contacts writer's own creation plan, as the bulk import would write it.
func (r approvalPreviewReader) importPartyDetails(ctx, execCtx context.Context, writer *csvWriters, row migration.Row, fields map[string]string, typed map[string]any, actor principal.Principal) ([]commonapi.ApprovalPreviewDetail, []string, error) {
	source := writer.provenanceOf(row.ExternalID)
	switch writer.object {
	case migration.ObjectCompany:
		in := companyCreateFrom(fields, typed, writer.sourceSystem, source)
		if err := writer.resolveSourceAuthor(execCtx, &in.Author); err != nil {
			return nil, nil, err
		}
		plan, err := writer.contacts.PreviewCompanyCreationForActor(contacts.WithBulkWrite(ctx), in, actor)
		if err != nil {
			return nil, nil, err
		}
		return r.companyCreationDetails(ctx, plan)
	case migration.ObjectContact:
		in := contactCreateFrom(fields, typed, writer.sourceSystem, source)
		if err := writer.resolveSourceAuthor(execCtx, &in.Author); err != nil {
			return nil, nil, err
		}
		plan, err := writer.contacts.PreviewContactCreationForActor(contacts.WithBulkWrite(ctx), in, actor)
		if err != nil {
			return nil, nil, err
		}
		return r.contactCreationDetails(ctx, plan)
	default:
		in := leadCreateFrom(fields, typed, writer.sourceSystem, row.ExternalID, source)
		if err := writer.resolveSourceAuthor(execCtx, &in.Author); err != nil {
			return nil, nil, err
		}
		plan, err := writer.contacts.PreviewLeadCreationForActor(contacts.WithBulkWrite(ctx), in, actor)
		if err != nil {
			return nil, nil, err
		}
		return r.leadCreationDetails(ctx, plan)
	}
}

func (r approvalPreviewReader) importActivityDetails(ctx, execCtx context.Context, writer *csvWriters, row migration.Row, typed map[string]any) ([]commonapi.ApprovalPreviewDetail, []string, error) {
	in, why := writer.activityBirthOf(row, typed)
	if why.Code != "" {
		return nil, nil, apperrors.ErrInvalidArgument
	}
	owner := in.Author.AuthorID
	if err := writer.resolveSourceAuthor(execCtx, &in.Author); err != nil {
		return nil, nil, err
	}
	if owner != nil {
		in.Author.AuthorID = owner
	}
	fields := map[string]any{
		previewFieldKind: in.Kind, activityTargetSubject: in.Subject, activityTargetBody: in.Body, activityTargetOccurredAt: previewOccurredAt(in),
		"direction": in.Direction, "duration_seconds": in.DurationSeconds, activityTargetMeetingStatus: in.MeetingStatus,
		fieldSource: in.Source, previewFieldSourceSystem: in.SourceSystem,
		previewFieldSourceAuthorID: in.Author.AuthorID, previewFieldSourceAuthorName: in.Author.AuthorName,
	}
	details, err := r.creationFieldDetails(ctx, "activity", fields)
	if err != nil {
		return nil, nil, err
	}
	for _, link := range in.Links {
		value, err := r.referenceValue(ctx, link.EntityType+"_id", link.EntityID.String())
		if err != nil {
			return nil, nil, err
		}
		details = append(details, commonapi.ApprovalPreviewDetail{Field: link.EntityType + "_id", Value: value})
	}
	return details, []string{"create_activity_record"}, nil
}

func (r approvalPreviewReader) importDealDetails(ctx context.Context, writer *csvWriters, row migration.Row, typed map[string]any, actor principal.Principal) ([]commonapi.ApprovalPreviewDetail, []string, error) {
	in, terminal := writer.dealBirthOf(row, typed)
	plan, err := writer.deals.PreviewImportDealCreationForActor(ctx, in.Deal, actor, terminal)
	if err != nil {
		return nil, nil, err
	}
	details, err := r.dealCreationDetails(ctx, plan)
	if err != nil {
		return nil, nil, err
	}
	effects := []string{"create_deal_record"}
	if terminal != nil {
		fields := map[string]any{previewFieldClosedAt: terminal.ClosedAt, previewFieldLostReason: terminal.LostReason}
		choice, problem := writer.dealStages.resolve(textFields(row.Fields)[dealTargetPipeline], textFields(row.Fields)[dealTargetStage])
		if problem == nil && choice.semantic == commonapi.StageSemanticWon {
			fields["won_without_contract_reason"] = importedWinReason
		}
		closed, err := r.creationFieldDetails(ctx, "deal", fields)
		if err != nil {
			return nil, nil, err
		}
		details = append(details, closed...)
		effects = append(effects, "import_close_deal")
	}
	return details, effects, nil
}

// previewOccurredAt is the activity's time as the preview shows it. A day
// entry shows its date, so the reviewer never reads the anchor as a time.
func previewOccurredAt(in activities.LogActivityInput) string {
	switch {
	case in.OccurredAt == nil:
		return ""
	case occurredday.IsDay(in.OccurredPrecision):
		return in.OccurredAt.Format(time.DateOnly)
	}
	return in.OccurredAt.Format(time.RFC3339Nano)
}
