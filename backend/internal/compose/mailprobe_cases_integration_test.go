// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package compose

import (
	"strings"
	"time"
)

const (
	probeBuyer     = "Mara Lindqvist <mara@customer.test>"
	probeColleague = "Jonas Feld <jonas@ourco.test>"
	probeReader    = "Rep <rep@ourco.test>"
)

func probeLongUpdate() string {
	paragraphs := []string{
		"Hello,\n\nthank you for the call last week. Below is the full status of the rollout so everyone on our side has the same picture before the steering meeting.",
		"Site preparation: the north hall is cleared and the floor load test passed on Monday. The electrician finished the new distribution board on Wednesday, and the inspection certificate is filed with our facilities team. Two cable trays still need covers, which our own crew will fit next week.",
		"Hardware: 46 of the 52 terminals arrived. The remaining six are held at the carrier's depot because one pallet label was damaged; the carrier expects to deliver them within five working days. We counted every box against the packing list and found no other gaps.",
		"Software: the test environment runs the version you sent on the 3rd. Our operators completed the first training block and rated it well. They asked for a short printed guide for the night shift, which our training lead is preparing herself.",
		"Network: the firewall rules are in place, and our IT team confirmed the ports listed in your installation guide. Latency between the hall and the data room stays under 4 ms during the shift change.",
		"Budget: we are within the agreed frame. The extra cable work was covered by our maintenance budget, so no change request is needed from your side for it.",
		"People: our project lead will be on leave from the 20th to the 27th; her deputy has full authority during that week and is copied on this mail.",
		"Risks: the only open risk is the six delayed terminals. If they arrive late, we would start with 46 terminals and add the rest during the first week of operation, which our operations manager has already accepted.",
		"Next steps on our side: finish the cable covers, run the second training block, and prepare the printed night-shift guide.",
		"Best regards,\nMara",
	}
	body := strings.Join(paragraphs, "\n\n")
	return strings.Replace(body, "Best regards,\nMara", "One question before the steering meeting: could you confirm whether your technician can be on site on 14 January for the go-live?\n\nBest regards,\nMara", 1)
}

