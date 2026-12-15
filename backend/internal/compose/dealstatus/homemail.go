// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package dealstatus

import (
	"time"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/shared/kernel/langcopy"
)

var homeSendFailures = map[crmcontracts.HomeDealSourceDeliveryIssue]langcopy.Phrase{
	crmcontracts.HomeDealSourceDeliveryIssueBounced: {En: "The email bounced. Check the address before sending again.", De: "Die E-Mail kam zurück. Prüfe die Adresse vor dem nächsten Versand.", Vi: "Email bị trả lại. Hãy kiểm tra địa chỉ trước khi gửi lại."},
	crmcontracts.HomeDealSourceDeliveryIssueUnsent:  {En: "The email was never sent. Check the send error.", De: "Die E-Mail wurde nicht gesendet. Prüfe den Versandfehler.", Vi: "Email chưa được gửi. Hãy kiểm tra lỗi gửi."},
}

// DescribeHomeMail uses only the latest readable exchange. A failed send
// cannot support a summary that assumes the recipient got the message.
func DescribeHomeMail(row *crmcontracts.HomeDealRow, mail activities.HomeSource, newest time.Time, language string) {
	if row.State != crmcontracts.HomeDealRowStateWaiting || row.Source.Kind != crmcontracts.HomeDealSourceKindExchange || row.Source.Ref == nil ||
		mail.Kind != string(crmcontracts.ActivityKindEmail) || newest.IsZero() || newest.After(mail.OccurredAt) {
		return
	}
	if mail.Inbound {
		row.Source.EmailExcerpt = mail.EmailExcerpt
		return
	}
	if mail.DeliveryIssue == nil {
		return
	}
	words, ok := homeSendFailures[*mail.DeliveryIssue]
	if !ok {
		return
	}
	row.State = crmcontracts.HomeDealRowStateReview
	row.Source.DeliveryIssue = mail.DeliveryIssue
	text := statusCopyFor(language).Say(words)
	if row.PauseEndsAt != nil {
		text += " " + row.Sentence.Text
	}
	row.Sentence = crmcontracts.HomeDealSentence{Text: text, MadeBy: crmcontracts.HomeDealSentenceMadeByRule, MadeAt: row.Sentence.MadeAt}
}

// ApplyHomeAdvice checks what can change after evidence and permissions were
// verified for this reader. A pause or delivery failure takes precedence over cached advice.
func (r StoredRead) ApplyHomeAdvice(row *crmcontracts.HomeDealRow, shown Shown, language string, now time.Time) {
	if row.Source.DeliveryIssue != nil || row.PauseEndsAt != nil || r.Advice == nil ||
		r.Advice.Language != language || shown.State != r.State || WindowPassed(shown, now) {
		return
	}
	row.Sentence = crmcontracts.HomeDealSentence{
		Text: r.Advice.Text, MadeBy: crmcontracts.HomeDealSentenceMadeByModel, MadeAt: r.Advice.WrittenAt,
	}
}
