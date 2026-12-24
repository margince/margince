// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package notices

import (
	"context"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/shared/kernel/systemtext"
	"github.com/margince/margince/backend/internal/shared/kernel/textlang"
)

func noticeSystemDisplay(ctx context.Context, message *systemtext.Message, subject, body string) *commonapi.SystemDisplay {
	if message == nil {
		return nil
	}
	locale := systemtext.Locale(ctx)
	title, text := message.Displays(subject, body, locale)
	if title == nil && text == nil {
		return nil
	}
	return &commonapi.SystemDisplay{Locale: commonapi.SystemDisplayLocale(locale), Subject: title, Body: text, SubjectBySystem: new(systemtext.SubjectBySystem(title, nil))}
}

// InLanguage renders an authorized recipient’s copy without changing stored text.
func (n Notice) InLanguage(locale textlang.Lang) Notice {
	n.Subject, n.Body = n.SystemText.SubjectIn(n.Subject, locale), n.SystemText.BodyIn(n.Body, locale)
	return n
}
