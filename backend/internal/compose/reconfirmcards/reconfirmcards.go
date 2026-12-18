// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// Package reconfirmcards is the data task that withdraws the cards a team-chat
// summary staged to ask a record owner to reconfirm something.
package reconfirmcards

import (
	"github.com/margince/margince/backend/internal/modules/approvals"
	"github.com/margince/margince/backend/internal/platform/datatask"
	"github.com/margince/margince/backend/internal/shared/kernel/systemtext"
)

// DataTask withdraws the pending reconfirmation cards. No summary stages one
// any more, so a stored card would otherwise list as pending until it expires.
func DataTask() datatask.Task {
	return datatask.Task{
		ID: "core/1797566985_reconfirm_cards_withdrawn", Version: 1,
		Title: systemtext.Literal("datatask.title.core.1797566985_reconfirm_cards_withdrawn"), Requires: []string{"core/1797462347"},
		Steps: []datatask.Step{{
			Name: "withdraw_reconfirm_cards", Limit: 200, MinLimit: 10,
			Audit:    datatask.AuditPolicy{PerRecord: true},
			Estimate: approvals.EstimateReconfirmCards, Batch: approvals.WithdrawReconfirmCardsTx,
			EmptyWhenDone: true,
		}},
	}
}
