// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"encoding/json"
	"strings"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

const previewFieldBillingModel = "billing_model"

func commercialChanges(approval commonapi.Approval) (map[string]json.RawMessage, bool, error) {
	switch approval.Kind {
	case operationMergeTags, operationSetUpPartner, toolArchiveRecord, operationEmitFlowEvent, toolCreateRecord, singleRelinkTool, operationRelinkActivities, operationRelinkThread, operationPromoteLead, operationDemoteLead, operationSendMessage, operationInviteMeeting, operationBookMeeting, enrichProposalKind, operationDisqualifyLead, previewSendEmail, previewSendCompanyEmail, previewAdvanceDeal, previewProgressDeal, operationAdvanceProjectPhase, toolUpdateRecord, "assign_owner", lifecycleProposalKind, deals.DealChangeProposalKind:
	default:
		return nil, false, nil
	}
	if approval.ProposedChange == nil {
		return nil, true, nil
	}
	args, err := commercialArguments(approval)
	if err != nil {
		return nil, true, err
	}
	changes, err := commercialChangesOf(approval.Kind, args)
	return changes, true, err
}

// commercialChangesOf maps the arguments of a previewed kind to the fields it would change.
func commercialChangesOf(kind string, args map[string]json.RawMessage) (map[string]json.RawMessage, error) {
	switch kind {
	case operationDisqualifyLead:
		return map[string]json.RawMessage{previewFieldStatus: json.RawMessage(`"disqualified"`)}, nil
	case operationMergeTags, operationSetUpPartner, toolArchiveRecord, operationEmitFlowEvent, toolCreateRecord, singleRelinkTool, operationRelinkActivities, operationRelinkThread, operationPromoteLead, operationDemoteLead, operationSendMessage, operationInviteMeeting, operationBookMeeting, enrichProposalKind, previewSendEmail, previewSendCompanyEmail:
		return map[string]json.RawMessage{}, nil
	case previewAdvanceDeal, previewProgressDeal:
		changes := map[string]json.RawMessage{fieldStageID: args["to_stage_id"]}
		keys := []string{"work_starts_on", "billing_months", previewFieldBillingModel, "confirmed_billing_total_minor", "won_without_contract_reason", "won_without_contract_detail", previewFieldLostReason, "lost_reason_code", bulkParamNote}
		for _, key := range keys {
			if value, ok := args[key]; ok {
				changes[key] = value
			}
		}
		return changes, nil
	case operationAdvanceProjectPhase:
		return map[string]json.RawMessage{fieldPhase: args["to_phase"]}, nil
	case lifecycleProposalKind:
		return map[string]json.RawMessage{previewFieldStatus: args["proposed_lifecycle"]}, nil
	case deals.DealChangeProposalKind:
		if _, stage := args["to_stage_id"]; stage {
			return map[string]json.RawMessage{fieldStageID: args["to_stage_id"]}, nil
		}
		changes := map[string]json.RawMessage{acceptFieldAmountMinor: args["amount_minor"]}
		if currency, ok := args["currency"]; ok {
			changes["currency"] = currency
		}
		return changes, nil
	case "assign_owner":
		owner, present := args[bulkParamOwner]
		if !present {
			return nil, apperrors.ErrInvalidArgument
		}
		return map[string]json.RawMessage{bulkParamOwner: owner}, nil
	default:
		if fields, ok := args["fields"]; ok {
			args = nil
			if err := json.Unmarshal(fields, &args); err != nil {
				return nil, apperrors.ErrInvalidArgument
			}
		}
		return args, nil
	}
}

func commercialArguments(approval commonapi.Approval) (map[string]json.RawMessage, error) {
	raw, err := json.Marshal(approval.ProposedChange)
	if err != nil {
		return nil, err
	}
	var args map[string]json.RawMessage
	if err := json.Unmarshal(raw, &args); err != nil {
		return nil, apperrors.ErrInvalidArgument
	}
	if _, rest := args["operation"]; rest {
		body := args["body"]
		args = nil
		if err := json.Unmarshal(body, &args); err != nil {
			return nil, apperrors.ErrInvalidArgument
		}
	}
	return args, nil
}

func commercialRequest[T any](approval commonapi.Approval) (T, error) {
	var empty T
	args, err := commercialArguments(approval)
	if err != nil {
		return empty, err
	}
	raw, err := json.Marshal(args)
	if err != nil {
		return empty, err
	}
	return commandBody[T](raw)
}

func previewRouteMatches(args map[string]any, tool, recordType string, id ids.UUID, method string) bool {
	operation, valid := args["operation"].(string)
	if !valid {
		return false
	}
	path, valid := args["path"].(string)
	if !valid {
		return false
	}
	for route, policy := range agentPolicies {
		if policy.Op == operation && policy.Tool == tool && string(policy.RecordType) == recordType && strings.ReplaceAll(route, "{id}", id.String()) == method+" "+path {
			return true
		}
	}
	return false
}
