// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package meetingbrief

import (
	"time"

	"github.com/margince/margince/backend/internal/compose/activitywhen"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/shared/kernel/occurredday"
)

// bookedSeconds is the meeting's length as the wire carries it. A negative
// stored length is no length the contract can state, so it reads as unknown.
func (in Input) bookedSeconds() *int {
	if in.DurationSeconds == nil || *in.DurationSeconds < 0 {
		return nil
	}
	seconds := int(*in.DurationSeconds)
	return &seconds
}

// startsPrecision says how to read the start the wire carries.
func (in Input) startsPrecision() *commonapi.OccurredPrecision {
	return activitywhen.PrecisionOf(occurredday.Moment{At: in.StartsAt, DateOnly: in.StartsDateOnly})
}

// today is the brief's own date in the installation zone, as the prompt states
// it.
func (in Input) today() string {
	zone := in.Zone
	if zone == nil {
		zone = time.UTC
	}
	return in.Now.In(zone).Format(time.DateOnly)
}
