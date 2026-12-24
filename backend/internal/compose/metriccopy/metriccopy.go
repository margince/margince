// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// Package metriccopy holds the words reporting says about each metric and the
// figures it reads. The tables are data; the compose package reads them.
package metriccopy

import (
	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/shared/kernel/langcopy"
)

// Names are the names the screen and the CSV export show for each metric.
// The id stays the machine identifier.
//
//nolint:dupl,goconst // every metric table is a map of phrases keyed by the metric id
var Names = map[crmcontracts.ReportingMetricID]langcopy.Phrase{
	"leads_awaiting_response_now":     {En: "Leads awaiting a first reply now", De: "Leads, die jetzt auf die erste Antwort warten", Vi: "Lead hiện chờ phản hồi đầu tiên"},
	"bookings_won":                    {En: "Sales won", De: "Gewonnener Umsatz", Vi: "Doanh số đã chốt"},
	"closed_win_rate":                 {En: "Closed win rate", De: "Gewinnquote abgeschlossener Deals", Vi: "Tỷ lệ thắng trên deal đã đóng"},
	"open_pipeline":                   {En: "Open pipeline", De: "Offene Pipeline", Vi: "Pipeline đang mở"},
	"stage_age":                       {En: "Time in current stage", De: "Zeit in der aktuellen Phase", Vi: "Thời gian ở giai đoạn hiện tại"},
	"qualified_pipeline_created":      {En: "Qualified pipeline created", De: "Neu qualifizierte Pipeline", Vi: "Pipeline đủ điều kiện đã tạo"},
	"meetings_held":                   {En: "Meetings held", De: "Durchgeführte Termine", Vi: "Cuộc họp đã diễn ra"},
	"accepted_opportunities":          {En: "Accepted handoffs", De: "Angenommene Übergaben", Vi: "Bàn giao đã chấp nhận"},
	"forecast_landing":                {En: "Forecast landing", De: "Erwartetes Ergebnis", Vi: "Dự kiến cuối kỳ"},
	"leads_created":                   {En: "New leads", De: "Neue Leads", Vi: "Lead mới"},
	"lead_status_moves":               {En: "Lead status changes", De: "Statuswechsel von Leads", Vi: "Lượt đổi trạng thái lead"},
	"leads_qualified":                 {En: "Leads qualified", De: "Qualifizierte Leads", Vi: "Lead đủ điều kiện"},
	"leads_promoted":                  {En: "Arriving leads qualified", De: "Qualifizierte eingegangene Leads", Vi: "Lead đến trong kỳ đã đủ điều kiện"},
	"lead_first_response":             {En: "First response time", De: "Zeit bis zur ersten Antwort", Vi: "Thời gian phản hồi đầu tiên"},
	"leads_awaiting_response":         {En: "This period’s arrivals awaiting a reply", De: "Eingänge dieses Zeitraums ohne Antwort", Vi: "Lead đến trong kỳ vẫn chờ phản hồi"},
	"partner_pipeline":                {En: "Partner pipeline", De: "Pipeline über Partnerunternehmen", Vi: "Pipeline từ đối tác"},
	"partner_won":                     {En: "Partner sales won", De: "Umsatz über Partnerunternehmen", Vi: "Doanh số chốt từ đối tác"},
	"partner_commission":              {En: "Partner commission", De: "Provision für Partnerunternehmen", Vi: "Hoa hồng đối tác"},
	"partner_activity":                {En: "Active partners", De: "Aktive Partnerunternehmen", Vi: "Đối tác đang hoạt động"},
	"stage_conversion":                {En: "Stage conversion", De: "Weiterkommen pro Phase", Vi: "Tỷ lệ đi tiếp theo giai đoạn"},
	"lead_cohort_outcomes":            {En: "What became of new leads", De: "Was aus neuen Leads wurde", Vi: "Kết quả của lead mới"},
	"account_progression":             {En: "How far companies got", De: "Wie weit Unternehmen kamen", Vi: "Công ty đã đi đến đâu"},
	"source_quality":                  {En: "Lead source quality", De: "Qualität der Lead-Quellen", Vi: "Chất lượng nguồn lead"},
	"bookings_mix":                    {En: "Commercial mix", De: "Umsatzmix", Vi: "Cơ cấu doanh số"},
	"qualified_opportunities_created": {En: "Qualified opportunities", De: "Qualifizierte Deals", Vi: "Cơ hội đủ điều kiện"},
	"initiative_pipeline":             {En: "Initiative pipeline by origin", De: "Initiativen-Pipeline nach Herkunft", Vi: "Pipeline sáng kiến theo nguồn gốc"},
	"introductions_made":              {En: "Introductions made", De: "Vorgenommene Vorstellungen", Vi: "Lời giới thiệu đã thực hiện"},
	"meetings_booked_for_colleagues":  {En: "Meetings booked for colleagues", De: "Für das Team gebuchte Termine", Vi: "Cuộc họp đã đặt cho đồng nghiệp"},
}

