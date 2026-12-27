// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package values

import "testing"

func TestAZoneNameIsTakenOnlyInItsCanonicalSpelling(t *testing.T) {
	for _, name := range []string{"Europe/Berlin", "America/Argentina/Buenos_Aires", "UTC"} {
		if err := ZoneName(name); err != nil {
			t.Errorf("ZoneName(%q) = %v, want it accepted", name, err)
		}
	}
	for _, name := range []string{"Europe//Berlin", "./Europe/Berlin", "Europe/./Berlin", "Europe/Berlin/"} {
		if err := ZoneName(name); err == nil {
			t.Errorf("ZoneName(%q) accepted a spelling the database does not know", name)
		}
	}
}