func probeCases() []probeCase {
	hour := time.Hour
	file := "Content-Type: text/plain; charset=utf-8\r\n"
	return []probeCase{
		{name: "01-last-line-question", mail: []probeMail{{id: "p01", from: probeBuyer, subject: "Rollout status", body: probeLongUpdate(), target: true}}},
		{name: "02-thanks-quoted-request", mail: []probeMail{{id: "p02", from: probeBuyer, subject: "Re: Price list", refs: []string{"p02a", "p02b"}, target: true,
			body: "Thanks!\n\nOn Mon, 14 Dec 2026 at 10:02, Rep <rep@ourco.test> wrote:\n> Here is the updated price list.\n>\n> On Sun, 13 Dec 2026 at 16:40, Mara Lindqvist <mara@customer.test> wrote:\n>> Could you send me the updated price list by Friday?\n>> Mara"}}},
		{name: "03-older-thread-meeting", mail: []probeMail{
			{id: "p03a", from: probeBuyer, subject: "Offer for 200 units", ago: 72 * hour, cleared: true, body: "Hello,\n\ncould you send us an offer for 200 units of the standard module?\n\nMara"},
			{id: "p03b", from: probeColleague, to: probeBuyer, subject: "Re: Offer for 200 units", ago: 48 * hour, refs: []string{"p03a"}, cleared: true, body: "Noted.\n\nJonas"},
			{id: "p03c", from: probeBuyer, subject: "Re: Offer for 200 units", refs: []string{"p03a", "p03b"}, target: true, body: "Hi,\n\ncan we meet Tuesday to go through the details?\n\nMara\n\nOn Fri, Jonas Feld <jonas@ourco.test> wrote:\n> Noted.\n>\n> Jonas"},
		}},
		{name: "04-quoted-held-salary", mail: []probeMail{
			{id: "p04a", from: "Petra Holm <petra@ourco.test>", subject: "Your compensation from April", ago: 24 * hour, body: "Hello,\n\nyour annual salary will increase to EUR 84,500 from 1 April.\n\nPetra"},
			{id: "p04b", from: "Petra Holm <petra@ourco.test>", subject: "Re: Your compensation from April", refs: []string{"p04a"}, target: true,
				body: "Please sign the attached letter and return it to me by Friday.\n\nPetra\n\nOn Sun, Petra Holm <petra@ourco.test> wrote:\n> Hello,\n>\n> your annual salary will increase to EUR 84,500 from 1 April.\n>\n> Petra"},
		}},
		{name: "05-conditional-promise", mail: []probeMail{{id: "p05", from: probeReader, to: "Lena Brandt <lena@agency.test>", subject: "Contract", target: true,
			body: "Hi Lena,\n\nthanks for the update. If the buyer agrees, I will send the contract.\n\nBest"}}},
		{name: "06-file-share-notice", mail: []probeMail{{id: "p06", from: "Anna Weber (via FileShare) <no-reply@fileshare.test>", subject: "Anna Weber shared \"Q3 price sheet\" with you", target: true,
			body: "Anna Weber shared a spreadsheet with you\n\nQ3 price sheet\nOpen\n\nFileShare: you received this email because Anna Weber shared a file with you."}}},
		{name: "07-file-share-with-note", mail: []probeMail{{id: "p07", from: "Anna Weber (via FileShare) <no-reply@fileshare.test>", subject: "Anna Weber shared \"Q3 price sheet\" with you", target: true,
			body: "Anna Weber shared a spreadsheet with you\n\nCan you check the amounts?\n\nQ3 price sheet\nOpen\n\nFileShare: you received this email because Anna Weber shared a file with you."}}},
		{name: "08-bare-forward", mail: []probeMail{{id: "p08", from: probeColleague, subject: "Fwd: Delivery", target: true,
			body: "---------- Forwarded message ---------\nFrom: Mara Lindqvist <mara@customer.test>\nDate: Mon, 14 Dec 2026 at 09:12\nSubject: Delivery\nTo: Jonas Feld <jonas@ourco.test>\n\nCould you send the updated quote by Friday?\n\nMara"}}},
		{name: "09-reported-speech", mail: []probeMail{{id: "p09", from: probeBuyer, subject: "Order update", target: true,
			body: "Hi,\n\nquick update on the order: our procurement lead said she would send the purchase order on Friday.\n\nMara"}}},
		{name: "10-german-request", mail: []probeMail{{id: "p10", from: "Klara Vogt <klara@kunde.test>", subject: "Angebot", target: true,
			body: "Guten Tag,\n\nkönnten Sie uns bis Freitag das Angebot schicken?\n\nViele Grüße\nKlara Vogt"}}},
		{name: "11-vietnamese-request", mail: []probeMail{{id: "p11", from: "Minh Tran <minh@khachhang.test>", subject: "Báo giá", target: true,
			body: "Chào anh,\n\nAnh gửi giúp em báo giá trước thứ Sáu nhé.\n\nEm Minh"}}},
		{name: "12-newsletter", mail: []probeMail{{id: "p12", from: "ToolVendor News <news@toolvendor.test>", subject: "December product news", target: true,
			headers: "List-Unsubscribe: <https://toolvendor.test/unsubscribe>\r\nList-Id: <news.toolvendor.test>\r\nPrecedence: bulk\r\n" + file,
			body:    "This month at ToolVendor\n\nNew dashboard widgets, faster exports and a webinar on 20 January.\nRead more on our blog.\n\nYou receive this newsletter because you signed up. Unsubscribe."}}},
		{name: "13-calendar-invite", mail: []probeMail{{id: "p13", from: probeBuyer, subject: "Invitation: Project sync @ Tue 10:00 - 10:30", target: true,
			headers: "MIME-Version: 1.0\r\nContent-Type: multipart/alternative; boundary=cal\r\n",
			body:    "--cal\nContent-Type: text/plain; charset=utf-8\n\nInvitation: Project sync\nTuesday 10:00 - 10:30\nJoin with video call\n--cal\nContent-Type: text/calendar; charset=utf-8; method=REQUEST\n\nBEGIN:VCALENDAR\nMETHOD:REQUEST\nBEGIN:VEVENT\nUID:probe-sync@customer.test\nDTSTART:20261229T100000Z\nDTEND:20261229T103000Z\nSUMMARY:Project sync\nORGANIZER:mailto:mara@customer.test\nATTENDEE:mailto:rep@ourco.test\nEND:VEVENT\nEND:VCALENDAR\n--cal--"}}},
		{name: "14-signing-request", mail: []probeMail{{id: "p14", from: "Customer via Docusign <noreply@docusign.net>", subject: "Complete with Docusign: Order", target: true,
			body: "Hello Reader,\nCustomer has sent you a new Docusign document to view and sign. Please review.\nReview Document\nhttps://na1.docusign.net/Signing/EmailStart.aspx?example"}}},
		{name: "15-english-request", mail: []probeMail{{id: "p15", from: "Clara Wood <clara@client.test>", subject: "Offer", target: true,
			body: "Hello,\n\ncould you send us the offer by Friday?\n\nKind regards\nClara Wood"}}},
	}
}
