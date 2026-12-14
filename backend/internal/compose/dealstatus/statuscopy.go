// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package dealstatus

import "github.com/margince/margince/backend/internal/shared/kernel/langcopy"

type statusCopy struct{ langcopy.Spoken }

func statusCopyFor(language string) statusCopy { return statusCopy{langcopy.For(language)} }

// English task subjects also define stored dismissal identities; their digests are pinned in tests.
var statusWords = struct {
	Call, Email, Message, Note, Task langcopy.Phrase
	Story                            langcopy.Phrase
	LastContact                      langcopy.Phrase
	NoContact                        langcopy.Phrase
	OpenTasksAtLeast                 langcopy.Phrase
	OpenTaskOne                      langcopy.Phrase
	OpenTasks                        langcopy.Phrase
	Meeting                          langcopy.Phrase
	Booked                           langcopy.Phrase
	Prepare                          langcopy.Phrase
	FarMeeting                       langcopy.Phrase
	Complete                         langcopy.Phrase
	Reminder                         langcopy.Phrase
	RepliedYou                       langcopy.Phrase
	RepliedTeam                      langcopy.Phrase
	RepliedMarkDone                  langcopy.Phrase
	RepliedOpen                      langcopy.Phrase
	RepliedAsked                     langcopy.Phrase
	Request                          langcopy.Phrase
	OwnReply                         langcopy.Phrase
	ReviewReply                      langcopy.Phrase
	Closed                           langcopy.Phrase
	Agree                            langcopy.Phrase
	Book                             langcopy.Phrase
	BookNamed                        langcopy.Phrase
	BookRole                         langcopy.Phrase
	Never                            langcopy.Phrase
	OpeningOne                       langcopy.Phrase
	OpeningMany                      langcopy.Phrase
	SeatRole                         langcopy.Phrase
	SeatNamed                        langcopy.Phrase
	NoContactNext                    langcopy.Phrase
	QuietNext                        langcopy.Phrase
	LastEvidence                     langcopy.Phrase
	FollowUp                         langcopy.Phrase
	Met                              langcopy.Phrase
	Today                            langcopy.Phrase
	Tomorrow                         langcopy.Phrase
	Yesterday                        langcopy.Phrase
	InDays                           langcopy.Phrase
	DaysAgo                          langcopy.Phrase
	Open                             langcopy.Phrase
	Won                              langcopy.Phrase
	Lost                             langcopy.Phrase
	ReplyOwed                        langcopy.Phrase
	ReplyOwedUnnamed                 langcopy.Phrase
	OverdueOne                       langcopy.Phrase
	OverdueMany                      langcopy.Phrase
	ClosePassed                      langcopy.Phrase
	NoStepAgreed                     langcopy.Phrase
	NoStepNoContact                  langcopy.Phrase
	MeetingAgreed                    langcopy.Phrase
	TaskAgreed                       langcopy.Phrase
	ReviewDue                        langcopy.Phrase
	ReviewUndated                    langcopy.Phrase
	ReviewTask                       langcopy.Phrase
	BookHeld                         langcopy.Phrase
	QuietNextHeld                    langcopy.Phrase
	NoStepReview                     langcopy.Phrase
}{
	Call:             langcopy.Phrase{En: "call", De: "Anruf", Vi: "cuộc gọi"},
	Email:            langcopy.Phrase{En: "email", De: "E-Mail", Vi: "email"},
	Message:          langcopy.Phrase{En: "message", De: "Nachricht", Vi: "tin nhắn"},
	Note:             langcopy.Phrase{En: "note", De: "Notiz", Vi: "ghi chú"},
	Task:             langcopy.Phrase{En: "task", De: "Aufgabe", Vi: "việc cần làm"},
	Story:            langcopy.Phrase{En: "%s is %s.", De: "%s ist %s.", Vi: "%s đang ở trạng thái %s."},
	LastContact:      langcopy.Phrase{En: "The last recorded exchange on this deal was %s: %s.", De: "Der letzte erfasste Austausch zu diesem Deal war %s: %s.", Vi: "Trao đổi gần nhất được ghi nhận trong deal này là %s: %s."},
	NoContact:        langcopy.Phrase{En: "No exchange is shown in this deal’s recent history.", De: "Im jüngsten Verlauf dieses Deals ist kein Austausch erfasst.", Vi: "Chưa có trao đổi nào được hiển thị trong lịch sử gần đây của deal này."},
	OpenTasksAtLeast: langcopy.Phrase{En: "At least %d tasks are still open on this deal.", De: "Für diesen Deal sind noch mindestens %d Aufgaben offen.", Vi: "Deal này còn ít nhất %d việc cần làm đang mở."},
	OpenTaskOne:      langcopy.Phrase{En: "One task is still open on this deal.", De: "Für diesen Deal ist noch eine Aufgabe offen.", Vi: "Deal này còn một việc cần làm đang mở."},
	OpenTasks:        langcopy.Phrase{En: "%d tasks are still open on this deal.", De: "Für diesen Deal sind noch %d Aufgaben offen.", Vi: "Deal này còn %d việc cần làm đang mở."},
	Meeting:          langcopy.Phrase{En: "meeting", De: "Besprechung", Vi: "cuộc họp"},
	Booked:           langcopy.Phrase{En: "Booked: %s", De: "Geplant: %s", Vi: "Đã lên lịch: %s"},
	Prepare:          langcopy.Phrase{En: "A meeting is booked %s. Read the brief before it.", De: "Eine Besprechung ist %s geplant. Lesen Sie vorher die Vorbereitung.", Vi: "Cuộc họp sẽ diễn ra %s. Đọc bản tóm tắt trước cuộc họp."},
	FarMeeting:       langcopy.Phrase{En: "A meeting is booked %s. No earlier open task is recorded.", De: "Eine Besprechung ist %s geplant. Davor ist keine offene Aufgabe erfasst.", Vi: "Cuộc họp sẽ diễn ra %s. Chưa ghi nhận việc cần làm nào đang mở trước cuộc họp."},
	Complete:         langcopy.Phrase{En: "Complete the existing task: %s", De: "Erledigen Sie die bestehende Aufgabe: %s", Vi: "Hoàn thành việc cần làm hiện có: %s"},
	Reminder:         langcopy.Phrase{En: "This request already has a reminder. The reply still needs to be handled.", De: "Für diese Anfrage gibt es bereits eine Erinnerung. Die Antwort steht noch aus.", Vi: "Yêu cầu này đã có lời nhắc. Vẫn cần xử lý câu trả lời."},
	RepliedYou:       langcopy.Phrase{En: "You replied %s.", De: "Sie haben %s geantwortet.", Vi: "Bạn đã trả lời %s."},
	RepliedTeam:      langcopy.Phrase{En: "Your team replied %s.", De: "Ihr Team hat %s geantwortet.", Vi: "Nhóm của bạn đã trả lời %s."},
	RepliedMarkDone:  langcopy.Phrase{En: "If nothing more is owed, mark the reminder done.", De: "Wenn nichts mehr aussteht, erledigen Sie die Erinnerung.", Vi: "Nếu không còn gì cần làm, hãy đánh dấu lời nhắc là xong."},
	RepliedOpen:      langcopy.Phrase{En: "The request is still open.", De: "Die Anfrage ist noch offen.", Vi: "Yêu cầu vẫn đang mở."},
	RepliedAsked:     langcopy.Phrase{En: "Still asked: %s", De: "Noch offen: %s", Vi: "Vẫn còn được hỏi: %s"},
	Request:          langcopy.Phrase{En: "Request: %s", De: "Anfrage: %s", Vi: "Yêu cầu: %s"},
	OwnReply:         langcopy.Phrase{En: "Review and take responsibility for the reply still owed: %s", De: "Prüfen und übernehmen Sie die noch ausstehende Antwort: %s", Vi: "Xem lại và nhận trách nhiệm cho câu trả lời còn thiếu: %s"},
	ReviewReply:      langcopy.Phrase{En: "Review whether this thread needs a follow-up: %s", De: "Prüfen Sie, ob dieser Thread eine Rückmeldung braucht: %s", Vi: "Xem lại xem chuỗi trao đổi này có cần phản hồi tiếp hay không: %s"},
	Closed:           langcopy.Phrase{En: "This deal is %s. There is no next step to take.", De: "Dieser Deal ist %s. Es steht kein nächster Schritt an.", Vi: "Deal này ở trạng thái %s. Không có bước tiếp theo cần thực hiện."},
	Agree:            langcopy.Phrase{En: "Agree the next step on %s", De: "Vereinbaren Sie den nächsten Schritt für %s", Vi: "Thống nhất bước tiếp theo cho %s"},
	Book:             langcopy.Phrase{En: "Last contact was %s, and no meeting is recorded. Book a meeting with %s.", De: "Der letzte Kontakt war %s, und es ist keine Besprechung erfasst. Vereinbaren Sie eine Besprechung mit %s.", Vi: "Lần liên hệ gần nhất là %s và chưa ghi nhận cuộc họp nào. Đặt lịch họp với %s."},
	BookNamed:        langcopy.Phrase{En: "Book a meeting with %s", De: "Besprechung mit %s vereinbaren", Vi: "Đặt lịch họp với %s"},
	BookRole:         langcopy.Phrase{En: "Book a meeting with the %s on %s", De: "Besprechung mit dem zuständigen Kontakt (%s) für %s vereinbaren", Vi: "Đặt lịch họp với vai trò %s cho %s"},
	Never:            langcopy.Phrase{En: "never", De: "noch nie", Vi: "chưa từng"},
	OpeningOne:       langcopy.Phrase{En: "Nobody has been contacted yet. Open with %s.", De: "Es gab noch keinen Kontakt. Beginnen Sie mit %s.", Vi: "Chưa liên hệ với ai. Hãy bắt đầu với %s."},
	OpeningMany:      langcopy.Phrase{En: "%d contacts are named on this deal and none has been contacted. Open with %s.", De: "Für diesen Deal sind %d Kontakte erfasst, aber noch keiner wurde kontaktiert. Beginnen Sie mit %s.", Vi: "Deal này có %d liên hệ nhưng chưa liên hệ với ai. Hãy bắt đầu với %s."},
	SeatRole:         langcopy.Phrase{En: "the %s", De: "dem zuständigen Kontakt (%s)", Vi: "vai trò %s"},
	SeatNamed:        langcopy.Phrase{En: "%s, the %s", De: "%s (%s)", Vi: "%s, vai trò %s"},
	NoContactNext:    langcopy.Phrase{En: "No exchange is shown in this deal’s recent history. Agree the next step.", De: "Im jüngsten Verlauf dieses Deals ist kein Austausch erfasst. Nächsten Schritt vereinbaren.", Vi: "Chưa có trao đổi nào được hiển thị trong lịch sử gần đây của deal này. Thống nhất bước tiếp theo."},
	QuietNext:        langcopy.Phrase{En: "The last recorded exchange on this deal was %s. No meeting is recorded. Agree the next step.", De: "Der letzte erfasste Austausch zu diesem Deal war %s. Es ist keine Besprechung erfasst. Nächsten Schritt vereinbaren.", Vi: "Trao đổi gần nhất được ghi nhận trong deal này là %s. Chưa ghi nhận cuộc họp nào. Thống nhất bước tiếp theo."},
	LastEvidence:     langcopy.Phrase{En: "Last recorded exchange on this deal: %s", De: "Letzter erfasster Austausch zu diesem Deal: %s", Vi: "Trao đổi gần nhất được ghi nhận trong deal này: %s"},
	FollowUp:         langcopy.Phrase{En: "A meeting is recorded %s and no later outgoing message is recorded. Draft a follow-up.", De: "Die Besprechung ist für %s erfasst. Seitdem ist keine ausgehende Nachricht erfasst. Entwerfen Sie eine Rückmeldung.", Vi: "Cuộc họp được ghi nhận %s và chưa ghi nhận thư gửi đi sau đó. Soạn thư phản hồi."},
	Met:              langcopy.Phrase{En: "Met: %s", De: "Besprechung: %s", Vi: "Đã họp: %s"},
	Today:            langcopy.Phrase{En: "today", De: "heute", Vi: "hôm nay"},
	Tomorrow:         langcopy.Phrase{En: "tomorrow", De: "morgen", Vi: "ngày mai"},
	Yesterday:        langcopy.Phrase{En: "yesterday", De: "gestern", Vi: "hôm qua"},
	InDays:           langcopy.Phrase{En: "in %d days", De: "in %d Tagen", Vi: "sau %d ngày"},
	DaysAgo:          langcopy.Phrase{En: "%d days ago", De: "vor %d Tagen", Vi: "%d ngày trước"},
	Open:             langcopy.Phrase{En: "open", De: "offen", Vi: "đang mở"},
	Won:              langcopy.Phrase{En: "won", De: "gewonnen", Vi: "thắng"},
	Lost:             langcopy.Phrase{En: "lost", De: "verloren", Vi: "thua"},
	ReplyOwed:        langcopy.Phrase{En: "A reply is owed on “%s”, received %s.", De: "Auf „%s“ steht eine Antwort aus, eingegangen %s.", Vi: "Cần trả lời “%s”, nhận được %s."},
	ReplyOwedUnnamed: langcopy.Phrase{En: "A reply is owed on a message received %s.", De: "Auf eine Nachricht, eingegangen %s, steht eine Antwort aus.", Vi: "Cần trả lời một tin nhắn nhận được %s."},
	OverdueOne:       langcopy.Phrase{En: "An open task on this deal is overdue: %s.", De: "Eine offene Aufgabe zu diesem Deal ist überfällig: %s.", Vi: "Một nhiệm vụ đang mở của deal này đã quá hạn: %s."},
	OverdueMany:      langcopy.Phrase{En: "%d open tasks on this deal are overdue.", De: "%d offene Aufgaben zu diesem Deal sind überfällig.", Vi: "%d nhiệm vụ đang mở của deal này đã quá hạn."},
	ClosePassed:      langcopy.Phrase{En: "The expected close date passed %s.", De: "Das erwartete Abschlussdatum ist %s verstrichen.", Vi: "Ngày dự kiến đóng deal đã qua (%s)."},
	NoStepAgreed:     langcopy.Phrase{En: "Nothing is agreed: no meeting is booked and no task is open. The last recorded exchange was %s.", De: "Nichts ist vereinbart: Es ist keine Besprechung geplant und keine Aufgabe offen. Der letzte erfasste Austausch war %s.", Vi: "Chưa thống nhất bước nào: chưa có lịch họp và không có nhiệm vụ đang mở. Trao đổi gần nhất được ghi nhận là %s."},
	NoStepNoContact:  langcopy.Phrase{En: "Nothing is agreed: no meeting is booked, no task is open and no exchange is recorded.", De: "Nichts ist vereinbart: Es ist keine Besprechung geplant, keine Aufgabe offen und kein Austausch erfasst.", Vi: "Chưa thống nhất bước nào: chưa có lịch họp, không có nhiệm vụ đang mở và chưa ghi nhận trao đổi nào."},
	MeetingAgreed:    langcopy.Phrase{En: "A meeting is booked %s.", De: "Eine Besprechung ist %s geplant.", Vi: "Cuộc họp đã được lên lịch %s."},
	ReviewDue:        langcopy.Phrase{En: "Margince set a review of this deal. It is due %s. Open it to move the date or finish it. No new follow-up is needed.", De: "Margince hat eine Prüfung dieses Deals angesetzt. Fällig: %s. Öffnen Sie sie, um das Datum zu verschieben oder sie abzuschließen. Eine neue Nachfassaufgabe ist nicht nötig.", Vi: "Margince đã đặt một lần xem lại deal này. Hạn: %s. Mở nó để dời ngày hoặc hoàn thành. Không cần tạo thêm việc theo dõi."},
	ReviewUndated:    langcopy.Phrase{En: "Margince set a review of this deal. Open it to set a date or finish it. No new follow-up is needed.", De: "Margince hat eine Prüfung dieses Deals angesetzt. Öffnen Sie sie, um ein Datum zu setzen oder sie abzuschließen. Eine neue Nachfassaufgabe ist nicht nötig.", Vi: "Margince đã đặt một lần xem lại deal này. Mở nó để đặt ngày hoặc hoàn thành. Không cần tạo thêm việc theo dõi."},
	ReviewTask:       langcopy.Phrase{En: "Margince review: %s", De: "Prüfung durch Margince: %s", Vi: "Margince xem lại: %s"},
	BookHeld:         langcopy.Phrase{En: "A meeting was held %s. No next meeting is booked. Book one with %s.", De: "Eine Besprechung hat %s stattgefunden. Es ist keine nächste Besprechung geplant. Vereinbaren Sie eine mit %s.", Vi: "Một cuộc họp đã diễn ra %s. Chưa có cuộc họp tiếp theo. Đặt lịch họp với %s."},
	QuietNextHeld:    langcopy.Phrase{En: "A meeting was held %s. No next meeting is booked. Agree the next step.", De: "Eine Besprechung hat %s stattgefunden. Es ist keine nächste Besprechung geplant. Nächsten Schritt vereinbaren.", Vi: "Một cuộc họp đã diễn ra %s. Chưa có cuộc họp tiếp theo. Thống nhất bước tiếp theo."},
	NoStepReview:     langcopy.Phrase{En: "No meeting is booked and no next step is agreed with the buyer. A Margince review is due %s. The last recorded exchange was %s.", De: "Es ist keine Besprechung geplant und mit der Käuferseite ist kein nächster Schritt vereinbart. Eine Prüfung durch Margince ist fällig: %s. Der letzte erfasste Austausch war %s.", Vi: "Chưa có lịch họp và chưa thống nhất bước tiếp theo với bên mua. Margince có một lần xem lại đến hạn: %s. Trao đổi gần nhất được ghi nhận là %s."},
	TaskAgreed:       langcopy.Phrase{En: "The agreed next step is open: %s.", De: "Der vereinbarte nächste Schritt ist offen: %s.", Vi: "Bước tiếp theo đã thống nhất đang mở: %s."},
}

func (said statusCopy) dealStatus(value string) string {
	switch value {
	case "open":
		return said.Say(statusWords.Open)
	case "won":
		return said.Say(statusWords.Won)
	case "lost":
		return said.Say(statusWords.Lost)
	default:
		return value
	}
}
