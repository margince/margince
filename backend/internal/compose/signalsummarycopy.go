// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

// The sentences the deterministic signal producers write onto an account.
//
// A signal summary is shared-record text: it is stored once and read by
// everyone who can see the account, so it follows the installation's base
// language rather than the language of whatever produced it. Hardcoding one
// language reads correctly on exactly the installations that chose it and
// wrongly on the rest, which is what a German summary on an English screen
// already looked like in production.
//
// The model-written producers need none of this — they are instructed through
// promptlang.Rule, which already answers for every shipped language. What lives
// here is the copy this product writes itself, in the shape onboardingcopy.go
// established: a table keyed by the language, with the shipped set as the
// census, so a language the product gains fails a test rather than a reader.

import (
	"fmt"

	"github.com/margince/margince/backend/internal/shared/kernel/textlang"
)

// signalSummaryCopy is one language's set. Every field is required — a partial
// set is a silent English fallback in miniature, and the census refuses one.
type signalSummaryCopy struct {
	// ghostedThread: the team made the last contact and nobody answered. %d is the
	// rule's threshold in days, the one age the finding proves. Its parts are stored once
	// and worded on each read (signals.SummaryWords.ForReader), so a real age would go stale.
	ghostedThread string
	// projectQuiet says a project has had nothing filed on it. %s is the
	// project's name, %d the rule's threshold in days, in that order.
	projectQuiet string
}

// signalSummaryByLang is the census, keyed by textlang.Lang so the test can
// walk textlang.Shipped and ask this map directly.
var signalSummaryByLang = map[textlang.Lang]signalSummaryCopy{
	textlang.English: {
		ghostedThread: "Your team last reached out at least %d days ago and nobody has answered.",
		projectQuiet:  "Nothing has been filed on %s for at least %d days.",
	},
	textlang.German: {
		ghostedThread: "Dein Team hat sich vor mindestens %d Tagen zuletzt gemeldet. Seitdem hat niemand geantwortet.",
		projectQuiet:  "Zu %s wurde seit mindestens %d Tagen nichts abgelegt.",
	},
	textlang.Vietnamese: {
		ghostedThread: "Nhóm của bạn liên hệ lần gần nhất cách đây ít nhất %d ngày và chưa ai trả lời.",
		projectQuiet:  "%s không có cập nhật nào trong ít nhất %d ngày.",
	},
}

// signalSummaryCopyFor answers the installation's language, and English for
// anything else.
//
// The fallback is unreachable for a language the product ships — the census
// holds that — and it is still here because the language comes off a settings
// row a contact can edit. Answering in a language beats answering in none.
func signalSummaryCopyFor(lang textlang.Lang) signalSummaryCopy {
	if said, ok := signalSummaryByLang[lang]; ok {
		return said
	}
	return signalSummaryByLang[textlang.English]
}

type ghostedThreadParts struct {
	Days int `json:"days"`
}

func (parts ghostedThreadParts) worded(lang textlang.Lang) string {
	return fmt.Sprintf(signalSummaryCopyFor(lang).ghostedThread, parts.Days)
}

func (parts ghostedThreadParts) complete() bool { return parts.Days > 0 }

type projectQuietParts struct {
	Project string `json:"project"`
	Days    int    `json:"days"`
}

func (parts projectQuietParts) worded(lang textlang.Lang) string {
	return fmt.Sprintf(signalSummaryCopyFor(lang).projectQuiet, parts.Project, parts.Days)
}

func (parts projectQuietParts) complete() bool { return parts.Project != "" && parts.Days > 0 }
