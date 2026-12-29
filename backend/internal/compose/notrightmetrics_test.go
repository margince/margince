// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build !integration

package compose

import (
	"strings"
	"testing"
)

func TestTheNotRightGaugeRendersOneSeriesPerReason(t *testing.T) {
	t.Parallel()
	var out strings.Builder
	if err := writeNotRight(&out, map[string]int64{"wrong_contact": 2, "too_early": 1}); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"# TYPE margince_home_not_right_reasons gauge",
		`margince_home_not_right_reasons{reason="wrong_contact"} 2`,
		`margince_home_not_right_reasons{reason="already_done"} 0`,
		`margince_home_not_right_reasons{reason="too_early"} 1`,
		`margince_home_not_right_reasons{reason="not_a_request"} 0`,
	} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("the scrape does not carry %q:\n%s", want, out.String())
		}
	}
}
