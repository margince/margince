// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package meetingbrief

import (
	contactsapi "github.com/margince/margince/backend/internal/contracts/contacts"
	"github.com/margince/margince/backend/internal/shared/kernel/langcopy"
)

//nolint:dupl // These distinct translations share a table shape, not behavior.
var headerWords = struct {
	WithStatus          langcopy.Phrase
	StatusMissing       langcopy.Phrase
	PromisedOurs        langcopy.Phrase
	PromisedTheirs      langcopy.Phrase
	PromisedTheirsNoted langcopy.Phrase
	Target              langcopy.Phrase
	Close               langcopy.Phrase
	Meeting             langcopy.Phrase
	With                langcopy.Phrase
	Phase               langcopy.Phrase
	Move                langcopy.Phrase
	MoveTarget          langcopy.Phrase
	Ours                langcopy.Phrase
	Theirs              langcopy.Phrase
	TheirsNoted         langcopy.Phrase
	Asked               langcopy.Phrase
	AskedNoted          langcopy.Phrase
	Due                 langcopy.Phrase
	Source              langcopy.Phrase
}{
	WithStatus:          langcopy.Phrase{En: "%s (status: %s).", De: "%s (Status: %s).", Vi: "%s (trạng thái: %s)."},
	StatusMissing:       langcopy.Phrase{En: "not recorded", De: "nicht erfasst", Vi: "chưa ghi nhận"},
	PromisedOurs:        langcopy.Phrase{En: "Your team promised %s: %s", De: "Dein Team hat %s zugesagt: %s", Vi: "Nhóm của bạn đã hứa với %s: %s"},
	PromisedTheirs:      langcopy.Phrase{En: "%s promised your team: %s", De: "%s hat deinem Team zugesagt: %s", Vi: "%s đã hứa với nhóm của bạn: %s"},
	PromisedTheirsNoted: langcopy.Phrase{En: "The record notes that %s promised your team: %s", De: "Laut Unterlagen hat %s deinem Team zugesagt: %s", Vi: "Theo hồ sơ, %s đã hứa với nhóm của bạn: %s"},
	Target:              langcopy.Phrase{En: "target %s", De: "Zieltermin %s", Vi: "mục tiêu %s"},
	Close:               langcopy.Phrase{En: "close %s", De: "Abschluss %s", Vi: "chốt %s"},
	Meeting:             langcopy.Phrase{En: "Meeting", De: "Besprechung", Vi: "Cuộc họp"},
	With:                langcopy.Phrase{En: "%s with %s.", De: "%s mit %s.", Vi: "%s với %s."},
	Phase:               langcopy.Phrase{En: "its current phase", De: "die aktuelle Phase", Vi: "giai đoạn hiện tại"},
	Move:                langcopy.Phrase{En: "Move %s on from %s.", De: "Bringe %s über %s hinaus voran.", Vi: "Đưa %s tiến lên từ %s."},
	MoveTarget:          langcopy.Phrase{En: "Move %s on from %s, against a target of %s.", De: "Bringe %s über %s hinaus voran, mit dem Zieltermin %s.", Vi: "Đưa %s tiến lên từ %s, hướng tới mục tiêu ngày %s."},
	Ours:                langcopy.Phrase{En: "Your team owes %s: %s", De: "Dein Team schuldet %s: %s", Vi: "Nhóm của bạn còn nợ %s: %s"},
	Theirs:              langcopy.Phrase{En: "%s owes your team: %s", De: "%s schuldet deinem Team: %s", Vi: "%s còn nợ nhóm của bạn: %s"},
	TheirsNoted:         langcopy.Phrase{En: "The record notes that %s owes your team: %s", De: "Laut Unterlagen schuldet %s deinem Team: %s", Vi: "Theo hồ sơ, %s còn nợ nhóm của bạn: %s"},
	Asked:               langcopy.Phrase{En: "%s asked: %s", De: "%s hat gefragt: %s", Vi: "%s đã hỏi: %s"},
	AskedNoted:          langcopy.Phrase{En: "The record notes that %s asked: %s", De: "Laut Unterlagen hat %s gefragt: %s", Vi: "Theo hồ sơ, %s đã hỏi: %s"},
	Due:                 langcopy.Phrase{En: " (due %s)", De: " (fällig am %s)", Vi: " (hạn %s)"},
	Source:              langcopy.Phrase{En: ", from %s", De: ", aus %s", Vi: ", từ %s"},
}

var claimStatusWords = map[contactsapi.ConversationClaimStatus]langcopy.Phrase{
	contactsapi.ConversationClaimStatusOpen:      {En: "open", De: "offen", Vi: "chưa hoàn tất"},
	contactsapi.ConversationClaimStatusDone:      {En: "done", De: "erledigt", Vi: "đã hoàn tất"},
	contactsapi.ConversationClaimStatusDismissed: {En: "dismissed", De: "verworfen", Vi: "đã loại bỏ"},
}

func (said briefCopy) claimStatus(status string) string {
	if status == "" {
		return said.Say(headerWords.StatusMissing)
	}
	if phrase, ok := claimStatusWords[contactsapi.ConversationClaimStatus(status)]; ok {
		return said.Say(phrase)
	}
	return status
}
