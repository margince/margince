// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package automation

import (
	"encoding/json"

	automationsapi "github.com/margince/margince/backend/internal/contracts/automations"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
)

func inquiryCatalogEntry() CatalogEntry {
	return CatalogEntry{
		Group: automationsapi.AutomationCatalogEntryGroupInquiries,
		Key:   inquiryRecipeName, Name: "Handle website inquiries",
		Description: "Route accepted website inquiries and give a colleague one task to answer each request.",
		Trigger:     eventActivityCaptured, Action: string(ActionTypeCreateTask),
		ParamsSchema: inquiryPolicySchema(), Validate: validateInquiryParams,
	}
}

func validateInquiryParams(params map[string]any) error {
	raw, err := json.Marshal(params)
	if err != nil {
		return err
	}
	_, err = ParseInquiryPolicy(raw)
	return err
}

func inquiryPolicySchema() map[string]any {
	uuid := func() map[string]any {
		return map[string]any{schemaKeyType: schemaTypeString, schemaKeyFormat: schemaFormatUUID}
	}
	return map[string]any{
		schemaKeyType: schemaTypeObject, schemaKeyAdditionalProps: false,
		schemaKeyRequired: []string{"form_id", paramMode, paramRouting, paramCoordinatorID, paramTaskTitle, paramDueInDays, paramTaskTimezone},
		schemaKeyProperties: map[string]any{
			"form_id": uuid(), paramCoordinatorID: uuid(),
			paramMode:            map[string]any{schemaKeyType: schemaTypeString, schemaKeyEnum: []commonapi.WebsiteInquiryMode{commonapi.WebsiteInquiryModeOneColleague, commonapi.WebsiteInquiryModeRotate, commonapi.WebsiteInquiryModeCoordinator}},
			paramRouting:         leadRoutingSchema(),
			paramTaskTitle:       map[string]any{schemaKeyType: schemaTypeString, schemaKeyMinLength: 1, schemaKeyMaxLength: 200},
			paramDueInDays:       intParamProperty(1, 30, "Calendar days after receipt before the task is due."),
			paramTaskTimezone:    taskTimezoneSchema(),
			"request_type_field": map[string]any{schemaKeyType: schemaTypeString, schemaKeyMinLength: 1, schemaKeyMaxLength: 100},
		},
	}
}
