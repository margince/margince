// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package maileval

import (
	"maps"
	"regexp"

	"github.com/margince/margince/backend/internal/shared/kernel/textlang"
)

var (
	linkText         = regexp.MustCompile(`(?i)(?:https?://|www\.)\S+`)
	sharingText      = cueWords(`shared|freigegeben|geteilt|chia sẻ`)
	discussionText   = cueWords(`mentioned|commented|comment|replied|assigned|erwähnt|kommentar|bình luận|nhắc đến`)
	accountAccess    = cueWords(`sign[- ]in|log[- ]in|access key|credentials?|private key|kennwort|password|passcode|đăng nhập`)
	agreementSubject = cueWords(`contracts?|confidentiality|agreement|vertrag|nda|legal|employment|hợp đồng`)
	confidentialText = cueWords(`secret|confidential|vertraulich|geheim|privileged|bảo mật`)
)

// A word boundary in Go's regular expressions counts only ASCII letters.
func cueWords(words string) *regexp.Regexp {
	return regexp.MustCompile(`(?i)(?:^|[^\pL\pN])(?:` + words + `)(?:$|[^\pL\pN])`)
}

// WithCurrentText derives flags before archiving. Keep message text out of
// the replay and never use a previous sender's words as a local cue.
func (e OwnerEvidence) WithCurrentText(subject, body string) OwnerEvidence {
	if !e.Readable || e.Flags == nil || e.broadcast() {
		return e
	}
	f := maps.Clone(e.Flags)
	e.Flags = f
	current := textlang.NewTextOnly(textlang.SenderText(body))
	current = linkText.ReplaceAllString(current, "")
	subject = linkText.ReplaceAllString(subject, "")
	if f["auto"] && f["service"] && f["authenticated"] {
		if sharingText.MatchString(subject) && sharingText.MatchString(current) {
			f["shareNotice"] = true
		}
		if discussionText.MatchString(current) {
			f["discussion"] = true
		}
	}
	if f["reply"] && !f["auto"] {
		if f["sent"] && e.Role == "author" && accountAccess.MatchString(current) {
			f["security"] = true
		}
		if f["document"] && agreementSubject.MatchString(subject) && confidentialText.MatchString(current) {
			f["sensitive"] = true
		}
	}
	return e
}
