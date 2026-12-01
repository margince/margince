// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package activities

import (
	"errors"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// A schedule names addresses the sender may see before the engine is asked
// about them. The engine's refusal carries the contact's subject and country,
// so asking it about an address the sender cannot see would tell them about
// that contact.
//
// Mutation: ask the stager before resolveRecipients in preflightPrepared and the
// engine is called for the address that is not on file.
func TestAScheduleAsksTheEngineOnlyAboutAddressesTheSenderMaySee(t *testing.T) {
	t.Parallel()
	e := setupSend(t)
	company := e.seedCompany(t)
	stager := &recordingStager{}
	store := draftStore(e).WithRecipientDirectory(partialRecipients{known: map[string]bool{}})

	_, err := store.SendOrSchedule(e.as(principal.RowScopeAll), accountOrigin(company), sendInput("transactional"),
		&SendSchedule{At: draftClock.Add(3 * time.Hour), TZ: "UTC"}, stubConsentGate{}, stager, &recordingTimer{})

	if _, ok := errors.AsType[*UnresolvedRecipientError](err); !ok {
		t.Fatalf("scheduling to an address the sender cannot see = %v, want UnresolvedRecipientError", err)
	}
	if stager.preflights != 0 {
		t.Fatalf("the engine was asked %d time(s) about an address the sender cannot see, want 0", stager.preflights)
	}
}
