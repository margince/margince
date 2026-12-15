// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package storekit

import (
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// A member's mark that they know a contact personally keeps the member's own
// words in the contact's audit row, as the evidence the issue requires. A
// reader of the contact's history is not that member, so the words are theirs
// alone. The writer (consent) and every reader of audit images (record history)
// take these names from here, so both read one definition.
const (
	// KnownPersonallyKind is the kind of the mark.
	KnownPersonallyKind = "known_personally"
	// AuditKeyMarkSet and AuditKeyMarkRetracted name the audit image key that
	// carries the kind when a mark is set and when it is taken back.
	AuditKeyMarkSet       = "qualifying_event"
	AuditKeyMarkRetracted = "qualifying_event_retracted"
	// AuditKeyMemberNote is the key holding the member's words.
	AuditKeyMemberNote = "note"
)

// WithholdMemberNote returns the audit image without the member's words unless
// the reader is the member the image is about. actor is the audit row's actor;
// onBehalfOf is the member an agent acted for, nil otherwise. The input is
// never changed, because the same row may be shown to another reader.
func WithholdMemberNote(image map[string]any, actor string, onBehalfOf *ids.UUID, reader ids.UUID) map[string]any {
	if image[AuditKeyMarkSet] != KnownPersonallyKind && image[AuditKeyMarkRetracted] != KnownPersonallyKind {
		return image
	}
	if !reader.IsZero() {
		if onBehalfOf != nil && *onBehalfOf == reader {
			return image
		}
		if member, ok := principal.HumanUserID(actor); ok && member == reader {
			return image
		}
	}
	out := make(map[string]any, len(image))
	for key, value := range image {
		if key != AuditKeyMemberNote {
			out[key] = value
		}
	}
	return out
}
