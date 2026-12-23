// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package momentaction

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

type claimsOnTasks struct {
	claims []contacts.TaskClaim
	err    error
}

func (c claimsOnTasks) ClaimsOnOrChasedByTasks(context.Context, []ids.UUID) ([]contacts.TaskClaim, error) {
	return c.claims, c.err
}

func claimOn(task, contact ids.UUID, status string) contacts.TaskClaim {
	return contacts.TaskClaim{Contact: contact, Task: &task, Status: status}
}

func TestOnlyAPromiseTaskReadFromAMessageIsACandidateWithItsOpenRecipients(t *testing.T) {
	promise, unsourced, hand, source := ids.NewV7(), ids.NewV7(), ids.NewV7(), ids.NewV7()
	open, settled, cc := ids.NewV7(), ids.NewV7(), ids.NewV7()
	claims := claimsOnTasks{claims: []contacts.TaskClaim{
		claimOn(promise, open, "open"), claimOn(promise, settled, "done"), claimOn(hand, cc, "open"),
	}}
	got, err := DoneCandidates(context.Background(), claims, []PromiseTask{
		{ID: promise, System: activities.CommitmentTaskSource, Source: &source},
		{ID: unsourced, System: activities.CommitmentTaskSource},
		{ID: hand, Source: &source},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].TaskID != promise || got[0].SourceActivityID != source || !slices.Equal(got[0].Recipients, []ids.UUID{open}) {
		t.Fatalf("candidates = %+v, want the promise task with its one open recipient", got)
	}
}

func TestAFollowUpAsksAboutTheCustomerWhosePromiseItChases(t *testing.T) {
	followUp, source, customer, kept := ids.NewV7(), ids.NewV7(), ids.NewV7(), ids.NewV7()
	open, done := claimOn(followUp, customer, "open"), claimOn(followUp, kept, "done")
	open.Chased, done.Chased = true, true
	claims := claimsOnTasks{claims: []contacts.TaskClaim{open, done}}
	got, err := DoneCandidates(context.Background(), claims, []PromiseTask{
		{ID: followUp, System: activities.CommitmentTaskSource, Source: &source},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].TaskID != followUp || !slices.Equal(got[0].Recipients, []ids.UUID{customer}) {
		t.Fatalf("candidates = %+v, want the follow-up asked about the customer whose promise is open", got)
	}
}

func TestAReaderWhoMayNotReadTheRecipientsHasNoCandidates(t *testing.T) {
	source := ids.NewV7()
	got, err := DoneCandidates(context.Background(), claimsOnTasks{err: apperrors.ErrPermissionDenied},
		[]PromiseTask{{ID: ids.NewV7(), System: activities.CommitmentTaskSource, Source: &source}})
	if err != nil || len(got) != 0 {
		t.Fatalf("candidates = %+v, %v; want none and no error", got, err)
	}
}

func TestNotYetHoldsForEveryRecipientOfTheSameSend(t *testing.T) {
	task := DoneCandidate{TaskID: ids.NewV7()}
	a, b := ids.NewV7(), ids.NewV7()
	bases := []activities.PromiseBasis{{PromiseID: a, RecipientContactID: ids.NewV7()}, {PromiseID: b, RecipientContactID: ids.NewV7()}}
	owners := map[ids.UUID]DoneCandidate{a: task, b: task}
	sent := activities.PromiseFollowUp{EmailID: ids.NewV7(), At: time.Date(2026, 6, 1, 8, 0, 0, 0, time.UTC)}
	replies := map[ids.UUID]activities.PromiseFollowUp{a: sent, b: sent}
	first := askTasks(t.Context(), bases[:1], owners, replies, nil)[task.TaskID]
	if first.Contact != bases[0].RecipientContactID {
		t.Fatal("wrong recipient")
	}
	held := map[DoneSetAside]bool{{Contact: first.Contact, Key: first.Key, Fingerprint: first.Fingerprint}: true}
	for range 2 {
		if len(askTasks(t.Context(), bases, owners, replies, held)) != 0 {
			t.Fatal("another recipient overrode Not yet")
		}
		slices.Reverse(bases)
	}
	sent.At = sent.At.Add(time.Hour)
	replies[b] = sent
	if next := askTasks(t.Context(), bases, owners, replies, held)[task.TaskID]; next.Contact != bases[1].RecipientContactID || next.Sent.At != sent.At {
		t.Fatalf("newer send missing: %+v", next)
	}
}
