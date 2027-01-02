// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package systemtext

import (
	"github.com/margince/margince/backend/internal/shared/kernel/langcopy"
	"github.com/margince/margince/backend/internal/shared/kernel/textlang"
)

var automationDefinitions = map[string]Definition{
	"automation.confirmation":        {Words: langcopy.Phrase{En: "Confirmation requested: %s", De: "Bestätigung erbeten: %s", Vi: "Yêu cầu xác nhận: %s"}, Arguments: []string{argumentText}},
	"automation.rule_trigger_hidden": {Words: langcopy.Phrase{En: "An automation fired on %s at %s.", De: "Eine Automatisierung wurde durch %s am %s ausgelöst.", Vi: "Một quy tắc tự động được kích hoạt bởi %s lúc %s."}, Arguments: []string{argumentText, argumentText}},
	"automation.rule_trigger":        {Words: langcopy.Phrase{En: "Rule “%s” fired on %s at %s.", De: "Die Regel „%s“ wurde durch %s am %s ausgelöst.", Vi: "Quy tắc “%s” được kích hoạt bởi %s lúc %s."}, Arguments: []string{argumentText, argumentText, argumentText}},
	"automation.stagedAction":        {Words: langcopy.Phrase{En: "automation wants to %s on %s %s", De: "Eine Automatisierung möchte %s für %s %s ausführen", Vi: "Một tự động hóa muốn thực hiện %s trên %s %s"}, Arguments: []string{argumentText, argumentText, argumentText}},
	"automation.heldDraft":           {Words: langcopy.Phrase{En: "an automation drafted a reply to %s; read it before it goes", De: "Eine Automatisierung hat eine Antwort an %s entworfen. Lies sie, bevor sie versendet wird.", Vi: "Một tự động hóa đã soạn thư trả lời gửi %s; hãy đọc trước khi thư được gửi đi"}, Arguments: []string{argumentText}, Retired: wordings{textlang.English: {"an automation drafted a reply to %s — read it before it goes"}}},
	"automation.stage_unavailable":   {Words: langcopy.Phrase{En: "Stage changed. The previous and new stages are unavailable.", De: "Die Phase wurde geändert. Die vorherige und neue Phase sind nicht verfügbar.", Vi: "Giai đoạn đã thay đổi. Không có thông tin giai đoạn cũ và mới."}, Arguments: []string{}},
	"automation.stage_changed":       {Words: langcopy.Phrase{En: "%s changed stage", De: "Phase von %s geändert", Vi: "%s đã đổi giai đoạn"}, Arguments: []string{argumentText}},
	"automation.stage_moved":         {Words: langcopy.Phrase{En: "%s moved to %s", De: "%s in Phase %s verschoben", Vi: "%s đã chuyển sang giai đoạn %s"}, Arguments: []string{argumentText, argumentText}},
	"automation.stage_moved_from":    {Words: langcopy.Phrase{En: "Previous stage: %s", De: "Vorherige Phase: %s", Vi: "Giai đoạn trước: %s"}, Arguments: []string{argumentText}},
	"automation.unnamed_deal":        {Words: langcopy.Phrase{En: dealCaption, De: dealCaption, Vi: dealCaption}, Arguments: []string{}},
	"automation.list_joined_task":    {Words: langcopy.Phrase{En: "Joined a Live List", De: "Einer Live-Liste beigetreten", Vi: "Đã vào danh sách tự cập nhật"}, Arguments: []string{}},
	"automation.list_left_task":      {Words: langcopy.Phrase{En: "Left a Live List", De: "Eine Live-Liste verlassen", Vi: "Đã rời danh sách tự cập nhật"}, Arguments: []string{}},
	"automation.list_joined_notice":  {Words: langcopy.Phrase{En: "A record joined the list.", De: "Ein Datensatz ist der Liste beigetreten.", Vi: "Một hồ sơ đã vào danh sách."}, Arguments: []string{}},
	"automation.list_left_notice":    {Words: langcopy.Phrase{En: "A record left the list.", De: "Ein Datensatz hat die Liste verlassen.", Vi: "Một hồ sơ đã rời danh sách."}, Arguments: []string{}},
	"automation.paused_subject":      {Words: langcopy.Phrase{En: "Paused: %s", De: "Angehalten: %s", Vi: "Đã tạm dừng: %s"}, Arguments: []string{argumentText}},
	"automation.pause_archived":      {Words: langcopy.Phrase{En: "The list this rule watches or adds to was archived. Restoring the list does not resume the rule; resume it in Settings.", De: "Die Liste, die diese Regel beobachtet oder ergänzt, wurde archiviert. Die Wiederherstellung setzt die Regel nicht fort; setze sie in den Einstellungen fort.", Vi: "Danh sách mà quy tắc theo dõi hoặc thêm vào đã được chuyển vào kho lưu trữ. Khôi phục danh sách không tự tiếp tục quy tắc; hãy tiếp tục trong Cài đặt."}, Arguments: []string{}},
	"automation.pause_invalid":       {Words: langcopy.Phrase{En: "The filter of the Live List this rule watches no longer works. Fixing the filter does not resume the rule; resume it in Settings.", De: "Der Filter der beobachteten Live-Liste funktioniert nicht mehr. Die Korrektur setzt die Regel nicht fort; setze sie in den Einstellungen fort.", Vi: "Bộ lọc của danh sách tự cập nhật mà quy tắc theo dõi không còn hoạt động. Sửa bộ lọc không tự tiếp tục quy tắc; hãy tiếp tục trong Cài đặt."}, Arguments: []string{}},
	"automation.pause_passport":      {Words: langcopy.Phrase{En: "The agent that set this rule up no longer has a live passport or connection, so the rule stopped. Resume it in Settings to keep it running as your own.", De: "Der Agent, der diese Regel eingerichtet hat, hat keinen gültigen Zugang oder keine Verbindung mehr. Deshalb wurde sie angehalten. Setze sie in den Einstellungen unter deinem eigenen Konto fort.", Vi: "Agent tạo quy tắc này không còn passport hoặc kết nối hợp lệ nên quy tắc đã dừng. Tiếp tục trong Cài đặt để chạy bằng tài khoản của bạn."}, Arguments: []string{}},
	"automation.pause_burst":         {Words: langcopy.Phrase{En: "One check of the list moved %d records, more than the %d this rule acts on at once, so it acted on none of them. Resume it in Settings when you are ready.", De: "Eine Prüfung der Liste hat %d Datensätze verschoben, mehr als die %d, die diese Regel gleichzeitig bearbeitet. Deshalb wurde keiner bearbeitet. Setze die Regel in den Einstellungen fort, wenn du bereit bist.", Vi: "Một lần kiểm tra danh sách đã thay đổi %d hồ sơ, vượt giới hạn xử lý đồng thời %d hồ sơ nên quy tắc chưa xử lý hồ sơ nào. Tiếp tục trong Cài đặt khi sẵn sàng."}, Arguments: []string{argumentCount, argumentCount}},
	"automation.pause_unavailable":   {Words: langcopy.Phrase{En: "You can no longer find the list this rule watches. Resume it in Settings once you can.", De: "Die Liste, die diese Regel beobachtet, ist für dich nicht mehr auffindbar. Setze die Regel in den Einstellungen fort, sobald du wieder Zugriff hast.", Vi: "Bạn không còn tìm thấy danh sách mà quy tắc này theo dõi. Tiếp tục trong Cài đặt khi có thể truy cập lại."}, Arguments: []string{}},
}
