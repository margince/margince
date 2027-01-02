// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capture

// What a company account says to a colleague about the messages they send it, in the
// language the colleague reads Margince in. A colleague with no language set
// reads English.

import (
	"fmt"
	"strings"
	"time"

	"github.com/margince/margince/backend/internal/modules/capture/whatsapp"
	"github.com/margince/margince/backend/internal/shared/kernel/draftfloor"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/textcut"
)

// clarifyWords is one language's copy. Every answer says what happened and what
// the colleague does next.
type clarifyWords struct {
	// who asks about one forward or several, plain or quoting the first one.
	whoOne, whoOneQuote, whoMany, whoManyQuote string
	// replyThis ends the question, and replyThat a note about the question still
	// to come. The card forms are for a network whose customers are named by
	// account, which only a contact card carries.
	replyThis, replyThisCard, replyThat, replyThatCard string
	// pickHead opens the question that lists the batches, and pickLine is one of
	// them: its place, when it was forwarded, how many and an excerpt.
	pickHead, pickLine string
	// hint and hintCard answer a reply that names no customer while a question
	// waits, and ask again.
	hint, hintCard string
	// received answers a new set of forwards and early an answer sent before its
	// question. Both name the minutes until the question.
	received, early string
	// confirmed answers a code, and guide a message that filed nothing.
	confirmed, guide string
	// filed and settled name the contact. The plain ones are for a member who may
	// not read it, or for messages on no single contact.
	filed, filedMany, filedPlain, filedPlainMany, settled, settledPlain string
	// chooseOne and chooseMany ask which known contact wrote the messages, and
	// chooseTail ends the list. chooseAgain opens the one repeat after a reply
	// that chose nothing. detail joins a contact's job title and company.
	chooseOne, chooseMany, chooseTail, chooseAgain, detail string
	// keptNumber and keptAccount follow a filing on a contact the colleague may
	// not change: the customer's number or account was not added to it.
	keptNumber, keptAccount string
}

