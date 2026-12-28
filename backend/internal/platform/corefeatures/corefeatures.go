// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// Package corefeatures reads which main-menu features this installation serves.
package corefeatures

import (
	"fmt"
	"slices"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
)

var known = []commonapi.CoreFeature{
	commonapi.CoreFeatureHome, commonapi.CoreFeatureContacts, commonapi.CoreFeatureCompanies,
	commonapi.CoreFeatureLeads, commonapi.CoreFeatureDeals, commonapi.CoreFeatureProjects,
	commonapi.CoreFeatureFilters, commonapi.CoreFeatureAnalytics,
}

// Availability bounds public access without changing stored grants.
type Availability struct {
	disabled []commonapi.CoreFeature
}

// New copies and normalizes the disabled feature names.
func New(disabled []string) Availability {
	out := Availability{disabled: make([]commonapi.CoreFeature, 0, len(disabled))}
	for _, feature := range disabled {
		value := commonapi.CoreFeature(feature)
		if !slices.Contains(out.disabled, value) {
			out.disabled = append(out.disabled, value)
		}
	}
	slices.Sort(out.disabled)
	return out
}

// ValidateDisabled refuses names the public contract does not serve.
func ValidateDisabled(disabled []string) error {
	for _, feature := range disabled {
		if !slices.Contains(known, commonapi.CoreFeature(feature)) {
			return fmt.Errorf("unknown core feature %q; choose one of %v", feature, known)
		}
	}
	return nil
}

// Enabled keeps features available unless the file turns them off.
func (a Availability) Enabled(feature commonapi.CoreFeature) bool {
	return !slices.Contains(a.disabled, feature)
}

// Disabled returns a copy so publishing cannot mutate the policy.
func (a Availability) Disabled() []commonapi.CoreFeature {
	return append([]commonapi.CoreFeature{}, a.disabled...)
}

// RecordEnabled applies feature dependencies to a record kind.
func (a Availability) RecordEnabled(recordType string) bool {
	if recordType == "commission" {
		return a.AreaEnabled("commissions")
	}
	feature, owned := RecordFeature(recordType)
	return !owned || a.Enabled(feature)
}

// RecordFeature links record kinds to their main-menu owner.
func RecordFeature(recordType string) (commonapi.CoreFeature, bool) {
	switch recordType {
	case "contact":
		return commonapi.CoreFeatureContacts, true
	case "company":
		return commonapi.CoreFeatureCompanies, true
	case "lead", "sdr_handoff", "reporting_credit":
		return commonapi.CoreFeatureLeads, true
	case "deal", "forecast", "forecast_projection", "pipeline", "pipeline_stage", "offer", "offer_line", "deal_room", "product", "offer_template":
		return commonapi.CoreFeatureDeals, true
	case "project":
		return commonapi.CoreFeatureProjects, true
	case "list", "tag", "saved_filter", "saved_view":
		return commonapi.CoreFeatureFilters, true
	case "commission", "report", "report_definition", "reporting_question", "report_edition", "report_schedule", "report_execution", "sales_target":
		return commonapi.CoreFeatureAnalytics, true
	default:
		return "", false
	}
}

// AreaEnabled also checks the record features a composite area needs.
func (a Availability) AreaEnabled(area string) bool {
	switch area {
	case "contacts", "duplicates":
		return a.Enabled(commonapi.CoreFeatureContacts)
	case "companies", "partners":
		return a.Enabled(commonapi.CoreFeatureCompanies)
	case "leads":
		return a.Enabled(commonapi.CoreFeatureLeads)
	case "deals", "deal_rooms", "buyer_rooms", "legal_reviews", "offers", "pipelines", "catalog":
		return a.Enabled(commonapi.CoreFeatureDeals)
	case "projects":
		return a.Enabled(commonapi.CoreFeatureProjects)
	case "lists", "tags":
		return a.Enabled(commonapi.CoreFeatureFilters)
	case "reports":
		return a.Enabled(commonapi.CoreFeatureAnalytics)
	case "forecast", "commissions":
		return a.Enabled(commonapi.CoreFeatureAnalytics) && a.Enabled(commonapi.CoreFeatureDeals)
	case "worklist":
		return a.Enabled(commonapi.CoreFeatureHome)
	default:
		return true
	}
}

// AreaUsesRecordScope marks calls that need their concrete record kind.
func AreaUsesRecordScope(area string) bool {
	switch area {
	case "bulk", "sharing", "imports", "exports", "search":
		return true
	default:
		return false
	}
}
