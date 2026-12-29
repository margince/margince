// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build !integration

package compose

import (
	"strings"
	"testing"
)

func TestTheHolderReviewGaugeRendersOneSeriesPerState(t *testing.T) {
	t.Parallel()
	var out strings.Builder
	if err := writeHolderReviews(&out, 3, 5); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"# TYPE margince_home_holder_reviews gauge",
		`margince_home_holder_reviews{state="open"} 3`,
		`margince_home_holder_reviews{state="settled"} 5`,
	} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("the scrape does not carry %q:\n%s", want, out.String())
		}
	}
}
