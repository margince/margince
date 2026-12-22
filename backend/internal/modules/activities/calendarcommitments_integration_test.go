// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package activities

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/datatask"
	"github.com/margince/margince/backend/internal/platform/mailcopy"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

func TestCalendarCommitmentsRepairPreservesHumanRepliesAndRenewals(t *testing.T) {
	t.Parallel()
	e := setupLoad(t)
	invite := seedCalendarMail(t, e, "REQUEST", "")
	reply := seedCalendarMailSaying(t, e, "REPLY", "", "I will send the offer.")
	rsvp := seedCalendarMailSaying(t, e, "REPLY", "", "Sam has accepted this invitation.")
	e.exec(t, `UPDATE activity SET subject=$2 WHERE id=$1`, rsvp, "Accepted: Review")
	reminder := seedCalendarMail(t, e, "", "")
	renewed := seedCalendarMail(t, e, "REQUEST", "")
	notice := mailcopy.For("en").MeetingMessage("Offer review", "", "", "https://example.test", requestInstant, requestInstant.Add(time.Hour))
	e.exec(t, `UPDATE activity SET subject=$2,body=$3 WHERE id=$1`, reminder, notice.Title, "From: sales@example.test\n\n"+notice.Text)
	now := requestInstant.Add(time.Hour)
	repair := CalendarCommitmentsDataTask(func() time.Time { return now })
	ctx := datatask.Acting(context.Background(), repair.ID)
	want := map[ids.UUID]bool{invite: false, rsvp: false, reminder: false, reply: true, renewed: true}
	err := database.WithTx(ctx, e.pool, func(tx pgx.Tx) error {
		for id := range want {
			decision := crmcontracts.CommitmentAdmission{
				Locator: "call", Summary: "Call the buyer", SourceQuote: "Offer review", CurrentWork: true,
				RuleVersion: CommitmentAdmissionVersion, Outcome: "task", EvaluatedAt: requestInstant,
				EvidenceIds: []crmcontracts.Id{crmcontracts.Id(id)},
				Meaning:     &crmcontracts.CommitmentMeaning{State: "open", DeadlinePrecision: "none"},
			}
			if id == renewed {
				decision.RenewedBy = new(crmcontracts.Id(reply))
				decision.RenewedAt = &requestInstant
			}
			if err := RecordCommitmentAdmissionTx(ctx, tx, ids.From[ids.ActivityKind](id), decision); err != nil {
				return err
			}
		}
		for _, expected := range []int{3, 0} {
			out, err := repair.Steps[0].Batch(ctx, tx, datatask.BatchIn{Limit: 20})
			if err != nil {
				return err
			}
			if out.Changed != expected || !out.Done {
				t.Errorf("repair changed %d, want %d; done=%t", out.Changed, expected, out.Done)
			}
		}
		for id, expected := range want {
			open, err := CommitmentStillOpenTx(ctx, tx, id, "call")
			if err != nil {
				return err
			}
			if open != expected {
				t.Errorf("%s open=%t, want %t", id, open, expected)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
