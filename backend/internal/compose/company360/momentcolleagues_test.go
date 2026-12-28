// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package company360

import (
	"context"
	"testing"
	"time"

	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/margince/margince/backend/internal/compose/momentaction"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	companiesapi "github.com/margince/margince/backend/internal/contracts/companies"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/owedwork"
)

// colleagueLine is the quiet card a reader who owes nothing on the account
// gets, when two colleagues hold its open work.
func colleagueLine(t *testing.T, tasks []companiesapi.Company360NextStep, claims []contacts.CompanyCommitment) commonapi.ContactMoment {
	t.Helper()
	company := openapi_types.UUID(ids.NewV7())
	_, theirs := owedwork.Whose{Reader: ids.NewV7()}.Split(accountPromises(tasks, nil, claims, time.UTC))
	said := momentCopyFor("en")
	moment := said.accountNothingNeeded()
	// Two holders, so the line names nobody and reads no member's name.
	err := momentaction.ColleagueWork(context.Background(), nil, said.Spoken, theirs,
		commonapi.ContactMomentDestinationEntityTypeCompany, company, &moment)
	if err != nil {
		t.Fatalf("drawing the colleague line: %v", err)
	}
	said.openColleagueCommitments(momentNow, theirs, &moment)
	return moment
}

func heldBy(claim contacts.CompanyCommitment) contacts.CompanyCommitment {
	taker := ids.NewV7()
	claim.TakenBy = &taker
	return claim
}

// The Tasks tab lists no commitment, so a line about commitments alone opens
// the contact the most urgent one came from.
func TestTheColleagueLineAboutCommitmentsAloneOpensTheirContact(t *testing.T) {
	late := heldBy(commitment("Send the signed order form", -4, "Carol Wagner"))
	later := heldBy(commitment("Send the NDA", 3, "Jonas Brandt"))

	got := colleagueLine(t, nil, []contacts.CompanyCommitment{later, late})

	dest := got.RecommendedAction.Destination
	if dest == nil || dest.Surface != commonapi.ContactMomentDestinationSurfaceRecord ||
		dest.EntityType == nil || *dest.EntityType != commonapi.ContactMomentDestinationEntityTypeContact ||
		dest.EntityId == nil || ids.UUID(*dest.EntityId) != late.ContactID.UUID {
		t.Fatalf("destination = %+v, want the contact of the late commitment", dest)
	}
	if got.Rule != commonapi.ContactMomentRuleNothingNeeded {
		t.Errorf("rule = %q, want the quiet card the colleague line is", got.Rule)
	}
}

func TestTheColleagueLineWithATaskOpensTheTaskList(t *testing.T) {
	step := task("Renew the certificate", -1)
	step.AssigneeId = new(openapi_types.UUID(ids.NewV7()))

	got := colleagueLine(t, tasksOf(step), []contacts.CompanyCommitment{heldBy(commitment("Send the NDA", 3, "Jonas Brandt"))})

	if dest := got.RecommendedAction.Destination; dest == nil || dest.Surface != commonapi.ContactMomentDestinationSurfaceTaskList {
		t.Fatalf("destination = %+v, want the task list", dest)
	}
}
