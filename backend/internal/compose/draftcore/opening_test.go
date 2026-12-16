// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package draftcore_test

import (
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/compose/draftcheck"
	"github.com/margince/margince/backend/internal/compose/draftcore"
)

func TestAnOpeningNeverEndsInsideALink(t *testing.T) {
	t.Parallel()
	words := strings.Repeat("a ", 184)
	got := draftcore.Opening(words+"https://ours.example.test/prices/secret", 400)
	if links := draftcheck.LinksIn(got); len(links) != 0 {
		t.Fatalf("the opening carries the cut link %v", links)
	}
	if got != strings.TrimSpace(words) {
		t.Errorf("the opening lost the words before the link: %q", got)
	}
	whole := words + "https://ours.example.test/p. More words follow here."
	if links := draftcheck.LinksIn(draftcore.Opening(whole, 400)); len(links) != 1 || links[0] != "https://ours.example.test/p" {
		t.Errorf("a link that ends before the bound was lost: %v", links)
	}
}

func TestAnOpeningNeverKeepsTheStartOfALongerAddress(t *testing.T) {
	t.Parallel()
	words := strings.Repeat("a ", 180)
	got := draftcore.Opening(words+"https://ours.example.test/p(the-rest-of-the-address", 400)
	if links := draftcheck.LinksIn(got); len(links) != 0 {
		t.Fatalf("the opening keeps part of a longer address: %v", links)
	}
}
