// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capture

import (
	"regexp"
	"strings"

	"github.com/margince/margince/backend/internal/modules/capture/telegram"
	"github.com/margince/margince/backend/internal/modules/capture/whatsapp"
	"github.com/margince/margince/backend/internal/modules/capture/zalo"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

// phoneInText finds a phone number as it is usually written.
var phoneInText = regexp.MustCompile(`\+?\d[\d\s().-]{5,18}\d`)

// The shortest and longest phone number the answer may name, in digits.
const (
	minPhoneDigits = 7
	maxPhoneDigits = 15
	// maxAnswerRunes bounds a text that is only a phone number.
	maxAnswerRunes = 40
)

// customerNamedBy reads the customer an answer names, in the network's own
// identity. WhatsApp knows a customer by phone number, from a contact card or a
// text that is one number. Telegram and Zalo know one by account id, which only a
// card carries.
func customerNamedBy(binding connector.ChatBinding, msg connector.ChatMessage) (connector.ChannelIdentity, string, bool) {
	card := msg.SharedContact
	switch binding.Provider {
	case whatsapp.Provider:
		digits, name := "", ""
		if card != nil && len(card.Phones) > 0 {
			digits, name = phoneDigits(card.Phones[0]), card.DisplayName
		} else if card == nil {
			digits = phoneInTextOnly(msg.Body)
		}
		if digits == "" {
			return connector.ChannelIdentity{}, "", false
		}
		return customerIdentity(binding, digits), name, true
	case telegram.Provider, zalo.Provider:
		if card == nil || card.UserID == "" {
			return connector.ChannelIdentity{}, "", false
		}
		return customerIdentity(binding, card.UserID), card.DisplayName, true
	}
	return connector.ChannelIdentity{}, "", false
}

// customerIdentity is the customer an answer names by account. A Zalo account is
// scoped to the official account the answer came through.
func customerIdentity(binding connector.ChatBinding, userID string) connector.ChannelIdentity {
	scope := ""
	if binding.Provider == zalo.Provider {
		scope = binding.AccountScope
	}
	return connector.ChannelIdentity{Provider: binding.Provider, AccountScope: scope, ChannelUserID: userID}
}

// phoneDigits is a number's digits when it has as many as a phone number does.
func phoneDigits(number string) string {
	digits := strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' {
			return r
		}
		return -1
	}, number)
	if len(digits) < minPhoneDigits || len(digits) > maxPhoneDigits {
		return ""
	}
	return digits
}

// phoneInTextOnly is the number a short text names, when the text names one
// number and nothing else of weight.
func phoneInTextOnly(text string) string {
	text = strings.TrimSpace(text)
	if text == "" || len([]rune(text)) > maxAnswerRunes {
		return ""
	}
	found := phoneInText.FindAllString(text, -1)
	if len(found) != 1 {
		return ""
	}
	return phoneDigits(found[0])
}
