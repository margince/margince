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
	AnswerQuestionNoted:  langcopy.Phrase{En: "Answer the open question the record notes for %s: %s", De: "Beantworte die offene Frage, die in den Unterlagen zu %s notiert ist: %s", Vi: "Trả lời câu hỏi còn mở mà hồ sơ ghi nhận cho %s: %s"},
	GetDecision:          langcopy.Phrase{En: "Get the decision %s is holding: %s", De: "Hole die ausstehende Entscheidung von %s ein: %s", Vi: "Lấy quyết định đang chờ từ %s: %s"},
	CloseOverdue:         langcopy.Phrase{En: "Close out what your team owes %s, overdue since %s: %s", De: "Erledige, was dein Team %s schuldet und seit %s überfällig ist: %s", Vi: "Hoàn tất điều nhóm của bạn còn nợ %s, đã quá hạn từ %s: %s"},
	ClosePromise:         langcopy.Phrase{En: "Close out what your team promised %s: %s", De: "Erfülle, was dein Team %s zugesagt hat: %s", Vi: "Hoàn tất điều nhóm của bạn đã hứa với %s: %s"},
	TheyWrote:            langcopy.Phrase{En: "They wrote last, about “%s”.", De: "Die letzte Nachricht kam von ihnen und betraf „%s“.", Vi: "Tin nhắn gần nhất đến từ họ, về “%s”."},
	WeWrote:              langcopy.Phrase{En: "Your team wrote last, about “%s”.", De: "Die letzte Nachricht kam von deinem Team und betraf „%s“.", Vi: "Tin nhắn gần nhất do nhóm của bạn gửi, về “%s”."},
	LastCaptured:         langcopy.Phrase{En: "The last thing captured was “%s”.", De: "Zuletzt wurde „%s“ erfasst.", Vi: "Nội dung được ghi nhận gần nhất là “%s”."},
	Agreed:               langcopy.Phrase{En: "Agreed with %s: %s", De: "Mit %s vereinbart: %s", Vi: "Đã thống nhất với %s: %s"},
	OpenObjection:        langcopy.Phrase{En: "%s’s objection is still open: %s", De: "Der Einwand von %s ist noch offen: %s", Vi: "Ý kiến phản đối của %s vẫn chưa được giải quyết: %s"},
	OpenObjectionNoted:   langcopy.Phrase{En: "The record notes an objection for %s that is still open: %s", De: "In den Unterlagen ist zu %s ein Einwand notiert, der noch nicht ausgeräumt ist: %s", Vi: "Hồ sơ ghi nhận một ý kiến phản đối liên quan đến %s, vẫn chưa được giải quyết: %s"},
	OweOverdue:           langcopy.Phrase{En: "Your team is past due to %s on: %s", De: "Die Zusage deines Teams an %s ist überfällig: %s", Vi: "Nhóm của bạn đã quá hạn với %s về: %s"},
	AnswerObjection:      langcopy.Phrase{En: "%s objected to %s and your team has not answered. Bring the answer, or say when.", De: "%s hatte einen Einwand zu %s, den dein Team noch nicht beantwortet hat. Bringe die Antwort mit oder nenne einen Termin.", Vi: "%s đã phản đối %s và nhóm của bạn chưa trả lời. Mang theo câu trả lời hoặc cho biết khi nào sẽ trả lời."},
	AnswerObjectionNoted: langcopy.Phrase{En: "The record notes that %s objected to %s, and it has no answer yet. Bring the answer, or say when.", De: "Laut Unterlagen hatte %s einen Einwand zu %s, der noch unbeantwortet ist. Bringe die Antwort mit oder nenne einen Termin.", Vi: "Theo hồ sơ, %s đã phản đối %s và vẫn chưa có câu trả lời. Mang theo câu trả lời hoặc cho biết khi nào sẽ trả lời."},
	CheckObjection:       langcopy.Phrase{En: "%s once objected to %s. Confirm it is settled before moving on.", De: "%s hatte einen Einwand zu %s. Kläre, ob er erledigt ist, bevor du fortfährst.", Vi: "%s từng phản đối %s. Xác nhận vấn đề đã được giải quyết trước khi tiếp tục."},
	CheckObjectionNoted:  langcopy.Phrase{En: "The record notes that %s once objected to %s. Confirm it is settled before moving on.", De: "Laut Unterlagen hatte %s einen Einwand zu %s. Kläre, ob er erledigt ist, bevor du fortfährst.", Vi: "Theo hồ sơ, %s từng phản đối %s. Xác nhận vấn đề đã được giải quyết trước khi tiếp tục."},
	DecisionProcess:      langcopy.Phrase{En: "%s described how they decide: %s. Walk the next step of it in the room.", De: "%s hat den Entscheidungsprozess beschrieben: %s. Besprich im Gespräch den nächsten Schritt.", Vi: "%s đã mô tả cách họ ra quyết định: %s. Cùng làm rõ bước tiếp theo trong cuộc họp."},
	DecisionProcessNoted: langcopy.Phrase{En: "The record notes how %s decides: %s. Walk the next step of it in the room.", De: "Laut Unterlagen entscheidet %s so: %s. Besprich im Gespräch den nächsten Schritt.", Vi: "Theo hồ sơ, %s ra quyết định như sau: %s. Cùng làm rõ bước tiếp theo trong cuộc họp."},
	Success:              langcopy.Phrase{En: "%s calls success %s. Tie what you show to it.", De: "%s definiert Erfolg als %s. Richte deine Präsentation daran aus.", Vi: "%s định nghĩa thành công là %s. Gắn nội dung trình bày với tiêu chí đó."},
	SuccessNoted:         langcopy.Phrase{En: "The record notes that %s calls success %s. Confirm it before you tie what you show to it.", De: "Laut Unterlagen definiert %s Erfolg als %s. Bestätige das, bevor du deine Präsentation daran ausrichtest.", Vi: "Theo hồ sơ, %s định nghĩa thành công là %s. Xác nhận trước khi gắn nội dung trình bày với tiêu chí đó."},
	TheirPromise:         langcopy.Phrase{En: "%s owes your team %s. Ask where it stands.", De: "%s hat deinem Team %s zugesagt. Frage nach dem aktuellen Stand.", Vi: "%s còn nợ nhóm của bạn %s. Hỏi về tình trạng hiện tại."},
	TheirPromiseNoted:    langcopy.Phrase{En: "The record notes that %s owes your team %s. Ask where it stands.", De: "Laut Unterlagen schuldet %s deinem Team %s. Frage nach dem aktuellen Stand.", Vi: "Theo hồ sơ, %s còn nợ nhóm của bạn %s. Hỏi về tình trạng hiện tại."},
	Priority:             langcopy.Phrase{En: "%s said %s matters. Lead with it.", De: "%s hat %s als wichtig bezeichnet. Beginne damit.", Vi: "%s đã nói %s là quan trọng. Hãy bắt đầu từ đó."},
	PriorityNoted:        langcopy.Phrase{En: "The record notes that %s cares about %s. Confirm it before you lead with it.", De: "Laut Unterlagen legt %s Wert auf %s. Bestätige das, bevor du damit beginnst.", Vi: "Theo hồ sơ, %s quan tâm đến %s. Xác nhận trước khi bắt đầu từ đó."},
}
