// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package identity

import (
	identityapi "github.com/margince/margince/backend/internal/contracts/identity"
)

// MemberWorkCount includes every transferable kind in a handover snapshot.
func MemberWorkCount(c identityapi.HandoverCounts) int {
	return c.Contact + c.Company + c.Deal + c.Lead + c.Project + c.Task + c.List + c.Webhook + c.SdrHandoff + c.RecordAssignment + c.MailDraft + c.HeldMail
}
