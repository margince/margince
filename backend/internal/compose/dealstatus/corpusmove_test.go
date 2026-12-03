// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package dealstatus

import (
	"fmt"
	"os"
	"testing"
	"time"

	"gopkg.in/yaml.v3"
)

const prepareFixture = "../aicert/corpus/deal_health/deal_status_quiet_after_proposal_01.yaml"

// The certification fixture carries the move the production rule writes, so a
// reworded Prepare must reword the fixture with it.
func TestTheCertificationFixtureHoldsTheMoveTheCodeWrites(t *testing.T) {
	raw, err := os.ReadFile(prepareFixture)
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Fixture struct {
			Move string `yaml:"move"`
		} `yaml:"fixture"`
	}
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	said := statusCopyFor("en")
	meeting := testNow.AddDate(0, 0, 3)
	reason := fmt.Sprintf(said.Say(statusWords.Prepare), said.until(testNow, meeting, time.UTC))
	if want := ActionOpenMeetingBrief + ": " + reason; doc.Fixture.Move != want {
		t.Fatalf("fixture move = %q, the code writes %q", doc.Fixture.Move, want)
	}
}
