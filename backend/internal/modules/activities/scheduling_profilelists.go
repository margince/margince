// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"fmt"
	"slices"
	"unicode/utf8"

	"github.com/margince/margince/backend/internal/shared/kernel/values"
)

// validateOfferedLengths holds a booking page to at most sixteen distinct
// lengths, each between a quarter hour and eight hours.
func validateOfferedLengths(lengths *[]int) error {
	if lengths == nil {
		return nil
	}
	if len(*lengths) > 16 {
		return &SchedulingArgumentError{Field: "offered_lengths", Code: faultTooMany, Message: "Choose at most sixteen meeting lengths"}
	}
	seen := map[int]bool{}
	for _, length := range *lengths {
		if length < 15 || length > 480 || seen[length] {
			return &SchedulingArgumentError{Field: "offered_lengths", Code: faultInvalid, Message: "Choose distinct meeting lengths between 15 and 480 minutes"}
		}
		seen[length] = true
	}
	return nil
}

// validateBlockingCalendars holds the calendars that block bookings to at
// most ten ids, none empty or longer than a provider id can be.
func validateBlockingCalendars(calendars *[]string) error {
	if calendars == nil {
		return nil
	}
	if len(*calendars) > 10 {
		return &SchedulingArgumentError{Field: fieldBlockingCalendars, Code: faultTooMany, Message: "Choose at most ten calendars"}
	}
	if slices.ContainsFunc(*calendars, func(id string) bool { return !values.HasVisibleText(id) }) {
		return &SchedulingArgumentError{Field: fieldBlockingCalendars, Code: faultInvalid, Message: "Remove the empty calendar entry"}
	}
	if slices.ContainsFunc(*calendars, func(id string) bool { return utf8.RuneCountInString(id) > maxSchedulingCalendar }) {
		return &SchedulingArgumentError{
			Field: fieldBlockingCalendars, Code: codeTooLong, Max: maxSchedulingCalendar,
			Message: fmt.Sprintf("A calendar id may be at most %d characters", maxSchedulingCalendar),
		}
	}
	return nil
}
