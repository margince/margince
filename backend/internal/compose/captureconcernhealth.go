// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	identityapi "github.com/margince/margince/backend/internal/contracts/identity"
	"github.com/margince/margince/backend/internal/modules/capture"
)

func captureConcernCounts(ctx context.Context, tx pgx.Tx, now time.Time) (map[string]int, error) {
	concerns, err := capture.FleetConcernsTx(ctx, tx, now)
	if err != nil {
		return nil, err
	}
	counts := map[string]int{}
	for _, concern := range concerns {
		counts[concern.Connection.Concern]++
	}
	return counts, nil
}

func captureConcernCondition(kind string) identityapi.HealthSourceCondition {
	switch kind {
	case "reauth_required", "notes_grant_missing", "notes_account_mismatch":
		return healthWaitingHuman
	case "capture_silent":
		return healthUnverified
	default:
		return healthTechnical
	}
}

// messagingConcernCondition is a waiting admin for a concern only an admin's
// choice ends, and a technical fault for work that failed.
func messagingConcernCondition(kind string) identityapi.HealthSourceCondition {
	switch kind {
	case capture.MessagingFilingFailed, capture.MessagingPollingStopped:
		return healthTechnical
	default:
		return healthWaitingHuman
	}
}

// sendToMessagingAccounts points a messaging finding at the accounts' rows,
// where each row names its cause and fix.
func sendToMessagingAccounts(f *identityapi.HealthFinding) {
	f.Action.Destination = identityapi.HealthActionDestinationMessagingAccounts
	f.Recovery = "messaging"
}
