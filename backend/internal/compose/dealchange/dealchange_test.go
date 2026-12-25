// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package dealchange

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

func TestAnEditedAnswerIsRefused(t *testing.T) {
	if err := Precheck(context.Background(), json.RawMessage(`{}`), json.RawMessage(`{"amount_minor":1}`)); err == nil {
		t.Fatal("an edited proposal was accepted")
	}
	if err := Precheck(context.Background(), json.RawMessage(`{}`), nil); err != nil {
		t.Fatalf("an unedited proposal was refused: %v", err)
	}
}

func TestAnUnreadableAcceptedProposalIsRefusedBeforeAnythingIsWritten(t *testing.T) {
	if err := AcceptEffect(nil, nil)(context.Background(), ids.ApprovalID{}, json.RawMessage(`{`), ""); err == nil {
		t.Fatal("an unreadable proposal was accepted")
	}
	if err := AcceptEffect(nil, nil)(context.Background(), ids.ApprovalID{}, json.RawMessage(`{"change":"amount"}`), ""); err == nil {
		t.Fatal("a proposal naming no deal was accepted")
	}
}
