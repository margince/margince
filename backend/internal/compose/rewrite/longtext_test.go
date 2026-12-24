// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package rewrite

// The rep's text decides how often each reader runs. One that read the whole
// text again for each line or sentence would not finish these.

import (
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/shared/kernel/textlang"
)

func TestManyWrappedLinesAreJoinedInOnePass(t *testing.T) {
	const lines = 40_000
	got := unwrapped(strings.TrimSuffix(strings.Repeat("a\n", lines), "\n"))
	if len(got) != 1 || len(got[0]) != 2*lines-1 {
		t.Fatalf("got %d lines, want one sentence of %d words", len(got), lines)
	}
}

func TestManySentencesAreAlignedInOnePass(t *testing.T) {
	sentences := make([]string, 40_000)
	for i := range sentences {
		sentences[i] = "Ab."
	}
	if lost, ok := firstUnclaimed(textlang.English, sentences, sentences); !ok {
		t.Fatalf("an answer that repeats the source lost %q", lost)
	}
}
