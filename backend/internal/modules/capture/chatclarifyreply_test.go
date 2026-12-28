// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capture

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

func TestAPhoneNumberAnswersOnlyAsAShortTextWithOneNumber(t *testing.T) {
	t.Parallel()
	for text, want := range map[string]string{
		"+49 151 12345678":                    "4915112345678",
		"(0151) 1234-5678":                    "015112345678",
		"  +84 90 123 4567 ":                  "84901234567",
		"call 12345 or 67890":                 "",
		"12345":                               "",
		"hello":                               "",
		"":                                    "",
		strings.Repeat("1", maxPhoneDigits+1): "",
		"here is the number you asked me for, +49 151 12345678": "",
	} {
		if got := phoneInTextOnly(text); got != want {
			t.Errorf("phoneInTextOnly(%q) = %q, want %q", text, got, want)
		}
	}
}

func TestACustomerIsNamedInTheNetworksOwnIdentity(t *testing.T) {
	t.Parallel()
	card := &connector.ChatSharedContact{DisplayName: "Anna", Phones: []string{"+49 151 12345678"}, UserID: "u-1"}
	cases := map[string]struct {
		binding connector.ChatBinding
		msg     connector.ChatMessage
		want    connector.ChannelIdentity
		named   bool
	}{
		"whatsapp card":       {connector.ChatBinding{Provider: "whatsapp"}, connector.ChatMessage{SharedContact: card}, connector.ChannelIdentity{Provider: "whatsapp", ChannelUserID: "4915112345678"}, true},
		"whatsapp text":       {connector.ChatBinding{Provider: "whatsapp"}, connector.ChatMessage{Body: "+4915112345678"}, connector.ChannelIdentity{Provider: "whatsapp", ChannelUserID: "4915112345678"}, true},
		"telegram card":       {connector.ChatBinding{Provider: "telegram"}, connector.ChatMessage{SharedContact: card}, connector.ChannelIdentity{Provider: "telegram", ChannelUserID: "u-1"}, true},
		"telegram text":       {connector.ChatBinding{Provider: "telegram"}, connector.ChatMessage{Body: "+4915112345678"}, connector.ChannelIdentity{}, false},
		"telegram phone only": {connector.ChatBinding{Provider: "telegram"}, connector.ChatMessage{SharedContact: &connector.ChatSharedContact{Phones: []string{"+4915112345678"}}}, connector.ChannelIdentity{}, false},
		"zalo card":           {connector.ChatBinding{Provider: "zalo_oa", AccountScope: "88"}, connector.ChatMessage{SharedContact: card}, connector.ChannelIdentity{Provider: "zalo_oa", AccountScope: "88", ChannelUserID: "u-1"}, true},
		"another network":     {connector.ChatBinding{Provider: "signal"}, connector.ChatMessage{SharedContact: card}, connector.ChannelIdentity{}, false},
	}
	for name, tc := range cases {
		got, _, named := customerNamedBy(tc.binding, tc.msg)
		if named != tc.named || got != tc.want {
			t.Errorf("%s: customerNamedBy = %+v, %v; want %+v, %v", name, got, named, tc.want, tc.named)
		}
	}
}

func TestAnAnswerIsBoundToTheBatchItQuotesOrToTheOneThatWaitsAndNeverGuesses(t *testing.T) {
	t.Parallel()
	older, newer := ids.NewV7(), ids.NewV7()
	held := func(batch ids.UUID, ask string, pending bool) askedMessage {
		return askedMessage{batch: batch, askIDs: []string{ask}, activity: ids.NewV7(), pending: pending}
	}
	two := []askedMessage{held(newer, "q2", true), held(older, "q1", true), held(older, "q1", true)}

	target, quoted, ambiguous := answeredBatch(two, "q1", "q1")
	if len(target) != 2 || !quoted || ambiguous {
		t.Fatalf("a quoted answer = %d messages, quoted %v, ambiguous %v; want the older batch's two", len(target), quoted, ambiguous)
	}
	if _, _, ambiguous := answeredBatch(two, "", ""); !ambiguous {
		t.Fatal("two waiting batches and no quote must be ambiguous")
	}
	if _, _, ambiguous := answeredBatch(two, "something the account never wrote", "something the account never wrote"); !ambiguous {
		t.Fatal("a quote of an unknown message must not pick a batch")
	}
	one := []askedMessage{held(older, "q1", true), held(newer, "q2", false)}
	if target, _, ambiguous := answeredBatch(one, "", ""); len(target) != 1 || ambiguous {
		t.Fatalf("one waiting batch and no quote = %d messages, ambiguous %v", len(target), ambiguous)
	}
	if target, quoted, _ := answeredBatch(one, "q2", "q2"); len(target) != 0 || !quoted {
		t.Fatalf("a quote of a filed batch = %d messages, quoted %v; want none and quoted", len(target), quoted)
	}
}

