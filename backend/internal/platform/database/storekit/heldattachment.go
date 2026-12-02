// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package storekit

import "fmt"

// HeldChatSource is the attachment source of a chat screenshot held for its
// capture. The activities module writes it; every reader outside the capture
// flow leaves such a row out through HeldAttachmentSQL.
const HeldChatSource = "chat_capture_held"

// HeldAttachmentSQL is true when file, an attachment alias, is a held chat
// screenshot: archived, with HeldChatSource. Filing one clears both.
func HeldAttachmentSQL(file string) string {
	return fmt.Sprintf(`(%[1]s.source = '%[2]s' AND %[1]s.archived_at IS NOT NULL)`, file, HeldChatSource)
}
