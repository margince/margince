// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package webformlead

import (
	"strings"
	"testing"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/modules/notices"
	"github.com/margince/margince/backend/internal/platform/emailview"
	"github.com/margince/margince/backend/internal/platform/mailcopy"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

func TestTheMailHoldsWhatTheVisitorSentThenOpensTheRecordBeforeAssigningIt(t *testing.T) {
	name, phone, message := "Mail Visitor", "+49 30 555 0100", "Please call\nafter lunch"
	id := ids.NewV7()
	for _, tc := range []struct{ target, open, page string }{
		{"lead", "Open lead", "https://crm.example/#/leads/" + id.String()},
		{"contact", "Open contact", "https://crm.example/#/contacts/" + id.String()},
	} {
		t.Run(tc.target, func(t *testing.T) {
			var body emailview.Content
			WriteMail(&body, notices.Target{Type: tc.target, ID: id}, commonapi.WebFormSubmission{
				Email: "visitor@mail.example", FullName: &name, Phone: &phone, Message: &message,
			}, "https://crm.example", mailcopy.For("en"))
			text := body.String()
			rest := text
			for _, part := range []string{name, "visitor@mail.example", phone, message, tc.open, tc.page, "Assign to a colleague", tc.page + "?action=assign"} {
				_, after, found := strings.Cut(rest, part)
				if !found {
					t.Fatalf("the mail holds no %q after what comes before it:\n%s", part, text)
				}
				rest = after
			}
			if strings.Contains(text, "Company") {
				t.Errorf("the mail names a company the visitor never gave:\n%s", text)
			}
		})
	}
}
