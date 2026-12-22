// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package deals

import (
	"regexp"
	"strings"

	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/kernel/textcut"
	"github.com/margince/margince/backend/internal/shared/kernel/values"
)

const dealNameTemplateField = "deal_name_template"

var dealNamePlaceholder = regexp.MustCompile(`\{([^{}]*)\}`)

// CleanDealNameTemplate is the one rule for a pipeline's deal name template.
// Blank cleans to "", which clears it. A placeholder other than {company} or
// {pipeline} is refused by name, so a stored template always renders.
func CleanDealNameTemplate(raw string) (string, error) {
	template := strings.TrimSpace(values.WithoutZeroWidth(raw))
	if err := httperr.RequireWithin(dealNameTemplateField, template, values.TextLabelCharacters); err != nil {
		return "", err
	}
	for _, token := range dealNamePlaceholder.FindAllString(template, -1) {
		if token != "{company}" && token != "{pipeline}" {
			return "", httperr.Validation(dealNameTemplateField, "unknown_placeholder",
				"Unknown placeholder "+token+". Use {company} and {pipeline}.")
		}
	}
	return template, nil
}

// cleanedDealNameTemplate is CleanDealNameTemplate for the optional value a
// request carries: nil in, or a blank, clears the template.
func cleanedDealNameTemplate(raw *string) (*string, error) {
	if raw == nil {
		return nil, nil //nolint:nilnil // an absent template is the answer that clears the setting
	}
	template, err := CleanDealNameTemplate(*raw)
	if err != nil || template == "" {
		return nil, err
	}
	return &template, nil
}

// withCleanTemplate cleans the template an update sets, and leaves an update
// that does not set it alone.
func (in UpdatePipelineInput) withCleanTemplate() (UpdatePipelineInput, error) {
	if !in.DealNameTemplateSet {
		return in, nil
	}
	var err error
	in.DealNameTemplate, err = cleanedDealNameTemplate(in.DealNameTemplate)
	return in, err
}

// renderDealName is the one place that names a deal Margince opens itself.
// No template or an empty result gives the company name. Every result is cut
// to the deal name limit at a character boundary, as a company name may be longer.
func renderDealName(template *string, company, pipeline string) string {
	name := company
	if template != nil {
		rendered := strings.TrimSpace(strings.NewReplacer("{company}", company, "{pipeline}", pipeline).Replace(*template))
		if values.HasVisibleText(rendered) {
			name = rendered
		}
	}
	return strings.TrimSpace(textcut.Runes(name, values.TextLabelCharacters))
}
