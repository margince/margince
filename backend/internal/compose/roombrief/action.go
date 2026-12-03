// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package roombrief

import crmcontracts "github.com/margince/margince/backend/internal/contracts"

// actionEmail is the one verb a room recommendation offers: a message to a buyer.
const actionEmail = string(crmcontracts.DealRoomBriefSentenceActionEmail)

// Line is one brief sentence with the verb it offers the reader. The verb
// stays out of claims.Sentence, which other briefs store and derive schemas from.
type Line struct {
	Sentence
	// Action is actionEmail on a recommendation to write to a buyer, else empty.
	Action string `json:"action,omitempty"`
}

// withActions offers email on each kept sentence that asks for it, is a
// recommendation, and cites exactly one buyer to write to. A sentence citing
// two buyers names no single recipient. Grounding has already dropped a
// sentence citing a revoked or unknown seat.
func withActions(kept []Sentence, asks func(Sentence) bool) []Line {
	out := make([]Line, 0, len(kept))
	for _, sentence := range kept {
		line := Line{Sentence: sentence}
		if asks(sentence) && sentence.Nature == natureRecommendation && citesOneBuyer(sentence) {
			line.Action = actionEmail
		}
		out = append(out, line)
	}
	return out
}

// floorLines offers email on the floor's one recommendation, which is always
// a reminder to a buyer who has not come.
func floorLines(floor []Sentence) []Line {
	return withActions(floor, func(Sentence) bool { return true })
}

func citesOneBuyer(sentence Sentence) bool {
	buyer := ""
	for _, cited := range sentence.Evidence {
		if cited.EntityType != citeParticipant || cited.EntityID == buyer {
			continue
		}
		if buyer != "" {
			return false
		}
		buyer = cited.EntityID
	}
	return buyer != ""
}
