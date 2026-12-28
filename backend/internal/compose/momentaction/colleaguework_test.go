// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package momentaction

import (
	"context"
	"testing"

	openapi_types "github.com/oapi-codegen/runtime/types"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/langcopy"
	"github.com/margince/margince/backend/internal/shared/kernel/langcopy/langcopytest"
	"github.com/margince/margince/backend/internal/shared/kernel/owedwork"
)

func TestColleagueWorkIsWrittenInEveryShippedLanguage(t *testing.T) {
	langcopytest.Census(t, colleagueWords)
}

// The line under the count says colleagues hold the work. It is shown too after
// the reader sets their own promise aside.
func TestTheColleagueLineSaysColleaguesHoldTheWork(t *testing.T) {
	work := []owedwork.Item{{Source: owedwork.FromTask}, {Source: owedwork.FromClaim}}
	var moment commonapi.ContactMoment
	err := ColleagueWork(context.Background(), nil, langcopy.For("en"), owedwork.Colleagues{Holders: 2, Work: work},
		commonapi.ContactMomentDestinationEntityTypeCompany, openapi_types.UUID(ids.NewV7()), &moment)
	if err != nil {
		t.Fatalf("drawing the colleague line: %v", err)
	}
	if moment.Headline != "2 colleagues have 2 open tasks here" || moment.WhyNow != "Colleagues hold this open work." {
		t.Errorf("line = %q / %q", moment.Headline, moment.WhyNow)
	}
}
