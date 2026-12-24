// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contacts

import (
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	companiesapi "github.com/margince/margince/backend/internal/contracts/companies"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
)

// clearableContactColumns maps the wire fields a contact restore may set to NULL
// onto the column holding each, with the row's current value for the audit
// image. The column names are literals here and never come from a caller, so
// nothing caller-supplied reaches the UPDATE text.
//
// A field absent from this map cannot be cleared, and the reversal path refuses
// rather than reporting a success it did not have.
//
//nolint:goconst // the map keys are wire field names and the values are COLUMN names; each is its own vocabulary, and the constants goconst names are filter params and report fields that spell the same words by coincidence
func clearableContactColumns(current commonapi.Contact) map[string]storekit.Clearable {
	return map[string]storekit.Clearable{
		"salutation":        {Column: "salutation", Current: current.Salutation},
		"first_name":        {Column: "first_name", Current: current.FirstName},
		"last_name":         {Column: "last_name", Current: current.LastName},
		"title":             {Column: "title", Current: current.Title},
		"owner_id":          {Column: ownerIDColumn, Current: current.OwnerId},
		"relationship_mark": {Column: fieldRelationshipMark, Current: current.RelationshipMark},
		"greeting_register": {Column: fieldGreetingRegister, Current: current.GreetingRegister},
	}
}

// clearableCompanyColumns names the wire fields a company restore may
// set to NULL, with literal column names — nothing caller-supplied reaches the
// UPDATE text. A field absent here cannot be cleared, and the reversal path
// refuses rather than reporting a success it did not have.
//
//nolint:goconst // wire field names against column names, each its own vocabulary — see clearableContactColumns
func clearableCompanyColumns(current companiesapi.Company) map[string]storekit.Clearable {
	return map[string]storekit.Clearable{
		"legal_name":               {Column: "legal_name", Current: current.LegalName},
		"description":              {Column: "description", Current: current.Description},
		"industry":                 {Column: "industry", Current: current.Industry},
		"size_band":                {Column: "size_band", Current: current.SizeBand},
		"linkedin_url":             {Column: "linkedin_url", Current: current.LinkedinUrl},
		"phone":                    {Column: columnCompanyPhone, Current: current.Phone},
		"email":                    {Column: columnCompanyEmail, Current: current.Email},
		"owner_id":                 {Column: ownerIDColumn, Current: current.OwnerId},
		"parent_company_id":        {Column: "parent_company_id", Current: current.ParentCompanyId},
		"assess_against_entity_id": {Column: "assess_against_entity_id", Current: current.AssessAgainstEntityId},
	}
}

// clearableLeadColumns names the wire fields a lead restore may set to NULL,
// with literal column names. `status` and the score pair are absent on purpose:
// a lead's status is a lifecycle position rather than a value. A null on score
// or its reason ends the override and restores the machine score. So
// buildLeadPatch hands it to applyScoreOverride instead of writing NULL here.
//
//nolint:goconst // wire field names against column names, each its own vocabulary — see clearableContactColumns
func clearableLeadColumns(current commonapi.Lead) map[string]storekit.Clearable {
	return map[string]storekit.Clearable{
		"salutation":            {Column: "salutation", Current: current.Salutation},
		"email":                 {Column: "email", Current: current.Email},
		"phone":                 {Column: leadPhoneColumn, Current: current.Phone},
		"title":                 {Column: "title", Current: current.Title},
		"company_name":          {Column: leadCompanyColumn, Current: current.CompanyName},
		"industry":              {Column: leadIndustryField, Current: current.Industry},
		"candidate_company_key": {Column: "candidate_company_key", Current: current.CandidateCompanyKey},
		"project_id":            {Column: "project_id", Current: current.ProjectId},
		"product_id":            {Column: leadProductField, Current: current.ProductId},
		"owner_id":              {Column: ownerIDColumn, Current: current.OwnerId},
		"origin":                {Column: leadOriginField, Current: current.Origin},
		"origin_detail":         {Column: leadOriginDetailField, Current: current.OriginDetail},
		"partner_company_id":    {Column: leadPartnerField, Current: current.PartnerCompanyId},
	}
}
