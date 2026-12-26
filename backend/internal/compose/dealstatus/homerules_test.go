// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package dealstatus

import (
	"strings"
	"testing"
	"time"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
)

func TestHomeOrderPutsStatesInTheOrderTheyWinAndSortsEachByItsRule(t *testing.T) {
	t.Parallel()
	loc := time.UTC
	now := time.Date(2026, 12, 14, 9, 0, 0, 0, loc)
	at := func(h int) *time.Time { v := now.Add(time.Duration(h) * time.Hour); return &v }
	entries := []HomeEntry{
		{Row: homeDeal(1), Shown: Shown{State: StateWaiting, DueAt: at(48)}},
		{Row: homeDeal(2), Shown: Shown{State: StateActNow, DueAt: at(5)}},
		{Row: homeDeal(3), Shown: Shown{State: StateReview, EventAt: at(-5)}},
		{Row: homeDeal(4), Shown: Shown{State: StateActNow, DueAt: at(1)}},
		{Row: homeDeal(5), Shown: Shown{State: StateReview, EventAt: at(-1)}},
		{Row: homeDeal(6), Shown: Shown{State: StateSuggested, DueAt: at(2)}},
		{Row: homeDeal(10), Shown: Shown{State: StateSuggested, EventAt: at(-2)}},
		{Row: homeDeal(11), Shown: Shown{State: StateSuggested, EventAt: at(-1)}},
		{Row: homeDeal(7), Shown: Shown{State: StateScheduled, DueAt: at(30)}},
		{Row: homeDeal(8), Shown: Shown{State: StateWaiting}},
		{Row: homeDeal(9), Shown: Shown{State: StateWaiting, DueAt: at(24)}},
	}
	OrderHome(entries, now, loc)
	var got []byte
	for _, e := range entries {
		got = append(got, e.Row.Id[0])
	}
	// Act now by due time, Suggested, Review newest event first, Scheduled, then
	// Waiting by next date with the undated one last.
	want := []byte{4, 2, 6, 11, 10, 5, 3, 7, 9, 1, 8}
	if string(got) != string(want) {
		t.Errorf("order = %v, want %v", got, want)
	}
}

func TestHomeOrderListsTheReadersOwnDealsBeforeAColleaguesWhateverTheState(t *testing.T) {
	t.Parallel()
	loc := time.UTC
	now := time.Date(2026, 12, 14, 9, 0, 0, 0, loc)
	at := func(h int) *time.Time { v := now.Add(time.Duration(h) * time.Hour); return &v }
	entries := []HomeEntry{
		{Row: homeDeal(1), Shown: Shown{State: StateActNow, DueAt: at(1)}, Colleague: true},
		{Row: homeDeal(2), Shown: Shown{State: StateWaiting, DueAt: at(48)}},
		{Row: homeDeal(3), Shown: Shown{State: StateActNow, DueAt: at(9)}, Colleague: true},
		{Row: homeDeal(4), Shown: Shown{State: StateActNow, DueAt: at(5)}},
		{Row: homeDeal(5), Shown: Shown{State: StateReview, EventAt: at(-1)}},
	}
	OrderHome(entries, now, loc)
	var got []byte
	for _, e := range entries {
		got = append(got, e.Row.Id[0])
	}
	want := []byte{4, 5, 2, 1, 3}
	if string(got) != string(want) {
		t.Errorf("order = %v, want own deals 4 5 2 first, then 1 3: %v", got, want)
	}
}

