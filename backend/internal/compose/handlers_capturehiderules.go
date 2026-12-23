// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"net/http"

	openapi_types "github.com/oapi-codegen/runtime/types"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

func hideRuleContract(r capture.HideRule) crmcontracts.HideRule {
	return crmcontracts.HideRule{
		Id: openapi_types.UUID(r.ID), Scope: crmcontracts.HideRuleScope(r.Scope), Value: r.Value, CreatedAt: r.CreatedAt,
	}
}

// ListHideRules answers the caller's standing hide rules.
func (h captureSenderHandlers) ListHideRules(w http.ResponseWriter, r *http.Request) {
	rules, err := capture.NewHideRuleStore(h.db).List(r.Context())
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	out := crmcontracts.HideRuleList{Data: make([]crmcontracts.HideRule, 0, len(rules))}
	for _, rule := range rules {
		out.Data = append(out.Data, hideRuleContract(rule))
	}
	httperr.WriteJSON(w, http.StatusOK, out)
}

// CreateHideRule makes one standing rule for the caller's mailbox.
func (h captureSenderHandlers) CreateHideRule(w http.ResponseWriter, r *http.Request) {
	var req crmcontracts.CreateHideRuleJSONRequestBody
	if !httperr.Decode(w, r, &req) {
		return
	}
	rule, err := capture.NewHideRuleStore(h.db).Add(r.Context(), string(req.Scope), req.Value)
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, hideRuleContract(rule))
}

// DeleteHideRule lifts one of the caller's rules.
func (h captureSenderHandlers) DeleteHideRule(w http.ResponseWriter, r *http.Request, ruleID openapi_types.UUID) {
	if err := capture.NewHideRuleStore(h.db).Remove(r.Context(), ids.UUID(ruleID)); err != nil {
		httperr.Write(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
