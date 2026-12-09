// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package webhooks

import "testing"

func TestTargetOriginKeepsOnlySchemeAndHost(t *testing.T) {
	for target, want := range map[string]string{
		"https://hooks.example.com/services/T0/B0/stands-in-for-a-token?x=1#f": "https://hooks.example.com",
		"https://user:pass@receiver.example:8443/hook":                         "https://receiver.example:8443",
		"https://receiver.example":                                             "https://receiver.example",
		"not a url":                                                            "",
		"":                                                                     "",
	} {
		if got := targetOrigin(target); got != want {
			t.Errorf("targetOrigin(%q) = %q, want %q", target, got, want)
		}
	}
}