var clarifyCatalog = map[string]clarifyWords{
	"en": {
		whoOne:        "Who wrote the message you forwarded?",
		whoOneQuote:   "Who wrote the message you forwarded, \"%s\"?",
		whoMany:       "Who wrote the %d messages you forwarded?",
		whoManyQuote:  "Who wrote the %d messages you forwarded, starting \"%s\"?",
		replyThis:     "Reply to this message with their contact card or phone number.",
		replyThisCard: "Reply to this message with their contact card.",
		replyThat:     "Reply to that question with their contact card or phone number.",
		replyThatCard: "Reply to that question with their contact card.",
		pickHead:      "Several sets of forwarded messages are waiting for an author. Reply to the question about the set you mean, with the contact card of who wrote it:",
		pickLine:      "%d. %s, %d message(s): \"%s\"",
		hint:          "Nothing was filed from that reply. Reply to my question with the customer's contact card or phone number, not a colleague's.",
		hintCard:      "Nothing was filed from that reply. Reply to my question with the customer's contact card, not a colleague's.",

		received:       "Got it. Forward any other messages from this customer now. About %d minutes after your last one, I'll ask who wrote them.",
		early:          "I'll ask who wrote your forwarded messages about %d minutes after the last one.",
		confirmed:      "Confirmed. You can now forward customer messages here.",
		guide:          "To file a message, forward the customer's message first. Then reply to my question with their contact card.",
		filed:          "Filed on %s.",
		filedMany:      "Filed %d messages on %s.",
		filedPlain:     "Filed in Margince.",
		filedPlainMany: "Filed %d messages in Margince.",
		settled:        "This was already filed on %s. To change it, open the message in Margince and use \"File under another record\".",
		settledPlain:   "This was already filed. To change it, open the message in Margince and use \"File under another record\".",
		chooseOne:      "I know 1 contact with this name: %s. Is it them? Reply 1, or NEW for a new contact.",
		chooseMany:     "I know %d contacts named %s:",
		chooseTail:     "Reply with the number of the one who wrote the messages, or NEW for a new contact.",
		chooseAgain:    "Please answer with one of these.",
		detail:         "%s at %s",
		keptNumber:     "You may not change this contact, so the number was not added to it.",
		keptAccount:    "You may not change this contact, so their chat account was not added to it.",
	},
	"de": {
		whoOne:        "Von wem ist die Nachricht, die du weitergeleitet hast?",
		whoOneQuote:   "Von wem ist die Nachricht „%s“, die du weitergeleitet hast?",
		whoMany:       "Von wem sind die %d Nachrichten, die du weitergeleitet hast?",
		whoManyQuote:  "Von wem sind die %d Nachrichten ab „%s“, die du weitergeleitet hast?",
		replyThis:     "Antworte auf diese Nachricht mit der Kontaktkarte oder der Telefonnummer.",
		replyThisCard: "Antworte auf diese Nachricht mit der Kontaktkarte.",
		replyThat:     "Antworte auf diese Frage mit der Kontaktkarte oder der Telefonnummer.",
		replyThatCard: "Antworte auf diese Frage mit der Kontaktkarte.",
		pickHead:      "Es warten mehrere Gruppen weitergeleiteter Nachrichten darauf, dass du sagst, von wem sie sind. Antworte auf die Frage zur gemeinten Gruppe mit der Kontaktkarte des Kunden, von dem sie stammen:",
		pickLine:      "%d. %s, %d Nachricht(en): \"%s\"",
		hint:          "Aus dieser Antwort wurde nichts abgelegt. Antworte auf meine Frage mit der Kontaktkarte oder der Telefonnummer des Kunden, nicht mit der eines Mitglieds.",
		hintCard:      "Aus dieser Antwort wurde nichts abgelegt. Antworte auf meine Frage mit der Kontaktkarte des Kunden, nicht mit der eines Mitglieds.",

		received:       "Angekommen. Leite jetzt alle weiteren Nachrichten dieses Kunden weiter. Etwa %d Minuten nach der letzten frage ich dich, von wem sie sind.",
		early:          "Ich frage dich etwa %d Minuten nach der letzten weitergeleiteten Nachricht, von wem sie sind.",
		confirmed:      "Bestätigt. Du kannst Kundennachrichten jetzt hierher weiterleiten.",
		guide:          "Um eine Nachricht abzulegen, leite zuerst die Nachricht des Kunden weiter. Antworte dann auf meine Frage mit der Kontaktkarte des Kunden.",
		filed:          "Abgelegt bei %s.",
		filedMany:      "%d Nachrichten bei %s abgelegt.",
		filedPlain:     "In Margince abgelegt.",
		filedPlainMany: "%d Nachrichten in Margince abgelegt.",
		settled:        "Das ist schon bei %s abgelegt. Zum Ändern öffne die Nachricht in Margince und wähle „Unter einem anderen Datensatz ablegen“.",
		settledPlain:   "Das ist schon abgelegt. Zum Ändern öffne die Nachricht in Margince und wähle „Unter einem anderen Datensatz ablegen“.",
		chooseOne:      "Ich kenne 1 Kontakt mit diesem Namen: %s. Ist er es? Antworte mit 1 oder NEU für einen neuen Kontakt.",
		chooseMany:     "Ich kenne %d Kontakte mit dem Namen %s:",
		chooseTail:     "Antworte mit der Nummer des Kontakts, der die Nachrichten geschrieben hat, oder mit NEU für einen neuen Kontakt.",
		chooseAgain:    "Bitte antworte mit einer dieser Möglichkeiten.",
		detail:         "%s bei %s",
		keptNumber:     "Du darfst diesen Kontakt nicht ändern, deshalb wurde die Nummer nicht hinzugefügt.",
		keptAccount:    "Du darfst diesen Kontakt nicht ändern, deshalb wurde das Chat-Konto nicht hinzugefügt.",
	},
	"vi": {
		whoOne:        "Ai đã viết tin nhắn bạn chuyển tiếp?",
		whoOneQuote:   "Ai đã viết tin nhắn bạn chuyển tiếp, “%s”?",
		whoMany:       "Ai đã viết %d tin nhắn bạn chuyển tiếp?",
		whoManyQuote:  "Ai đã viết %d tin nhắn bạn chuyển tiếp, bắt đầu bằng “%s”?",
		replyThis:     "Hãy trả lời tin nhắn này bằng danh thiếp hoặc số điện thoại của họ.",
		replyThisCard: "Hãy trả lời tin nhắn này bằng danh thiếp của họ.",
		replyThat:     "Hãy trả lời câu hỏi đó bằng danh thiếp hoặc số điện thoại của họ.",
		replyThatCard: "Hãy trả lời câu hỏi đó bằng danh thiếp của họ.",
		pickHead:      "Có nhiều nhóm tin nhắn chuyển tiếp đang chờ người viết. Hãy trả lời câu hỏi về nhóm bạn muốn nói, kèm danh thiếp của người viết:",
		pickLine:      "%d. %s, %d tin nhắn: \"%s\"",
		hint:          "Chưa lưu gì từ câu trả lời này. Hãy trả lời câu hỏi của tôi bằng danh thiếp hoặc số điện thoại của khách hàng, không phải của đồng nghiệp.",
		hintCard:      "Chưa lưu gì từ câu trả lời này. Hãy trả lời câu hỏi của tôi bằng danh thiếp của khách hàng, không phải của đồng nghiệp.",

		received:       "Đã nhận. Hãy chuyển tiếp ngay các tin nhắn khác của khách hàng này. Khoảng %d phút sau tin nhắn cuối cùng, tôi sẽ hỏi ai đã viết chúng.",
		early:          "Tôi sẽ hỏi ai đã viết các tin nhắn bạn chuyển tiếp khoảng %d phút sau tin nhắn cuối cùng.",
		confirmed:      "Đã xác nhận. Giờ có thể chuyển tiếp tin nhắn của khách hàng vào đây.",
		guide:          "Để lưu tin nhắn, trước tiên hãy chuyển tiếp tin nhắn của khách hàng. Sau đó trả lời câu hỏi của tôi bằng danh thiếp của họ.",
		filed:          "Đã lưu vào hồ sơ của %s.",
		filedMany:      "Đã lưu %d tin nhắn vào hồ sơ của %s.",
		filedPlain:     "Đã lưu vào Margince.",
		filedPlainMany: "Đã lưu %d tin nhắn vào Margince.",
		settled:        "Tin này đã được lưu vào hồ sơ của %s. Để thay đổi, hãy mở tin nhắn trong Margince và chọn “Lưu vào hồ sơ khác”.",
		settledPlain:   "Tin này đã được lưu. Để thay đổi, hãy mở tin nhắn trong Margince và chọn “Lưu vào hồ sơ khác”.",
		chooseOne:      "Tôi biết 1 liên hệ có tên này: %s. Có phải người này không? Trả lời 1, hoặc MỚI để tạo liên hệ mới.",
		chooseMany:     "Tôi biết %d liên hệ tên %s:",
		chooseTail:     "Trả lời bằng số của người đã viết các tin nhắn, hoặc MỚI để tạo liên hệ mới.",
		chooseAgain:    "Vui lòng trả lời bằng một trong các lựa chọn sau.",
		detail:         "%s tại %s",
		keptNumber:     "Bạn không có quyền sửa liên hệ này, nên số điện thoại chưa được thêm vào.",
		keptAccount:    "Bạn không có quyền sửa liên hệ này, nên tài khoản chat chưa được thêm vào.",
	},
}

