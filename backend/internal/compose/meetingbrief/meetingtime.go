// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package meetingbrief

import (
	"time"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
)

// bookedSeconds is the meeting's length as the wire carries it.
func (in Input) bookedSeconds() *int {
	if in.DurationSeconds == nil {
		return nil
	}
	seconds := int(*in.DurationSeconds)
	return &seconds
}

// startsPrecision says how to read the start the wire carries.
func (in Input) startsPrecision() *crmcontracts.OccurredPrecision {
	precision := crmcontracts.OccurredPrecisionOccurredPrecisionInstant
	if in.StartsDateOnly {
		precision = crmcontracts.OccurredPrecisionOccurredPrecisionDay
	}
	return &precision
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
