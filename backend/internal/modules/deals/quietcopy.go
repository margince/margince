// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package deals

import "github.com/margince/margince/backend/internal/shared/kernel/langcopy"

type quietCopy struct{ langcopy.Spoken }

func quietCopyFor(language string) quietCopy { return quietCopy{langcopy.For(language)} }

var quietWords = struct{ Fallback, Paced, Missed, InMessage, InCall, InMeeting, OutMessage, OutCall, OutMeeting, NoCorrespondence, Contact, ContactObject, ContactRecipient, Today, Yesterday, Days, Weeks langcopy.Phrase }{
	Fallback:         langcopy.Phrase{En: "This deal has gone quiet and its correspondence could not be read. Check the account.", De: "Dieser Deal ist still geworden. Die Korrespondenz konnte nicht gelesen werden. Prüfe das Konto.", Vi: "Deal này đã lâu không hoạt động và không đọc được trao đổi. Hãy kiểm tra tài khoản."},
	Paced:            langcopy.Phrase{En: "Unconfirmed estimate from %d won deals in this pipeline: median %.1f days per stage; open stages remaining: %d. No buyer confirmed this date.", De: "Unbestätigte Schätzung aus %d gewonnenen Deals in dieser Pipeline: Median %.1f Tage pro Phase. Verbleibende offene Phasen: %d. Die Käuferseite hat dieses Datum nicht bestätigt.", Vi: "Ước tính chưa xác nhận từ %d deal đã chốt trong pipeline này: trung vị %.1f ngày mỗi giai đoạn; còn %d giai đoạn mở. Chưa có người mua nào xác nhận ngày này."},
	Missed:           langcopy.Phrase{En: "The estimated close date %s has passed (%s) and the customer has not moved the deal since it was set. No new date was estimated. Set the date the customer agreed to, or close the deal.", De: "Das geschätzte Abschlussdatum %s ist verstrichen (%s). Seit seiner Festlegung hat die Käuferseite den Deal nicht weitergebracht. Es wurde kein neues Datum geschätzt. Trag das mit der Käuferseite vereinbarte Datum ein oder schließe den Deal.", Vi: "Ngày chốt ước tính %s đã qua (%s) và từ khi đặt ra, khách hàng chưa có động thái nào với deal. Không có ngày mới được ước tính. Hãy nhập ngày đã thống nhất với khách hàng hoặc đóng deal."},
	InMessage:        langcopy.Phrase{En: "%s wrote on %s and nobody has answered since (%s).", De: "%s hat am %s geschrieben. Seitdem hat niemand geantwortet (%s).", Vi: "%s đã viết ngày %s và từ đó chưa có ai trả lời (%s)."},
	InCall:           langcopy.Phrase{En: "%s called on %s and nobody has followed up since (%s).", De: "%s hat am %s angerufen. Seitdem hat niemand nachgefasst (%s).", Vi: "%s đã gọi ngày %s và từ đó chưa có ai liên hệ tiếp (%s)."},
	InMeeting:        langcopy.Phrase{En: "%s met your team on %s and nobody has followed up since (%s).", De: "%s hat dein Team am %s getroffen. Seitdem hat niemand nachgefasst (%s).", Vi: "%s đã gặp nhóm của bạn ngày %s và từ đó chưa có ai liên hệ tiếp (%s)."},
	OutMessage:       langcopy.Phrase{En: "Your team wrote to %s on %s and there has been no reply (%s).", De: "Dein Team hat %s am %s geschrieben und keine Antwort erhalten (%s).", Vi: "Nhóm của bạn đã viết cho %s ngày %s và chưa nhận được trả lời (%s)."},
	OutCall:          langcopy.Phrase{En: "Your team called %s on %s and nothing has happened since (%s).", De: "Dein Team hat %s am %s angerufen. Seitdem ist nichts passiert (%s).", Vi: "Nhóm của bạn đã gọi %s ngày %s và từ đó chưa có hoạt động nào (%s)."},
	OutMeeting:       langcopy.Phrase{En: "Your team met %s on %s and nothing has happened since (%s).", De: "Dein Team hat %s am %s getroffen. Seitdem ist nichts passiert (%s).", Vi: "Nhóm của bạn đã gặp %s ngày %s và từ đó chưa có hoạt động nào (%s)."},
	NoCorrespondence: langcopy.Phrase{En: "Nobody has been in touch on this deal either way, so there is no correspondence to judge it by.", De: "Zu diesem Deal hat noch kein Austausch stattgefunden. Es gibt keine Korrespondenz als Grundlage für eine Einschätzung.", Vi: "Chưa có bên nào liên hệ về deal này; không có trao đổi để đánh giá."},
	Contact:          langcopy.Phrase{En: "The contact", De: "Der Kontakt", Vi: "Người liên hệ"},
	ContactObject:    langcopy.Phrase{En: "the contact", De: "den Kontakt", Vi: "người liên hệ"},
	ContactRecipient: langcopy.Phrase{En: "the contact", De: "dem Kontakt", Vi: "người liên hệ"},
	Today:            langcopy.Phrase{En: "that was today", De: "das war heute", Vi: "đó là hôm nay"},
	Yesterday:        langcopy.Phrase{En: "that was yesterday", De: "das war gestern", Vi: "đó là hôm qua"},
	Days:             langcopy.Phrase{En: "%d days ago", De: "vor %d Tagen", Vi: "%d ngày trước"},
	Weeks:            langcopy.Phrase{En: "%d weeks ago", De: "vor %d Wochen", Vi: "%d tuần trước"},
}
