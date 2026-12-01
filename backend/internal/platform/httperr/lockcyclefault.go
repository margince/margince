// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package httperr

import (
	"net/http"

	"github.com/margince/margince/backend/internal/platform/database/storekit"
)

// WriteContentionCode names a write that met concurrent work on the same
// records. Nothing about the request is wrong, and it can succeed a moment later.
const WriteContentionCode = "write_contention"

// IdempotencyInProgressCode refuses a retry whose first attempt under the same
// key is still running. It clears when that attempt settles.
const IdempotencyInProgressCode = "idempotency_key_in_progress"

// IdempotencyUnavailableCode refuses a call whose idempotency key could not be
// recorded. The call was not run, so the same call under the same key is safe.
const IdempotencyUnavailableCode = "idempotency_unavailable"

// lockCycleRetryAfter is the Retry-After, in seconds, a contention refusal
// carries. The other side of a cycle is a short write that is long finished a
// second later; the store has already retried inside that window.
const lockCycleRetryAfter = 1

// lockCycleFault answers a deadlock (40P01) or serialization failure (40001)
// that outlasted the store's own retries. Unmapped, it is an opaque 500 logged
// as an unknown fault and told to an agent as settled — the one advice that is
// wrong, since the same call a moment later is exactly what succeeds.
func lockCycleFault(err error) (Fault, bool) {
	if !storekit.IsLockCycle(err) {
		return Fault{}, false
	}
	return Fault{
		Status: http.StatusServiceUnavailable, Code: WriteContentionCode,
		Detail: "this write met a concurrent write to the same records and was rolled back to let the " +
			"other finish. Nothing in the request is wrong and nothing was written; send it again.",
		RetryAfterSeconds: lockCycleRetryAfter,
		InfraCause:        err,
	}, true
}

// WriteContention refuses a write that met concurrent work on the same records
// before it changed anything. detail names the work it met, for the caller.
func WriteContention(detail string) *DetailedError {
	return &DetailedError{
		Status: http.StatusServiceUnavailable, Code: WriteContentionCode, Detail: detail,
		RetryAfterSeconds: lockCycleRetryAfter,
	}
}

// IdempotencyUnavailable refuses a call that asked for at most one run when its
// key could not be recorded. subject names the call, as the caller knows it.
func IdempotencyUnavailable(subject string) *DetailedError {
	return &DetailedError{
		Status: http.StatusServiceUnavailable, Code: IdempotencyUnavailableCode, RetryAfterSeconds: lockCycleRetryAfter,
		Detail: subject + " could not be made safe to retry just now, so it was not run; send the identical call again",
	}
}
