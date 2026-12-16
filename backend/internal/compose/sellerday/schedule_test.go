// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package sellerday

import (
	"strings"
	"testing"
	"time"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/modules/identity"
	"github.com/margince/margince/backend/internal/shared/homereview"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

func TestHomeReviewRunsInsideLocalWorkingHoursAcrossDaylightChange(t *testing.T) {
	hours := identity.DefaultWorkingHours("Europe/Berlin")
	for _, tc := range []struct {
		at   string
		want bool
	}{
		{"2026-03-27T07:59:00Z", false},
		{"2026-03-27T08:00:00Z", true},
		{"2026-03-29T08:00:00Z", false},
		{"2026-03-30T07:00:00Z", true},
		{"2026-03-30T15:00:00Z", false},
	} {
		now, err := time.Parse(time.RFC3339, tc.at)
		if err != nil {
			t.Fatal(err)
		}
		if _, active, err := inReviewWindow(hours, now); err != nil || active != tc.want {
			t.Errorf("%s active %t: %v", tc.at, active, err)
		}
	}
}

func TestHomeReviewBindsAuthorityEvidenceAndDueBoundary(t *testing.T) {
	passport := ids.NewV7()
	at := time.Date(2026, time.January, 5, 9, 0, 0, 0, time.UTC)
	rev := func(credential ids.UUID, subject string, now time.Time) string {
		t.Helper()
		in := homereview.Input{Facts: []homereview.Fact{{Summary: subject, Due: at.Format(time.RFC3339)}}}
		if err := bindReview(&in, credential, now, nil); err != nil {
			t.Fatal(err)
		}
		return in.Revision
	}
	base := rev(passport, "quote", at)
	if rev(passport, "quote", at.Add(time.Hour)) != base || rev(passport, "quote", at.Add(-time.Hour)) == base ||
		rev(ids.NewV7(), "quote", at) == base || rev(passport, "call", at) == base {
		t.Fatal("a clock tick alone must not change the revision, a due boundary or changed authority or work must")
	}
}

func TestDealReviewDoesNotMistakeAColleagueForABuyerReply(t *testing.T) {
	direction := crmcontracts.ActivityDirectionInbound
	name := "Sam"
	mail := crmcontracts.Activity{
		Kind: crmcontracts.ActivityKindEmail, Direction: &direction,
		Voice: &crmcontracts.ActivityVoice{Author: &crmcontracts.ActivityAuthor{Kind: crmcontracts.ActivityAuthorKindColleague, DisplayName: &name}},
	}
	fact := reviewDeal(deals.HomeDeal{}, ids.NewV7(), time.Time{}, []crmcontracts.Activity{mail})
	if !strings.Contains(fact.Summary, "outbound by Sam (colleague, seller=false)") || strings.Contains(fact.Summary, "inbound") {
		t.Fatalf("internal reply attributed to a customer: %q", fact.Summary)
	}
}
