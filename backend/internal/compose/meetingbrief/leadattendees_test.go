// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package meetingbrief

import (
	"fmt"
	"testing"
	"time"
)

// A lead has no contact page to take recent conversations from. A lead-led
// room takes them from its own history, up to the same cap. A row the reader
// may not read stays out.
func TestALeadLedRoomTakesRecentFromItsHistory(t *testing.T) {
	at := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	in := Input{History: []HistoryIn{{ID: "held", Kind: "email", Withheld: true, At: at}}}
	for i := range recentCap + 2 {
		in.History = append(in.History, HistoryIn{ID: fmt.Sprint(i), Kind: "call", Subject: "Intro", At: at})
	}
	leadRecent(&in)
	if len(in.Recent) != recentCap {
		t.Fatalf("recent holds %d rows, want the cap %d", len(in.Recent), recentCap)
	}
	if in.Recent[0].ID != "0" || in.Recent[0].Subject != "Intro" {
		t.Errorf("recent starts with %+v, want the first readable row with its subject", in.Recent[0])
	}
}
