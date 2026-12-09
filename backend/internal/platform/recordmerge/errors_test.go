// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package recordmerge

import (
	"strings"
	"testing"
)

func TestAMergedAwayTargetIsAFaultOfTheTargetThatSaysWhereToMerge(t *testing.T) {
	field, code, message := (&MergedTargetError{Kind: "deal"}).FieldFault()
	if field != "target_id" || code != "merged_target" {
		t.Errorf("fault = %s %s, want target_id merged_target", field, code)
	}
	if !strings.Contains(message, "deal was merged away") || !strings.Contains(message, "merge into the record it now lives in") {
		t.Errorf("message %q does not name the kind and what to do instead", message)
	}
}
