// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contacts

import (
	"testing"

	companiesapi "github.com/margince/margince/backend/internal/contracts/companies"
	"github.com/margince/margince/backend/internal/shared/kernel/provenance"
)

func TestTheCompanyDoorsCarryTheOutsideIDAndRefuseOneWithNoSystem(t *testing.T) {
	system, id := "acme-erp", "C-1"
	for name, door := range map[string]func(companiesapi.CreateCompanyRequest) (CreateCompanyInput, error){
		"client":   CompanyCreationInput,
		"importer": companyCreateInputFromImporter,
	} {
		in, err := door(companiesapi.CreateCompanyRequest{Source: "manual", DisplayName: "X", SourceSystem: &system, SourceId: &id})
		if err != nil || in.SourceID == nil || *in.SourceID != id {
			t.Errorf("%s door: SourceID = %v, err %v; want %q carried", name, in.SourceID, err, id)
		}
		_, err = door(companiesapi.CreateCompanyRequest{Source: "manual", DisplayName: "X", SourceId: &id})
		if _, refused := err.(*provenance.SourceIDError); !refused {
			t.Errorf("%s door: an id with no system = %v, want a *provenance.SourceIDError", name, err)
		}
	}
}
