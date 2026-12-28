// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package dealstatus

import (
	"time"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/shared/kernel/langcopy"
)

var homeSendFailures = map[commonapi.HomeDealSourceDeliveryIssue]langcopy.Phrase{
	commonapi.HomeDealSourceDeliveryIssueBounced: {En: "The email bounced. Check the address before sending again.", De: "Die E-Mail kam zurück. Prüfe die Adresse vor dem nächsten Versand.", Vi: "Email bị trả lại. Hãy kiểm tra địa chỉ trước khi gửi lại."},
	commonapi.HomeDealSourceDeliveryIssueUnsent:  {En: "The email was never sent. Check the send error.", De: "Die E-Mail wurde nicht gesendet. Prüfe den Versandfehler.", Vi: "Email chưa được gửi. Hãy kiểm tra lỗi gửi."},
}

// DescribeHomeMail uses only the latest readable exchange. A failed send
// cannot support a summary that assumes the recipient got the message.
func DescribeHomeMail(row *commonapi.HomeDealRow, mail activities.HomeSource, newest time.Time, language string) {
	if row.State != commonapi.HomeDealRowStateWaiting || row.Source.Kind != commonapi.HomeDealSourceKindExchange || row.Source.Ref == nil ||
		mail.Kind != string(commonapi.ActivityKindEmail) || newest.IsZero() || newest.After(mail.OccurredAt) {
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
	row.State = commonapi.HomeDealRowStateReview
	row.Source.DeliveryIssue = mail.DeliveryIssue
	text := statusCopyFor(language).Say(words)
	if row.PauseEndsAt != nil {
		text += " " + row.Sentence.Text
	}
	row.Sentence = commonapi.HomeDealSentence{Text: text, MadeBy: commonapi.HomeDealSentenceMadeByRule, MadeAt: row.Sentence.MadeAt}
}
