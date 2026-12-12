// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// Package requestkey names what a buyer asked us to do. The same ask
// arriving by mail and in a call is then one request on a deal.
//
// Only the ask for a call is named. Other asks, such as a quote or a
// contract, stay one request per source. Two of them on one deal
// are usually two different things.
package requestkey

import (
	"regexp"

	"github.com/margince/margince/backend/internal/shared/kernel/specifics"
)

// Action is the kind of thing a request asks for.
type Action string

// The actions a request can be keyed on.
const (
	// ActionNone means the words name no action this package merges on.
	ActionNone Action = ""
	// ActionCall is a request to phone the buyer or to speak to them.
	ActionCall Action = "call"
)

// callWords matches an ask to call, in English, German and Vietnamese. It
// reads folded text: lower case, no diacritics.
var callWords = regexp.MustCompile(`\b(?:call|phone|ring|give\s+me\s+a\s+ring|callback|call\s+back|speak\s+to|talk\s+to|anruf\w*|rueckruf|ruckruf|zurueckrufen|zuruckrufen|rufen\s+sie|ruf\s+mich|telefon\w*|anrufen|goi|dien\s+thoai)\b`)

// Of returns the action the text asks for.
func Of(text string) Action {
	if callWords.MatchString(specifics.Fold(text)) {
		return ActionCall
	}
	return ActionNone
}
