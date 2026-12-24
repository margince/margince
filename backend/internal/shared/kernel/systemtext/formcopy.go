// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package systemtext

import "github.com/margince/margince/backend/internal/shared/kernel/langcopy"

var formDefinitions = map[string]Definition{
	// Lines written before a notice listed each field keep owner_body, and offers
	// written before a team handed leads out keep claim_subject.
	"form.claim_subject":  {Words: langcopy.Phrase{En: "Website lead to claim: %s", De: "Website-Lead zum Übernehmen: %s", Vi: "Lead từ trang web chờ người nhận: %s"}, Arguments: []string{argumentText}},
	"form.owner_subject":  {Words: langcopy.Phrase{En: "New website lead: %s", De: "Neue Website-Anfrage: %s", Vi: "Khách hàng mới từ trang web: %s"}, Arguments: []string{argumentText}},
	"form.owner_body":     {Words: langcopy.Phrase{En: "Name: %s · Company: %s · Email: %s", De: "Name: %s · Unternehmen: %s · E-Mail: %s", Vi: "Tên: %s · Công ty: %s · Email: %s"}, Arguments: []string{argumentText, argumentText, argumentText}},
	"form.lead_arrived":   {Words: langcopy.Phrase{En: "New lead: %s via %s", De: "Neuer Lead: %s über %s", Vi: "Lead mới: %s qua %s"}, Arguments: []string{argumentText, argumentText}},
	"form.lead_assigned":  {Words: langcopy.Phrase{En: "%s assigned you a lead: %s", De: "%s hat dir einen Lead zugewiesen: %s", Vi: "%s đã giao cho bạn một lead: %s"}, Arguments: []string{argumentText, argumentText}},
	"form.lead_taken":     {Words: langcopy.Phrase{En: "%s has this lead now: %s", De: "%s hat diesen Lead jetzt: %s", Vi: "%s hiện phụ trách lead này: %s"}, Arguments: []string{argumentText, argumentText}},
	"form.lead_taken_by":  {Words: langcopy.Phrase{En: "%s has this lead now", De: "%s hat diesen Lead jetzt", Vi: "%s hiện phụ trách lead này"}, Arguments: []string{argumentText}},
	"form.lead_hidden":    {Words: langcopy.Phrase{En: "A website lead you can no longer see", De: "Ein Website-Lead, den du nicht mehr sehen kannst", Vi: "Một lead từ trang web mà bạn không còn xem được"}, Arguments: []string{}},
	"form.lead_message":   {Words: langcopy.Phrase{En: "Message: %s", De: "Nachricht: %s", Vi: "Tin nhắn: %s"}, Arguments: []string{argumentText}},
	"form.subject":        {Words: langcopy.Phrase{En: "Website form: %s", De: "Website-Formular: %s", Vi: "Biểu mẫu trang web: %s"}, Arguments: []string{argumentText}},
	"form.consent_no":     {Words: langcopy.Phrase{En: "Consent: not ticked", De: "Einwilligung: nicht angekreuzt", Vi: "Đồng ý: chưa đánh dấu"}, Arguments: []string{}},
	"form.consent_yes":    {Words: langcopy.Phrase{En: "Consent: ticked: %s", De: "Einwilligung: angekreuzt: %s", Vi: "Đồng ý: đã đánh dấu: %s"}, Arguments: []string{argumentText}},
	"form.consent_policy": {Words: langcopy.Phrase{En: "Consent: ticked: %s (policy %s)", De: "Einwilligung: angekreuzt: %s (Richtlinie %s)", Vi: "Đồng ý: đã đánh dấu: %s (chính sách %s)"}, Arguments: []string{argumentText, argumentText}},
	"core.source":         {Words: langcopy.Phrase{En: "%s", De: "%s", Vi: "%s"}, Arguments: []string{argumentText}},
}