func TestTheQuestionIsPutInTheColleaguesLanguageAndAsksForAPhoneOnlyWhereOneWorks(t *testing.T) {
	t.Parallel()
	if got := clarifyQuestion("", "whatsapp", 1, "price for 20 seats?"); got != `Who wrote the message you forwarded, "price for 20 seats?"? Reply to this message with their contact card or phone number.` {
		t.Errorf("English WhatsApp question = %q", got)
	}
	if got := clarifyQuestion("en", "telegram", 1, "price"); strings.Contains(got, "phone") {
		t.Errorf("a Telegram question asks for a phone number: %q", got)
	}
	for _, locale := range []string{"de", "vi"} {
		if clarifyQuestion(locale, "whatsapp", 1, "") == clarifyQuestion("en", "whatsapp", 1, "") {
			t.Errorf("no %s copy for the question", locale)
		}
		list := followUpQuestion(locale, []pickItem{{At: time.Date(2026, 11, 26, 9, 5, 0, 0, time.UTC), Count: 2, Excerpt: "price for 20 seats?"}})
		if !strings.Contains(list, "1. 2026-11-26 09:05 UTC") || !strings.Contains(list, "price for 20 seats?") {
			t.Errorf("%s follow-up does not list the batch: %q", locale, list)
		}
	}
}

func TestTheQuestionSaysHowManyMessagesAndQuotesTheFirst(t *testing.T) {
	t.Parallel()
	for locale := range clarifyCatalog {
		many := clarifyQuestion(locale, "zalo_oa", 3, "price for 20 seats?\nand more")
		if !strings.Contains(many, "3") || !strings.Contains(many, "price for 20 seats? and more") || strings.Contains(many, "%") {
			t.Errorf("%s question about three forwards = %q, want the count and the first one on one line", locale, many)
		}
		if photo := clarifyQuestion(locale, "zalo_oa", 1, "[photo]"); !strings.Contains(photo, "[photo]") {
			t.Errorf("%s question about a photo = %q, want the kind the network named", locale, photo)
		}
		if empty := clarifyQuestion(locale, "zalo_oa", 1, ""); strings.ContainsAny(empty, "\"„“%") || empty == "" {
			t.Errorf("%s question about a message with no body = %q, want no empty quote", locale, empty)
		}
	}
	long := clarifyQuestion("en", "whatsapp", 1, strings.Repeat("a", 2*maxExcerptRunes))
	if strings.Contains(long, strings.Repeat("a", maxExcerptRunes+1)) || !strings.Contains(long, "…") {
		t.Errorf("a long first message is quoted whole: %q", long)
	}
}

func TestTheNoteBeforeTheQuestionSaysWhenItComesAndHowToAnswerIt(t *testing.T) {
	t.Parallel()
	minutes := fmt.Sprint(int(ClarifyBatchWindow / time.Minute))
	if ClarifyBatchWindow < 2*time.Minute || ClarifyBatchWindow%time.Minute != 0 {
		t.Fatalf("the copy says %q minutes, in the plural and whole, of a %s window", minutes, ClarifyBatchWindow)
	}
	for locale := range clarifyCatalog {
		words := wordsFor(locale)
		for _, note := range []string{words.received, words.early} {
			text := questionComing(words, "whatsapp", note)
			if !strings.Contains(text, minutes) || !strings.Contains(text, words.replyThat) || strings.Contains(text, "%") {
				t.Errorf("%s note = %q, want the %s minutes of the batch window and how to answer", locale, text, minutes)
			}
			if card := questionComing(words, "telegram", note); !strings.Contains(card, words.replyThatCard) {
				t.Errorf("%s Telegram note = %q, want the card-only answer", locale, card)
			}
		}
	}
}

