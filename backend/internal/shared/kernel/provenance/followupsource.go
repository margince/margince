// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package provenance

import (
	"strings"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// Overnight proposals retain the initiating actor through approval.
const (
	OvernightAgent       = "agent:overnight"
	OvernightSweep       = "system:overnight"
	FollowUpApprovalKind = "deal_follow_up"
	followUpSeparator    = "/"
)

// FollowUpSourceSQL compares a stored key to a pair of UUID columns.
func FollowUpSourceSQL(deal, mail string) string {
	return deal + "::text || '" + followUpSeparator + "' || " + mail + "::text"
}

// FollowUpSourceID names one overnight follow-up by its deal and the mail
// behind it. The worklist reads it back through ParseFollowUpSourceID.
func FollowUpSourceID(deal, mail ids.UUID) string {
	return deal.String() + followUpSeparator + mail.String()
}

// ParseFollowUpSourceID reads a source id FollowUpSourceID wrote. Any other
// text, such as the approval id a staged follow-up carries, names no mail.
func ParseFollowUpSourceID(sourceID string) (deal, mail ids.UUID, ok bool) {
	dealText, mailText, found := strings.Cut(sourceID, followUpSeparator)
	if !found {
		return deal, mail, false
	}
	deal, dealErr := ids.Parse(dealText)
	mail, mailErr := ids.Parse(mailText)
	return deal, mail, dealErr == nil && mailErr == nil
}
