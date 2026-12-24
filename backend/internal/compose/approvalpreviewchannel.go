// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"context"
	"strings"

	activitiesapi "github.com/margince/margince/backend/internal/contracts/activities"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

type channelPreviewRequest struct {
	activitiesapi.SendMessageRequest
	ActivityID *ids.UUID `json:"activity_id"`
}

func (r approvalPreviewReader) channelPreview(ctx context.Context, approval commonapi.Approval, out *commonapi.ApprovalPreview) (*commonapi.ApprovalPreview, error) {
	out.Version, out.State = 2, previewIncompleteState
	request, in, err := channelMessageRequest(approval)
	if previewUnavailable(err) {
		return out, nil
	}
	if err != nil {
		return nil, err
	}
	anchorID := ids.From[ids.ActivityKind](ids.UUID(*approval.TargetEntityId))
	reply, err := r.activities.PreviewChannelReply(ctx, anchorID)
	if previewUnavailable(err) {
		return out, nil
	}
	if err != nil {
		return nil, err
	}
	linked, err := r.previewLinkedRecords(ctx, reply.Links)
	if previewUnavailable(err) {
		return out, nil
	}
	if err != nil {
		return nil, err
	}
	files, err := r.previewFiles(ctx, request.AttachmentIds)
	if previewUnavailable(err) {
		return out, nil
	}
	if err != nil {
		return nil, err
	}
	contextDetails, err := r.communicationDetails(ctx, communicationPreviewClaim{category: in.Context, purpose: in.ConsentPurpose, marketing: in.MarketingPurpose, reason: in.OperatorReason, evidence: in.Evidence})
	if previewUnavailable(err) {
		return out, nil
	}
	if err != nil {
		return nil, err
	}
	details := []commonapi.ApprovalPreviewDetail{
		previewDetail("channel_provider", reply.Provider),
		previewDetail("channel_account", reply.Recipient.ChannelUserID),
		previewDetail("body", in.Body),
	}
	if reply.Recipient.Username != "" {
		details = append(details, previewDetail("channel_username", reply.Recipient.Username))
	}
	details = append(details, linked...)
	details = append(details, contextDetails...)
	out.Details, out.Files, out.Effects = &details, &files, &[]string{"authorize_channel_reply"}
	out.State = previewReadyState
	return out, r.currentEvidence(ctx, approval, out)
}

func channelMessageRequest(approval commonapi.Approval) (channelPreviewRequest, activities.SendMessageInput, error) {
	request, err := commercialRequest[channelPreviewRequest](approval)
	if previewUnavailable(err) {
		return request, activities.SendMessageInput{}, apperrors.ErrInvalidArgument
	}
	if err != nil {
		return request, activities.SendMessageInput{}, err
	}
	in, err := activities.DecodeSendMessageRequest(request.SendMessageRequest)
	if previewUnavailable(err) {
		return request, activities.SendMessageInput{}, apperrors.ErrInvalidArgument
	}
	if err != nil {
		return request, activities.SendMessageInput{}, err
	}
	if strings.TrimSpace(in.Body) == "" || approval.TargetEntityType == nil || *approval.TargetEntityType != string(recordTypeActivity) || approval.TargetEntityId == nil {
		return request, activities.SendMessageInput{}, apperrors.ErrInvalidArgument
	}
	if request.ActivityID != nil && *request.ActivityID != ids.UUID(*approval.TargetEntityId) {
		return request, activities.SendMessageInput{}, apperrors.ErrInvalidArgument
	}
	return request, in, nil
}
