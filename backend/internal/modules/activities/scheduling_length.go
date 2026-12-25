// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"slices"
	"time"

	activitiesapi "github.com/margince/margince/backend/internal/contracts/activities"
	"github.com/margince/margince/backend/internal/platform/httperr"
)

// bookingLength is the profile at the length a guest asked for, or at its
// default when the page does not offer that length. Opening the page uses it,
// so an old or mistyped length link still opens.
func bookingLength(profile activitiesapi.SchedulingProfile, requested *int) activitiesapi.SchedulingProfile {
	profile.DurationMinutes = offeredLength(bookingLengths(profile), requested)
	return profile
}

// chosenLength is the profile at the length a guest chose on the page. Times
// and bookings refuse a length the page no longer offers. A silent default
// would book a guest at a length the page did not show.
func chosenLength(profile activitiesapi.SchedulingProfile, requested *int) (activitiesapi.SchedulingProfile, error) {
	if requested != nil && !slices.Contains(bookingLengths(profile), *requested) {
		return profile, httperr.Validation("l", "length_not_offered", "This meeting length is no longer offered. Choose another length.")
	}
	return bookingLength(profile, requested), nil
}

// checkChosenSlot refuses a booking whose slot length differs from the length
// the guest chose on the page.
func checkChosenSlot(profile activitiesapi.SchedulingProfile, requested *int, start, end time.Time) error {
	profile, err := chosenLength(profile, requested)
	if err != nil {
		return err
	}
	if end.Sub(start) != time.Duration(profile.DurationMinutes)*time.Minute {
		return httperr.Validation("end", "duration", "Choose a time offered by this booking page")
	}
	return nil
}

// bookingLengths are the meeting lengths a page offers, its default first.
func bookingLengths(profile activitiesapi.SchedulingProfile) []int {
	lengths := []int{profile.DurationMinutes}
	if profile.OfferedLengths != nil {
		for _, length := range *profile.OfferedLengths {
			if !slices.Contains(lengths, length) {
				lengths = append(lengths, length)
			}
		}
	}
	return lengths
}

// offeredLength is the length a booking runs at: the requested one when
// lengths offers it, else the default that lengths names first.
func offeredLength(lengths []int, requested *int) int {
	if requested != nil && slices.Contains(lengths, *requested) {
		return *requested
	}
	return lengths[0]
}