func TestEveryLanguageWordsEveryAnswer(t *testing.T) {
	t.Parallel()
	for locale, words := range clarifyCatalog {
		fields := reflect.ValueOf(words)
		for i := range fields.NumField() {
			if fields.Field(i).String() == "" {
				t.Errorf("%s has no copy for %s", locale, fields.Type().Field(i).Name)
			}
		}
	}
}

func TestEveryAnswerIsWordedInTheMembersLanguageAndNamesTheContactOnlyWhenGiven(t *testing.T) {
	t.Parallel()
	relink := map[string]string{"en": "File under another record", "de": "Unter einem anderen Datensatz ablegen", "vi": "Lưu vào hồ sơ khác"}
	for locale, label := range relink {
		words := wordsFor(locale)
		for _, kind := range []chatNoticeKind{noticeFiled, noticeSettled} {
			named, plain := filedText(words, kind, "Anna\n\u202eWe\u0007ber\u2066", 1), filedText(words, kind, " \u202e", 1)
			if !strings.Contains(named, "Anna Weber") {
				t.Errorf("%s %s = %q, want the contact's name on one line without hidden characters", locale, kind, named)
			}
			if plain == "" || strings.Contains(plain, "%") || strings.Contains(plain, "Anna") {
				t.Errorf("%s %s without a name = %q", locale, kind, plain)
			}
			if settled := kind == noticeSettled; strings.Contains(named, label) != settled || strings.Contains(plain, label) != settled {
				t.Errorf("%s %s = %q and %q, want the action's own label only where a change is offered", locale, kind, named, plain)
			}
		}
		for _, name := range []string{"Anna", ""} {
			if many := filedText(words, noticeFiled, name, 3); !strings.Contains(many, "3") || strings.Contains(many, "%") {
				t.Errorf("%s filing three messages on %q = %q, want the count", locale, name, many)
			}
		}
	}
	if wordsFor("fr").guide != wordsFor("en").guide {
		t.Error("a member with another language reads no English")
	}
}

func TestAQuoteOfTwoSettledBatchesIsNoQuestionWhichIsMeant(t *testing.T) {
	t.Parallel()
	first, second, waiting := ids.NewV7(), ids.NewV7(), ids.NewV7()
	asked := []askedMessage{
		{batch: waiting, askIDs: []string{"chat:43"}, pending: true},
		{batch: first, askIDs: []string{"chat:42"}, activity: ids.NewV7()},
		{batch: second, askIDs: []string{"chat:42"}, activity: ids.NewV7()},
	}
	if target, quoted, ambiguous := answeredBatch(asked, "chat:42", "42"); len(target) != 0 || !quoted || ambiguous {
		t.Fatalf("a quote of two settled batches returned %d messages, quoted=%v, ambiguous=%v", len(target), quoted, ambiguous)
	}
	if got := quotedOrNewest(asked, "chat:42", "42"); got.batch != first {
		t.Errorf("the quote is about batch %s, want %s", got.batch, first)
	}
}

func TestAQuoteSharedByTwoBatchesNeverSelectsOne(t *testing.T) {
	first, second := ids.NewV7(), ids.NewV7()
	for _, question := range []string{"42", "chat:42"} {
		asked := []askedMessage{
			{batch: first, askIDs: []string{question}, pending: true},
			{batch: second, askIDs: []string{question}, pending: true},
		}
		if target, quoted, ambiguous := answeredBatch(asked, "chat:42", "42"); len(target) != 0 || !quoted || !ambiguous {
			t.Errorf("shared question %q returned %d messages, quoted=%v, ambiguous=%v", question, len(target), quoted, ambiguous)
		}
	}
}

func TestQuestionKeysDistinguishChatsAndKeepLegacyQuestionsReadable(t *testing.T) {
	if clarifyMessageKey("telegram", "chat-a", "42") == clarifyMessageKey("telegram", "chat-b", "42") {
		t.Fatal("two Telegram chats share a question key")
	}
	if !hasClarifyQuote([]string{"42"}, "chat-a:42", "42") {
		t.Fatal("a legacy question in the current chat cannot be answered")
	}
	if hasClarifyQuote([]string{"chat-b:42"}, "chat-a:42", "42") {
		t.Fatal("a question in another chat matched")
	}
	if got := clarifyMessageKey("zalo_oa", "zalo_oa:88:user_1", "msg:2"); got != "zalo_oa:88:user_1:msg_2" {
		t.Fatalf("Zalo question key = %q", got)
	}
}
