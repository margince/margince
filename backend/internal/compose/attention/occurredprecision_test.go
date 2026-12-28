// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package attention

import (
	"context"
	"testing"
	"time"

	briefapi "github.com/margince/margince/backend/internal/contracts/brief"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// A meeting's time reaches its row with the precision it was stored with, and
// every other row still states one, because the wire requires it.
func TestEveryWorklistRowStatesHowToReadItsTime(t *testing.T) {
	t.Parallel()
	asOf := time.Date(2026, 3, 10, 15, 0, 0, 0, time.UTC)
	day := commonapi.OccurredPrecisionOccurredPrecisionDay
	started := time.Date(2026, 3, 10, 12, 0, 0, 0, time.UTC)
	rows := []ranked{
		classifyMeeting(meetingItem(Meeting{
			ID: ids.New[ids.ActivityKind]().UUID, Subject: "Fair day two", StartsAt: started.Add(24 * time.Hour), Precision: day,
		}), asOf),
		classifyMeeting(meetingItem(Meeting{
			ID: ids.New[ids.ActivityKind]().UUID, Subject: "Review", StartsAt: asOf.Add(time.Hour),
		}), asOf),
		{item: briefapi.WorklistItem{Id: "no-time", Source: briefapi.WorklistItemSourceBatch}},
	}

	got := map[string]commonapi.OccurredPrecision{}
	for _, item := range renderInOrder(rows, ids.UUID{}) {
		title := item.Id
		if item.Title != nil {
			title = *item.Title
		}
		got[title] = item.OccurredPrecision
	}
	want := map[string]commonapi.OccurredPrecision{
		"Fair day two": day,
		"Review":       commonapi.OccurredPrecisionOccurredPrecisionInstant,
		"no-time":      commonapi.OccurredPrecisionOccurredPrecisionInstant,
	}
	for title, precision := range want {
		if got[title] != precision {
			t.Errorf("%s states %q, want %q", title, got[title], precision)
		}
	}
}

// A day meeting has no start to be near or past. It never raises meeting_soon
// and is never overdue, read before or after its stored noon.
func TestADayMeetingIsNeverAboutToStartOrLate(t *testing.T) {
	t.Parallel()
	noon := time.Date(2026, 3, 10, 12, 0, 0, 0, time.UTC)
	for _, asOf := range []time.Time{noon.Add(-time.Hour), noon.Add(3 * time.Hour)} {
		row := classifyMeeting(meetingItem(Meeting{
			ID: ids.New[ids.ActivityKind]().UUID, Subject: "Trade fair", StartsAt: noon,
			Precision: commonapi.OccurredPrecisionOccurredPrecisionDay,
		}), asOf)
		for _, because := range row.item.Because {
			if because.Kind == "meeting_soon" {
				t.Errorf("at %v a day meeting says meeting_soon", asOf)
			}
		}
		if row.item.Overdue != nil && *row.item.Overdue {
			t.Errorf("at %v a day meeting is marked overdue", asOf)
		}
	}
}

// laneWindows answers each meeting lane with rows and keeps the window it was asked.
type laneWindows struct {
	rows  []Meeting
	today *MeetingWindow
}

func (w *laneWindows) Today(_ context.Context, window MeetingWindow, _ int, _ TaskScope, _ ids.UUID) ([]Meeting, bool, error) {
	w.today = &window
	return w.rows, false, nil
}

func zoneOf(t *testing.T, name string) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation(name)
	if err != nil {
		t.Fatal(err)
	}
	return loc
}

// The meetings lane asks for today's day meetings by their date, which the
// installation zone names. A day meeting stays on it for its whole date, east
// and west of UTC. Timed meetings keep the window from now.
func TestTheMeetingsLaneAsksForTodaysDayMeetingsByDate(t *testing.T) {
	t.Parallel()
	tenth := time.Date(2026, 3, 10, 12, 0, 0, 0, time.UTC)
	for _, c := range []struct {
		zone string
		hour int
	}{{"Pacific/Auckland", 23}, {"America/Los_Angeles", 8}, {"Asia/Tokyo", 23}, {"UTC", 0}} {
		loc := zoneOf(t, c.zone)
		lanes := &laneWindows{}
		svc := &Service{meetings: lanes, zone: func(context.Context) (*time.Location, error) { return loc, nil }}
		asOf := time.Date(2026, 3, 10, c.hour, 30, 0, 0, loc)
		if _, _, err := svc.meetingsAhead(context.Background(), asOf, asOf.Add(time.Hour)); err != nil {
			t.Fatal(err)
		}
		got := *lanes.today
		if !got.DaysFrom.Equal(tenth) || !got.DaysUntil.Equal(tenth.AddDate(0, 0, 1)) || !got.From.Equal(asOf) {
			t.Errorf("%s at %v asks %+v, want 10 March's anchor and timed meetings from now", c.zone, asOf, got)
		}
	}
}
