// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package dealstatus

// The stored standing read at one moment: when an item turns Act now, and the
// state a stored document shows at a given time.

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/margince/margince/backend/internal/shared/kernel/deadline"
)

// dueByEndOfDay is the day rule of Act now. The due time must fall before the
// first instant after the day that holds now.
func dueByEndOfDay(due *time.Time, now time.Time, loc *time.Location) bool {
	return deadline.Passed(due, dayEnd(now, loc))
}

// timedSellerTask says whether an obligation is the seller's own task or
// follow-up with a time of day. Such an item waits for its instant.
func timedSellerTask(hasTime bool, owner Owner, kind SourceKind) bool {
	return hasTime && owner == OwnerSeller && kind == SourceTask
}

// actsNow is the rule that puts an obligation in Act now. A timed seller task
// acts at its instant, so a call set for 13:00 stays Scheduled until 13:00.
// Any other dated item acts for the whole day it is due.
func actsNow(due *time.Time, hasTime bool, owner Owner, kind SourceKind, now time.Time, loc *time.Location) bool {
	if due != nil && timedSellerTask(hasTime, owner, kind) {
		return deadline.Arrived(due, now)
	}
	return dueByEndOfDay(due, now, loc)
}

// Shown is the standing as it reads at one moment.
type Shown struct {
	State      State
	Owner      Owner
	Source     Source
	DueAt      *time.Time
	DueHasTime bool
	// EventAt is when the cited source happened or was written.
	EventAt *time.Time
}

// DecodeStored reads a stored document back.
func DecodeStored(raw json.RawMessage) (Stored, error) {
	var doc Stored
	if err := json.Unmarshal(raw, &doc); err != nil {
		return Stored{}, fmt.Errorf("read a stored standing: %w", err)
	}
	// A standing can outlive the rule that assumed every meeting owed mail.
	if doc.Source.Kind == SourceFollowUp {
		doc.State, doc.Owner, doc.Source = StateWaiting, OwnerBuyer, storedRef{Kind: SourceNone}
		doc.Move, doc.DueAt, doc.EventAt, doc.DueHasTime = nil, nil, nil, false
	}
	if doc.Pending != nil && doc.Pending.Source.Kind == SourceFollowUp {
		doc.Pending = nil
	}
	return doc, nil
}

// StateAt is the state a stored standing shows at now, in the reader's zone.
// A Scheduled item turns Act now on its day. So does the item a Suggested or
// Review state hid. Every other state holds until the next recompute.
func StateAt(now time.Time, loc *time.Location, stored Stored) Shown {
	shown := Shown{
		State: stored.State, Owner: stored.Owner, DueAt: stored.DueAt, DueHasTime: stored.DueHasTime,
		Source: sourceOf(stored.Source), EventAt: stored.EventAt,
	}
	switch {
	case stored.State == StateScheduled && actsNow(stored.DueAt, stored.DueHasTime, stored.Owner, stored.Source.Kind, now, loc):
		shown.State = StateActNow
	case (stored.State == StateSuggested || stored.State == StateReview) && stored.Pending != nil &&
		actsNow(stored.Pending.DueAt, stored.Pending.DueHasTime, stored.Pending.Owner, stored.Pending.Source.Kind, now, loc):
		p := stored.Pending
		shown = Shown{State: StateActNow, Owner: p.Owner, Source: sourceOf(p.Source), DueAt: p.DueAt, DueHasTime: p.DueHasTime, EventAt: p.EventAt}
	}
	return shown
}

func sourceOf(ref storedRef) Source {
	source := Source{Kind: ref.Kind}
	if ref.ActivityID != nil {
		source.ActivityID = *ref.ActivityID
	}
	return source
}
