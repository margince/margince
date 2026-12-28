// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package dealverdict

import (
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/modules/deals"
)

func TestOnlyTheBuyersDecisionDayCanConfirmTheForecast(t *testing.T) {
	t.Parallel()
	const day = "2027-01-29"
	const signing = "We will sign on 2027-01-29."
	for _, tc := range []struct {
		name, body string
		accept     bool
	}{
		{"signing", signing, true},
		{"greeting", "Hi Anna,\n\n" + signing + "\nBest regards,\nAlex", true},
		{"start month", "Our board meets in January, so we will sign on 29 January 2027 and start in February.", true},
		{"contraction", "We'll sign on 29 January 2027.", true},
		{"planned", "We plan to sign on 29 January 2027.", false},
		{"no budget", "No approval yet. " + signing, false},
		{"contraction negated", "The budget isn’t approved. " + signing, false},
		{"cannot", "We cannot commit. " + signing, false},
		{"German negation", "Keine Freigabe. Wir entscheiden am 29. Januar 2027.", false},
		{"German exception", "Ohne Garantie. Wir entscheiden am 29. Januar 2027.", false},
		{"prior condition", "Nothing is approved yet. " + signing, false},
		{"prior condition German", "Noch nicht sicher. Wir entscheiden am 29. Januar 2027.", false},
		{"prior condition Vietnamese", "Chưa chắc. Chúng tôi sẽ ký hợp đồng vào ngày 29 tháng 1 năm 2027.", false},
		{"long signature", signing + "\nRegards,\nAlex\nPurchasing Manager\nAcme GmbH", false},
		{"approval", signing + " This is not confirmed yet.", false},
		{"pending", "We will sign on 2027-01-29; subject to board approval.", false},
		{"board", "Our board will decide on 29 January 2027.", true},
		{"US", "We will make our final decision on January 29, 2027.", true},
		{"German", "Wir unterschreiben am 29.01.2027.", true},
		{"German words", "Wir entscheiden am 29. Januar 2027.", true},
		{"Vietnamese", "Chúng tôi sẽ ký hợp đồng vào ngày 29 tháng 1 năm 2027.", true},
		{"different milestones", "We submit on 2027-01-20. We sign on 2027-01-29.", true},
		{"proposal", "We plan to submit the proposal by 29 January 2027.", false},
		{"deadline", "Please send the quote by 2027-01-29.", false},
		{"go live", "We launch on 2027-01-29.", false},
		{"start", "Project start on 2027-01-29.", false},
		{"extension", "Our existing contract ends on 2027-01-29.", false},
		{"meeting", "We meet on 2027-01-29 to discuss signing.", false},
		{"two events", "We sign on 2027-02-23. Proposal due 2027-01-29.", false},
		{"exact day matters", "We will sign on 12 January 2027.", false},
		{"month only", "We will sign in January 2027.", false},
		{"quarter only", "We will decide in Q1 2027.", false},
		{"tentative", "We might sign on 2027-01-29.", false},
		{"conditional", "If funding arrives, we will sign on 2027-01-29.", false},
		{"conditional suffix", "We will sign on 2027-01-29 if our board approves.", false},
		{"question", "We sign on 2027-01-29?", false},
		{"negated", "We will not sign on 2027-01-29.", false},
		{"two commitments", "We sign on 2027-01-29. We sign on 2027-02-04.", false},
		{"two choices", "We sign on 2027-01-29 or 2027-02-03.", false},
		{"quoted history", "No decision yet.\n> " + signing, false},
		{"forwarded suggestion", "You wrote: We will sign on 2027-01-29.", false},
		{"unrelated document", "We sign the NDA on 2027-01-29.", false},
		{"no year", "We sign on 29 January.", false},
		{"German deadline", "Bitte senden Sie das Angebot bis zum 29.01.2027.", false},
		{"German condition", "Wir unterschreiben am 29.01.2027, falls der Vorstand zustimmt.", false},
		{"Vietnamese deadline", "Vui lòng gửi báo giá trước ngày 2027-01-29.", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in := guardInput()
			in.Activities[0].Body = tc.body
			got, err := Decide(in, guardState(), Payload{Actions: []Action{dateAction(day)}}, nil)
			if err != nil || len(got) != 1 || (got[0].Change != nil) != tc.accept {
				t.Fatalf("decision=%+v err=%v want apply=%v", got, err, tc.accept)
			}
		})
	}
}

func TestCloseDateCannotBorrowAuthorityFromAnotherSource(t *testing.T) {
	t.Parallel()
	for _, variant := range []string{"note", "outbound", "own copy", "subject", "unverified", "skew", "tie", "truncated", "retraction", "replaced", "newer unrelated citation", "late import"} {
		t.Run(variant, func(t *testing.T) {
			in, state, a := guardInput(), guardState(), dateAction("2027-01-29")
			source := &in.Activities[0]
			source.Body = "We will sign on 2027-01-29."
			want := DroppedDateNotStated
			switch variant {
			case "retraction", "replaced":
				reply := "On hold."
				if variant == "replaced" {
					reply = "We sign on 2027-03-01."
				}
				in.Activities = append(in.Activities, Activity{ID: "reply", Kind: "email", Direction: "inbound", ArrivedAt: today, OccurredAt: today, Body: reply})
			case "skew", "tie":
				reply := *source
				reply.ID, reply.Body = "withdrawn", "Please hold."
				if variant == "skew" {
					reply.OccurredAt = source.OccurredAt.Add(-time.Hour)
					reply.ArrivedAt = today
				}
				in.Activities = append(in.Activities, reply)
			case "unverified":
				source.AuthenticatedInbound = false
			case "truncated":
				source.BodyTruncated = true
			case "note":
				source.Kind = "note"
			case "outbound":
				source.Direction = "outbound"
			case "own copy":
				source.FromOurSide = true
			case "subject":
				source.Subject, source.Body = source.Body, "No."
			case "newer unrelated citation", "late import":
				state.HumanEditedAt = map[string]time.Time{deals.VerdictCloseDateCorrection: today.AddDate(0, 0, -2)}
				if variant == "late import" {
					want = DroppedHumanEdit
					source.ArrivedAt = today
				} else {
					in.Activities = append(in.Activities, Activity{ID: "later", Kind: "email", Direction: "inbound", ArrivedAt: today, OccurredAt: today, Body: "Thanks"})
					a.Cited = append(a.Cited, "later")
				}
			}
			got, err := Decide(in, state, Payload{Actions: []Action{a}}, nil)
			if err != nil || len(got) != 1 || got[0].Change != nil || got[0].Outcome != want {
				t.Fatalf("decision=%+v err=%v", got, err)
			}
		})
	}
}

func TestOurAcknowledgmentLeavesTheBuyerCommitmentCurrent(t *testing.T) {
	t.Parallel()
	in := guardInput()
	in.Activities = append(in.Activities, Activity{ID: "ours", Direction: "outbound", Kind: "email", OccurredAt: today, ArrivedAt: today, Body: "Thank you."})
	got, err := Decide(in, guardState(), Payload{Actions: []Action{dateAction("2027-03-15")}}, nil)
	if err != nil || len(got) != 1 || got[0].Change == nil {
		t.Fatalf("decision=%+v err=%v", got, err)
	}
}