// Definitions answer what a salesperson asks about a figure: what it counts.
// Each sentence states only what that metric's reader computes.
//
//nolint:dupl // every metric table is a map of phrases keyed by the metric id
var Definitions = map[crmcontracts.ReportingMetricID]langcopy.Phrase{
	"leads_awaiting_response_now": {En: "Open incoming-email leads still awaiting their first reply now, regardless of when they arrived.", De: "Offene eingehende E-Mail-Leads ohne erste Antwort, unabhängig vom Eingangsdatum.", Vi: "Lead email đến đang mở và chưa có phản hồi đầu tiên, bất kể ngày đến."},
	"leads_qualified":             {En: "Leads first qualified into a deal during the period, credited to their owner at first qualification. Each lead counts once, regardless of arrival date or later reassignment.", De: "Leads, die im Zeitraum erstmals zu einem Deal qualifiziert wurden, gutgeschrieben ihrer verantwortlichen Person zu diesem Zeitpunkt. Jeder Lead zählt einmal, unabhängig vom Eingang oder einer späteren Neuzuweisung.", Vi: "Lead lần đầu đủ điều kiện thành deal trong kỳ, tính cho người phụ trách tại thời điểm đó. Mỗi lead chỉ được tính một lần, không phụ thuộc ngày đến hay việc đổi người phụ trách sau đó."},
	"bookings_won": {
		En: "The total value of deals won with a close date in the period you picked, credited to the deal's current owner. Example: a €10,000 deal marked won on 12 March counts in March, even if its expected close date was in April.",
		De: "Der Gesamtwert der gewonnenen Deals mit einem Abschlussdatum im gewählten Zeitraum, gutgeschrieben der Person, die den Deal jetzt verantwortet. Beispiel: Ein Deal über 10.000 €, gewonnen am 12. März, zählt im März, auch wenn der erwartete Abschluss im April lag.",
		Vi: "Tổng giá trị các deal đã thắng có ngày chốt trong khoảng thời gian bạn chọn, tính cho người đang phụ trách deal. Ví dụ: deal 10.000 € thắng ngày 12.03 được tính vào tháng 3, kể cả khi ngày chốt dự kiến là tháng 4.",
	},
	"closed_win_rate": {
		En: "Of the deals won or lost with a close date in the period you picked, the share that was won, credited to the deal's current owner. Example: 6 deals won and 4 lost in March give a win rate of 60%.",
		De: "Von allen Deals, die im gewählten Zeitraum gewonnen oder verloren wurden, der Anteil der gewonnenen, gutgeschrieben der Person, die den Deal jetzt verantwortet. Beispiel: 6 gewonnene und 4 verlorene Deals im März ergeben eine Gewinnquote von 60 %.",
		Vi: "Trong các deal đã chốt hoặc thua có ngày chốt trong khoảng thời gian bạn chọn, phần deal đã chốt, tính cho người đang phụ trách deal. Ví dụ: tháng 3 có 6 deal đã chốt và 4 deal thua thì tỷ lệ thắng là 60%.",
	},
	"open_pipeline": {
		En: "The total value of all deals open right now, credited to the deal's current owner; the period you pick does not change it, only the expected close filter does. Example: three open deals of €5,000 each give €15,000, whichever period is chosen.",
		De: "Der Gesamtwert aller Deals, die gerade offen sind, gutgeschrieben der Person, die den Deal jetzt verantwortet; der gewählte Zeitraum ändert die Zahl nicht, nur der Filter für den erwarteten Abschluss. Beispiel: Drei offene Deals über je 5.000 € ergeben 15.000 €, egal welcher Zeitraum gewählt ist.",
		Vi: "Tổng giá trị tất cả deal đang mở ngay lúc này, tính cho người đang phụ trách deal; khoảng thời gian bạn chọn không làm thay đổi con số này, chỉ bộ lọc ngày chốt dự kiến mới có tác dụng. Ví dụ: ba deal đang mở, mỗi deal 5.000 €, cho 15.000 € dù chọn khoảng thời gian nào.",
	},
	"stage_age": {
		En: "How many whole days open deals have spent in the stage they are in now, counted from the last time they entered it; the figure is the middle value, so about half the deals have waited longer. Example: deals waiting 2, 3, 5, 9 and 30 days give 5 days.",
		De: "Wie viele volle Tage offene Deals schon in ihrer jetzigen Phase sind, gezählt ab dem letzten Eintritt in diese Phase; angezeigt wird der mittlere Wert, etwa die Hälfte der Deals wartet also länger. Beispiel: Deals, die seit 2, 3, 5, 9 und 30 Tagen warten, ergeben 5 Tage.",
		Vi: "Số ngày trọn vẹn các deal đang mở đã nằm ở giai đoạn hiện tại, tính từ lần gần nhất deal vào giai đoạn đó; con số là giá trị ở giữa, nên khoảng một nửa số deal đã chờ lâu hơn. Ví dụ: các deal đã chờ 2, 3, 5, 9 và 30 ngày cho kết quả 5 ngày.",
	},
	"qualified_pipeline_created": {
		En: "The total value of deals that reached a qualifying stage for the first time in the period you picked, credited to whoever owned the deal at that moment. Example: a €8,000 deal that moves into a qualifying stage on 4 May counts €8,000 in May, and moving back and forward again later adds nothing.",
		De: "Der Gesamtwert der Deals, die im gewählten Zeitraum zum ersten Mal eine qualifizierende Phase erreicht haben, gutgeschrieben der Person, die den Deal in diesem Moment verantwortet hat. Beispiel: Ein Deal über 8.000 €, der am 4. Mai in eine qualifizierende Phase wechselt, zählt 8.000 € im Mai; wechselt er später zurück und wieder vor, kommt nichts hinzu.",
		Vi: "Tổng giá trị các deal lần đầu vào một giai đoạn đủ điều kiện trong khoảng thời gian bạn chọn, tính cho người phụ trách deal tại thời điểm đó. Ví dụ: deal 8.000 € vào giai đoạn đủ điều kiện ngày 04.05 được tính 8.000 € vào tháng 5; lùi lại rồi vào lại sau đó không cộng thêm.",
	},
	"meetings_held": {
		En: "The number of meetings with a contact, lead or company that took place in the period you picked and are marked as held, credited to the meeting's host. Example: a customer meeting on 3 June marked as held counts once in June; a meeting not yet held does not count.",
		De: "Die Zahl der Termine mit einem Kontakt, Lead oder Unternehmen, die im gewählten Zeitraum stattfanden und als durchgeführt markiert sind, gutgeschrieben der Person, die den Termin leitet. Beispiel: Ein Termin mit Kundschaft am 3. Juni, der als durchgeführt markiert ist, zählt einmal im Juni; ein Termin, der noch nicht stattgefunden hat, zählt nicht.",
		Vi: "Số cuộc họp với một liên hệ, lead hoặc công ty diễn ra trong khoảng thời gian bạn chọn và được đánh dấu là đã diễn ra, tính cho người chủ trì cuộc họp. Ví dụ: cuộc họp với khách hàng ngày 03.06 được đánh dấu đã diễn ra được tính một lần vào tháng 6; cuộc họp chưa diễn ra không được tính.",
	},
	"accepted_opportunities": {
		En: "The number of deals whose handoff was accepted for the first time in the period you picked, credited to whoever submitted the handoff. Example: a deal handed off twice and accepted on 10 April counts once, in April.",
		De: "Die Zahl der Deals, deren Übergabe im gewählten Zeitraum zum ersten Mal angenommen wurde, gutgeschrieben der Person, die die Übergabe eingereicht hat. Beispiel: Ein Deal, der zweimal übergeben und am 10. April angenommen wurde, zählt einmal, im April.",
		Vi: "Số deal có bàn giao được chấp nhận lần đầu trong khoảng thời gian bạn chọn, tính cho người đã gửi bàn giao. Ví dụ: deal được bàn giao hai lần và được chấp nhận ngày 10.04 chỉ được tính một lần, vào tháng 4.",
	},
	"forecast_landing": {
		En: "Where this fiscal quarter is expected to finish, meaning the deals already won this quarter plus the open deals the projection basis adds. Example: €40,000 won so far plus €25,000 in committed deals with confirmed close dates give a landing of €65,000.",
		De: "Wo dieses Geschäftsquartal voraussichtlich endet, also die in diesem Quartal gewonnenen Deals plus die offenen Deals, die die Grundlage der Hochrechnung hinzunimmt. Beispiel: 40.000 € bereits gewonnen plus 25.000 € aus Commit-Deals mit bestätigtem Abschlussdatum ergeben ein erwartetes Ergebnis von 65.000 €.",
		Vi: "Con số quý tài chính này dự kiến đạt được, gồm các deal đã thắng trong quý cộng với các deal đang mở mà cơ sở tính dự kiến cộng vào. Ví dụ: đã thắng 40.000 € cộng 25.000 € từ các deal Commit có ngày chốt đã xác nhận cho kết quả dự kiến 65.000 €.",
	},
	"leads_created": {
		En: "The number of leads that came in during the period you picked, counted on the day each was created and credited to the lead's current owner. Example: a lead created on 2 May counts once in May, even after it is qualified or disqualified.",
		De: "Die Zahl der Leads, die im gewählten Zeitraum eingegangen sind, gezählt am Tag ihrer Erstellung und gutgeschrieben der Person, die den Lead jetzt verantwortet. Beispiel: Ein am 2. Mai erstellter Lead zählt einmal im Mai, auch wenn er später qualifiziert oder disqualifiziert wird.",
		Vi: "Số lead đến trong khoảng thời gian bạn chọn, tính theo ngày tạo của từng lead, tính cho người đang phụ trách lead. Ví dụ: lead tạo ngày 02.05 được tính một lần vào tháng 5, kể cả khi sau đó đủ điều kiện hoặc bị loại.",
	},
	"lead_status_moves": {
		En: "The number of times leads moved to Contacted, Engaged, Qualified or Disqualified in the period you picked, counted on the day of each move and credited to the lead's current owner. Example: a lead moved from New to Contacted on 3 May and to Engaged on 9 May counts twice in May.",
		De: "Wie oft Leads im gewählten Zeitraum auf Kontaktiert, Im Gespräch, Qualifiziert oder Disqualifiziert gewechselt sind, gezählt am Tag jedes Wechsels und gutgeschrieben der Person, die den Lead jetzt verantwortet. Beispiel: Ein Lead, der am 3. Mai von Neu auf Kontaktiert und am 9. Mai auf Im Gespräch wechselt, zählt im Mai zweimal.",
		Vi: "Số lần lead chuyển sang Đã liên hệ, Đang trao đổi, Đủ điều kiện hoặc Đã loại trong khoảng thời gian bạn chọn, tính theo ngày của từng lần chuyển, tính cho người đang phụ trách lead. Ví dụ: lead chuyển từ Mới sang Đã liên hệ ngày 03.05 và sang Đang trao đổi ngày 09.05 được tính hai lần vào tháng 5.",
	},
	"leads_promoted": {
		En: "Of the leads that came in during the period you picked, the number since qualified into a deal, credited to the lead's current owner; the reading also shows how many came in. Example: 20 leads came in during May and 5 of them were qualified into a deal, so May shows 5 of 20.",
		De: "Von den Leads, die im gewählten Zeitraum eingegangen sind, die Zahl derer, die seitdem zu einem Deal qualifiziert wurden, gutgeschrieben der Person, die den Lead jetzt verantwortet; daneben steht, wie viele eingegangen sind. Beispiel: Im Mai gehen 20 Leads ein und 5 davon werden zu einem Deal qualifiziert, also zeigt der Mai 5 von 20.",
		Vi: "Trong các lead đến trong khoảng thời gian bạn chọn, số lead sau đó đủ điều kiện thành deal, tính cho người đang phụ trách lead; kèm theo là tổng số lead đã đến. Ví dụ: tháng 5 có 20 lead đến và 5 lead trong số đó thành deal, nên tháng 5 hiển thị 5 trên 20.",
	},
	"lead_first_response": {
		En: "How many hours leads waited for a first response, from when each arrived, whoever had it first; nights and weekends count. The figure is the middle value, so about half the leads waited longer. Example: answers after 1, 2, 4, 8 and 30 hours give 4 hours.",
		De: "Wie viele Stunden Leads auf eine erste Antwort gewartet haben, ab dem Eingang des Leads, egal wer ihn zuerst hatte; Nächte und Wochenenden zählen mit. Angezeigt wird der mittlere Wert, etwa die Hälfte der Leads hat also länger gewartet. Beispiel: Antworten nach 1, 2, 4, 8 und 30 Stunden ergeben 4 Stunden.",
		Vi: "Số giờ lead chờ phản hồi đầu tiên, tính từ lúc lead đến, bất kể ai phụ trách trước; ban đêm và cuối tuần cũng được tính. Con số là giá trị ở giữa, nên khoảng một nửa số lead đã chờ lâu hơn. Ví dụ: phản hồi sau 1, 2, 4, 8 và 30 giờ cho kết quả 4 giờ.",
	},
	"leads_awaiting_response": {
		En: "Of the leads that wrote in by email during the period you picked, the number still waiting for a first reply now, credited to the lead's current owner. These are the leads the first response time cannot count yet. Example: 12 leads wrote in during May and 3 have had no reply, so May shows 3.",
		De: "Von den Leads, die im gewählten Zeitraum per E-Mail geschrieben haben, die Zahl derer, die jetzt noch auf eine erste Antwort warten, gutgeschrieben der Person, die den Lead jetzt verantwortet. Diese Leads kann die Zeit bis zur ersten Antwort noch nicht zählen. Beispiel: Im Mai schreiben 12 Leads und 3 haben noch keine Antwort, also zeigt der Mai 3.",
		Vi: "Trong các lead đã gửi email trong khoảng thời gian bạn chọn, số lead hiện vẫn đang chờ phản hồi đầu tiên, tính cho người đang phụ trách lead. Thời gian phản hồi đầu tiên chưa thể tính các lead này. Ví dụ: tháng 5 có 12 lead gửi email và 3 lead chưa được phản hồi, nên tháng 5 hiển thị 3.",
	},
	"partner_pipeline": {
		En: "The total value of deals created in the period you picked that name a partner, split by partner and by whether the partner sourced or influenced the deal, credited to the deal's current owner. Example: a €20,000 deal a partner sourced, created on 6 May, adds €20,000 to that partner's sourced pipeline in May.",
		De: "Der Gesamtwert der im gewählten Zeitraum erstellten Deals, die ein Partnerunternehmen nennen, aufgeteilt nach Partnerunternehmen und danach, ob es den Deal vermittelt oder beeinflusst hat, gutgeschrieben der Person, die den Deal jetzt verantwortet. Beispiel: Ein vermittelter Deal über 20.000 €, erstellt am 6. Mai, zählt 20.000 € als vermittelt im Mai.",
		Vi: "Tổng giá trị các deal tạo trong khoảng thời gian bạn chọn có ghi một đối tác, chia theo đối tác và theo việc đối tác mang deal về hay hỗ trợ deal, tính cho người đang phụ trách deal. Ví dụ: deal 20.000 € do đối tác mang về, tạo ngày 06.05, cộng 20.000 € vào phần mang deal về của đối tác đó trong tháng 5.",
	},
	"partner_won": {
		En: "The total value of deals won in the period you picked that name a partner, split by partner and by whether the partner sourced or influenced the deal, credited to the deal's current owner. Example: a €12,000 deal a partner influenced, won on 14 May, counts €12,000 as influenced in May.",
		De: "Der Gesamtwert der im gewählten Zeitraum gewonnenen Deals, die ein Partnerunternehmen nennen, aufgeteilt nach Partnerunternehmen und danach, ob es den Deal vermittelt oder beeinflusst hat, gutgeschrieben der Person, die den Deal jetzt verantwortet. Beispiel: Ein beeinflusster Deal über 12.000 €, gewonnen am 14. Mai, zählt 12.000 € als beeinflusst im Mai.",
		Vi: "Tổng giá trị các deal thắng trong khoảng thời gian bạn chọn có ghi một đối tác, chia theo đối tác và theo việc đối tác mang deal về hay hỗ trợ deal, tính cho người đang phụ trách deal. Ví dụ: deal 12.000 € do đối tác hỗ trợ, thắng ngày 14.05, được tính 12.000 € ở phần hỗ trợ trong tháng 5.",
	},
	"partner_commission": {
		En: "The total commission partners earned in the period you picked, read from the commission ledger by the day each entry was recorded, split by partner and credited to the deal's current owner. Example: a commission of €2,000 on a deal won on 2 June counts €2,000 in June.",
		De: "Die Provision, die Partnerunternehmen im gewählten Zeitraum verdient haben, gelesen aus dem Provisionsbuch nach dem Tag, an dem jeder Eintrag erfasst wurde, aufgeteilt nach Partnerunternehmen und gutgeschrieben der Person, die den Deal jetzt verantwortet. Beispiel: Eine Provision von 2.000 € auf einen am 2. Juni gewonnenen Deal zählt 2.000 € im Juni.",
		Vi: "Tổng hoa hồng đối tác kiếm được trong khoảng thời gian bạn chọn, đọc từ sổ hoa hồng theo ngày ghi nhận từng mục, chia theo đối tác và tính cho người đang phụ trách deal. Ví dụ: hoa hồng 2.000 € trên deal thắng ngày 02.06 được tính 2.000 € vào tháng 6.",
	},
	"partner_activity": {
		En: "The number of active partners right now, out of all partners not archived: a partner is active when it is certified and an activity was logged on its company within the past 90 days, credited to the owner of the partner's company. Example: 12 partners, of which 8 are certified and had an activity in the last 90 days, show 8 of 12.",
		De: "Die Zahl der aktiven Partnerunternehmen gerade jetzt, von allen nicht archivierten: aktiv ist ein Partnerunternehmen, wenn es zertifiziert ist und in den letzten 90 Tagen eine Aktivität beim Unternehmen erfasst wurde, gutgeschrieben der Person, die das Unternehmen verantwortet. Beispiel: Von 12 Partnerunternehmen sind 8 zertifiziert und hatten in den letzten 90 Tagen eine Aktivität, also zeigt die Zahl 8 von 12.",
		Vi: "Số đối tác đang hoạt động ngay lúc này, trên tổng số đối tác chưa chuyển vào kho lưu trữ: đối tác đang hoạt động khi đã được chứng nhận và công ty của đối tác có hoạt động được ghi nhận trong 90 ngày qua, tính cho người phụ trách công ty của đối tác. Ví dụ: có 12 đối tác, 8 đối tác đã chứng nhận và có hoạt động trong 90 ngày qua, nên hiển thị 8 trên 12.",
	},
	"stage_conversion": {
		En: "Of the deals that entered a stage during the period you picked, the share that next moved to a later stage or was won, out of those that have left the stage since. Deals still in the stage are shown apart and never count as lost. Example: 10 deals entered Demo in May, 4 moved on, 1 was won, 3 were lost and 2 are still in Demo, so Demo shows 5 of 8.",
		De: "Von den Deals, die im gewählten Zeitraum in eine Phase gekommen sind, der Anteil derer, die danach in eine spätere Phase gewechselt sind oder gewonnen wurden, gemessen an denen, die die Phase seitdem verlassen haben. Deals, die noch in der Phase sind, stehen getrennt und zählen nie als verloren. Beispiel: Im Mai kommen 10 Deals in die Phase Demo, 4 gehen weiter, 1 wird gewonnen, 3 gehen verloren und 2 sind noch in Demo, also zeigt Demo 5 von 8.",
		Vi: "Trong các deal vào một giai đoạn trong khoảng thời gian bạn chọn, phần deal sau đó sang giai đoạn sau hoặc đã thắng, trên số deal đã rời giai đoạn đó. Deal vẫn còn trong giai đoạn được hiển thị riêng và không bao giờ bị tính là thua. Ví dụ: tháng 5 có 10 deal vào giai đoạn Demo, 4 deal đi tiếp, 1 deal thắng, 3 deal thua và 2 deal vẫn ở Demo, nên Demo hiển thị 5 trên 8.",
	},
	"lead_cohort_outcomes": {
		En: "Of the leads that arrived during the period you picked, the share since qualified or handed on and accepted, out of those that reached an outcome; leads still open are shown apart and never count as lost. Example: 20 leads arrived in May, 3 were handed on and accepted, 4 qualified, 5 disqualified and 8 are still open, so May shows 7 of 12.",
		De: "Von den Leads, die im gewählten Zeitraum eingegangen sind, der Anteil derer, die seitdem qualifiziert oder übergeben und angenommen wurden, gemessen an denen mit einem Ergebnis; noch offene Leads stehen getrennt und zählen nie als verloren. Beispiel: Im Mai gehen 20 Leads ein, 3 werden übergeben und angenommen, 4 qualifiziert, 5 disqualifiziert und 8 sind noch offen, also zeigt der Mai 7 von 12.",
		Vi: "Trong các lead đến trong khoảng thời gian bạn chọn, phần lead sau đó đủ điều kiện hoặc được bàn giao và chấp nhận, trên số lead đã có kết quả; lead vẫn đang mở được hiển thị riêng và không bao giờ bị tính là thất bại. Ví dụ: tháng 5 có 20 lead đến, 3 lead được bàn giao và chấp nhận, 4 lead đủ điều kiện, 5 lead bị loại và 8 lead vẫn đang mở, nên tháng 5 hiển thị 7 trên 12.",
	},
	"account_progression": {
		En: "Of the companies that own the leads that arrived during the period you picked, how many each reached: handoff accepted, qualified, disqualified or still open. A company counts once, under the furthest outcome any of its leads reached. Example: 3 leads from one company arrived in May, one was qualified and two are open, so the company shows once, as qualified.",
		De: "Von den Unternehmen, zu denen die im gewählten Zeitraum eingegangenen Leads gehören, wie weit jedes kam: Übergabe angenommen, qualifiziert, disqualifiziert oder noch offen. Ein Unternehmen zählt einmal, mit dem weitesten Ergebnis, das einer seiner Leads erreicht hat. Beispiel: Im Mai gehen 3 Leads eines Unternehmens ein, einer wird qualifiziert und zwei sind offen, also steht das Unternehmen einmal da, als qualifiziert.",
		Vi: "Trong các công ty có lead đến trong khoảng thời gian bạn chọn, mỗi công ty đã đi đến đâu: bàn giao đã chấp nhận, đủ điều kiện, bị loại hoặc vẫn đang mở. Mỗi công ty được tính một lần, theo kết quả xa nhất mà một lead của công ty đạt được. Ví dụ: tháng 5 có 3 lead của một công ty đến, 1 lead đủ điều kiện và 2 lead đang mở, nên công ty hiển thị một lần, là đủ điều kiện.",
	},
	"source_quality": {
		En: "For each lead origin, how many leads arrived during the period you picked and how many of them were linked to a deal by the time the figures were read. Example: 20 leads arrived from the website in May and 5 were qualified into a deal, so the website shows 5 of 20.",
		De: "Je Herkunft eines Leads, wie viele Leads im gewählten Zeitraum eingegangen sind und wie viele davon beim Abruf der Zahlen mit einem Deal verknüpft waren. Beispiel: Im Mai gehen 20 Leads von der Website ein und 5 werden zu einem Deal qualifiziert, also zeigt die Website 5 von 20.",
		Vi: "Với mỗi nguồn lead, có bao nhiêu lead đến trong khoảng thời gian bạn chọn và bao nhiêu lead trong số đó đã gắn với một deal tại thời điểm số liệu được đọc. Ví dụ: tháng 5 có 20 lead đến từ trang web và 5 lead đủ điều kiện thành deal, nên trang web hiển thị 5 trên 20.",
	},
	"bookings_mix": {
		En: "The value of deals won in the period you picked, split by what each product sold is: software, implementation or other, with the part of a deal no product carries shown as unallocated. The split reads the accepted offer's lines, or the products set by hand on the deal. Example: a €10,000 deal won in May with €7,000 of software and €3,000 of implementation on its accepted offer counts €7,000 under software and €3,000 under implementation.",
		De: "Der Wert der im gewählten Zeitraum gewonnenen Deals, aufgeteilt danach, was jedes verkaufte Produkt ist: Software, Umsetzung oder Sonstiges. Der Teil eines Deals, der keinem Produkt zugeordnet ist, steht als nicht zugeordnet. Die Aufteilung liest die Positionen des angenommenen Angebots oder die am Deal von Hand gesetzten Produkte. Beispiel: Ein im Mai gewonnener Deal über 10.000 € mit 7.000 € Software und 3.000 € Umsetzung im angenommenen Angebot zählt 7.000 € unter Software und 3.000 € unter Umsetzung.",
		Vi: "Giá trị các deal đã thắng trong khoảng thời gian bạn chọn, chia theo loại của từng sản phẩm đã bán: phần mềm, triển khai hoặc khác; phần của deal không gắn với sản phẩm nào hiển thị là chưa phân bổ. Việc chia đọc từ các dòng của báo giá đã chấp nhận, hoặc từ các sản phẩm đặt thủ công trên deal. Ví dụ: deal 10.000 € thắng vào tháng 5 với 7.000 € phần mềm và 3.000 € triển khai trong báo giá đã chấp nhận được tính 7.000 € vào phần mềm và 3.000 € vào triển khai.",
	},
	"qualified_opportunities_created": {
		En: "The number of distinct deals that entered a qualifying stage of the reporting framework during the period you picked, each counted once. With a sales initiative chosen, only the deals a member lead was promoted into after the launch count: membership says a deal belongs, never that the effort made it. Example: 12 deals reached Qualification in May, so May shows 12.",
		De: "Die Zahl der Deals, die im gewählten Zeitraum eine qualifizierende Phase der Berichtseinstellungen erreicht haben, jeder einmal gezählt. Mit einer gewählten Vertriebsinitiative zählen nur Deals, in die ein zugehöriger Lead nach dem Start umgewandelt wurde: Die Zugehörigkeit sagt, dass ein Deal dazugehört, nie, dass die Initiative ihn hervorgebracht hat. Beispiel: 12 Deals erreichen im Mai die Qualifizierung, also zeigt der Mai 12.",
		Vi: "Số deal riêng biệt đã vào một giai đoạn đủ điều kiện của thiết lập báo cáo trong khoảng thời gian bạn chọn, mỗi deal tính một lần. Khi đã chọn một sáng kiến bán hàng, chỉ tính các deal mà một lead thành viên được chuyển vào sau khi khởi động: tư cách thành viên cho biết deal thuộc về sáng kiến, không phải sáng kiến tạo ra nó. Ví dụ: 12 deal đạt Đủ điều kiện trong tháng 5, nên tháng 5 hiển thị 12.",
	},
	"initiative_pipeline": {
		En: "The known open value of the selected initiative's member deals as of today, split by where each deal came from: existing at launch, sourced by the initiative, created after launch, or added after launch. Example: an initiative launched on 1 May with 50,000 € of open deals, and a member lead promoted into a 10,000 € deal in June, shows 50,000 € existing and 10,000 € sourced.",
		De: "Der bekannte offene Wert der zugehörigen Deals der gewählten Initiative zum heutigen Tag, aufgeteilt nach Herkunft: beim Start vorhanden, durch die Initiative gewonnen, nach dem Start erstellt oder nach dem Start hinzugefügt. Beispiel: Eine am 1. Mai gestartete Initiative mit 50.000 € offenen Deals und ein zugehöriger Lead, der im Juni in einen Deal über 10.000 € umgewandelt wurde, zeigt 50.000 € vorhanden und 10.000 € gewonnen.",
		Vi: "Giá trị đang mở đã biết của các deal thành viên thuộc sáng kiến đã chọn tính đến hôm nay, chia theo nguồn gốc của từng deal: có sẵn khi khởi động, do sáng kiến mang về, tạo sau khi khởi động, hoặc thêm sau khi khởi động. Ví dụ: sáng kiến khởi động ngày 1 tháng 5 với 50.000 € deal đang mở, và một lead thành viên được chuyển thành deal 10.000 € vào tháng 6, hiển thị 50.000 € có sẵn và 10.000 € do sáng kiến mang về.",
	},
	"introductions_made": {
		En: "Introductions of a colleague to a contact, credited to the colleague who made them. An asked introduction counts on the day it was completed. One recorded afterwards counts on the day it was recorded, not on the date it names, so it cannot fill a past period. Permission to mention a name does not count. Example: on 4 June you record an introduction you made in May, so June shows 1 for you.",
		De: "Vorstellungen durch ein Teammitglied bei einem Kontakt, gutgeschrieben der Person, die vorgestellt hat. Eine angefragte Vorstellung zählt am Tag, an dem sie abgeschlossen wurde. Eine nachträglich erfasste zählt am Tag der Erfassung, nicht an dem Datum, das sie nennt, und füllt so keinen vergangenen Zeitraum auf. Die Erlaubnis, einen Namen zu nennen, zählt nicht. Beispiel: Du erfasst am 4. Juni eine Vorstellung aus dem Mai, also zeigt der Juni 1 für dich.",
		Vi: "Các lần giới thiệu một đồng nghiệp với một liên hệ, tính cho người đã giới thiệu. Lời giới thiệu được yêu cầu tính vào ngày hoàn tất. Lời giới thiệu được ghi lại sau đó tính vào ngày ghi, không phải ngày được nêu, nên không thể bù cho kỳ đã qua. Việc cho phép nhắc tên không được tính. Ví dụ: ngày 04.06 bạn ghi lại một lời giới thiệu từ tháng 5, nên tháng 6 hiển thị 1 cho bạn.",
	},
	"meetings_booked_for_colleagues": {
		En: "Meetings booked in the period you picked for another colleague to host, counted on the day of booking and credited to the colleague who booked. A meeting you host yourself does not count. Neither does one entered after it took place, an imported one, or one from a transcript. A booking canceled later still counts. Example: on 3 June you book a demo that a teammate hosts on 10 June, so June shows 1 for you.",
		De: "Termine, die im gewählten Zeitraum für eine andere Person aus dem Team gebucht wurden, die den Termin leitet, gezählt am Tag der Buchung und gutgeschrieben der Person, die gebucht hat. Ein Termin, den du selbst leitest, zählt nicht. Ebenso wenig einer, der erst nach dem Treffen eingetragen wurde, ein importierter oder einer aus einem Transkript. Eine später abgesagte Buchung zählt trotzdem. Beispiel: Du buchst am 3. Juni eine Demo, die jemand aus deinem Team am 10. Juni leitet, also zeigt der Juni 1 für dich.", //nolint:misspell // German translation uses German spelling.
		Vi: "Các cuộc họp được đặt trong khoảng thời gian bạn chọn để một đồng nghiệp khác chủ trì, tính vào ngày đặt và cho người đã đặt. Cuộc họp bạn tự chủ trì không được tính. Cuộc họp được nhập sau khi đã diễn ra, cuộc họp nhập từ hệ thống khác hoặc từ bản chép lời cũng vậy. Lượt đặt bị hủy sau đó vẫn được tính. Ví dụ: ngày 03.06 bạn đặt một buổi demo do đồng nghiệp chủ trì ngày 10.06, nên tháng 6 hiển thị 1 cho bạn.",
	},
}

