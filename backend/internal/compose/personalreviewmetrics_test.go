// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build !integration

package compose

import (
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/compose/sellerday"
)

func TestPersonalReviewGaugeDistinguishesReadableAdviceFromGaps(t *testing.T) {
	t.Parallel()
	var out strings.Builder
	if err := writePersonalReviews(&out, sellerday.ReviewCounts{Current: 7, Previous: 4, Hidden: 2}); err != nil {
		t.Fatal(err)
	}
	const want = `# TYPE margince_home_reviews gauge
margince_home_reviews{state="current"} 7
margince_home_reviews{state="previous"} 4
margince_home_reviews{state="hidden"} 2
margince_home_reviews{state="missing"} 0
`
	if !strings.HasSuffix(out.String(), want) {
		t.Errorf("personal review gauge:\n%s", out.String())
	}
}
