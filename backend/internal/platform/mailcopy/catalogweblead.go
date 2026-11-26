// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package mailcopy

// WebLeadWords is the message that tells a record's owner a website form post
// landed on it. Subject is a prefix the visitor's name follows.
type WebLeadWords struct {
	Subject, Intro, Open, Preview string
	Name, Company, Email          string
}

// webLeadLines is that message. The German is informal: it goes to a colleague,
// as the approval mail does.
func webLeadLines(line writeLine) {
	line(func(c *Copy) *string { return &c.WebLead.Subject },
		"New website lead: ",
		"Neue Website-Anfrage: ",
		"Khách hàng tiềm năng mới từ website: ")
	line(func(c *Copy) *string { return &c.WebLead.Intro },
		"Somebody sent a website form, and the record it landed on is yours.",
		"Jemand hat ein Website-Formular abgeschickt, und der Datensatz dazu gehört dir.",
		"Có người vừa gửi biểu mẫu website, và hồ sơ nhận bài gửi này thuộc về bạn.")
	line(func(c *Copy) *string { return &c.WebLead.Open },
		"Open the record",
		"Datensatz öffnen",
		"Mở hồ sơ")
	line(func(c *Copy) *string { return &c.WebLead.Preview },
		"Read the post and get back to the sender.",
		"Lies die Anfrage und melde dich bei der Person.",
		"Đọc bài gửi và phản hồi người gửi.")
	line(func(c *Copy) *string { return &c.WebLead.Name }, "Name", "Name", "Tên")
	line(func(c *Copy) *string { return &c.WebLead.Company }, "Company", "Firma", "Công ty")
	line(func(c *Copy) *string { return &c.WebLead.Email }, "Email", "E-Mail", "Email")
}
