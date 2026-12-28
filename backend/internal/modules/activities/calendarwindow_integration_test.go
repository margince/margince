// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package activities

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	activitiesapi "github.com/margince/margince/backend/internal/contracts/activities"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

func TestCalendarWindowShowsOnlyTheReadersMeetings(t *testing.T) {
	t.Parallel()
	e := setupLoad(t)
	h := Handlers{store: storeKnowing(e)}
	from := requestInstant
	until := from.AddDate(0, 0, 7)
	for _, entry := range []struct {
		other bool
		at    time.Time
		kind  string
	}{
		{false, from, KindMeeting}, {true, from.Add(time.Hour), KindMeeting}, {false, until, KindMeeting}, {false, from, "note"},
	} {
		actor, ok := principal.Actor(e.as())
		if !ok {
			t.Fatal("missing reader")
		}
		if entry.other {
			actor.UserID = e.other
			actor.ID = "human:" + e.other.String()
		}
		actor.Permissions.Objects["activity"] = principal.ObjectGrant{Read: true, Create: true}
		_, _, err := h.store.LogActivity(principal.WithActor(e.as(), actor), LogActivityInput{Kind: entry.kind, Subject: new("Session"), Source: "manual", OccurredAt: &entry.at})
		if err != nil {
			t.Fatal(err)
		}
	}
	params := activitiesapi.ListActivitiesParams{MyMeetings: new(true), OccurredAfter: &from, OccurredBefore: &until}
	r := httptest.NewRequest(http.MethodGet, "/v1/activities?my_meetings=true", nil)
	rec := httptest.NewRecorder()
	h.ListActivities(rec, r.WithContext(e.as()), params)
	var page commonapi.ActivityListResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &page); err != nil || rec.Code != http.StatusOK || len(page.Data) != 1 || !page.Data[0].OccurredAt.Equal(from) || page.Data[0].Kind != KindMeeting {
		t.Fatalf("calendar window: %d %s", rec.Code, rec.Body)
	}
	denied := httptest.NewRecorder()
	h.ListActivities(denied, r, params)
	if denied.Code != http.StatusForbidden {
		t.Fatalf("missing reader returned %d", denied.Code)
	}
}

func TestReviewReadsPastAgentNotesBeforeApplyingTheLimit(t *testing.T) {
	t.Parallel()
	e := setupLoad(t)
	store := storeKnowing(e)
	actor, ok := principal.Actor(e.as())
	if !ok {
		t.Fatal("missing reader")
	}
	actor.Permissions.Objects["activity"] = principal.ObjectGrant{Read: true, Create: true}
	ctx := principal.WithActor(e.as(), actor)
	for i, origin := range []string{"", OriginAgent, OriginAgent} {
		_, _, err := store.LogActivity(ctx, LogActivityInput{Kind: "note", Subject: new("Account update"), Body: new("The account review flags missing terms."), Source: "manual", Origin: origin, OccurredAt: new(requestInstant.Add(time.Duration(i) * time.Hour))})
		if err != nil {
			t.Fatal(err)
		}
	}
	rows, _, err := store.ListActivities(ctx, ListActivitiesInput{Kind: new("note"), WrittenByHuman: true, Limit: new(1)})
	if err != nil || len(rows) != 1 || !rows[0].OccurredAt.Equal(requestInstant) {
		t.Fatalf("expected the original note, got %v: %v", rows, err)
	}
}
