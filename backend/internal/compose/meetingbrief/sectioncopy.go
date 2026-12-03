// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package meetingbrief

import "github.com/margince/margince/backend/internal/shared/kernel/langcopy"

//nolint:dupl // These distinct translations share a table shape, not behavior.
var sectionWords = struct {
	AnswerQuestion       langcopy.Phrase
	AnswerQuestionNoted  langcopy.Phrase
	GetDecision          langcopy.Phrase
	CloseOverdue         langcopy.Phrase
	ClosePromise         langcopy.Phrase
	TheyWrote            langcopy.Phrase
	WeWrote              langcopy.Phrase
	LastCaptured         langcopy.Phrase
	Agreed               langcopy.Phrase
	OpenObjection        langcopy.Phrase
	OpenObjectionNoted   langcopy.Phrase
	OweOverdue           langcopy.Phrase
	AnswerObjection      langcopy.Phrase
	AnswerObjectionNoted langcopy.Phrase
	CheckObjection       langcopy.Phrase
	CheckObjectionNoted  langcopy.Phrase
	DecisionProcess      langcopy.Phrase
	DecisionProcessNoted langcopy.Phrase
	Success              langcopy.Phrase
	SuccessNoted         langcopy.Phrase
	TheirPromise         langcopy.Phrase
	TheirPromiseNoted    langcopy.Phrase
	Priority             langcopy.Phrase
	PriorityNoted        langcopy.Phrase
}{
	AnswerQuestion:       langcopy.Phrase{En: "Answer the open question from %s: %s", De: "Beantworte die offene Frage von %s: %s", Vi: "Trả lời câu hỏi còn mở của %s: %s"},
	AnswerQuestionNoted:  langcopy.Phrase{En: "Answer the open question your colleague noted for %s: %s", De: "Beantworte die offene Frage, die ein Teammitglied zu %s notiert hat: %s", Vi: "Trả lời câu hỏi còn mở mà đồng nghiệp của bạn đã ghi chú cho %s: %s"},
	GetDecision:          langcopy.Phrase{En: "Get the decision %s is holding: %s", De: "Hole die ausstehende Entscheidung von %s ein: %s", Vi: "Lấy quyết định đang chờ từ %s: %s"},
	CloseOverdue:         langcopy.Phrase{En: "Close out what we owe %s, overdue since %s: %s", De: "Erledige, was wir %s schulden und seit %s überfällig ist: %s", Vi: "Hoàn tất điều chúng ta còn nợ %s, đã quá hạn từ %s: %s"},
	ClosePromise:         langcopy.Phrase{En: "Close out what we promised %s: %s", De: "Erfülle, was wir %s zugesagt haben: %s", Vi: "Hoàn tất điều chúng ta đã hứa với %s: %s"},
	TheyWrote:            langcopy.Phrase{En: "They wrote last, about “%s”.", De: "Die letzte Nachricht kam von ihnen und betraf „%s“.", Vi: "Tin nhắn gần nhất đến từ họ, về “%s”."},
	WeWrote:              langcopy.Phrase{En: "We wrote last, about “%s”.", De: "Die letzte Nachricht kam von uns und betraf „%s“.", Vi: "Tin nhắn gần nhất do chúng ta gửi, về “%s”."},
	LastCaptured:         langcopy.Phrase{En: "The last thing captured was “%s”.", De: "Zuletzt wurde „%s“ erfasst.", Vi: "Nội dung được ghi nhận gần nhất là “%s”."},
	Agreed:               langcopy.Phrase{En: "Agreed with %s: %s", De: "Mit %s vereinbart: %s", Vi: "Đã thống nhất với %s: %s"},
	OpenObjection:        langcopy.Phrase{En: "%s's objection is still open: %s", De: "Der Einwand von %s ist noch offen: %s", Vi: "Ý kiến phản đối của %s vẫn chưa được giải quyết: %s"},
	OpenObjectionNoted:   langcopy.Phrase{En: "Your colleague noted an objection for %s that is still open: %s", De: "Ein Teammitglied hat zu %s einen Einwand notiert, der noch offen ist: %s", Vi: "Đồng nghiệp của bạn đã ghi chú một ý kiến phản đối liên quan đến %s, vẫn chưa được giải quyết: %s"},
	OweOverdue:           langcopy.Phrase{En: "We are past due to %s on: %s", De: "Unsere Zusage an %s ist überfällig: %s", Vi: "Chúng ta đã quá hạn với %s về: %s"},
	AnswerObjection:      langcopy.Phrase{En: "%s objected to %s and we have not answered — bring the answer, or say when.", De: "%s hatte einen Einwand zu %s, den wir noch nicht beantwortet haben. Bringe die Antwort mit oder nenne einen Termin.", Vi: "%s đã phản đối %s và chúng ta chưa trả lời — hãy mang theo câu trả lời hoặc cho biết khi nào sẽ trả lời."},
	AnswerObjectionNoted: langcopy.Phrase{En: "Your colleague noted that %s objected to %s, and it has no answer yet. Bring the answer, or say when.", De: "Laut Notiz eines Teammitglieds hatte %s einen Einwand zu %s, der noch unbeantwortet ist. Bringe die Antwort mit oder nenne einen Termin.", Vi: "Theo ghi chú của đồng nghiệp, %s đã phản đối %s và vẫn chưa có câu trả lời. Hãy mang theo câu trả lời hoặc cho biết khi nào sẽ trả lời."},
	CheckObjection:       langcopy.Phrase{En: "%s once objected to %s — confirm it is settled before moving on.", De: "%s hatte einen Einwand zu %s. Kläre, ob er erledigt ist, bevor du fortfährst.", Vi: "%s từng phản đối %s — xác nhận vấn đề đã được giải quyết trước khi tiếp tục."},
	CheckObjectionNoted:  langcopy.Phrase{En: "Your colleague noted that %s once objected to %s. Confirm it is settled before moving on.", De: "Laut Notiz eines Teammitglieds hatte %s einen Einwand zu %s. Kläre, ob er erledigt ist, bevor du fortfährst.", Vi: "Theo ghi chú của đồng nghiệp, %s từng phản đối %s. Xác nhận vấn đề đã được giải quyết trước khi tiếp tục."},
	DecisionProcess:      langcopy.Phrase{En: "%s described how they decide: %s — walk the next step of it in the room.", De: "%s hat den Entscheidungsprozess beschrieben: %s. Besprich im Gespräch den nächsten Schritt.", Vi: "%s đã mô tả cách họ ra quyết định: %s — cùng làm rõ bước tiếp theo trong cuộc họp."},
	DecisionProcessNoted: langcopy.Phrase{En: "Your colleague noted how %s decides: %s. Walk the next step of it in the room.", De: "Laut Notiz eines Teammitglieds entscheidet %s so: %s. Besprich im Gespräch den nächsten Schritt.", Vi: "Theo ghi chú của đồng nghiệp, %s ra quyết định như sau: %s. Cùng làm rõ bước tiếp theo trong cuộc họp."},
	Success:              langcopy.Phrase{En: "%s calls success %s — tie what you show to it.", De: "%s definiert Erfolg als %s. Richte deine Präsentation daran aus.", Vi: "%s định nghĩa thành công là %s — gắn nội dung trình bày với tiêu chí đó."},
	SuccessNoted:         langcopy.Phrase{En: "Your colleague noted that %s calls success %s. Confirm it before you tie what you show to it.", De: "Laut Notiz eines Teammitglieds definiert %s Erfolg als %s. Bestätige das, bevor du deine Präsentation daran ausrichtest.", Vi: "Theo ghi chú của đồng nghiệp, %s định nghĩa thành công là %s. Hãy xác nhận trước khi gắn nội dung trình bày với tiêu chí đó."},
	TheirPromise:         langcopy.Phrase{En: "%s owes us %s — ask where it stands.", De: "%s hat uns %s zugesagt. Frage nach dem aktuellen Stand.", Vi: "%s còn nợ chúng ta %s — hỏi về tình trạng hiện tại."},
	TheirPromiseNoted:    langcopy.Phrase{En: "Your colleague noted that %s owes you %s. Ask where it stands.", De: "Laut Notiz eines Teammitglieds schuldet %s dir %s. Frag nach dem Stand.", Vi: "Theo ghi chú của đồng nghiệp, %s còn nợ bên bạn %s. Hãy hỏi tình hình hiện tại."},
	Priority:             langcopy.Phrase{En: "%s said %s matters — lead with it.", De: "%s hat %s als wichtig bezeichnet. Beginne damit.", Vi: "%s đã nói %s là quan trọng — hãy bắt đầu từ đó."},
	PriorityNoted:        langcopy.Phrase{En: "Your colleague noted that %s cares about %s. Confirm it before you lead with it.", De: "Laut Notiz eines Teammitglieds legt %s Wert auf %s. Bestätige das, bevor du damit beginnst.", Vi: "Theo ghi chú của đồng nghiệp, %s quan tâm đến %s. Hãy xác nhận trước khi bắt đầu từ đó."},
}
