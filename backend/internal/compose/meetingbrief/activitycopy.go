// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package meetingbrief

import (
	"unicode"
	"unicode/utf8"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/shared/kernel/langcopy"
)

var activityWords = map[commonapi.ActivityKind]langcopy.Phrase{
	commonapi.ActivityKindCall:    {En: "call", De: "Anruf", Vi: "cuộc gọi"},
	commonapi.ActivityKindEmail:   {En: "email", De: "E-Mail", Vi: "email"},
	commonapi.ActivityKindMeeting: {En: "meeting", De: "Besprechung", Vi: "cuộc họp"},
	commonapi.ActivityKindMessage: {En: "message", De: "Nachricht", Vi: "tin nhắn"},
	commonapi.ActivityKindNote:    {En: "note", De: "Notiz", Vi: "ghi chú"},
	commonapi.ActivityKindTask:    {En: "task", De: "Aufgabe", Vi: "việc cần làm"},
}

func (said briefCopy) subjectOrKind(activity ActIn) string {
	if activity.Subject != "" {
		return activity.Subject
	}
	if phrase, ok := activityWords[commonapi.ActivityKind(activity.Kind)]; ok {
		return said.Say(phrase)
	}
	return activity.Kind
}

// upperFirst capitalises a phrase that leads a sentence or a label.
func upperFirst(phrase string) string {
	if phrase == "" {
		return ""
	}
	first, size := utf8.DecodeRuneInString(phrase)
	return string(unicode.ToUpper(first)) + phrase[size:]
}