// wordsFor is the copy for a language, English when it has none.
func wordsFor(locale string) clarifyWords {
	if words, ok := clarifyCatalog[locale]; ok {
		return words
	}
	return clarifyCatalog["en"]
}

// phoneAnswers says whether a provider names its customers by phone
// number, so a phone number answers the question.
func phoneAnswers(provider string) bool { return provider == whatsapp.Provider }

// clarifyQuestion is the question about a batch of count forwards. It quotes the
// first one as the network named it, so a photo reads [photo].
func clarifyQuestion(locale, provider string, count int, first string) string {
	words := wordsFor(locale)
	excerpt := excerptOf(first)
	var who string
	switch {
	case count > 1 && excerpt != "":
		who = fmt.Sprintf(words.whoManyQuote, count, excerpt)
	case count > 1:
		who = fmt.Sprintf(words.whoMany, count)
	case excerpt != "":
		who = fmt.Sprintf(words.whoOneQuote, excerpt)
	default:
		who = words.whoOne
	}
	reply := words.replyThisCard
	if phoneAnswers(provider) {
		reply = words.replyThis
	}
	return who + " " + reply
}

// questionComing tells a colleague when the question about their forwards comes
// and how to answer it. note is the received or early copy.
func questionComing(words clarifyWords, provider, note string) string {
	reply := words.replyThatCard
	if phoneAnswers(provider) {
		reply = words.replyThat
	}
	return fmt.Sprintf(note, batchMinutes()) + " " + reply
}

