// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// Package activitywhen says when an activity happened, as a prompt states it.
// A brief or a draft then never shows a day entry's stored noon.
package activitywhen

import (
	"time"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/shared/kernel/occurredday"
)

// Text is an activity's time for a prompt: the date of a day entry and the
// RFC 3339 instant otherwise. A day's stored noon is no time anybody named.
func Text(a commonapi.Activity) string {
	return occurredday.When(MomentOf(a))
}

// MomentOf is an activity's time as occurredday reads it.
func MomentOf(a commonapi.Activity) occurredday.Moment {
	return occurredday.Moment{At: a.OccurredAt, DateOnly: occurredday.IsDay(a.OccurredPrecision)}
}

// StampOf is a wire time and its precision as occurredday reads them: a zero
// time when the wire sent none.
func StampOf(at *time.Time, precision *commonapi.OccurredPrecision) occurredday.Moment {
	if at == nil {
		return occurredday.Moment{}
	}
	return occurredday.Moment{At: *at, DateOnly: occurredday.IsStatedDay(precision)}
}

// PrecisionOf is the wire precision of a time occurredday reads.
func PrecisionOf(m occurredday.Moment) *commonapi.OccurredPrecision {
	if m.DateOnly {
		return new(commonapi.OccurredPrecisionOccurredPrecisionDay)
	}
	return new(commonapi.OccurredPrecisionOccurredPrecisionInstant)
}

// Stated is the wire precision of a row a reader found. It is nil when there
// was no row ("" from a SQL coalesce): a missing time has no precision.
func Stated(precision string) *commonapi.OccurredPrecision {
	if precision == "" {
		return nil
	}
	out := commonapi.OccurredPrecision(precision)
	return &out
}
