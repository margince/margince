// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build !integration

package compose

// What draftFollowUpReply does with each answer the address resolver can give.
//
// The fallback to the task proposal must cover exactly one case — this thread
// has no counterparty. An earlier cut treated EVERY error as that case, so a
// denied read or a database failure was reported as a successful nightly pass
// that chose the other proposal, and the draft was never retried.

import (
	"context"
	"errors"
	"slices"
	"testing"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/systemtext"
	"github.com/margince/margince/backend/internal/shared/kernel/textlang"
)

// addressStub answers ReplyAddress with whatever the case under test needs.
type addressStub struct {
	address string
	err     error
}

func (s addressStub) ReplyAddress(context.Context, ids.UUID) (string, error) {
	return s.address, s.err
}

func (s addressStub) ReplyName(context.Context, ids.UUID) (string, error) {
	return "", nil
}

func (s addressStub) DraftEmail(context.Context, ids.UUID, string) (string, string, error) {
	return "Re: something", "some words", nil
}

func TestOnlyAMissingCounterpartyFallsBackToTheTaskProposal(t *testing.T) {
	proposal := deals.FollowUpProposal{EvidenceActivityID: ids.From[ids.ActivityKind](ids.NewV7())}
	cases := []struct {
		name       string
		stub       addressStub
		wantDraft  bool
		wantFailed bool
	}{
		{
			name:      "a thread with a counterparty is drafted",
			stub:      addressStub{address: "anna@example.test"},
			wantDraft: true,
		},
		{
			name: "a thread carrying no address falls back",
			stub: addressStub{err: &activities.NoReplyAddressError{}},
		},
		{
			name: "an empty address with no error falls back",
			stub: addressStub{address: ""},
		},
		{
			name:       "a denied read is a failure, not a fallback",
			stub:       addressStub{err: apperrors.ErrPermissionDenied},
			wantFailed: true,
		},
		{
			name:       "a database failure is a failure, not a fallback",
			stub:       addressStub{err: errors.New("connection reset")},
			wantFailed: true,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, drafted, err := draftFollowUpReply(context.Background(), tc.stub, proposal)
			if tc.wantFailed {
				if err == nil {
					t.Fatal("the pass reported success — a real failure reported as a " +
						"fallback is a nightly run that hides it and never retries")
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected failure: %v", err)
			}
			if drafted != tc.wantDraft {
				t.Errorf("drafted = %v, want %v", drafted, tc.wantDraft)
			}
		})
	}
}

func TestADraftedReplyIsHeadedByWhomItAnswersAndShownInTheReadersLanguage(t *testing.T) {
	english := approvalSummaryByLang[textlang.English]
	headlines := map[string]bool{}
	for _, name := range []string{"Jonas Becker", "Anna Schmidt", "Tran Minh Duc", "Lena Hoffmann"} {
		headlines[draftedReplyHeadline(english, name, "Re: Pricing").parts.Sentence] = true
	}
	if len(headlines) != 4 {
		t.Fatalf("four replies to four contacts read as %d headlines: %v", len(headlines), headlines)
	}
	named := draftedReplyHeadline(english, "Jonas Becker", "Re: Pricing")
	wantFields := []commonapi.ApprovalSummaryField{{Field: "intent", Value: "No next step planned"}, {Field: "subject", Value: "Re: Pricing"}}
	if named.parts.Sentence != "Reply to Jonas Becker ready to send" || !slices.Equal(named.parts.Fields, wantFields) {
		t.Errorf("named reply reads %q with %v", named.parts.Sentence, named.parts.Fields)
	}
	unnamed := draftedReplyHeadline(english, "", "Re: Pricing")
	if unnamed.parts.Sentence != "Reply to “Re: Pricing” ready to send" || !slices.Equal(unnamed.parts.Fields, wantFields[:1]) {
		t.Errorf("a reply to an unreadable contact reads %q with %v", unnamed.parts.Sentence, unnamed.parts.Fields)
	}
	stored := draftedReplyHeadline(approvalSummaryByLang[textlang.German], "Jonas Becker", "Re: Pricing")
	bound, err := systemtext.Bind(&systemtext.Message{Subject: stored.sentence}, stored.parts.Sentence, "")
	if err != nil || bound == nil || bound.Subject == nil {
		t.Fatalf("the German headline %q does not bind to its descriptor: %v", stored.parts.Sentence, err)
	}
	if shown := bound.SubjectIn(stored.parts.Sentence, textlang.Vietnamese); shown != "Thư trả lời cho Jonas Becker đã sẵn sàng để gửi" {
		t.Errorf("a Vietnamese reader sees %q", shown)
	}
}

// nameStub answers ReplyName with whatever the case under test needs.
type nameStub struct {
	addressStub
	name string
	err  error
}

func (s nameStub) ReplyName(context.Context, ids.UUID) (string, error) {
	return s.name, s.err
}

func TestARecipientTheOwnerCanNoLongerReadLeavesTheReplyUnnamed(t *testing.T) {
	cases := []struct {
		name       string
		stub       nameStub
		want       string
		wantFailed bool
	}{
		{name: "a readable recipient is named", stub: nameStub{name: "Jonas Becker"}, want: "Jonas Becker"},
		{name: "a denied read leaves it unnamed", stub: nameStub{err: apperrors.ErrPermissionDenied}},
		{name: "a thread gone from sight leaves it unnamed", stub: nameStub{err: apperrors.ErrNotFound}},
		{name: "an archived thread leaves it unnamed", stub: nameStub{err: apperrors.ErrArchived}},
		{name: "a database failure fails the deal", stub: nameStub{err: errors.New("connection reset")}, wantFailed: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := replyRecipientName(context.Background(), tc.stub, ids.NewV7())
			if tc.wantFailed != (err != nil) {
				t.Fatalf("err = %v, want failed %v", err, tc.wantFailed)
			}
			if got != tc.want {
				t.Errorf("named %q, want %q", got, tc.want)
			}
		})
	}
}
