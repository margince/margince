// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contact360

import (
	"time"

	"github.com/margince/margince/backend/internal/shared/kernel/langcopy"
	"github.com/margince/margince/backend/internal/shared/kernel/owedwork"
)

type momentCopy struct {
	langcopy.Spoken
	zone *time.Location
	// lastMailAnswered is the badge's own answer for our latest mail: the
	// contact it went to accepted a later meeting. Nothing is awaited then, and
	// the contact has not gone quiet.
	lastMailAnswered bool
	// whose keeps the promise rungs to the reader's own work.
	whose owedwork.Whose
}

func momentCopyFor(language string) momentCopy {
	return momentCopy{Spoken: langcopy.For(language), zone: time.UTC}
}

var momentWords = struct {
	Meeting           langcopy.Phrase
	Prepare           langcopy.Phrase
	PrepareWhy        langcopy.Phrase
	Brief             langcopy.Phrase
	Agenda            langcopy.Phrase
	Replied           langcopy.Phrase
	RepliedWhy        langcopy.Phrase
	Reply             langcopy.Phrase
	Quiet             langcopy.Phrase
	QuietWhy          langcopy.Phrase
	Awaiting          langcopy.Phrase
	AwaitingToday     langcopy.Phrase
	AwaitingYesterday langcopy.Phrase
	AwaitingWhy       langcopy.Phrase
	FollowUp          langcopy.Phrase
	AskUnavailable    langcopy.Phrase
	ReplyUnavailable  langcopy.Phrase
	Ask               langcopy.Phrase
	Log               langcopy.Phrase
	QuietNothing      langcopy.Phrase
	HiddenNothing     langcopy.Phrase
	Nothing           langcopy.Phrase
	MissingEvidence   langcopy.Phrase
	MissingHeadline   langcopy.Phrase
	MissingWhy        langcopy.Phrase
	OpenDeal          langcopy.Phrase
	Thin              langcopy.Phrase
	ThinWhy           langcopy.Phrase
	Book              langcopy.Phrase
	TheirMessage      langcopy.Phrase
	LastSentMessage   langcopy.Phrase
	Stakeholder       langcopy.Phrase
	RecordedRole      langcopy.Phrase
	OpenTask          langcopy.Phrase
	Write             langcopy.Phrase
	Call              langcopy.Phrase
	TeamOwes          langcopy.Phrase
	YouOwe            langcopy.Phrase
	TaskUndated       langcopy.Phrase
	PromisedToday     langcopy.Phrase
	PromisedAgo       langcopy.Phrase
	PromisedYesterday langcopy.Phrase
	Send              langcopy.Phrase
	ClaimUndated      langcopy.Phrase
}{
	Meeting:           langcopy.Phrase{En: "Meeting", De: "die Besprechung", Vi: "Cuộc họp"},
	Prepare:           langcopy.Phrase{En: "Prepare for %s", De: "Auf %s vorbereiten", Vi: "Chuẩn bị cho %s"},
	PrepareWhy:        langcopy.Phrase{En: "Prepare before the meeting, not after.", De: "Vor der Besprechung vorbereiten, nicht danach.", Vi: "Chuẩn bị trước cuộc họp, không phải sau đó."},
	Brief:             langcopy.Phrase{En: "Open meeting brief", De: "Besprechungsvorbereitung öffnen", Vi: "Mở bản tóm tắt trước cuộc họp"},
	Agenda:            langcopy.Phrase{En: "Draft agenda", De: "Tagesordnung entwerfen", Vi: "Soạn chương trình họp"},
	Replied:           langcopy.Phrase{En: "They wrote back %d days after your team’s last message", De: "Eine Antwort ist eingegangen; Ihre letzte Nachricht lag %d Tage davor", Vi: "Họ đã trả lời; tin nhắn gần nhất của bạn được gửi trước đó %d ngày"},
	RepliedWhy:        langcopy.Phrase{En: "No one has answered them yet.", De: "Auf die Nachricht dieses Kontakts hat noch niemand geantwortet.", Vi: "Chưa ai trả lời tin nhắn của họ."},
	Reply:             langcopy.Phrase{En: "Draft a reply", De: "Antwort entwerfen", Vi: "Soạn phản hồi"},
	Quiet:             langcopy.Phrase{En: "No reply to the last message for %d days", De: "Seit %d Tagen keine Antwort auf die letzte Nachricht", Vi: "Chưa có phản hồi cho tin nhắn gần nhất trong %d ngày"},
	QuietWhy:          langcopy.Phrase{En: "Your team wrote %d days ago, with no reply in the messages you can access. Margince flags this after %d days.", De: "Ihr Team hat vor %d Tagen geschrieben, ohne Antwort in den Nachrichten, auf die Sie zugreifen können. Margince meldet das nach %d Tagen.", Vi: "Nhóm bạn đã viết %d ngày trước, chưa có phản hồi trong các tin nhắn bạn được truy cập. Margince đánh dấu sau %d ngày."},
	Awaiting:          langcopy.Phrase{En: "Waiting for their reply", De: "Warten auf ihre Antwort", Vi: "Đang chờ họ phản hồi"},
	AwaitingToday:     langcopy.Phrase{En: "Your team wrote today. Margince flags a missing reply after %d days.", De: "Ihr Team hat heute geschrieben. Margince meldet eine fehlende Antwort nach %d Tagen.", Vi: "Nhóm bạn đã viết hôm nay. Margince đánh dấu khi chưa có phản hồi sau %d ngày."},
	AwaitingYesterday: langcopy.Phrase{En: "Your team wrote yesterday. Margince flags a missing reply after %d days.", De: "Ihr Team hat gestern geschrieben. Margince meldet eine fehlende Antwort nach %d Tagen.", Vi: "Nhóm bạn đã viết hôm qua. Margince đánh dấu khi chưa có phản hồi sau %d ngày."},
	AwaitingWhy:       langcopy.Phrase{En: "Your team wrote %d days ago. Margince flags a missing reply after %d days.", De: "Ihr Team hat vor %d Tagen geschrieben. Margince meldet eine fehlende Antwort nach %d Tagen.", Vi: "Nhóm bạn đã viết %d ngày trước. Margince đánh dấu khi chưa có phản hồi sau %d ngày."},
	FollowUp:          langcopy.Phrase{En: "Draft a follow-up", De: "Nachfassnachricht entwerfen", Vi: "Soạn tin nhắn theo dõi"},
	ReplyUnavailable:  langcopy.Phrase{En: "The original message is unavailable. Open a new email and describe its purpose.", De: "Die ursprüngliche Nachricht ist nicht verfügbar. Öffne eine neue E-Mail und beschreibe ihren Zweck.", Vi: "Tin nhắn gốc không khả dụng. Hãy mở email mới và mô tả mục đích."},
	AskUnavailable:    langcopy.Phrase{En: "Asking a colleague for context is not available yet", De: "Das Einholen von Kontext bei Teammitgliedern ist noch nicht verfügbar", Vi: "Chức năng hỏi đồng nghiệp về bối cảnh chưa khả dụng"},
	Ask:               langcopy.Phrase{En: "Ask for context", De: "Nach Kontext fragen", Vi: "Hỏi thêm bối cảnh"},
	Log:               langcopy.Phrase{En: "Log an interaction", De: "Interaktion erfassen", Vi: "Ghi lại tương tác"}, //nolint:misspell // German translation uses German spelling.
	QuietNothing:      langcopy.Phrase{En: "No next step is recorded.", De: "In den geprüften Daten ist kein nächster Schritt erfasst.", Vi: "Chưa thấy bước tiếp theo trong các dữ liệu đã kiểm tra."},
	HiddenNothing:     langcopy.Phrase{En: "Nothing needs you in what you can see. Some of this record is hidden from you.", De: "In den sichtbaren Daten ist nichts zu tun. Teile dieses Datensatzes sind für Sie nicht sichtbar.", Vi: "Không có việc cần làm trong dữ liệu bạn được xem. Một số phần của hồ sơ bị ẩn với bạn."},
	Nothing:           langcopy.Phrase{En: "Nothing needs you today", De: "Heute steht nichts an", Vi: "Hôm nay không có việc cần bạn xử lý"},
	MissingEvidence:   langcopy.Phrase{En: "%s has no next step with them", De: "Für %s ist kein nächster Schritt mit diesem Kontakt geplant", Vi: "%s chưa có bước tiếp theo với họ"},
	MissingHeadline:   langcopy.Phrase{En: "No next step on the open deal", De: "Kein nächster Schritt für den offenen Deal", Vi: "Deal đang mở chưa có bước tiếp theo"},
	MissingWhy:        langcopy.Phrase{En: "The deal is open and no meeting with them is recorded. Their role is %s.", De: "Der Deal ist offen, aber es ist keine Besprechung mit diesem Kontakt erfasst. Beteiligung: %s.", Vi: "Deal đang mở nhưng chưa ghi nhận cuộc họp nào với họ. Vai trò: %s."},
	OpenDeal:          langcopy.Phrase{En: "Open the deal", De: "Deal öffnen", Vi: "Mở deal"},
	Thin:              langcopy.Phrase{En: "No interactions recorded", De: "Keine Interaktionen erfasst", Vi: "Chưa ghi nhận tương tác"},                                                                                                                                            //nolint:misspell // German translation uses German spelling.
	ThinWhy:           langcopy.Phrase{En: "No interactions or colleagues found in the records you can see.", De: "In den sichtbaren Daten wurden keine Interaktionen oder Teammitglieder gefunden.", Vi: "Không tìm thấy tương tác hay đồng nghiệp trong các hồ sơ bạn được xem."}, //nolint:misspell // German translation uses German spelling.
	Book:              langcopy.Phrase{En: "Book a meeting", De: "Besprechung buchen", Vi: "Đặt lịch họp"},
	TheirMessage:      langcopy.Phrase{En: "Their last message", De: "Letzte Nachricht des Kontakts", Vi: "Tin nhắn gần nhất của họ"},
	LastSentMessage:   langcopy.Phrase{En: "Last message to them", De: "Letzte Nachricht an den Kontakt", Vi: "Tin nhắn gần nhất gửi cho họ"},
	Stakeholder:       langcopy.Phrase{En: "a stakeholder", De: "ein beteiligter Kontakt", Vi: "người liên quan"},
	RecordedRole:      langcopy.Phrase{En: "the recorded %s", De: "erfasste Rolle %s", Vi: "được ghi nhận là %s"},
	OpenTask:          langcopy.Phrase{En: "an open task", De: "eine offene Aufgabe", Vi: "một việc cần làm đang mở"},
	Write:             langcopy.Phrase{En: "Write to them", De: "Nachricht schreiben", Vi: "Viết cho họ"},
	Call:              langcopy.Phrase{En: "Call them", De: "Anrufen", Vi: "Gọi cho họ"},
	TeamOwes:          langcopy.Phrase{En: "Your team owes them: %s", De: "Ihr Team schuldet ihnen: %s", Vi: "Nhóm của bạn cần thực hiện cho họ: %s"},
	YouOwe:            langcopy.Phrase{En: "You owe them: %s", De: "Sie schulden ihnen: %s", Vi: "Bạn cần thực hiện cho họ: %s"},
	TaskUndated:       langcopy.Phrase{En: "Task from %s with no due date.", De: "Aufgabe vom %s ohne Fälligkeitsdatum.", Vi: "Việc cần làm từ ngày %s chưa có hạn."},
	PromisedToday:     langcopy.Phrase{En: "Promised for a date earlier today.", De: "Für einen früheren Zeitpunkt heute zugesagt.", Vi: "Đã cam kết thực hiện vào thời điểm trước đó trong hôm nay."},
	PromisedAgo:       langcopy.Phrase{En: "Promised for a date %d days ago.", De: "Für einen Termin vor %d Tagen zugesagt.", Vi: "Đã cam kết thực hiện cách đây %d ngày."},
	PromisedYesterday: langcopy.Phrase{En: "Promised for yesterday.", De: "Für gestern zugesagt.", Vi: "Đã cam kết thực hiện vào hôm qua."},
	Send:              langcopy.Phrase{En: "Send it", De: "Senden", Vi: "Gửi đi"},
	ClaimUndated:      langcopy.Phrase{En: "No due date agreed.", De: "Kein Fälligkeitsdatum vereinbart.", Vi: "Chưa thống nhất hạn."},
}
