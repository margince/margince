// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package meetingbrief

import "testing"

// The contract states a length of zero or more. A negative stored length is
// read as no length at all.
func TestANegativeMeetingLengthIsNoLength(t *testing.T) {
	in := fullInput()
	in.DurationSeconds = new(int32(-1800))
	if got := in.bookedSeconds(); got != nil {
		t.Errorf("a negative length reached the wire as %d", *got)
	}
	in.DurationSeconds = new(int32(1800))
	if got := in.bookedSeconds(); got == nil || *got != 1800 {
		t.Errorf("a half-hour meeting reads %v, want 1800 seconds", got)
	}
}
