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
	"github.com/margince/margince/backend/internal/shared/kernel/textcut"
)

// clarifyWords is one language's copy.
type clarifyWords struct {
	// ask is the question, and askCard the one for a network whose customers are
	// named by account, which only a contact card carries.
	ask, askCard string
	// pickHead opens the question that lists the batches, and pickLine is one of
	// them: its place, when it was forwarded, how many and an excerpt.
	pickHead, pickLine string
	// hint and hintCard tell a colleague who wrote something that is no answer
	// how to answer.
	hint, hintCard string
	// confirmed answers a code, received a set of forwards, and guide a message
	// that filed nothing.
	confirmed, received, guide string
	// filed and settled name the contact. The plain ones are for a member who may
	// not read it, or for messages on no single contact.
	filed, filedPlain, settled, settledPlain string
}

var clarifyCatalog = map[string]clarifyWords{
	"en": {
		ask:      "Who wrote this? Reply with their contact card or phone number.",
		askCard:  "Who wrote this? Reply with their contact card.",
		pickHead: "Several sets of forwarded messages are waiting for an author. Reply to the question about the set you mean, with the contact card of who wrote it:",
		pickLine: "%d. %s, %d message(s): \"%s\"",
		hint:     "Please reply with the customer's contact card or phone number, not a colleague's, so I can file the messages you forwarded.",
		hintCard: "Please reply with the customer's contact card, not a colleague's, so I can file the messages you forwarded.",

		confirmed:    "Confirmed. You can now forward customer messages here.",
		received:     "Got it. I'll ask who wrote it in a moment.",
		guide:        "To file a message, forward the customer's message first. Then reply to my question with their contact card.",
		filed:        "Filed on %s.",
		filedPlain:   "Filed in Margince.",
		settled:      "This was already filed on %s. To change it, open the message in Margince and use \"File under another record\".",
		settledPlain: "This was already filed. To change it, open the message in Margince and use \"File under another record\".",
	},
	"de": {
		ask:      "Von wem ist das? Antworte mit der Kontaktkarte oder der Telefonnummer.",
		askCard:  "Von wem ist das? Antworte mit der Kontaktkarte.",
		pickHead: "Es warten mehrere Gruppen weitergeleiteter Nachrichten darauf, dass du sagst, von wem sie sind. Antworte auf die Frage zur gemeinten Gruppe mit der Kontaktkarte des Kunden, von dem sie stammen:",
		pickLine: "%d. %s, %d Nachricht(en): \"%s\"",
		hint:     "Bitte antworte mit der Kontaktkarte oder der Telefonnummer des Kunden, nicht die eines Mitglieds, damit ich die weitergeleiteten Nachrichten ablegen kann.",
		hintCard: "Bitte antworte mit der Kontaktkarte des Kunden, nicht die eines Mitglieds, damit ich die weitergeleiteten Nachrichten ablegen kann.",

		confirmed:    "Bestätigt. Du kannst Kundennachrichten jetzt hierher weiterleiten.",
		received:     "Angekommen. Ich frage dich gleich, von wem das ist.",
		guide:        "Um eine Nachricht abzulegen, leite zuerst die Nachricht des Kunden weiter. Antworte dann auf meine Frage mit der Kontaktkarte des Kunden.",
		filed:        "Abgelegt bei %s.",
		filedPlain:   "In Margince abgelegt.",
		settled:      "Das ist schon bei %s abgelegt. Zum Ändern öffne die Nachricht in Margince und wähle „Unter einem anderen Datensatz ablegen“.",
		settledPlain: "Das ist schon abgelegt. Zum Ändern öffne die Nachricht in Margince und wähle „Unter einem anderen Datensatz ablegen“.",
	},
	"vi": {
		ask:      "Ai đã viết tin này? Hãy trả lời bằng danh thiếp hoặc số điện thoại của họ.",
		askCard:  "Ai đã viết tin này? Hãy trả lời bằng danh thiếp của họ.",
		pickHead: "Có nhiều nhóm tin nhắn chuyển tiếp đang chờ người viết. Hãy trả lời câu hỏi về nhóm bạn muốn nói, kèm danh thiếp của người viết:",
		pickLine: "%d. %s, %d tin nhắn: \"%s\"",
		hint:     "Hãy trả lời bằng danh thiếp hoặc số điện thoại của khách hàng, không phải của đồng nghiệp, để tôi lưu các tin nhắn bạn đã chuyển tiếp.",
		hintCard: "Hãy trả lời bằng danh thiếp của khách hàng, không phải của đồng nghiệp, để tôi lưu các tin nhắn bạn đã chuyển tiếp.",

		confirmed:    "Đã xác nhận. Giờ có thể chuyển tiếp tin nhắn của khách hàng vào đây.",
		received:     "Đã nhận. Lát nữa tôi sẽ hỏi ai đã viết tin này.",
		guide:        "Để lưu tin nhắn, trước tiên hãy chuyển tiếp tin nhắn của khách hàng. Sau đó trả lời câu hỏi của tôi bằng danh thiếp của họ.",
		filed:        "Đã lưu vào hồ sơ của %s.",
		filedPlain:   "Đã lưu vào Margince.",
		settled:      "Tin này đã được lưu vào hồ sơ của %s. Để thay đổi, hãy mở tin nhắn trong Margince và chọn “Lưu vào hồ sơ khác”.",
		settledPlain: "Tin này đã được lưu. Để thay đổi, hãy mở tin nhắn trong Margince và chọn “Lưu vào hồ sơ khác”.",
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

// clarifyQuestion is the question about one batch.
func clarifyQuestion(locale, provider string) string {
	words := wordsFor(locale)
	if phoneAnswers(provider) {
		return words.ask
	}
	return words.askCard
}

// hintQuestion is the one hint a colleague gets when they wrote something that
// answers nothing.
func hintQuestion(locale, provider string) string {
	words := wordsFor(locale)
	if phoneAnswers(provider) {
		return words.hint
	}
	return words.hintCard
}

// filedText says where messages are filed, or were before the member answered.
// An empty name gives the wording that names nobody.
func filedText(words clarifyWords, kind chatNoticeKind, name string) string {
	named, plain := words.filed, words.filedPlain
	if kind == noticeSettled {
		named, plain = words.settled, words.settledPlain
	}
	if name = excerptOf(name); name == "" {
		return plain
	}
	return fmt.Sprintf(named, name)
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
