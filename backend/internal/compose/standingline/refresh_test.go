// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package standingline

import (
	"context"
	"errors"
	"testing"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/ports/model"
)

// goneActivity answers every read of the activity with one refusal.
type goneActivity struct{ err error }

func (g goneActivity) GetActivity(context.Context, ids.ActivityID, storekit.ArchivedFilter) (commonapi.Activity, error) {
	return commonapi.Activity{}, g.err
}

func (g goneActivity) ListActivities(context.Context, activities.ListActivitiesInput) ([]commonapi.Activity, storekit.Page, error) {
	return nil, storekit.Page{}, g.err
}

func (g goneActivity) AwaitsThreadVerdict(context.Context, ids.ActivityID) (bool, error) {
	return false, g.err
}

func (g goneActivity) AllModelReadable(context.Context, []ids.UUID) (bool, error) {
	return false, g.err
}

// countedLane counts the model calls a check makes.
type countedLane struct{ calls int }

func (l *countedLane) Complete(context.Context, model.Request) (model.Response, error) {
	l.calls++
	return model.Response{}, errors.New("no model call was expected")
}

func TestAnArchivedOrDeletedActivityHasNoLineToCheck(t *testing.T) {
	for name, gone := range map[string]error{"deleted": apperrors.ErrNotFound, "archived": apperrors.ErrArchived} {
		t.Run(name, func(t *testing.T) {
			lane := &countedLane{}
			refresher := NewRefresher(nil, goneActivity{err: gone}, lane, func() string { return "" }, nil)
			if err := refresher.Refresh(context.Background(), ids.From[ids.ActivityKind](ids.NewV7())); err != nil {
				t.Fatalf("Refresh = %v, want nil: the check is done", err)
			}
			if lane.calls != 0 {
				t.Errorf("the check called the model %d times, want none", lane.calls)
			}
		})
	}
}

func TestAnotherReadFailureStillFailsTheCheck(t *testing.T) {
	refresher := NewRefresher(nil, goneActivity{err: errors.New("database unavailable")}, &countedLane{}, func() string { return "" }, nil)
	if err := refresher.Refresh(context.Background(), ids.From[ids.ActivityKind](ids.NewV7())); err == nil {
		t.Fatal("Refresh = nil for a failed read, want the error so the job retries")
	}
}
