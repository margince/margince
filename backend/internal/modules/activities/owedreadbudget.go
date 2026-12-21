// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

// The statement budget of the owed-verdict pass's reads.

import "time"

// OwedReadBudget is how long one statement of the owed-verdict pass's reads
// may run. On a large mailbox they can pass the general StatementCeiling and
// still make progress. A cut read fails the hour's whole run.
const OwedReadBudget = 2 * time.Minute

// ForOwedReads is this store with its handle bounded to OwedReadBudget. Use it
// for the pass's reads only: the verdict writes keep the pool ceiling.
func (s *Store) ForOwedReads() *Store {
	reads := *s
	reads.db = s.db.Bounded(OwedReadBudget)
	return &reads
}
