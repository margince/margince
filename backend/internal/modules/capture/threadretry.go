// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capture

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/threadverdict"
)

// ThreadVerdictMaxAttempts bounds the tries on one thread. The sender ledger
// keeps its own, shorter bound. A thread stays hidden while it waits, and an
// outage can outlast two tries made half an hour apart.
const ThreadVerdictMaxAttempts = threadverdict.ThreadMaxAttempts

// threadRetryDays is the wait, in days, after the second, third and fourth try
// fails. The fifth failure retires the thread instead.
var threadRetryDays = [...]int{1, 3, 7}

// ReasonThreadAttemptsExhausted is what RetireExhausted records on a thread
// that spent every try without an answer.
const ReasonThreadAttemptsExhausted = "no confidentiality answer was reached before the attempts ran out"

// ThreadRetryWait is how long a thread waits after its attempts-th try failed.
// The first try is retried after quick, the next three after a day, three days
// and seven days. The row's attempt count is the only input, so the schedule
// needs no column of its own.
func ThreadRetryWait(attempts int, quick time.Duration) time.Duration {
	later := attempts - PendingMaxAttempts
	if later < 0 || later >= len(threadRetryDays) {
		return quick
	}
	return time.Duration(threadRetryDays[later]) * 24 * time.Hour
}

// The closed list of reasons a thread's check failed, kept in
// disposition_reason while the thread waits. Never model text: a sender can
// steer what a model writes.
const (
	CauseWrongShape  = "wrong_shape"
	CauseWrongID     = "wrong_id"
	CauseUnknownKind = "unknown_kind"
	CauseTimeout     = "timeout"
	CauseOther       = "other"
)

// ThreadFailureCauses lists every cause, in the order the metrics print them.
func ThreadFailureCauses() []string {
	return []string{CauseWrongShape, CauseWrongID, CauseUnknownKind, CauseTimeout, CauseOther}
}

// ExhaustedOwner is a mailbox owner whose threads ran out of tries in one
// retirement, with how many.
type ExhaustedOwner struct {
	User    ids.UUID
	Threads int64
}

// ExhaustedTeller writes what the owners are told, on the transaction that
// retires their threads, so a thread is never retired unannounced.
type ExhaustedTeller func(ctx context.Context, tx pgx.Tx, owners []ExhaustedOwner) error

// TellOnExhaustion sets who is told when threads run out of tries. The notices
// module is not capture's to import, so compose supplies the writer.
func (s *ThreadVerdictStore) TellOnExhaustion(tell ExhaustedTeller) { s.tell = tell }

// threadReopenSQL is the assignment list every path that reopens a settled
// thread question shares. The reopened question starts the full schedule over,
// so the tries a past answer needed are not charged to it. A path adds its own
// message pointer and address list.
func threadReopenSQL(due string) string {
	return `status = '` + VerdictPending + `', kind = NULL, confidence = NULL, attempts = 0,
		       disposition_reason = NULL, resolved_at = NULL, claimed_until = NULL, claimed_by = NULL,
		       next_attempt_at = ` + due
}

// UseClock sets the clock that decides when a thread is due and when it is
// due next. The default is the wall clock.
func (s *ThreadVerdictStore) UseClock(now func() time.Time) { s.now = now }

func (s *ThreadVerdictStore) clock() time.Time {
	if s.now == nil {
		return time.Now()
	}
	return s.now()
}