// Attribution says who gets credit for each metric.
//
//nolint:dupl // every metric table is a map of phrases keyed by the metric id
var Attribution = map[crmcontracts.ReportingMetricID]langcopy.Phrase{
	"leads_awaiting_response_now": {En: "Credited to the lead’s current owner.", De: "Für die Person, die den Lead jetzt verantwortet.", Vi: "Tính cho người hiện phụ trách lead."},
	"leads_qualified":             {En: "Owner at first qualification; team membership follows the reporting population.", De: "Verantwortliche Person bei der ersten Qualifizierung; die Teamzugehörigkeit folgt der Berichtspopulation.", Vi: "Người phụ trách tại lần đầu đủ điều kiện; thành viên nhóm theo phạm vi báo cáo."},
	"bookings_won": {
		En: "Credit goes to the deal's current owner and pipeline, so a reassigned deal moves with it; a saved snapshot keeps the owner it had when it was captured.",
		De: "Gutgeschrieben wird der aktuell verantwortlichen Person und der aktuellen Pipeline des Deals, ein neu zugewiesener Deal wandert also mit; ein gespeicherter Snapshot behält die Zuordnung vom Zeitpunkt der Erfassung.",
		Vi: "Kết quả tính cho người đang phụ trách và pipeline hiện tại của deal, nên deal được chuyển giao sẽ đi theo người mới; ảnh chụp đã lưu giữ nguyên người phụ trách tại lúc ghi nhận.",
	},
	"closed_win_rate": {
		En: "Credit goes to the deal's current owner and pipeline; a reopened deal counts again only once it is won or lost anew.",
		De: "Gutgeschrieben wird der aktuell verantwortlichen Person und der aktuellen Pipeline des Deals; ein wiedereröffneter Deal zählt erst wieder, wenn er erneut gewonnen oder verloren ist.",
		Vi: "Kết quả tính cho người đang phụ trách và pipeline hiện tại của deal; deal được mở lại chỉ được tính lại khi đã thắng hoặc thua lần nữa.",
	},
	"open_pipeline": {
		En: "Credit goes to the deal's current owner and pipeline, as they are at the moment the figure is read.",
		De: "Gutgeschrieben wird der aktuell verantwortlichen Person und der aktuellen Pipeline des Deals, so wie sie beim Abruf der Zahl sind.",
		Vi: "Kết quả tính cho người đang phụ trách và pipeline hiện tại của deal, tại thời điểm số liệu được đọc.",
	},
	"stage_age": {
		En: "Each deal counts for its current owner and pipeline, measured at the moment the figure is read.",
		De: "Jeder Deal zählt für die aktuell verantwortliche Person und seine aktuelle Pipeline, gemessen beim Abruf der Zahl.",
		Vi: "Mỗi deal được tính cho người đang phụ trách và pipeline hiện tại, đo tại thời điểm số liệu được đọc.",
	},
	"qualified_pipeline_created": {
		En: "Owner, pipeline and value are fixed at the first move into a stage chosen as qualifying in Reporting setup; a move that was undone does not count.",
		De: "Zuordnung, Pipeline und Wert werden beim ersten Wechsel in eine Phase festgehalten, die in den Berichtseinstellungen als qualifizierend gewählt ist; ein rückgängig gemachter Wechsel zählt nicht.",
		Vi: "Người phụ trách, pipeline và giá trị được giữ cố định tại lần đầu vào giai đoạn được chọn là đủ điều kiện trong Thiết lập báo cáo; lần chuyển đã bị hoàn tác không được tính.",
	},
	"meetings_held": {
		En: "Credit goes to the host recorded when the meeting was marked held; older meetings without that record count for their current host.",
		De: "Gutgeschrieben wird die leitende Person, die beim Markieren als durchgeführt erfasst wurde; ältere Termine ohne diese Angabe zählen für die aktuell leitende Person.",
		Vi: "Kết quả tính cho người chủ trì được ghi nhận lúc cuộc họp được đánh dấu đã diễn ra; cuộc họp cũ không có ghi nhận này tính cho người chủ trì hiện tại.",
	},
	"accepted_opportunities": {
		En: "Credit stays with whoever submitted the first accepted handoff, even after the deal is reassigned.",
		De: "Die Gutschrift bleibt bei der Person, die die erste angenommene Übergabe eingereicht hat, auch wenn der Deal später neu zugewiesen wird.",
		Vi: "Kết quả vẫn thuộc người đã gửi bàn giao được chấp nhận đầu tiên, kể cả khi deal được chuyển cho người phụ trách khác.",
	},
	"forecast_landing": {
		En: "Each deal counts for its current owner; when the projection basis is the manager's call, that number replaces the whole total and is not split across owners.",
		De: "Jeder Deal zählt für die aktuell verantwortliche Person; ist die Einschätzung der Führungskraft die Grundlage der Hochrechnung, ersetzt diese Zahl die gesamte Summe und wird nicht auf einzelne Verantwortliche verteilt.",
		Vi: "Mỗi deal được tính cho người đang phụ trách; khi cơ sở tính dự kiến là nhận định của quản lý, con số đó thay cho toàn bộ tổng và không chia cho từng người.",
	},
	"leads_created": {
		En: "Credit goes to the lead's current owner, and the breakdown splits leads by their origin.",
		De: "Gutgeschrieben wird der Person, die den Lead jetzt verantwortet, und die Aufteilung trennt Leads nach ihrer Herkunft.",
		Vi: "Kết quả tính cho người đang phụ trách lead, và phần chia nhỏ tách lead theo nguồn gốc.",
	},
	"lead_status_moves": {
		En: "Credit goes to the lead's current owner; a step back, such as Engaged to Contacted, does not count, the same rule the weekly summary counts by.",
		De: "Gutgeschrieben wird der Person, die den Lead jetzt verantwortet; ein Schritt zurück, etwa von Im Gespräch auf Kontaktiert, zählt nicht, nach derselben Regel wie in der Wochenzusammenfassung.",
		Vi: "Kết quả tính cho người đang phụ trách lead; lùi lại, như từ Đang trao đổi về Đã liên hệ, không được tính, theo cùng quy tắc với bản tóm tắt hằng tuần.",
	},
	"leads_promoted": {
		En: "Each lead counts in the period it came in, however late it is qualified, and only a qualification that names a deal counts.",
		De: "Jeder Lead zählt im Zeitraum seines Eingangs, egal wie spät er qualifiziert wird, und nur eine Qualifizierung, die einen Deal nennt, zählt.",
		Vi: "Mỗi lead được tính vào kỳ lead đến, dù đủ điều kiện muộn đến đâu, và chỉ tính lần đánh giá đủ điều kiện có gắn với một deal.",
	},
	"lead_first_response": {
		En: "A lead counts in the period it arrived, for its current owner.",
		De: "Ein Lead zählt im Zeitraum seines Eingangs für die Person, die ihn jetzt verantwortet.",
		Vi: "Mỗi lead được tính vào kỳ lead đến, cho người đang phụ trách lead.",
	},
	"leads_awaiting_response": {
		En: "A lead counts in the period it arrived, for its current owner.",
		De: "Ein Lead zählt im Zeitraum seines Eingangs für die Person, die ihn jetzt verantwortet.",
		Vi: "Mỗi lead được tính vào kỳ lead đến, cho người đang phụ trách lead.",
	},
	"partner_pipeline": {
		En: "The partner and its role are read from the deal as it is now; a deal with no role set counts as sourced, as the deal page says.",
		De: "Partnerunternehmen und Rolle werden aus dem Deal gelesen, wie er jetzt ist; ein Deal ohne festgelegte Rolle zählt als vermittelt, wie auf der Deal-Seite.",
		Vi: "Đối tác và vai trò được đọc từ deal như hiện tại; deal chưa đặt vai trò được tính là mang deal về, như trên trang deal.",
	},
	"partner_won": {
		En: "Credit goes to the deal's current owner; the partner and its role are read from the deal as it is now, and a deal with no role set counts as sourced.",
		De: "Gutgeschrieben wird der Person, die den Deal jetzt verantwortet; Partnerunternehmen und Rolle stammen aus dem Deal, wie er jetzt ist, und ein Deal ohne festgelegte Rolle zählt als vermittelt.",
		Vi: "Kết quả tính cho người đang phụ trách deal; đối tác và vai trò được đọc từ deal như hiện tại, và deal chưa đặt vai trò được tính là mang deal về.",
	},
	"partner_commission": {
		En: "Each entry counts on the day it was recorded, for the partner it names and the current owner of its deal; an entry that was taken back does not count.",
		De: "Jeder Eintrag zählt am Tag seiner Erfassung für das genannte Partnerunternehmen und die Person, die seinen Deal jetzt verantwortet; ein zurückgenommener Eintrag zählt nicht.",
		Vi: "Mỗi mục được tính vào ngày ghi nhận, cho đối tác được ghi và người đang phụ trách deal; mục đã bị thu hồi không được tính.",
	},
	"partner_activity": {
		En: "Each partner counts once, for the current owner of its company, as it stands at the moment the figure is read.",
		De: "Jedes Partnerunternehmen zählt einmal für die Person, die das Unternehmen jetzt verantwortet, so wie es beim Abruf der Zahl steht.",
		Vi: "Mỗi đối tác được tính một lần cho người đang phụ trách công ty, theo trạng thái tại thời điểm số liệu được đọc.",
	},
	"stage_conversion": {
		En: "Credit goes to the owner and pipeline the deal had when it entered the stage, so a reassigned deal stays with them; whether a move went forward or back is read from the stage order at the time of the move.",
		De: "Gutgeschrieben wird der Person und der Pipeline, die der Deal beim Eintritt in die Phase hatte, sodass ein neu zugewiesener Deal dort bleibt; ob ein Wechsel vor- oder zurückging, wird aus der Reihenfolge der Phasen zum Zeitpunkt des Wechsels gelesen.",
		Vi: "Kết quả tính cho người phụ trách và pipeline của deal tại lúc deal vào giai đoạn, nên deal được giao lại vẫn tính cho họ; việc chuyển tiến hay lùi được đọc từ thứ tự giai đoạn tại thời điểm chuyển.",
	},
	"lead_cohort_outcomes": {
		En: "Credit goes to the owner the lead had when it arrived, so a reassigned lead stays with them; each lead counts in the period it arrived, however late its outcome.",
		De: "Gutgeschrieben wird der Person, der der Lead bei seinem Eingang gehörte, sodass ein neu zugewiesener Lead dort bleibt; jeder Lead zählt im Zeitraum seines Eingangs, egal wie spät sein Ergebnis kommt.",
		Vi: "Kết quả tính cho người phụ trách lead tại lúc lead đến, nên lead được giao lại vẫn tính cho họ; mỗi lead được tính vào kỳ lead đến, dù kết quả đến muộn đến đâu.",
	},
	"account_progression": {
		En: "Credit goes to the owner each lead had when it arrived; a company counts for the owner of the lead that took it furthest, in the period that lead arrived.",
		De: "Gutgeschrieben wird der Person, der jeder Lead bei seinem Eingang gehörte; ein Unternehmen zählt für die Person, deren Lead am weitesten kam, in dem Zeitraum, in dem dieser Lead eingegangen ist.",
		Vi: "Kết quả tính cho người phụ trách mỗi lead tại lúc lead đến; một công ty được tính cho người phụ trách lead đi xa nhất, trong kỳ lead đó đến.",
	},
	"source_quality": {
		En: "Credit goes to the owner the lead had when it arrived, so a reassigned lead stays with them; each lead counts under the origin it had when it arrived, in the period it arrived, so editing its origin later does not move it.",
		De: "Gutgeschrieben wird der Person, der der Lead bei seinem Eingang gehörte, sodass ein neu zugewiesener Lead dort bleibt; jeder Lead zählt unter der Herkunft, die er bei seinem Eingang hatte, in dem Zeitraum seines Eingangs, eine spätere Änderung der Herkunft verschiebt ihn also nicht.",
		Vi: "Kết quả tính cho người phụ trách lead tại lúc lead đến, nên lead được giao lại vẫn tính cho họ; mỗi lead được tính theo nguồn lúc lead đến, trong kỳ lead đến, nên sửa nguồn sau đó không làm lead chuyển sang nguồn khác.",
	},
	"bookings_mix": {
		En: "Credit goes to the deal's current owner and pipeline, so a reassigned deal moves with it; each allocation keeps the product's classification from when it was written, so a later catalog change does not rewrite a closed deal.",
		De: "Gutgeschrieben wird der aktuell verantwortlichen Person und der aktuellen Pipeline des Deals, ein neu zugewiesener Deal wandert also mit; jede Zuordnung behält die Einordnung des Produkts vom Zeitpunkt des Schreibens, sodass eine spätere Katalogänderung einen abgeschlossenen Deal nicht umschreibt.",
		Vi: "Kết quả tính cho người đang phụ trách và pipeline hiện tại của deal, nên deal được chuyển giao sẽ đi theo người mới; mỗi phân bổ giữ phân loại của sản phẩm tại lúc ghi, nên thay đổi danh mục sau này không viết lại deal đã đóng.",
	},
	"qualified_opportunities_created": {
		En: "Credit goes to the owner and pipeline the deal had when it entered the qualifying stage, so a reassigned deal stays with them.",
		De: "Gutgeschrieben wird der Person und der Pipeline, die der Deal beim Eintritt in die qualifizierende Phase hatte, sodass ein neu zugewiesener Deal dort bleibt.",
		Vi: "Kết quả tính cho người phụ trách và pipeline của deal tại lúc deal vào giai đoạn đủ điều kiện, nên deal được giao lại vẫn tính cho họ.",
	},
	"initiative_pipeline": {
		En: "Credit goes to the deal's current owner and pipeline; a deal's origin is read against the launch time and the frozen baseline, and never changes when membership is edited.",
		De: "Gutgeschrieben wird der aktuell verantwortlichen Person und der aktuellen Pipeline des Deals; die Herkunft eines Deals wird am Startzeitpunkt und an der eingefrorenen Ausgangsbasis gelesen und ändert sich bei einer Bearbeitung der Zugehörigkeit nie.",
		Vi: "Kết quả tính cho người đang phụ trách và pipeline hiện tại của deal; nguồn gốc của deal được đọc theo thời điểm khởi động và đường cơ sở đã đóng băng, và không bao giờ thay đổi khi chỉnh sửa thành viên.",
	},
	"introductions_made": {
		En: "Credit goes to the colleague who made the introduction: on the day an asked one was completed, or the day a past one was recorded.",
		De: "Gutgeschrieben wird die Person, die vorgestellt hat: am Tag, an dem eine angefragte Vorstellung abgeschlossen oder eine frühere erfasst wurde.",
		Vi: "Ghi nhận cho người đã giới thiệu: vào ngày lời giới thiệu được yêu cầu hoàn tất, hoặc ngày lời giới thiệu trước đó được ghi lại.",
	},
	"meetings_booked_for_colleagues": {
		En: "Credit goes to the colleague who booked the meeting, or whose agent booked it, on the day it was booked. The host the booking named is the one that counts; a later change of host moves no credit.",
		De: "Gutgeschrieben wird die Person, die den Termin gebucht hat oder deren Agent ihn gebucht hat, am Tag der Buchung. Es zählt die leitende Person, die bei der Buchung genannt wurde; ein späterer Wechsel verschiebt nichts.",
		Vi: "Ghi nhận cho người đã đặt cuộc họp, hoặc người có agent đã đặt thay, vào ngày đặt. Người chủ trì được nêu khi đặt là người được tính; đổi người chủ trì sau đó không chuyển ghi nhận.",
	},
}

