// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package systemtext

import "github.com/margince/margince/backend/internal/shared/kernel/langcopy"

// mailShareExpiredBodyEn is the English line the expiry notices of three requests share.
const mailShareExpiredBodyEn = "Your request ran out after 7 days with no answer. You can ask again."

var mailShareDefinitions = map[string]Definition{
	"mailShare.Asked": {Words: langcopy.Phrase{
		En: "%s asks you to share an email conversation in your mailbox. Asked from: %s. Approving shares the whole conversation, as Share with the company does, and lifts your hold only.",
		De: "%s bittet dich, eine E-Mail-Unterhaltung aus deinem Postfach zu teilen. Gefragt von: %s. Mit deiner Zustimmung wird die ganze Unterhaltung geteilt, wie bei „Mit dem Unternehmen teilen“, und nur dein Rückhalt endet.",
		Vi: "%s xin bạn chia sẻ một cuộc trao đổi email trong hộp thư của bạn. Hỏi từ: %s. Khi duyệt, toàn bộ cuộc trao đổi được chia sẻ như khi chọn Chia sẻ với công ty, và chỉ việc giữ lại của bạn được gỡ.",
	}, Arguments: []string{argumentText, argumentText}},
	"mailShare.Shared": {Words: langcopy.Phrase{
		En: "%s shared an email you asked about", De: "%s hat eine E-Mail geteilt, nach der du gefragt hast", Vi: "%s đã chia sẻ một email bạn hỏi",
	}, Arguments: []string{argumentText}},
	"mailShare.SharedBody": {Words: langcopy.Phrase{
		En: "You can open it now.", De: "Du kannst sie jetzt öffnen.", Vi: "Giờ bạn có thể mở email này.",
	}, Arguments: []string{}},
	"mailShare.StillClosed": {Words: langcopy.Phrase{
		En: "%s lifted their hold on an email you asked about, and it is still closed to you",
		De: "%s hat den Rückhalt einer E-Mail aufgehoben, nach der du gefragt hast. Die E-Mail bleibt für dich geschlossen",
		Vi: "%s đã gỡ việc giữ lại một email bạn hỏi, nhưng email vẫn đang đóng với bạn",
	}, Arguments: []string{argumentText}},
	"mailShare.StillClosedBody": {Words: langcopy.Phrase{
		En: "Another hold still keeps it closed. You can ask again from the email.",
		De: "Ein weiterer Rückhalt hält die E-Mail noch geschlossen. Du kannst in der E-Mail erneut fragen.",
		Vi: "Vẫn còn một việc giữ lại khác nên email chưa mở. Bạn có thể hỏi lại từ email.",
	}, Arguments: []string{}},
	"mailShare.Declined": {Words: langcopy.Phrase{
		En: "%s did not share an email you asked about", De: "%s hat eine E-Mail, nach der du gefragt hast, nicht geteilt", Vi: "%s chưa chia sẻ một email bạn hỏi",
	}, Arguments: []string{argumentText}},
	"mailShare.DeclinedBody": {Words: langcopy.Phrase{
		En: "The decision is final for this conversation. They can still share it themselves.",
		De: "Die Entscheidung gilt endgültig für diese Unterhaltung. Wer das Postfach hält, kann die Unterhaltung weiterhin selbst teilen.",
		Vi: "Quyết định này là cuối cùng với cuộc trao đổi. Họ vẫn có thể tự chia sẻ.",
	}, Arguments: []string{}},
	"mailShare.Expired": {Words: langcopy.Phrase{
		En: "%s did not answer your request to share an email", De: "%s hat deine Bitte, eine E-Mail zu teilen, nicht beantwortet", Vi: "%s chưa trả lời yêu cầu chia sẻ email của bạn",
	}, Arguments: []string{argumentText}},
	"mailShare.ExpiredBody": {Words: langcopy.Phrase{
		En: mailShareExpiredBodyEn,
		De: "Deine Bitte ist nach 7 Tagen ohne Antwort abgelaufen. Du kannst erneut fragen.",
		Vi: "Yêu cầu của bạn đã hết hạn sau 7 ngày không có trả lời. Bạn có thể hỏi lại.",
	}, Arguments: []string{}},
	"mailShare.StillHeld": {Words: langcopy.Phrase{
		En: "The conversation you shared is still closed to your colleagues",
		De: "Die Unterhaltung, die du geteilt hast, bleibt für andere Mitglieder geschlossen",
		Vi: "Cuộc trao đổi bạn đã chia sẻ vẫn đóng với đồng nghiệp",
	}, Arguments: []string{}},
	"mailShare.StillHeldBody": {Words: langcopy.Phrase{
		En: "A private-correspondence hold or a sender's confidentiality mark still holds it. Change that in Settings under mail privacy, or leave it closed.",
		De: "Ein Rückhalt für private Korrespondenz oder eine Vertraulichkeitsmarkierung für die Absendeadresse hält die Unterhaltung noch zurück. Ändere das in den Einstellungen unter E-Mail-Datenschutz, oder lass die Unterhaltung geschlossen.",
		Vi: "Một việc giữ lại cho thư riêng hoặc dấu bảo mật của người gửi vẫn giữ cuộc trao đổi. Hãy đổi trong Cài đặt, mục quyền riêng tư của email, hoặc để nguyên.",
	}, Arguments: []string{}},
}
