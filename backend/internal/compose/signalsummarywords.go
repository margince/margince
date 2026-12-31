// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"bytes"
	"encoding/json"

	"github.com/margince/margince/backend/internal/modules/signals"
	"github.com/margince/margince/backend/internal/shared/kernel/textlang"
)

// signalSummaryWords words a summary again from the parts its producer stored,
// through the same function that producer wrote it with.
func signalSummaryWords(lang textlang.Lang, kind string, params json.RawMessage) (signals.WordedSummary, bool) {
	switch kind {
	case kindTechnicalChange:
		parts, ok := decodeSummaryParts[technicalChangeParts](params)
		if !ok || !parts.complete() {
			return signals.WordedSummary{}, false
		}
		text, ok := parts.worded(lang)
		if !ok {
			return signals.WordedSummary{}, false
		}
		return signals.WordedSummary{Text: text, TechnicalChange: parts.served(lang)}, true
	case kindGhostedThread:
		parts, ok := decodeSummaryParts[ghostedThreadParts](params)
		if !ok || !parts.complete() {
			return signals.WordedSummary{}, false
		}
		return signals.WordedSummary{Text: parts.worded(lang)}, true
	case kindProjectGoneQuiet:
		parts, ok := decodeSummaryParts[projectQuietParts](params)
		if !ok || !parts.complete() {
			return signals.WordedSummary{}, false
		}
		return signals.WordedSummary{Text: parts.worded(lang)}, true
	default:
		return signals.WordedSummary{}, false
	}
}

// decodeSummaryParts refuses a field the parts do not declare, so parts of
// another shape fall back to the stored summary instead of a half-worded one.
func decodeSummaryParts[P technicalChangeParts | ghostedThreadParts | projectQuietParts](params json.RawMessage) (P, bool) {
	var parts P
	decoder := json.NewDecoder(bytes.NewReader(params))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&parts); err != nil {
		return parts, false
	}
	return parts, true
}
