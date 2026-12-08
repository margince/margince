// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package automation

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"
	"unicode/utf8"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/provenance"
	"github.com/margince/margince/backend/internal/shared/kernel/values"
)

const inquiryRecipeName = provenance.WebsiteInquirySource

// ParseInquiryPolicy keeps every policy reader on the same typed configuration.
func ParseInquiryPolicy(raw json.RawMessage) (crmcontracts.WebsiteInquiryPolicy, error) {
	var policy crmcontracts.WebsiteInquiryPolicy
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		return policy, inquiryParamError("", "must match the website inquiry policy")
	}
	if routing, present := fields[paramRouting]; !present || bytes.Equal(bytes.TrimSpace(routing), []byte("null")) {
		return policy, inquiryParamError(paramRouting, "must declare how inquiries are routed")
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&policy); err != nil {
		return policy, &ParamError{Field: keyParams, Reason: "must match the website inquiry policy"}
	}
	return policy, checkInquiryPolicy(policy)
}

func checkInquiryPolicy(p crmcontracts.WebsiteInquiryPolicy) error {
	switch {
	case ids.UUID(p.FormId) == ids.Nil:
		return inquiryParamError("form_id", "must name a website form")
	case !validTaskTitle(p.TaskTitle):
		return inquiryParamError(paramTaskTitle, "must contain between 1 and 200 characters")
	case p.RequestTypeField != nil && (strings.TrimSpace(*p.RequestTypeField) == "" || utf8.RuneCountInString(*p.RequestTypeField) > 100):
		return inquiryParamError("request_type_field", "must name a mapped picklist field")
	}
	return checkHandlingPlan(handlingPlan{mode: p.Mode, routing: p.Routing, coordinator: ids.UUID(p.CoordinatorId), dueInDays: p.DueInDays, timezone: p.Timezone})
}

// handlingPlan is what a website form's and a chat account's plan share: who
// gets the work, and when it is due.
type handlingPlan struct {
	mode        crmcontracts.WebsiteInquiryMode
	routing     crmcontracts.LeadRoutingConfig
	coordinator ids.UUID
	dueInDays   int
	timezone    string
}

func checkHandlingPlan(p handlingPlan) error {
	switch {
	case p.coordinator == ids.Nil:
		return inquiryParamError(paramCoordinatorID, "must name a colleague for review and fallback")
	case !p.mode.Valid():
		return inquiryParamError(paramMode, "must be one_colleague, rotate or coordinator")
	case p.dueInDays < 1 || p.dueInDays > 30:
		return inquiryParamError(paramDueInDays, "must be between 1 and 30 calendar days")
	}
	if err := values.ZoneName(p.timezone); err != nil {
		return inquiryParamError(paramTaskTimezone, "must be a valid IANA timezone name")
	}
	return checkInquiryRouting(p)
}

func checkInquiryRouting(p handlingPlan) error {
	if p.routing.CapPerOwner != nil || (p.routing.Rules != nil && len(*p.routing.Rules) != 0) {
		return inquiryParamError(paramRouting, "a handling plan supports selected colleagues without capacity or territory rules")
	}
	owners, err := distinctRoutingOwners(p.routing)
	if err != nil {
		return err
	}
	if err := checkInquiryMode(p, len(owners)); err != nil {
		return err
	}
	return checkLeadRoutingShape(p.routing)
}

// distinctRoutingOwners is the set of colleagues the routing pool names. A
// colleague named twice, or the zero id, is refused.
func distinctRoutingOwners(routing crmcontracts.LeadRoutingConfig) (map[ids.UUID]bool, error) {
	owners := map[ids.UUID]bool{}
	if routing.Owners == nil {
		return owners, nil
	}
	for _, owner := range *routing.Owners {
		id := ids.UUID(owner)
		if id == ids.Nil || owners[id] {
			return nil, inquiryParamError("routing.owners", "must name distinct colleagues")
		}
		owners[id] = true
	}
	return owners, nil
}

// checkInquiryMode holds the pool size each mode needs.
func checkInquiryMode(p handlingPlan, owners int) error {
	switch p.mode {
	case crmcontracts.WebsiteInquiryModeOneColleague:
		if owners != 1 {
			return inquiryParamError("routing.owners", "must name exactly one colleague")
		}
	case crmcontracts.WebsiteInquiryModeRotate:
		if owners == 0 {
			return inquiryParamError("routing.owners", "must name at least one colleague")
		}
	case crmcontracts.WebsiteInquiryModeCoordinator:
		if owners != 0 || p.routing.CapPerOwner != nil || (p.routing.Rules != nil && len(*p.routing.Rules) != 0) {
			return inquiryParamError(paramRouting, "coordinator review leaves the lead unowned")
		}
	}
	return nil
}

// checkLeadRoutingShape runs the lead routing params check over the policy's
// routing, and names any refusal under params.routing.
func checkLeadRoutingShape(routing crmcontracts.LeadRoutingConfig) error {
	raw, err := json.Marshal(routing)
	if err != nil {
		return err
	}
	var params map[string]any
	if err := json.Unmarshal(raw, &params); err != nil {
		return err
	}
	err = validateLeadRoutingParams(params)
	if field, ok := errors.AsType[*ParamError](err); ok {
		return &ParamError{Field: strings.Replace(field.Field, "params.", "params.routing.", 1), Reason: field.Reason}
	}
	return err
}

func inquiryParamError(field, reason string) error {
	if field == "" {
		return &ParamError{Field: keyParams, Reason: reason}
	}
	return &ParamError{Field: "params." + field, Reason: reason}
}
