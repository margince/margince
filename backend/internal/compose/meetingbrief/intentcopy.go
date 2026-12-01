// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package meetingbrief

import "github.com/margince/margince/backend/internal/shared/kernel/langcopy"

var intentWords = struct {
	Claim, Message, Unmatched          langcopy.Phrase
	AskFirst, WhyFirst, ListenFirst    langcopy.Phrase
	AskOwner, WhyOwner, ListenOwner    langcopy.Phrase
	Objective, Opening                 langcopy.Phrase
	Ready, ReadyPlay, Early, EarlyPlay langcopy.Phrase
	Pricing, PricingPlay               langcopy.Phrase
}{
	Claim:       langcopy.Phrase{En: "%s named this as a priority: “%s”", De: "%s hat dies als Priorität genannt: „%s“", Vi: "%s đã nêu đây là ưu tiên: “%s”"},
	Message:     langcopy.Phrase{En: "%s wrote on %s: “%s”", De: "%s schrieb am %s: „%s“", Vi: "%s đã viết vào %s: “%s”"},
	Unmatched:   langcopy.Phrase{En: "A message on %s, from a sender not matched to anyone in the room, says: “%s”", De: "Eine Nachricht vom %s, deren Absender niemandem im Termin zugeordnet ist, lautet: „%s“", Vi: "Một tin nhắn vào %s, từ người gửi chưa khớp với ai trong cuộc họp, có nội dung: “%s”"},
	AskFirst:    langcopy.Phrase{En: "What is the first piece of work you would want done, and by when?", De: "Was wäre das erste Arbeitspaket, das Sie erledigt haben möchten, und bis wann?", Vi: "Phần việc đầu tiên bạn muốn hoàn thành là gì, và trước khi nào?"},
	WhyFirst:    langcopy.Phrase{En: "%s asked for this. The first deliverable and its date turn the request into work you can scope.", De: "%s hat danach gefragt. Das erste Arbeitspaket und sein Termin machen aus der Anfrage Arbeit, deren Umfang sich klären lässt.", Vi: "%s đã đưa ra yêu cầu này. Phần việc đầu tiên và thời hạn của nó biến yêu cầu thành công việc có thể xác định phạm vi."},
	ListenFirst: langcopy.Phrase{En: "A concrete deliverable and a start window, or a sign it is still an idea.", De: "Ein konkretes Ergebnis und ein Startzeitraum, oder ein Zeichen, dass es noch eine Idee ist.", Vi: "Một kết quả cụ thể và khung thời gian bắt đầu, hoặc dấu hiệu cho thấy đây vẫn chỉ là ý tưởng."},
	AskOwner:    langcopy.Phrase{En: "Who on your side would own this work, and who accepts the result?", De: "Wer wäre bei Ihnen für diese Arbeit verantwortlich, und wer nimmt das Ergebnis ab?", Vi: "Ai bên bạn sẽ phụ trách công việc này và ai nghiệm thu kết quả?"},
	WhyOwner:    langcopy.Phrase{En: "How much direction %s expects to give decides what to propose.", De: "Wie viel Steuerung %s selbst übernehmen will, entscheidet, was du vorschlägst.", Vi: "Mức độ định hướng mà %s muốn tự đảm nhận quyết định bạn nên đề xuất gì."},
	ListenOwner: langcopy.Phrase{En: "A named owner and reviewer, and whether they want to steer the work or hand it over.", De: "Eine verantwortliche und eine abnehmende Person, und ob sie die Arbeit selbst steuern oder abgeben wollen.", Vi: "Người phụ trách và người nghiệm thu cụ thể, và họ muốn tự điều phối công việc hay giao lại."},
	Objective:   langcopy.Phrase{En: "Turn %s's request into a first piece of work: what it is, who owns it and when it starts. Leave with a dated next step.", De: "Mache aus der Anfrage von %s ein erstes Arbeitspaket: was es ist, wer verantwortlich ist und wann es beginnt. Vereinbare einen nächsten Schritt mit Termin.", Vi: "Biến yêu cầu của %s thành phần việc đầu tiên: đó là gì, ai phụ trách và khi nào bắt đầu. Kết thúc với một bước tiếp theo có ngày cụ thể."},
	Opening:     langcopy.Phrase{En: "Open on what %s asked for, and ask what the first piece of work would be.", De: "Beginne mit dem, worum %s gebeten hat, und frage nach dem ersten Arbeitspaket.", Vi: "Mở đầu bằng điều %s đã yêu cầu và hỏi phần việc đầu tiên sẽ là gì."},
	Ready:       langcopy.Phrase{En: "They are ready to start", De: "Sie wollen bald starten", Vi: "Họ sẵn sàng bắt đầu"},
	ReadyPlay:   langcopy.Phrase{En: "Agree the first piece of work and its owner on their side, and book the scoping session before the call ends.", De: "Vereinbare das erste Arbeitspaket und die verantwortliche Person auf ihrer Seite, und lege den Termin zur Umfangsklärung noch im Gespräch fest.", Vi: "Thống nhất phần việc đầu tiên và người phụ trách phía họ, rồi đặt lịch buổi xác định phạm vi trước khi kết thúc cuộc gọi."},
	Early:       langcopy.Phrase{En: "It is still taking shape", De: "Es nimmt noch Gestalt an", Vi: "Mọi thứ vẫn đang định hình"},
	EarlyPlay:   langcopy.Phrase{En: "Pick one candidate piece of work, and agree what a small first step would prove and who judges it.", De: "Wähle ein mögliches Arbeitspaket und vereinbare, was ein kleiner erster Schritt zeigen soll und wer das beurteilt.", Vi: "Chọn một phần việc khả thi, rồi thống nhất bước đầu nhỏ sẽ chứng minh điều gì và ai đánh giá."},
	Pricing:     langcopy.Phrase{En: "They ask for prices first", De: "Sie fragen zuerst nach Preisen", Vi: "Họ hỏi giá trước"},
	PricingPlay: langcopy.Phrase{En: "Ask what they want priced and for when, agree what you will send, and book a time to go through it together.", De: "Frage, was bis wann bepreist werden soll, vereinbare, was du schickst, und lege einen Termin fest, um es gemeinsam durchzugehen.", Vi: "Hỏi họ muốn báo giá cho việc gì và khi nào, thống nhất những gì bạn sẽ gửi và đặt lịch để cùng xem xét."},
}
