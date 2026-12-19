// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package compose

import (
	"fmt"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// A mail of ours whose own words only close the conversation owes nobody an
// answer. The badge, the follow-up lane and Contact 360 read the one answer
// stored when the mail was captured, so they agree on each body.
func TestAClosingMailOfOursEndsTheFollowUpOnEverySurface(t *testing.T) {
	t.Parallel()
	o := setupOwed(t)
	o.now = clocktest.Now(t)
	sent := o.now.Add(-3 * 24 * time.Hour)

	for i, c := range []struct {
		name, body string
		waiting    bool
	}{
		{"an English thank-you", "Thanks, all done!", false},
		{"a German confirmation", "Danke, ist erledigt.", false},
		{"a Vietnamese thank-you", "Cảm ơn bạn, đã xong rồi.", false},
		{"a greeting before the thanks", "Hi Pat, thanks, all good.", false},
		{"thanks above a four-line signature", "Thanks, all done!\n\nBest regards,\nLars Becker\nHead of Sales\nGradion GmbH, Berlin", false},
		{"thanks above a delimiter signature", "Danke, erledigt.\n--\nLars Becker\nHead of Sales\nGradion GmbH, Berlin\n+49 30 1234567", false},
		{"thanks with a question", "Thanks, could you send the quote?", true},
		{"thanks with a promise", "Thanks, I will send the quote tomorrow.", true},
		{"thanks then an update request", "Thanks.\nAny update on the PO.", true},
		{"done with a proposal to proceed", "Done, can we proceed.", true},
		{"a promise after a confirmation", "Great, will update Friday.", true},
		{"a request after a thanks line", "Thanks.\nMany thanks for confirming; please send the signed PO.", true},
		{"a German request", "Danke, bitte schick uns das Angebot.", true},
		{"a Vietnamese request", "Cảm ơn, vui lòng gửi báo giá.", true},
		{"a short forwarded mail", "Thanks.\n\n---------- Forwarded message ---------\nFrom: Pat <pat@customer.example>\nSubject: Quote\n\nPlease send the quote.", true},
		{"a mail that does not close", "Here is the proposal.", true},
	} {
		address := fmt.Sprintf("pat%d@customer.example", i)
		contact := o.customerContact(t, fmt.Sprintf("Pat Buyer %d", i), address)
		message := o.weWrite(t, owedMail{to: address, subject: fmt.Sprintf("Case %d", i), body: c.body, at: sent})

		want := crmcontracts.EmailSummaryMoveNone
		if c.waiting {
			want = crmcontracts.EmailSummaryMoveWaitingForThem
		}
		if got := o.followedUp(t, message); got != c.waiting {
			t.Errorf("%s: on the follow-up lane %v, want %v", c.name, got, c.waiting)
		}
		if got := o.move(t, message); got != want {
			t.Errorf("%s: badge move %q, want %q", c.name, got, want)
		}
		if got := o.awaitsNothingOnContact360(t, message, contact); got == c.waiting {
			t.Errorf("%s: Contact 360 says the mail awaits nothing: %v, want %v", c.name, got, !c.waiting)
		}
	}
}

// awaitsNothingOnContact360 is the answer Contact 360 reads before it raises an
// awaiting_reply or gone_quiet moment for the contact's latest mail.
func (o *owedEnv) awaitsNothingOnContact360(t *testing.T, message, contact ids.UUID) bool {
	t.Helper()
	var answered map[ids.UUID]bool
	if err := database.WithTx(o.reader(), o.e.Pool, func(tx pgx.Tx) error {
		var err error
		answered, err = activities.MailsAwaitingNothing(o.reader(), tx, []ids.UUID{message}, ids.From[ids.ContactKind](contact))
		return err
	}); err != nil {
		t.Fatalf("reading Contact 360's answer: %v", err)
	}
	return answered[message]
}

// Mail stored before the decision existed has none, so it keeps waiting.
func TestAMailWithNoStoredClosingAnswerKeepsWaiting(t *testing.T) {
	t.Parallel()
	o := setupOwed(t)
	o.now = clocktest.Now(t)
	o.customerContact(t, "Pat Buyer", "pat@customer.example")
	message := o.weWrite(t, owedMail{to: "pat@customer.example", subject: "Old", body: "Thanks, all done!", at: o.now.Add(-3 * 24 * time.Hour)})
	o.e.WsExec(t, `UPDATE activity SET closes_thread = NULL WHERE id = $1`, message)

	if !o.followedUp(t, message) || o.move(t, message) != crmcontracts.EmailSummaryMoveWaitingForThem {
		t.Fatal("a mail with no stored answer stopped waiting")
	}
}
