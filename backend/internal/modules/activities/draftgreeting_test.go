// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/shared/kernel/textlang"
)

func TestFallbackKeepsTheSendersOwnGreeting(t *testing.T) {
	const greeting = "Guten Tag Herr Dr. Muster,"
	_, body := DeterministicEmailDraft(DraftContext{Language: textlang.German, Recipient: "Max", LastName: "Muster", Greeting: greeting})
	if !strings.HasPrefix(body, greeting+"\n\n") {
		t.Fatalf("fallback = %q", body)
	}
}
