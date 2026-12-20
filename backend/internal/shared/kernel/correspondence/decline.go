// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package correspondence

import (
	"slices"
	"strings"
)

var declinePhrases = []string{
	"not interested", "no interest", "kein interesse", "nicht interessiert",
	"please remove me", "remove me from", "unsubscribe", "opt out", "opt-out",
	"austragen", "abmelden", "bitte löschen sie", "keine weiteren e-mails",
	"do not contact", "don't contact", "stop emailing", "stop contacting",
	"no thanks", "no thank you",
}

// Declines is a broad signal for routing a message to classification.
func Declines(text string) bool {
	lowered := strings.Join(strings.Fields(strings.ToLower(text)), " ")
	for _, phrase := range declinePhrases {
		if strings.Contains(lowered, phrase) {
			return true
		}
	}
	return false
}

// RefusalOnly is stricter than Declines. A fragment such as "not interested"
// can be followed by a request for a different offer.
func RefusalOnly(message string) bool {
	body := strings.Trim(strings.Join(strings.Fields(strings.ToLower(message)), " "), " .,!")
	switch body {
	case "please do not email me again", "please do not contact me again", "please stop emailing me",
		"do not contact me", "do not email me", "no more email", "no more emails",
		"we chose another supplier", "we chose another supplier, no more email", "we have chosen another supplier",
		"we went with another supplier", "bitte nicht mehr kontaktieren", "bitte kontaktieren sie mich nicht mehr",
		"wir haben uns für einen anderen anbieter entschieden", "vui lòng không liên hệ lại", "không quan tâm":
		return true
	default:
		return slices.Contains(declinePhrases, body)
	}
}