func TestHomeSentenceSaysWhoseDateAndWhenFromTheFixedRules(t *testing.T) {
	t.Parallel()
	loc := time.UTC
	now := time.Date(2026, 12, 14, 9, 0, 0, 0, loc)
	due := now.AddDate(0, 0, 1)
	late := now.AddDate(0, 0, -2)
	last := now.AddDate(0, 0, -11)
	yesterday := now.AddDate(0, 0, -1)
	cases := []struct {
		name     string
		language string
		shown    Shown
		withheld bool
		want     string
	}{
		{"request due tomorrow", "en", Shown{State: StateActNow, DueAt: &due, Source: Source{Kind: SourceRequest}}, false, "due tomorrow"},
		{"request overdue", "en", Shown{State: StateActNow, DueAt: &late, Source: Source{Kind: SourceRequest}}, false, "overdue"},
		{"waiting", "en", Shown{State: StateWaiting}, false, "No next step recorded."},
		{"waiting since the last exchange", "en", Shown{State: StateWaiting, Source: Source{Kind: SourceExchange}, EventAt: &last}, false, "The last exchange was 11 days ago."},
		{"waiting since yesterday", "en", Shown{State: StateWaiting, Source: Source{Kind: SourceExchange}, EventAt: &yesterday}, false, "The last exchange was yesterday."},
		{"german waiting since", "de", Shown{State: StateWaiting, Source: Source{Kind: SourceExchange}, EventAt: &last}, false, "Der letzte Austausch war vor 11 Tagen."},
		{"vietnamese waiting since", "vi", Shown{State: StateWaiting, Source: Source{Kind: SourceExchange}, EventAt: &last}, false, "Trao đổi gần nhất là 11 ngày trước."},
		{"withheld exchange", "en", Shown{State: StateWaiting}, true, "unavailable"},
	}
	for _, c := range cases {
		got := HomeSentence(c.language, now, loc, c.shown, 0, c.withheld).Text
		if !strings.Contains(got, c.want) {
			t.Errorf("%s: %q does not contain %q", c.name, got, c.want)
		}
	}
	if got := HomeSentence("en", now, loc, Shown{State: StateSuggested}, 3, false).Text; !strings.Contains(got, "3 separate messages") {
		t.Errorf("suggested sentence = %q, want the count of messages", got)
	}
}

func TestAPassedBuyerWindowChangesTheRowWithoutAnyWrite(t *testing.T) {
	t.Parallel()
	loc := time.UTC
	at := time.Date(2026, 12, 14, 11, 0, 0, 0, loc)
	shown := Shown{State: StateActNow, Owner: OwnerBuyer, DueAt: &at, DueHasTime: true, Source: Source{Kind: SourceRequest}}
	before := HomeSentence("en", at.Add(-time.Minute), loc, shown, 0, false).Text
	after := HomeSentence("en", at.Add(time.Minute), loc, shown, 0, false).Text
	if WindowPassed(shown, at.Add(-time.Minute)) || WindowPassed(shown, at) {
		t.Error("the window counts as passed before 11:01")
	}
	if !WindowPassed(shown, at.Add(time.Minute)) || before == after || !strings.Contains(after, "Offer a new time") {
		t.Errorf("at 11:01 the row reads %q, at 10:59 %q", after, before)
	}
	seller := shown
	seller.Owner = OwnerSeller
	if WindowPassed(seller, at.Add(time.Hour)) {
		t.Error("a seller's own timed task is not a buyer's window")
	}
}

func TestDaysAreCalendarDaysAcrossTheSpringClockChange(t *testing.T) {
	t.Parallel()
	berlin, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		t.Skip("no tz database")
	}
	// Clocks went forward on 28 March 2027, so these two noons are 47 hours apart.
	last := time.Date(2027, 3, 27, 12, 0, 0, 0, berlin)
	now := time.Date(2027, 3, 29, 12, 0, 0, 0, berlin)
	waiting := Shown{State: StateWaiting, Source: Source{Kind: SourceExchange}, EventAt: &last}
	if got := HomeSentence("en", now, berlin, waiting, 0, false).Text; !strings.Contains(got, "2 days ago") {
		t.Errorf("waiting sentence = %q, want 2 days ago", got)
	}
	due := time.Date(2027, 3, 29, 12, 0, 0, 0, berlin)
	ahead := time.Date(2027, 3, 27, 12, 0, 0, 0, berlin)
	meeting := Shown{State: StateScheduled, Source: Source{Kind: SourceMeeting}, DueAt: &due}
	if got := HomeSentence("en", ahead, berlin, meeting, 0, false).Text; !strings.Contains(got, "in 2 days") {
		t.Errorf("scheduled sentence = %q, want in 2 days", got)
	}
}

