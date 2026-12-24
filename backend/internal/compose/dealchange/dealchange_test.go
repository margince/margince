// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package dealchange

import (
	"context"
	"encoding/json"
	"testing"
)

func TestAnEditedAnswerIsRefused(t *testing.T) {
	if err := Precheck(context.Background(), json.RawMessage(`{}`), json.RawMessage(`{"amount_minor":1}`)); err == nil {
		t.Fatal("an edited proposal was accepted")
	}
	if err := Precheck(context.Background(), json.RawMessage(`{}`), nil); err != nil {
		t.Fatalf("an unedited proposal was refused: %v", err)
	}
}
