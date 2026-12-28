// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package connector

// Postgres refuses a btree index entry past about 8 KB, and a refused write
// fails the whole page it sits in. A value somebody outside typed is bounded
// before it reaches such an index. The counts are bytes, as the index's are.
const (
	// MaxIndexedAddressBytes is RFC 5321 §4.5.3.1.3's cap on a forward path.
	MaxIndexedAddressBytes = 320
	// MaxIndexedKeyBytes is RFC 5322 §2.1.1's line cap. It bounds a header or
	// provider identifier that becomes an indexed key.
	MaxIndexedKeyBytes = 998
)

// indexableParties drops the identities too long to index, and the parties
// that are left with none.
func indexableParties(parties []MessageParticipant) []MessageParticipant {
	kept := make([]MessageParticipant, 0, len(parties))
	for _, party := range parties {
		oversized := false
		if len(party.Email) > MaxIndexedAddressBytes {
			party.Email, oversized = "", true
		}
		if len(party.ChannelUserID) > MaxIndexedKeyBytes {
			party.ChannelUserID, oversized = "", true
		}
		if oversized && party.Email == "" && party.ChannelUserID == "" {
			continue
		}
		kept = append(kept, party)
	}
	return kept
}