func TestOnlyAnActualPauseGivesHomeAPauseDate(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 9, 14, 10, 0, 0, 0, time.UTC)
	tomorrow := now.Add(24 * time.Hour)
	shown := Shown{State: StateWaiting, Source: Source{Kind: SourceNone}}
	for _, c := range []struct {
		stored, hidden bool
		pause          *time.Time
		want           HomeSaid
	}{
		{false, false, nil, HomeSaid{"Not assessed yet.", true}},
		{true, false, nil, HomeSaid{"No next step recorded.", true}},
		{true, true, nil, HomeSaid{"Some activity on this deal is unavailable.", true}},
		{true, true, &tomorrow, HomeSaid{"Some activity on this deal is unavailable.", true}},
		{true, false, &tomorrow, HomeSaid{"Follow-up resumes tomorrow.", false}},
	} {
		if got := HomeContext("en", now, time.UTC, shown, 0, HomeEvidence{Withheld: c.hidden, Stored: c.stored, PauseEndsAt: c.pause}); got != c.want {
			t.Errorf("got %+v, want %+v", got, c.want)
		}
	}
}

func TestOnlyASentenceAboutWhatIsMissingStatesAnAbsence(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 9, 14, 10, 0, 0, 0, time.UTC)
	past := now.AddDate(0, 0, -3)
	waiting := func(kind SourceKind) Shown { return Shown{State: StateWaiting, Source: Source{Kind: kind}} }
	for _, c := range []struct {
		name  string
		shown Shown
		facts HomeEvidence
		want  bool
	}{
		{"nothing recorded", waiting(SourceNone), HomeEvidence{Stored: true}, true},
		{"a last exchange with no stored source", waiting(SourceNone), HomeEvidence{Stored: true, Newest: past}, false},
		{"a last exchange with its source", waiting(SourceExchange), HomeEvidence{Stored: true, Newest: past}, false},
		{"a passed close date", waiting(SourceNone), HomeEvidence{Stored: true, PastForecast: &past}, false},
		{"unreadable activity after a passed close date", waiting(SourceNone), HomeEvidence{Stored: true, Withheld: true, PastForecast: &past}, true},
		{"a deal that needs the reader today", Shown{State: StateActNow}, HomeEvidence{Stored: true}, false},
		{"a suggested call", Shown{State: StateSuggested}, HomeEvidence{Stored: true}, false},
		{"a message to review", Shown{State: StateReview}, HomeEvidence{Stored: true}, false},
	} {
		if got := HomeContext("en", now, time.UTC, c.shown, 2, c.facts); got.StatesAbsence != c.want {
			t.Errorf("%s: %+v, want StatesAbsence %v", c.name, got, c.want)
		}
	}
}

func TestHomeShowsAPastForecastWithoutDisplacingARealRequest(t *testing.T) {
	now := time.Date(2026, 1, 6, 12, 0, 0, 0, time.UTC)
	forecast := now.AddDate(0, 0, -1)
	evidence := HomeEvidence{Stored: true, PastForecast: &forecast}
	if text := HomeContext("en", now, time.UTC, Shown{State: StateWaiting}, 0, evidence).Text; !strings.Contains(text, "2026-01-05") {
		t.Fatal(text)
	}
	if text := HomeContext("en", now, time.UTC, Shown{State: StateActNow, Source: Source{Kind: SourceRequest}, DueAt: &now}, 0, evidence).Text; strings.Contains(text, "2026-01-05") {
		t.Fatal(text)
	}
}

func homeDeal(n byte) *commonapi.HomeDealRow {
	var row commonapi.HomeDealRow
	row.Id[0] = n
	return &row
}

func TestHomeOrderUsesTheOwnersDayForUndatedWorkAndKeepsFactualTies(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 9, 14, 9, 0, 0, 0, time.UTC)
	due := now.Add(10 * time.Hour)
	entries := []HomeEntry{
		{Row: homeDeal(3), Shown: Shown{State: StateWaiting}},
		{Row: homeDeal(2), Shown: Shown{State: StateActNow, DueAt: &due}},
		{Row: homeDeal(1), Shown: Shown{State: StateActNow}, Loc: time.FixedZone("east", 7*3600)},
		{Row: homeDeal(4), Shown: Shown{State: StateActNow}},
		{Row: homeDeal(5), Shown: Shown{State: StateWaiting}, ReviewRank: 1},
		{Row: homeDeal(6), Shown: Shown{State: StateWaiting}, ReviewRank: 2},
		{Row: homeDeal(1), Shown: Shown{State: StateWaiting}},
	}
	OrderHome(entries, now, time.UTC)
	for i, want := range []byte{6, 5, 1, 2, 4, 1, 3} {
		if got := entries[i].Row.Id[0]; got != want {
			t.Fatalf("position %d got %d, want %d", i, got, want)
		}
	}
}
