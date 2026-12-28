// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package optional

import "testing"

func TestOrEmptyReadsNilAsNoText(t *testing.T) {
	t.Parallel()
	if got := OrEmpty(nil); got != "" {
		t.Errorf("OrEmpty(nil) = %q, want no text", got)
	}
	if got := OrEmpty(new(" kept ")); got != " kept " {
		t.Errorf("OrEmpty = %q, want the text unchanged", got)
	}
}

func TestNonEmptyIsNilOnlyForTheEmptyString(t *testing.T) {
	t.Parallel()
	if got := NonEmpty(""); got != nil {
		t.Errorf("NonEmpty(\"\") = %q, want nil", *got)
	}
	if got := NonEmpty(" "); got == nil || *got != " " {
		t.Errorf("NonEmpty(\" \") = %v, want a pointer to the space", got)
	}
}
