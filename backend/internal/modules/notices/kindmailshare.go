// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package notices

// The answers to a colleague's request that a mailbox holder share an email,
// and the holder's own word that a share left the conversation closed.
func init() {
	for _, kind := range []string{
		"mail_share_shared", "mail_share_closed", "mail_share_declined",
		"mail_share_expired", "mail_share_still_held",
	} {
		classByKind[kind] = classSystem
	}
}
