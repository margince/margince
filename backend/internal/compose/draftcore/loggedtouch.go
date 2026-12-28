// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package draftcore

import (
	"context"
	"slices"
	"time"

	"github.com/margince/margince/backend/internal/compose/activitywhen"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/shared/kernel/convstate"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/occurredday"
	"github.com/margince/margince/backend/internal/shared/kernel/relstrength"
)

// ClassifyWithLogged counts past meetings as prior contact, even without mail.
// A note is internal and never counts. A meeting counts as our side: nothing
// claims the contact wrote.
func ClassifyWithLogged(now time.Time, zone *time.Location, lastIn, lastOut occurredday.Moment, activities []commonapi.Activity) convstate.State {
	if logged := lastLoggedTouch(activities, now, zone); !logged.At.IsZero() &&
		(lastOut.At.IsZero() || convstate.Starts(logged, zone).After(convstate.Starts(lastOut, zone))) {
		lastOut = logged
	}
	return convstate.Classify(now, lastIn, lastOut, zone)
}

// Date-only anchors can sort differently once read in the record calendar.
func lastLoggedTouch(activities []commonapi.Activity, now time.Time, zone *time.Location) occurredday.Moment {
	var latest occurredday.Moment
	for _, activity := range activities {
		if !CountsAsContact(activity, now, zone) {
			continue
		}
		moment := activitywhen.MomentOf(activity)
		if latest.At.IsZero() || convstate.Starts(moment, zone).After(convstate.Starts(latest, zone)) {
			latest = moment
		}
	}
	return latest
}

// IsLoggedKind reports the kinds a rep writes down about contact outside the
// mailbox.
func IsLoggedKind(kind commonapi.ActivityKind) bool {
	return kind == commonapi.ActivityKindNote || kind == commonapi.ActivityKindMeeting
}

// CountsAsContact reports whether a logged row is an exchange with the contact,
// which is only a meeting that took place. A note is the rep's own writing, so it
// opens no conversation, however recent.
func CountsAsContact(activity commonapi.Activity, now time.Time, zone *time.Location) bool {
	return activity.Kind == commonapi.ActivityKindMeeting && IsLoggedTouch(activity, now, zone)
}

// IsLoggedTouch reports a note or meeting that has happened by now in zone
// (occurredday.Happened), the Go form of relstrength.HappenedByNowSQL. A
// meeting is contact once it is past and nobody called it off
// (relstrength.HadContact); nobody has to report it held.
func IsLoggedTouch(activity commonapi.Activity, now time.Time, zone *time.Location) bool {
	at := activitywhen.MomentOf(activity)
	if !IsLoggedKind(activity.Kind) || !occurredday.Happened(string(activity.Kind), at, now, zone) {
		return false
	}
	var status string
	if activity.MeetingStatus != nil {
		status = string(*activity.MeetingStatus)
	}
	if activity.Kind == commonapi.ActivityKindMeeting {
		return relstrength.HadContact(string(activity.Kind), status, "", at, now, zone)
	}
	return relstrength.MeetingStatusNotCalledOff(status)
}

// LoggedOn names the record whose newest logged touch a draft reads: a
// contact, company or lead, narrowed to one project when the draft is.
type LoggedOn struct {
	RecordType string
	ID         ids.UUID
	ProjectID  *ids.ProjectID
}

// LoggedTouchReader reads the newest past meeting on one record that the caller
// may read. The timeline page a draft folds is bounded, and a meeting older
// than a page of newer activity is still contact.
type LoggedTouchReader interface {
	NewestLoggedTouch(ctx context.Context, on LoggedOn, now time.Time) ([]commonapi.Activity, error)
}

// WithNewestLogged is rows with the newest past meeting on the record added,
// for ClassifyWithLogged. A nil reader adds nothing.
func WithNewestLogged(ctx context.Context, reader LoggedTouchReader, on LoggedOn, now time.Time, rows []commonapi.Activity) ([]commonapi.Activity, error) {
	if reader == nil {
		return rows, nil
	}
	newest, err := reader.NewestLoggedTouch(ctx, on, now)
	if err != nil {
		return nil, err
	}
	return append(slices.Clone(rows), newest...), nil
}