// Incomplete says what missing data does to each metric.
//
//nolint:dupl // every metric table is a map of phrases keyed by the metric id
var Incomplete = map[crmcontracts.ReportingMetricID]langcopy.Phrase{
	"leads_awaiting_response_now": {En: "Only leads you may read are counted; hidden leads make the reading incomplete.", De: "Nur sichtbare Leads werden gezählt; ausgeblendete Leads machen den Wert unvollständig.", Vi: "Chỉ tính lead bạn được đọc; lead bị ẩn làm số liệu chưa đầy đủ."},
	"leads_qualified":             {En: "Qualification events without recorded ownership are partial history; no current owner is substituted.", De: "Qualifizierungen ohne gespeicherte Verantwortung gelten als unvollständige Historie.", Vi: "Sự kiện đủ điều kiện không ghi nhận người phụ trách là lịch sử chưa đầy đủ."},
	"bookings_won": {
		En: "Only deals you may see are counted; a won deal with no amount, or with no exchange rate into the reporting currency, adds nothing and marks the figure as partial.",
		De: "Gezählt werden nur Deals, die du sehen darfst; ein gewonnener Deal ohne Betrag oder ohne Wechselkurs in die Berichtswährung fließt nicht in den Wert ein, und die Zahl gilt dann als unvollständig.",
		Vi: "Chỉ tính các deal bạn được phép xem; deal đã thắng không có giá trị hoặc không có tỷ giá sang đồng tiền báo cáo sẽ không được cộng vào và số liệu được đánh dấu là bao phủ một phần.",
	},
	"closed_win_rate": {
		En: "No rate is shown when fewer than 5 deals closed in the period, or when details of some of them are hidden from you.",
		De: "Es wird keine Quote angezeigt, wenn im Zeitraum weniger als 5 Deals abgeschlossen wurden oder du Angaben zu einigen davon nicht sehen darfst.",
		Vi: "Không hiển thị tỷ lệ khi có ít hơn 5 deal đã đóng trong kỳ, hoặc khi bạn không được xem một số thông tin của các deal đó.",
	},
	"open_pipeline": {
		En: "Only deals you may see are counted; an open deal with no amount, or with no exchange rate into the reporting currency, adds nothing and marks the figure as partial.",
		De: "Gezählt werden nur Deals, die du sehen darfst; ein offener Deal ohne Betrag oder ohne Wechselkurs in die Berichtswährung fließt nicht in den Wert ein, und die Zahl gilt dann als unvollständig.",
		Vi: "Chỉ tính các deal bạn được phép xem; deal đang mở không có giá trị hoặc không có tỷ giá sang đồng tiền báo cáo sẽ không được cộng vào và số liệu được đánh dấu là bao phủ một phần.",
	},
	"stage_age": {
		En: "A deal with no record of entering its stage is counted from the day it was created, and no figure is shown with fewer than 5 open deals.",
		De: "Ein Deal ohne erfassten Eintritt in seine Phase zählt ab seinem Erstellungsdatum, und bei weniger als 5 offenen Deals wird keine Zahl angezeigt.",
		Vi: "Deal không có lịch sử vào giai đoạn được tính từ ngày tạo, và không hiển thị số liệu khi có ít hơn 5 deal đang mở.",
	},
	"qualified_pipeline_created": {
		En: "There is no figure until qualifying stages are chosen in Reporting setup, and moves made before that, or without a recorded owner, mark the figure as partial.",
		De: "Ohne qualifizierende Phasen in den Berichtseinstellungen gibt es keine Zahl, und Wechsel aus der Zeit davor oder ohne erfasste verantwortliche Person machen die Zahl unvollständig.",
		Vi: "Không có số liệu cho đến khi chọn giai đoạn đủ điều kiện trong Thiết lập báo cáo; các lần chuyển trước thời điểm đó hoặc thiếu người phụ trách làm số liệu được đánh dấu là bao phủ một phần.",
	},
	"meetings_held": {
		En: "Only meetings you may see are counted; older meetings counted for their current host mark the figure as partial, and with a pipeline chosen there is no figure.",
		De: "Gezählt werden nur Termine, die du sehen darfst; ältere Termine, die für die aktuell leitende Person zählen, machen die Zahl unvollständig, und mit einer gewählten Pipeline gibt es keine Zahl.",
		Vi: "Chỉ tính các cuộc họp bạn được phép xem; cuộc họp cũ tính cho người chủ trì hiện tại làm số liệu được đánh dấu là bao phủ một phần, và khi chọn một pipeline thì không có số liệu.",
	},
	"accepted_opportunities": {
		En: "Older handoffs with no recorded submitter or deal mark the figure as partial, and with a pipeline chosen there is no figure, because handoffs belong to no pipeline.",
		De: "Ältere Übergaben ohne erfasste einreichende Person oder ohne Deal machen die Zahl unvollständig, und mit einer gewählten Pipeline gibt es keine Zahl, weil Übergaben zu keiner Pipeline gehören.",
		Vi: "Bàn giao cũ không ghi nhận người gửi hoặc deal làm số liệu được đánh dấu là bao phủ một phần, và khi chọn một pipeline thì không có số liệu vì bàn giao không thuộc pipeline nào.",
	},
	"forecast_landing": {
		En: "A deal with no amount or exchange rate adds nothing; if the projection basis is the manager's call, a missing call or a chosen pipeline means the committed deals are used instead, and either way the figure is marked partial.",
		De: "Ein Deal ohne Betrag oder Wechselkurs fließt nicht ein; ist die Einschätzung der Führungskraft die Grundlage der Hochrechnung, zählen bei fehlender Einschätzung oder gewählter Pipeline stattdessen die Commit-Deals, und in beiden Fällen gilt die Zahl als unvollständig.",
		Vi: "Deal không có giá trị hoặc tỷ giá không được cộng vào; nếu cơ sở tính dự kiến là nhận định của quản lý, khi chưa có nhận định hoặc đã chọn một pipeline thì dùng các deal Commit thay thế, và trong cả hai trường hợp số liệu được đánh dấu là bao phủ một phần.",
	},
	"leads_created": {
		En: "Only leads you may see are counted; merged duplicates and leads archived without being qualified or disqualified do not count, and with a pipeline chosen there is no figure.",
		De: "Gezählt werden nur Leads, die du sehen darfst; zusammengeführte Duplikate und Leads, die ohne Qualifizierung oder Disqualifizierung archiviert wurden, zählen nicht, und mit einer gewählten Pipeline gibt es keine Zahl.",
		Vi: "Chỉ tính các lead bạn được phép xem; lead trùng đã gộp và lead trong kho lưu trữ mà không đủ điều kiện hay bị loại không được tính, và khi chọn một pipeline thì không có số liệu.",
	},
	"lead_status_moves": {
		En: "Only leads you may see are counted, and with a pipeline chosen there is no figure.",
		De: "Gezählt werden nur Leads, die du sehen darfst, und mit einer gewählten Pipeline gibt es keine Zahl.",
		Vi: "Chỉ tính các lead bạn được phép xem, và khi chọn một pipeline thì không có số liệu.",
	},
	"leads_promoted": {
		En: "Only leads you may see are counted; merged duplicates and leads archived without being qualified or disqualified do not count, and with a pipeline chosen there is no figure.",
		De: "Gezählt werden nur Leads, die du sehen darfst; zusammengeführte Duplikate und Leads, die ohne Qualifizierung oder Disqualifizierung archiviert wurden, zählen nicht, und mit einer gewählten Pipeline gibt es keine Zahl.",
		Vi: "Chỉ tính các lead bạn được phép xem; lead trùng đã gộp và lead trong kho lưu trữ mà không đủ điều kiện hay bị loại không được tính, và khi chọn một pipeline thì không có số liệu.",
	},
	"lead_first_response": {
		En: "Leads not answered yet, imported leads, merged duplicates and leads archived without being qualified or disqualified are left out; no figure is shown with fewer than 5 answered leads, or with a pipeline chosen.",
		De: "Noch nicht beantwortete und importierte Leads, zusammengeführte Duplikate und Leads, die ohne Qualifizierung oder Disqualifizierung archiviert wurden, bleiben außen vor; bei weniger als 5 beantworteten Leads oder mit einer gewählten Pipeline wird keine Zahl angezeigt.",
		Vi: "Lead chưa được phản hồi, lead nhập từ hệ thống khác, lead trùng đã gộp và lead trong kho lưu trữ mà không đủ điều kiện hay bị loại không được tính; không hiển thị số liệu khi có ít hơn 5 lead đã được phản hồi hoặc khi chọn một pipeline.",
	},
	"leads_awaiting_response": {
		En: "Only leads you may see are counted; a lead counts only once an email from it came in, imported leads, merged duplicates and archived leads are left out, and with a pipeline chosen there is no figure.",
		De: "Gezählt werden nur Leads, die du sehen darfst; ein Lead zählt erst, wenn eine E-Mail von ihm eingegangen ist, importierte Leads, zusammengeführte Duplikate und archivierte Leads bleiben außen vor, und mit einer gewählten Pipeline gibt es keine Zahl.",
		Vi: "Chỉ tính các lead bạn được phép xem; lead chỉ được tính khi đã có email từ lead gửi đến, lead nhập từ hệ thống khác, lead trùng đã gộp và lead trong kho lưu trữ không được tính, và khi chọn một pipeline thì không có số liệu.",
	},
	"partner_pipeline": {
		En: "Only deals you may see are counted; a deal with no amount or exchange rate adds nothing and marks the figure as partial, and partners you cannot see share one group without a name.",
		De: "Gezählt werden nur Deals, die du sehen darfst; ein Deal ohne Betrag oder Wechselkurs fließt nicht ein und die Zahl gilt dann als unvollständig, und Partnerunternehmen, die du nicht sehen darfst, stehen ohne Namen in einer gemeinsamen Gruppe.",
		Vi: "Chỉ tính các deal bạn được phép xem; deal không có giá trị hoặc tỷ giá không được cộng vào và số liệu được đánh dấu là bao phủ một phần, và các đối tác bạn không xem được nằm chung một nhóm không có tên.",
	},
	"partner_won": {
		En: "Only deals you may see are counted; a deal with no amount or exchange rate adds nothing and marks the figure as partial, and partners you cannot see share one group without a name.",
		De: "Gezählt werden nur Deals, die du sehen darfst; ein Deal ohne Betrag oder Wechselkurs fließt nicht ein und die Zahl gilt dann als unvollständig, und Partnerunternehmen, die du nicht sehen darfst, stehen ohne Namen in einer gemeinsamen Gruppe.",
		Vi: "Chỉ tính các deal bạn được phép xem; deal không có giá trị hoặc tỷ giá không được cộng vào và số liệu được đánh dấu là bao phủ một phần, và các đối tác bạn không xem được nằm chung một nhóm không có tên.",
	},
	"partner_commission": {
		En: "Only entries on deals you may see are counted; an entry in another currency with no stored exchange rate adds nothing and marks the figure as partial, partners you cannot see share one group without a name, and with a pipeline chosen there is no figure.",
		De: "Gezählt werden nur Einträge zu Deals, die du sehen darfst; ein Eintrag in einer anderen Währung ohne gespeicherten Wechselkurs fließt nicht ein und die Zahl gilt dann als unvollständig, Partnerunternehmen, die du nicht sehen darfst, stehen ohne Namen in einer gemeinsamen Gruppe, und mit einer gewählten Pipeline gibt es keine Zahl.",
		Vi: "Chỉ tính các mục thuộc deal bạn được phép xem; mục bằng đồng tiền khác không có tỷ giá đã lưu sẽ không được cộng vào và số liệu được đánh dấu là bao phủ một phần, các đối tác bạn không xem được nằm chung một nhóm không có tên, và khi chọn một pipeline thì không có số liệu.",
	},
	"partner_activity": {
		En: "Only partners you may see are counted; a partner whose company has no logged activity counts as inactive, and with a pipeline chosen there is no figure.",
		De: "Gezählt werden nur Partnerunternehmen, die du sehen darfst; ohne erfasste Aktivität beim Unternehmen gilt ein Partnerunternehmen als inaktiv, und mit einer gewählten Pipeline gibt es keine Zahl.",
		Vi: "Chỉ tính các đối tác bạn được phép xem; đối tác mà công ty chưa có hoạt động nào được tính là không hoạt động, và khi chọn một pipeline thì không có số liệu.",
	},
	"stage_conversion": {
		En: "Only deals you may see are counted, and moves an import brought in or another CRM synced in are left out; a deal whose next move was imported, synced, or saved before Margince kept the stage order, is counted apart as next move imported, synced or unknown, and there is no rate with fewer than 5 deals that left the stage.",
		De: "Gezählt werden nur Deals, die du sehen darfst, und Wechsel, die ein Import mitgebracht oder ein anderes CRM synchronisiert hat, bleiben außen vor; ein Deal, dessen nächster Wechsel importiert, synchronisiert oder gespeichert wurde, bevor Margince die Reihenfolge der Phasen festgehalten hat, steht getrennt als Nächster Wechsel importiert, synchronisiert oder unbekannt, und bei weniger als 5 Deals, die die Phase verlassen haben, gibt es keine Quote.",
		Vi: "Chỉ tính các deal bạn được phép xem và không tính các lần chuyển do nhập dữ liệu mang vào hoặc được đồng bộ từ CRM khác; deal có lần chuyển tiếp theo được nhập, được đồng bộ, hoặc được lưu trước khi Margince ghi thứ tự giai đoạn, được đếm riêng là lần chuyển tiếp theo được nhập, đồng bộ hoặc không rõ, và không có tỷ lệ khi có ít hơn 5 deal đã rời giai đoạn.",
	},
	"lead_cohort_outcomes": {
		En: "Only leads you may see are counted; imported leads, merged duplicates and leads archived without being qualified or disqualified are left out, there is no rate with fewer than 5 leads with an outcome, and with a pipeline chosen there is no figure.",
		De: "Gezählt werden nur Leads, die du sehen darfst; importierte Leads, zusammengeführte Duplikate und Leads, die ohne Qualifizierung oder Disqualifizierung archiviert wurden, bleiben außen vor, bei weniger als 5 Leads mit einem Ergebnis gibt es keine Quote, und mit einer gewählten Pipeline gibt es keine Zahl.",
		Vi: "Chỉ tính các lead bạn được phép xem; lead nhập từ hệ thống khác, lead trùng đã gộp và lead trong kho lưu trữ mà không đủ điều kiện hay bị loại không được tính, không có tỷ lệ khi có ít hơn 5 lead đã có kết quả, và khi chọn một pipeline thì không có số liệu.",
	},
	"account_progression": {
		En: "Only companies and leads you may see are counted; imported leads, merged duplicates, leads without a company and leads archived without being qualified or disqualified are left out, there is no rate with fewer than 5 companies with an outcome, and with a pipeline chosen there is no figure.",
		De: "Gezählt werden nur Unternehmen und Leads, die du sehen darfst; importierte Leads, zusammengeführte Duplikate, Leads ohne Unternehmen und Leads, die ohne Qualifizierung oder Disqualifizierung archiviert wurden, bleiben außen vor, bei weniger als 5 Unternehmen mit einem Ergebnis gibt es keine Quote, und mit einer gewählten Pipeline gibt es keine Zahl.",
		Vi: "Chỉ tính các công ty và lead bạn được phép xem; lead nhập từ hệ thống khác, lead trùng đã gộp, lead không có công ty và lead trong kho lưu trữ mà không đủ điều kiện hay bị loại không được tính, không có tỷ lệ khi có ít hơn 5 công ty đã có kết quả, và khi chọn một pipeline thì không có số liệu.",
	},
	"source_quality": {
		En: "Only leads you may see are counted; imported leads, merged duplicates and leads archived without being qualified or disqualified are left out, a lead with no origin counts under No origin, there is no rate with fewer than 5 leads from an origin, and with a pipeline chosen there is no figure.",
		De: "Gezählt werden nur Leads, die du sehen darfst; importierte Leads, zusammengeführte Duplikate und Leads, die ohne Qualifizierung oder Disqualifizierung archiviert wurden, bleiben außen vor, ein Lead ohne Herkunft zählt unter Keine Herkunft, bei weniger als 5 Leads einer Herkunft gibt es keine Quote, und mit einer gewählten Pipeline gibt es keine Zahl.",
		Vi: "Chỉ tính các lead bạn được phép xem; lead nhập từ hệ thống khác, lead trùng đã gộp và lead trong kho lưu trữ mà không đủ điều kiện hay bị loại không được tính, lead không có nguồn được tính vào Chưa có nguồn gốc, không có tỷ lệ khi một nguồn có ít hơn 5 lead, và khi chọn một pipeline thì không có số liệu.",
	},
	"bookings_mix": {
		En: "Only deals you may see are counted; a won deal with no accepted offer and no products set by hand counts whole as unallocated, an allocation in another currency than the deal's has no value, and a deal whose amount is unknown adds nothing.",
		De: "Gezählt werden nur Deals, die du sehen darfst; ein gewonnener Deal ohne angenommenes Angebot und ohne von Hand gesetzte Produkte zählt ganz als nicht zugeordnet, eine Zuordnung in einer anderen Währung als der des Deals hat keinen Wert, und ein Deal ohne bekannten Betrag trägt nichts bei.",
		Vi: "Chỉ tính các deal bạn được phép xem; deal đã thắng không có báo giá được chấp nhận và không có sản phẩm đặt thủ công được tính toàn bộ là chưa phân bổ, phân bổ bằng loại tiền khác với deal không có giá trị, và deal không rõ số tiền không đóng góp gì.",
	},
	"qualified_opportunities_created": {
		En: "Only deals you may see are counted; nothing counts before qualifying stages were set up, and a deal whose qualifying entry was reversed is left out.",
		De: "Gezählt werden nur Deals, die du sehen darfst; vor der Einrichtung der qualifizierenden Phasen zählt nichts, und ein Deal, dessen qualifizierender Eintritt zurückgenommen wurde, bleibt außen vor.",
		Vi: "Chỉ tính các deal bạn được phép xem; không tính gì trước khi thiết lập các giai đoạn đủ điều kiện, và deal có lượt vào giai đoạn đủ điều kiện bị đảo ngược sẽ không được tính.",
	},
	"initiative_pipeline": {
		En: "Only member deals you may see are counted; an unpriced deal stays in the count and adds nothing to the value, a rule that matches more records than one read lists is marked as cut, and with no initiative chosen there is no figure.",
		De: "Gezählt werden nur zugehörige Deals, die du sehen darfst; ein Deal ohne Betrag bleibt in der Zahl und trägt nichts zum Wert bei, eine Regel, die mehr Datensätze trifft, als eine Abfrage auflistet, wird als gekürzt markiert, und ohne gewählte Initiative gibt es keine Zahl.",
		Vi: "Chỉ tính các deal thành viên bạn được phép xem; deal chưa có giá trị vẫn được đếm nhưng không đóng góp giá trị, quy tắc khớp nhiều bản ghi hơn một lần đọc liệt kê sẽ được đánh dấu là bị cắt, và khi chưa chọn sáng kiến thì không có số liệu.",
	},
	"introductions_made": {
		En: "Only introductions you may see are counted: those you asked for or made, and every introduction recorded on a contact you may open. With a pipeline chosen there is no figure.",
		De: "Gezählt werden nur Vorstellungen, die du sehen darfst: solche, die du angefragt oder gemacht hast, und jede nachträglich erfasste Vorstellung bei einem Kontakt, den du öffnen darfst. Mit einer gewählten Pipeline gibt es keine Zahl.",
		Vi: "Chỉ tính các lời giới thiệu bạn được phép xem: lời giới thiệu bạn đã yêu cầu hoặc đã thực hiện, và mọi lời giới thiệu được ghi lại trên liên hệ bạn được mở. Khi chọn một pipeline thì không có số liệu.",
	},
	"meetings_booked_for_colleagues": {
		En: "Only meetings you may see are counted. A meeting from a calendar sync, an import, a transcript or a public booking page was booked by no colleague and is left out. With a pipeline chosen there is no figure.",
		De: "Gezählt werden nur Termine, die du sehen darfst. Einen Termin aus einem Kalenderabgleich, einem Import, einem Transkript oder von einer öffentlichen Buchungsseite hat niemand aus dem Team gebucht, er bleibt außen vor. Mit einer gewählten Pipeline gibt es keine Zahl.", //nolint:misspell // German translation uses German spelling.
		Vi: "Chỉ tính các cuộc họp bạn được phép xem. Cuộc họp từ đồng bộ lịch, dữ liệu nhập, bản chép lời hoặc trang đặt lịch công khai không do đồng nghiệp nào đặt nên không được tính. Khi chọn một pipeline thì không có số liệu.",
	},
}
