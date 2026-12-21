// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

// The statement budget of the owed-verdict pass's reads.

import "time"

// OwedReadBudget is how long one statement of the owed-verdict pass may run
// before Postgres cuts it. On a large mailbox the backlog, stale and
// answered-request reads can pass the general StatementCeiling while still
// making progress, and a cut read fails the hour's whole run. The reads come
// before any model call, so no connection waits on one.
const OwedReadBudget = 2 * time.Minute

// StatementBudget is the per-statement ceiling this store's handle was bounded
// to, or zero when nobody bounded it.
func (s *Store) StatementBudget() time.Duration { return s.db.Budget() }
