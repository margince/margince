// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package dealstatus

import (
	"os"
	"testing"
	"time"

	"gopkg.in/yaml.v3"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

const prepareFixture = "../aicert/corpus/deal_health/deal_status_quiet_after_proposal_01.yaml"

type corpusEvent struct {
	Kind    string `yaml:"kind"`
	When    string `yaml:"when"`
	Subject string `yaml:"subject"`
	At      string `yaml:"at"`
}

type corpusDeal struct {
	Fixture struct {
		Deal struct {
			Status string `yaml:"status"`
		} `yaml:"deal"`
		Move     string        `yaml:"move"`
		Timeline []corpusEvent `yaml:"timeline"`
	} `yaml:"fixture"`
}

// The certification fixture carries the move the production rules write for
// its own deal, so a reworded rule must reword the fixture with it.
func TestTheCertificationFixtureHoldsTheMoveTheCodeWrites(t *testing.T) {
	raw, err := os.ReadFile(prepareFixture)
	if err != nil {
		t.Fatal(err)
	}
	var doc corpusDeal
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	mv := decideMove(corpusFacts(t, doc))
	if got := mv.Action + ": " + mv.Reason; doc.Fixture.Move != got {
		t.Fatalf("fixture move = %q, the code writes %q", doc.Fixture.Move, got)
	}
}

// corpusFacts reads the fixture's deal as the card's facts: its status, and its
// scheduled meeting as the deal's next booked meeting. The fixture states no
// clock, so the package's test clock stands in for the day it was written.
func corpusFacts(t *testing.T, doc corpusDeal) facts {
	t.Helper()
	f := facts{
		deal: crmcontracts.Deal{Name: "fixture", Status: crmcontracts.DealStatus(doc.Fixture.Deal.Status)},
		now:  testNow, loc: time.UTC,
	}
	for _, event := range doc.Fixture.Timeline {
		if event.Kind != string(crmcontracts.ActivityKindMeeting) || event.When != "scheduled" {
			continue
		}
		day, err := time.Parse(time.DateOnly, event.At)
		if err != nil {
			t.Fatalf("fixture meeting %q: %v", event.Subject, err)
		}
		f.nextMeeting = &activities.BookedMeeting{ID: ids.NewV7(), Subject: event.Subject, StartsAt: day, Precision: activities.PrecisionDay}
	}
	if f.nextMeeting == nil {
		t.Fatal("the fixture books no meeting, so it no longer tests the Prepare move")
	}
	return f
}
