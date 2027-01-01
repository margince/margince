// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package sellerday

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/modules/agents/runner"
	"github.com/margince/margince/backend/internal/modules/identity"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// ReviewProcessor identifies the daily check across storage and scheduling.
const ReviewProcessor = "review"

// ReviewTimeKey names the stored time preference.
const ReviewTimeKey = ReviewProcessor + ".time"

// ReviewTime distinguishes the requested hour from the next permitted check.
type ReviewTime struct {
	Before, Requested, Effective, Zone string
	Next                               time.Time
	Consumed, Busy                     bool
	grant                              ids.UUID
	policy, date                       string
}

func localMinute(h identity.WorkingHours, request string) (int, error) {
	t, err := time.Parse("15:04", request)
	if err != nil || t.Format("15:04") != request || h.EndMinute <= h.StartMinute {
		return 0, apperrors.ErrInvalidArgument
	}
	return max(h.StartMinute, min(h.EndMinute-60, t.Hour()*60+t.Minute())), nil
}

// Walk real minutes on the selected working day. Local wall times can occur twice or never.
func nextDailyCheck(h identity.WorkingHours, now time.Time, request string, used bool) (time.Time, error) {
	loc, err := h.Location()
	if err != nil {
		return time.Time{}, err
	}
	local := now.In(loc)
	minute := 0
	if request != "" {
		minute, err = localMinute(h, request)
		if err != nil {
			return time.Time{}, err
		}
	}
	for offset := 0; offset <= 8; offset++ {
		if offset == 0 && used {
			continue
		}
		day := storekit.StartOfDay(time.Date(local.Year(), local.Month(), local.Day()+offset, 12, 0, 0, 0, loc), loc)
		if request == "" {
			return laterCheck(day, local), nil
		}
		if !h.Works((int(day.Weekday())+6)%7 + 1) {
			continue
		}
		for at := laterCheck(day, local); at.Day() == day.Day(); at = at.Add(time.Minute) {
			m := at.Hour()*60 + at.Minute()
			if m >= minute && m < h.EndMinute {
				return at, nil
			}
		}
	}
	return time.Time{}, apperrors.ErrInvalidArgument
}

func laterCheck(day, now time.Time) time.Time {
	if day.Before(now) {
		return now.Truncate(time.Minute)
	}
	return day
}

// ReviewTimeTx reads the grant and slot under the same lock as the scheduler.
func ReviewTimeTx(ctx context.Context, tx pgx.Tx, now time.Time, request string) (ReviewTime, error) {
	reader, err := auth.OwnSeat(ctx)
	if err != nil {
		return ReviewTime{}, err
	}
	if err := lockReviewSeat(ctx, tx, reader); err != nil {
		return ReviewTime{}, err
	}
	stamp, _, err := readReviewStamp(ctx, tx, now, false)
	if err != nil {
		return ReviewTime{}, err
	}
	if stamp.passport.IsZero() {
		return ReviewTime{}, apperrors.ErrPermissionDenied
	}
	user := ids.From[ids.UserKind](reader)
	day, err := reviewDayTx(ctx, tx, user, now)
	if err != nil {
		return ReviewTime{}, err
	}
	key := runner.HomeReviewSpec().TriggerRef(calendarDate(day.local), user)
	if err := day.loadSlots(ctx, tx, key); err != nil {
		return ReviewTime{}, err
	}
	h := day.hours
	view := ReviewTime{Before: day.preferred, Requested: request, Zone: h.Timezone, Consumed: day.used > 0, Busy: day.busy, grant: stamp.passport, policy: fmt.Sprint(h), date: day.local.Format(time.DateOnly)}
	if request != "" {
		minute, err := localMinute(h, request)
		if err != nil {
			return ReviewTime{}, err
		}
		view.Effective = fmt.Sprintf("%02d:%02d", minute/60, minute%60)
	}
	view.Next, err = nextDailyCheck(h, now, request, view.Consumed)
	view.Next = view.Next.UTC()
	return view, err
}

// Leave the first review and recovery of hidden work on the normal path.
// A change to another reader's records also moves the shared cursor.
func (d reviewDay) beforeDaily(stamp reviewStamp) bool {
	if d.preferred == "" || d.used != 0 || !stamp.readable() {
		return false
	}
	minute, err := localMinute(d.hours, d.preferred)
	return err == nil && (!d.onShift || d.local.Hour()*60+d.local.Minute() < minute)
}

func (d reviewDay) deferDaily(stamp reviewStamp) bool {
	return d.beforeDaily(stamp) && (!d.onShift || stamp.saved == stamp.cursor)
}

func (s Scheduler) unchangedBeforeDaily(ctx context.Context, stamp reviewStamp, day reviewDay) (bool, error) {
	// The saved cursor stays behind until the next review, so remember the answer
	// for this cursor instead of reading the whole portfolio on every tick.
	const memo = "home_review:unchanged"
	key := fmt.Sprintf("%s:%s:%x:%x:%s", stamp.passport, stamp.revision, stamp.cursor, stamp.access, day.local.Format("2006-01-02T15"))
	if s.Seeded.Has(day.local, memo, key) {
		return true, nil
	}
	saved, found, err := s.savedReview(ctx, stamp, day.local)
	if err != nil || !found {
		return false, err
	}
	in, err := s.evidence(ctx, stamp, nil, day.local)
	if err != nil {
		return false, err
	}
	if err := stamp.bindOriginalDay(&in, saved.Result); err != nil {
		return false, err
	}
	unchanged := !in.Partial && in.Revision == saved.Revision
	if unchanged {
		s.Seeded.Add(memo, key)
	}
	return unchanged, nil
}
