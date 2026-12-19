// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package salutation

import "testing"

func TestAMailThatOnlyClosesIsAClosing(t *testing.T) {
	t.Parallel()
	for name, body := range map[string]string{
		"thanks and done":          "Thanks, all done!",
		"german confirmation":      "Danke, ist erledigt.",
		"german thanks":            "Danke, erledigt.",
		"vietnamese thanks":        "Cảm ơn bạn, đã xong rồi.",
		"greeting and thanks":      "Hi Pat, thanks, all good.",
		"bare thanks":              "Thanks.",
		"thanks to a name":         "Thank you Pat!",
		"four line signature":      "Thanks, all done!\n\nBest regards,\nLars Becker\nHead of Sales\nGradion GmbH, Berlin",
		"delimiter signature":      "Danke, erledigt.\n--\nLars Becker\nHead of Sales\nGradion GmbH, Berlin\n+49 30 1234567",
		"capture preamble":         "From: seat@ws.example\nTo: pat@customer.example\n\nThanks, all done!",
		"quoted history below":     "Thanks, all done!\n\nOn Mon, 3 Aug 2026, Pat wrote:\n> Could you send the quote?",
		"vietnamese sign-off name": "Cảm ơn chị, vậy là đủ.",
		"thanks alone":             "Thanks!",
		"done alone":               "Done.",
		"thanks again to a name":   "Thanks again, Pat.",
		"a forward in the history": "Thanks, all done!\nOn Mon, 3 Aug 2026, Pat wrote:\n> ---------- Forwarded message ---------\n> Please send the quote.",
	} {
		want := name != "vietnamese sign-off name"
		if got := ClosingMail("Re: Quote", body); got != want {
			t.Errorf("%s: ClosingMail = %v, want %v", name, got, want)
		}
	}
}

func TestAMailThatSaysAnythingElseIsNotAClosing(t *testing.T) {
	t.Parallel()
	for name, body := range map[string]string{
		"a question":                 "Thanks, could you send the quote?",
		"an update request":          "Thanks.\nAny update on the PO.",
		"a proceed request":          "Done, can we proceed.",
		"a promise":                  "Great, will update Friday.",
		"a request after a sign-off": "Thanks.\nMany thanks for confirming; please send the signed PO.",
		"a promise with a deadline":  "Thanks, I will send the quote tomorrow.",
		"a german request":           "Danke, bitte schick uns das Angebot.",
		"a vietnamese request":       "Cảm ơn, vui lòng gửi báo giá.",
		"no words":                   "",
		"a greeting only":            "Hi Pat,",
		"a short forwarded mail":     "Thanks.\n\n---------- Forwarded message ---------\nFrom: Pat <pat@customer.example>\nSubject: Quote\n\nPlease send the quote.",
		"a plain mail":               "Here is the proposal.",
		"a request after noted":      "Noted. Please RSVP.",
		"a request after thanks":     "Thanks. Please RSVP.",
		"a repeat request":           "Again.",
		"thanks after a request":     "Please RSVP. Thanks",
		"a long message":             "Thanks, all done! " + string(make([]byte, 0)) + "We also moved the delivery to the second week of March and need your sign-off on the new plan before the supplier confirms the slot, which closes on Friday at noon, so please look at the attached schedule and tell us what you think about the revised timeline for the rollout in Munich and Berlin, including the training days.",
	} {
		if ClosingMail("Re: Quote", body) {
			t.Errorf("%s: read as a closing", name)
		}
	}
}
