// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capture

import "testing"

// Several blank values always name the same one, whatever order a map yields.
func TestTwoBlankCredentialsAlwaysNameTheSameOne(t *testing.T) {
	blank := map[string]string{
		filledAccessToken: "", filledAppSecret: "", filledRefreshToken: "", filledOASecretKey: "",
	}
	first := requireFilled(blank).Error()
	for range 50 {
		if got := requireFilled(blank).Error(); got != first {
			t.Fatalf("blank values named %q, then %q", first, got)
		}
	}
}
