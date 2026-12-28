// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package magic

import (
	"slices"
	"testing"

	briefapi "github.com/margince/margince/backend/internal/contracts/brief"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
)

func linesOfLength(n int) []commonapi.MagicLine {
	return make([]commonapi.MagicLine, n)
}

func TestALaneReadToItsBoundIsNamedCut(t *testing.T) {
	floor, whole := true, false
	cases := []struct {
		name    string
		receipt briefapi.MagicReceipt
		want    []briefapi.MagicReceiptCutAtLimit
	}{
		{"every lane under its bound", briefapi.MagicReceipt{
			Done: linesOfLength(2), NeedsYou: linesOfLength(4), CouldNotComplete: linesOfLength(0),
			Watching: linesOfLength(9), DoneIsFloor: &whole,
		}, []briefapi.MagicReceiptCutAtLimit{}},
		{"lanes at their bound", briefapi.MagicReceipt{
			Done: linesOfLength(5), NeedsYou: linesOfLength(5), CouldNotComplete: linesOfLength(5),
			DoneIsFloor: &whole,
		}, []briefapi.MagicReceiptCutAtLimit{
			briefapi.MagicReceiptCutAtLimitDone, briefapi.MagicReceiptCutAtLimitNeedsYou,
			briefapi.MagicReceiptCutAtLimitCouldNotComplete,
		}},
		{"a done floor under its bound", briefapi.MagicReceipt{
			Done: linesOfLength(1), DoneIsFloor: &floor,
		}, []briefapi.MagicReceiptCutAtLimit{briefapi.MagicReceiptCutAtLimitDone}},
	}
	for _, c := range cases {
		if got := cutLanes(c.receipt, 5); !slices.Equal(got, c.want) {
			t.Errorf("%s: cut = %v, want %v", c.name, got, c.want)
		}
	}
}
