// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
)

func hasTypedProposalDisplay(kind string) bool {
	switch kind {
	case "capture_counterparty", "close_date_correction", "company_name_promotion", "contact_share", "deal_follow_up", "deal_proposal_stage", "edit_access", "employer_change", "fx_rate_proposal", "held_draft", "legal_review_request", "linkedin_match", "mail_share", "ownership_transfer", "site_lead", "task_due_date", "vcard_create", "volume_release":
		return true
	default:
		return false
	}
}

func unsupportedApprovalPreview(out *commonapi.ApprovalPreview) *commonapi.ApprovalPreview {
	out.State = previewUnavailableState
	out.Conflicts = &[]commonapi.ApprovalPreviewConflict{{Kind: "unsupported_approval_kind", BlocksApproval: true, Summary: ""}}
	return out
}
