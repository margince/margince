// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package approvalsubject

import (
	"encoding/json"
	"time"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// KindMailShare asks the mailbox owner holding an email a colleague cannot read
// to share the conversation with the company. It carries ids and dates only:
// no subject, address or hold reason of the mail.
const KindMailShare = "mail_share"

// MailShareAsk is one colleague's press of the button.
type MailShareAsk struct {
	UserID ids.UUID `json:"user_id"`
	// ActivityID is the message they asked from, which opens for them when
	// every hold on it is gone.
	ActivityID ids.UUID  `json:"activity_id"`
	At         time.Time `json:"at"`
}

// MailShare is that request. ActivityID is the holder's oldest message of the
// conversation, so every colleague asking about the conversation reaches the
// same request. HolderID is the mailbox owner whose hold it is. OwnerID decides,
// under the key every payload-owned kind uses: the holder, or the colleague who
// took over a departed holder's mail. Requesters are oldest first, and the last
// one filed this row. ThreadKey is the conversation as the server read it from
// the holder's message when the request was filed. The approval shares only
// while that conversation is still the one the holder holds.
type MailShare struct {
	ActivityID     ids.UUID       `json:"activity_id"`
	ThreadKey      string         `json:"thread_key"`
	HolderID       ids.UUID       `json:"holder_id"`
	OwnerID        ids.UUID       `json:"owner_id"`
	Requesters     []MailShareAsk `json:"requesters"`
	FromRecordType string         `json:"from_record_type,omitempty"`
	FromRecordID   ids.UUID       `json:"from_record_id,omitempty"`
}

// MailShareRequester is the colleague who filed this row, or zero for a body
// that names nobody.
func MailShareRequester(body json.RawMessage) ids.UUID {
	var ask MailShare
	if err := json.Unmarshal(body, &ask); err != nil || len(ask.Requesters) == 0 {
		return ids.Nil
	}
	return ask.Requesters[len(ask.Requesters)-1].UserID
}

// AskedAt is when user asked, and whether they did.
func (m MailShare) AskedAt(user ids.UUID) (time.Time, bool) {
	for _, ask := range m.Requesters {
		if ask.UserID == user {
			return ask.At, true
		}
	}
	return time.Time{}, false
}
