// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import "testing"

func TestSignatureMatchingPreservesNamesAndProjectNumbers(t *testing.T) {
	t.Parallel()
	if key := signatureKey("An Phú SOW 41 v1.2 draft.pdf"); key == "" || key != signatureKey("AN_PHÚ_SOW_41_2026-10-05_signed.pdf") || key == signatureKey("An Phú SOW 42.pdf") || key == signatureKey("An Phát SOW 41.pdf") {
		t.Fatalf("ambiguous signature key %q", key)
	}
	for _, name := range []string{"NDA.pdf", "NDA 123.pdf", "Employment contract Acme.pdf", "SOW_v2_final.pdf"} {
		if signatureKey(name) != "" {
			t.Errorf("unsafe match for %q", name)
		}
	}
}
