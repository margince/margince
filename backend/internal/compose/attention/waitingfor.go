// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package attention

import "github.com/margince/margince/backend/internal/shared/kernel/ids"

// WaitingFor is whose waiting mail one read answers. The zero value reads
// every seat's.
type WaitingFor struct {
	ConfirmedOnly bool
	// Owner is one seat's own queue, read as that seat.
	Owner *ids.UUID
	// Team keeps the read to the mail a seat in Seats answers for, the rows the
	// team filter keeps. A message that is not mail answers to nobody and stays.
	Team  bool
	Seats []ids.UUID
	// Unowned keeps what no seat answers for, the rows the unassigned scope
	// keeps: every waiting mail has its one seat, so only other messages.
	Unowned bool
}