// batchMinutes is ClarifyBatchWindow in the whole minutes the colleague is told.
func batchMinutes() int { return int(ClarifyBatchWindow / time.Minute) }

// hintQuestion asks again, after a reply that names no customer.
func hintQuestion(locale, provider string) string {
	words := wordsFor(locale)
	if phoneAnswers(provider) {
		return words.hint
	}
	return words.hintCard
}

// filedText says where count messages are filed, or were before the member
// answered. An empty name gives the wording that names nobody.
func filedText(words clarifyWords, kind chatNoticeKind, name string, count int) string {
	if kind == noticeSettled {
		if name = excerptOf(name); name == "" {
			return words.settledPlain
		}
		return fmt.Sprintf(words.settled, name)
	}
	name = excerptOf(name)
	switch {
	case name == "" && count > 1:
		return fmt.Sprintf(words.filedPlainMany, count)
	case name == "":
		return words.filedPlain
	case count > 1:
		return fmt.Sprintf(words.filedMany, count, name)
	}
	return fmt.Sprintf(words.filed, name)
}

// pickItem is one batch the colleague is asked to choose between.
type pickItem struct {
	At      time.Time
	Count   int
	Excerpt string
}

// maxExcerptRunes bounds the words of a message, or a contact's name, sent to a
// member.
const maxExcerptRunes = 40

// followUpQuestion lists the batches waiting for an answer.
func followUpQuestion(locale string, items []pickItem) string {
	words := wordsFor(locale)
	lines := []string{words.pickHead}
	for i, item := range items {
		lines = append(lines, fmt.Sprintf(words.pickLine, i+1, item.At.UTC().Format("2006-01-02 15:04 UTC"), item.Count, excerptOf(item.Excerpt)))
	}
	return strings.Join(lines, "\n")
}

// excerptOf drops line breaks and direction marks, which would reword the rest of
// the message for its reader.
func excerptOf(body string) string {
	return textcut.RunesMarked(draftfloor.NameLine(body), maxExcerptRunes, "…")
}

// ContactChoice is how one contact reads to the colleague choosing among them.
type ContactChoice struct {
	Name, Title, Company string
}

// choiceLine is a contact's name, then its job title and company as far as known.
func choiceLine(words clarifyWords, c ContactChoice) string {
	title, company := excerptOf(c.Title), excerptOf(c.Company)
	detail := title + company
	if title != "" && company != "" {
		detail = fmt.Sprintf(words.detail, title, company)
	}
	if detail == "" {
		return excerptOf(c.Name)
	}
	return excerptOf(c.Name) + ", " + detail
}

// chooseQuestion asks which of the contacts named alike wrote the messages. Each
// keeps the number it was first given, so a reply means the same contact after
// one is hidden from the colleague. It is empty when no contact is left to name.
func chooseQuestion(words clarifyWords, again bool, name string, contacts []ids.UUID, seen map[ids.UUID]ContactChoice, link func(ids.UUID) string) string {
	var lines []string
	for i, id := range contacts {
		if c, ok := seen[id]; ok {
			lines = append(lines, withLink(fmt.Sprintf("%d. %s", i+1, choiceLine(words, c)), link(id)))
		}
	}
	var question string
	switch {
	case len(lines) == 0:
		return ""
	case len(contacts) == 1:
		question = withLink(fmt.Sprintf(words.chooseOne, choiceLine(words, seen[contacts[0]])), link(contacts[0]))
	default:
		question = strings.Join(append(append([]string{fmt.Sprintf(words.chooseMany, len(contacts), excerptOf(name))}, lines...), words.chooseTail), "\n")
	}
	if again {
		return words.chooseAgain + "\n" + question
	}
	return question
}

// keptText says the customer's account was not added to a contact the colleague
// may not change.
func keptText(words clarifyWords, provider string) string {
	if phoneAnswers(provider) {
		return words.keptNumber
	}
	return words.keptAccount
}
