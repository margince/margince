// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package compose

// The invented deal scenarios and the judgment stated for each before any
// replay ran. The judgment lives in testdata and no run rewrites it.

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"testing"
	"time"
)

type replayJudgment struct {
	Action      string   `json:"action"`
	Allowed     []string `json:"allowed_changes"`
	Prohibited  []string `json:"prohibited"`
	Reason      string   `json:"reason"`
	OwnerReview bool     `json:"owner_review"`
}

type replayEvent struct {
	Key     string `json:"key"`
	Kind    string `json:"kind"`
	DaysAgo int    `json:"days_ago"`
	InDays  int    `json:"in_days"`
	Text    string `json:"text"`
	Verdict string `json:"verdict"`
}

type replayOffer struct {
	Price          int64  `json:"price"`
	State          string `json:"state"`
	ExpiredDaysAgo int    `json:"expired_days_ago"`
}

type replayFacts struct {
	AgeDays           int           `json:"age_days"`
	Amount            *int64        `json:"amount"`
	CloseInDays       *int          `json:"close_in_days"`
	Events            []replayEvent `json:"events"`
	WaitInDays        int           `json:"wait_in_days"`
	EstimateClockDays int           `json:"estimate_clock_days"`
	Criteria          []string      `json:"criteria"`
	Offer             *replayOffer  `json:"offer"`
	Mailbox           string        `json:"mailbox"`
	AboutOther        bool          `json:"about_other"`
	OtherDealName     string        `json:"other_deal_name"`
}

// replayProposal is one change the stand-in model proposes.
type replayProposal struct {
	Do         string            `json:"do"`
	Cite       string            `json:"cite"`
	Date       string            `json:"date"`
	Quote      string            `json:"quote"`
	Amount     int64             `json:"amount"`
	Delta      int               `json:"delta"`
	Confidence float64           `json:"confidence"`
	Criteria   map[string]string `json:"criteria"`
}

type replayCase struct {
	ID       string           `json:"id"`
	Group    string           `json:"group"`
	Evidence string           `json:"evidence"`
	Expected replayJudgment   `json:"expected"`
	Facts    replayFacts      `json:"facts"`
	Model    []replayProposal `json:"model"`
	Update   struct {
		Event    replayEvent      `json:"event"`
		Model    []replayProposal `json:"model"`
		Expected replayJudgment   `json:"expected"`
	} `json:"update"`
}

func replayFile(name string) string {
	return filepath.Join("testdata", "pipelinereplay", name)
}

func readReplayJSON[T any](t *testing.T, name string, into *T) {
	t.Helper()
	raw, err := os.ReadFile(replayFile(name))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, into); err != nil {
		t.Fatalf("%s: %v", name, err)
	}
}

func loadReplayCases(t *testing.T) []replayCase {
	t.Helper()
	var file struct {
		Cases []replayCase `json:"cases"`
	}
	readReplayJSON(t, "reference.json", &file)
	if len(file.Cases) != 31 {
		t.Fatalf("reference holds %d cases, want 31", len(file.Cases))
	}
	return file.Cases
}

var replayDayMark = regexp.MustCompile(`\{d\+(\d+)\}`)

// replayDated writes each {d+N} mark as the date N days after today.
func replayDated(text string, today time.Time) string {
	return replayDayMark.ReplaceAllStringFunc(text, func(mark string) string {
		days, err := strconv.Atoi(replayDayMark.FindStringSubmatch(mark)[1])
		if err != nil {
			return mark
		}
		return today.AddDate(0, 0, days).Format(time.DateOnly)
	})
}
