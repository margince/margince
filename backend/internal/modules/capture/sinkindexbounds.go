// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capture

// The bound between a sender-controlled header and a btree index.
//
// Postgres caps a btree index entry at 8191 bytes and refuses the write above it
// (SQLSTATE 54000). Three indexed columns on `activity` are filled from headers
// the sender wrote: thread_key, source_id and counterparty_email. So whoever
// sends the mail chooses whether the row can be written.
//
// Unbounded, the refusal arrives as a plain driver error from inside the page
// transaction. It matches no connector sentinel, so classifySyncError calls it
// `internal`, recordPageFault treats it as a fault no delay repairs, and the run
// ends. One message then costs every message behind it, and every retry reaches
// it again.
//
// So the record is refused here, at the sink door, where a refusal is already the
// record's own shape rather than a fault (`admitRecord`). It is refused as a
// skip: every sync loop counts connector.ErrSkip and fails nothing, so the page
// keeps its remaining messages and the import continues.
//
// mailmap's DSN parsing guards the same hazard on its own path, where a non-UTF-8
// header would fail the write. The remedy is the same, applied to size rather
// than encoding.
//
// The activities module writes the same three columns and does not repeat this
// bound, though it does bound a meeting identity, which this door never sees.
// Every value arriving from outside reaches the row through this sink. Mail and
// calendar come through the connectors. An extension's inbound webhook builds a
// NormalizedRecord and enters by the same door. What the activities path receives
// is derived inside the installation, or read back off a row already admitted.

import (
	"fmt"
	"strings"

	"github.com/margince/margince/backend/internal/shared/kernel/threadverdict"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

const (
	maxIndexedHeaderChars  = connector.MaxIndexedKeyBytes
	maxIndexedAddressChars = connector.MaxIndexedAddressBytes
)

// admitIndexableKeys refuses a record whose sender-controlled identity values
// are too large for the indexes they land in.
//
// The count is in BYTES, not runes, because the limit Postgres enforces is on
// the stored index entry. A rune count would admit a multi-byte header three
// times over the byte limit and hand the page the very write error this refusal
// exists to prevent.
//
// The message names the field and the bound but never the value: it reaches an
// operator's log, and the value is somebody's mail.
func admitIndexableKeys(rec connector.NormalizedRecord) error {
	if strings.HasPrefix(rec.ThreadKey, threadverdict.BurstKeyPrefix) {
		return fmt.Errorf("capture: the record's thread key starts with the prefix reserved for chat bursts: %w", connector.ErrSkip)
	}
	for _, field := range []struct {
		name  string
		value string
		limit int
	}{
		{"thread key", rec.ThreadKey, maxIndexedHeaderChars},
		{"source id", rec.NaturalKey.SourceID, maxIndexedHeaderChars},
		{"counterparty address", rec.Counterparty.Email, maxIndexedAddressChars},
	} {
		if len(field.value) > field.limit {
			return fmt.Errorf(
				"capture: the record's %s is %d bytes, over the %d-byte bound its index can hold: %w",
				field.name, len(field.value), field.limit, connector.ErrSkip)
		}
	}
	return nil
}
