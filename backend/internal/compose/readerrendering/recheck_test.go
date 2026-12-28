// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package readerrendering

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	activitiesapi "github.com/margince/margince/backend/internal/contracts/activities"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// movingActivity answers the activity as it was on the first read. Every read
// after answers what `later` makes of it: the row changing while the model writes.
type movingActivity struct {
	activity commonapi.Activity
	later    func(commonapi.Activity) (commonapi.Activity, error)
	reads    int
}

func (m *movingActivity) GetActivityContent(context.Context, ids.ActivityID, storekit.ArchivedFilter) (commonapi.Activity, error) {
	m.reads++
	if m.reads == 1 {
		return m.activity, nil
	}
	return m.later(m.activity)
}

func renderMoving(t *testing.T, rows *movingActivity, lane *recordingLane) (activitiesapi.ActivityReaderRendering, error) {
	t.Helper()
	now := clocktest.Now(t)
	svc := NewService(nil, rows, func() time.Time { return now }).WithLane(lane)
	return svc.Render(reader("en"), ids.From[ids.ActivityKind](ids.UUID(rows.activity.Id)), nil)
}

func TestARowThatChangedWhileTheModelWroteShowsNoRendering(t *testing.T) {
	version := commonapi.RowVersion(3)
	cases := map[string]func(commonapi.Activity) (commonapi.Activity, error){
		"archived, held or out of the audience": func(commonapi.Activity) (commonapi.Activity, error) {
			return commonapi.Activity{}, apperrors.ErrNotFound
		},
		"withheld from the reader": func(a commonapi.Activity) (commonapi.Activity, error) {
			a.ContentState = new(commonapi.ActivityContentStateWithheld)
			return a, nil
		},
		"edited": func(a commonapi.Activity) (commonapi.Activity, error) {
			a.Body = new(germanBody + " Nachtrag.")
			return a, nil
		},
		"a new version": func(a commonapi.Activity) (commonapi.Activity, error) {
			a.Version = new(version + 1)
			return a, nil
		},
	}
	for name, later := range cases {
		activity := note(commonapi.ActivityKindNote, germanBody, nil)
		activity.Version = &version
		lane := &recordingLane{reply: englishReply}
		got, err := renderMoving(t, &movingActivity{activity: activity, later: later}, lane)
		if !errors.Is(err, apperrors.ErrNotFound) || got.Body != nil {
			t.Errorf("%s: rendering %+v, %v, want ErrNotFound and nothing shown", name, got, err)
		}
		if len(lane.sent) != 1 {
			t.Errorf("%s: the model was asked %d times, want once before the row moved", name, len(lane.sent))
		}
	}

	unmoved := note(commonapi.ActivityKindNote, germanBody, nil)
	unmoved.Version = &version
	same := func(a commonapi.Activity) (commonapi.Activity, error) { return a, nil }
	if got, err := renderMoving(t, &movingActivity{activity: unmoved, later: same}, &recordingLane{reply: englishReply}); err != nil || got.Body == nil {
		t.Errorf("a row that did not move is refused: %+v, %v", got, err)
	}
}

func TestTextPastTheLimitIsRefusedEvenInTheReadersLanguage(t *testing.T) {
	de := commonapi.ActivityLanguageDe
	long := strings.Repeat(germanBody+" ", MaxSourceRunes/len([]rune(germanBody))+1)
	lane := &recordingLane{reply: englishReply}
	if _, err := render(reader("de"), t, note(commonapi.ActivityKindNote, long, &de), lane); !errors.Is(err, ErrTooLong) {
		t.Errorf("an oversized German note for a German reader: %v, want ErrTooLong", err)
	}
	if len(lane.sent) != 0 {
		t.Error("an oversized note reached the model")
	}
}

func TestTheTextsOwnLanguageWinsOverAStaleLabel(t *testing.T) {
	stale := commonapi.ActivityLanguageDe
	english := "We talked about the renewal. They want to see the offer by Friday, and purchasing is no longer against the price."
	lane := &recordingLane{reply: englishReply}
	got, err := render(reader("en"), t, note(commonapi.ActivityKindNote, english, &stale), lane)
	if err != nil {
		t.Fatal(err)
	}
	if !got.Unchanged || got.SourceLanguage == nil || *got.SourceLanguage != "en" || len(lane.sent) != 0 {
		t.Errorf("an English note labelled de, read in English: %+v after %d calls, want unchanged with no call", got, len(lane.sent))
	}

	unplaced := note(commonapi.ActivityKindNote, "Termin ok.", &stale)
	unplaced.Subject = new("Ok")
	if got, err := render(reader("de"), t, unplaced, &recordingLane{}); err != nil || !got.Unchanged {
		t.Errorf("text the detector cannot place keeps its stored label: %+v, %v", got, err)
	}
}
