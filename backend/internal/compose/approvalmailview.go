// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/modules/agents"
	"github.com/margince/margince/backend/internal/modules/approvals"
	"github.com/margince/margince/backend/internal/modules/dealrooms"
	"github.com/margince/margince/backend/internal/modules/notices"
	"github.com/margince/margince/backend/internal/platform/mailcopy"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/textlang"
)

// approvalNoticeUse says who reads the refreshed notice. Only the single email
// reads an approval's facts. The digest is claimed once and not retried, so a
// failed read of them must not cost the seat all of it.
type approvalNoticeUse bool

const (
	forDigestLine  approvalNoticeUse = false
	forSingleEmail approvalNoticeUse = true
)

// refreshApprovalNotice re-reads the approval as the recipient. The notice's
// body stays the line the digest shows; the facts are what the single email
// adds.
func refreshApprovalNotice(
	ctx context.Context, pool *pgxpool.Pool, attempt notices.EmailAttempt, now time.Time, use approvalNoticeUse,
) (notices.EmailAttempt, approvalMailFacts, bool, error) {
	var facts approvalMailFacts
	if attempt.Notice.Kind == notices.KindRoomBuyerWrote {
		ok, err := dealrooms.NewStore(InstallationDB(pool)).CanReadDealRoom(ctx, attempt.Notice.Target.ID)
		return attempt, facts, ok, err
	}
	if attempt.TeamRequestPage != nil {
		refreshed, current, err := refreshTeamRequest(ctx, pool, attempt)
		return refreshed, facts, current, err
	}
	if attempt.ApprovalID == nil {
		if attempt.Notice.Kind == notices.KindApprovalPending {
			return attempt, facts, false, errors.New("approval notice has no decision reference")
		}
		return attempt, facts, true, nil
	}
	service := NewApprovalsService(InstallationDB(pool))
	approval, err := service.Get(ctx, *attempt.ApprovalID)
	if errors.Is(err, apperrors.ErrNotFound) || errors.Is(err, apperrors.ErrArchived) || errors.Is(err, apperrors.ErrPermissionDenied) {
		return attempt, facts, false, nil
	}
	if err != nil {
		return attempt, facts, false, err
	}
	if !approval.PendingAt(now) {
		return attempt, facts, false, nil
	}
	// The decider is in the conversation that staged it and sees it there. Their
	// approvals list and digest still carry it.
	if use == forSingleEmail && approval.StagedInItsDecidersSession() {
		return attempt, facts, false, nil
	}
	current, err := service.GetWire(ctx, *attempt.ApprovalID)
	if errors.Is(err, apperrors.ErrNotFound) || errors.Is(err, apperrors.ErrArchived) || errors.Is(err, apperrors.ErrPermissionDenied) {
		return attempt, facts, false, nil
	}
	if err != nil {
		return attempt, facts, false, err
	}
	if current.RequestedDeciderId == nil || ids.UUID(*current.RequestedDeciderId) != attempt.Recipient.UUID {
		return attempt, facts, false, nil
	}
	if approvals.PreviewRefusal(current.Preview) != nil && !awaitsWiderSight(current.Preview) {
		return attempt, facts, false, nil //nolint:nilerr // A refused preview suppresses mail; delivery itself has not failed.
	}
	return withApprovalWords(ctx, pool, attempt, current, approval.ExpiresAt, use)
}

// withApprovalWords writes the notice's subject and digest line for the
// recipient, and the facts its single email adds. A commitment has its own;
// any other approval says what its preview shows.
func withApprovalWords(
	ctx context.Context, pool *pgxpool.Pool, attempt notices.EmailAttempt, current commonapi.Approval, expires time.Time, use approvalNoticeUse,
) (notices.EmailAttempt, approvalMailFacts, bool, error) {
	var facts approvalMailFacts
	// A digest line is all its reader gets, so it keeps the values; the single
	// email lists them under the sentence.
	if line := digestOrSubjectLine(current, use); line != "" {
		attempt.Notice.Subject = line
	}
	if current.TargetLabel != nil {
		attempt.Notice.Body = mailcopy.OneLine(*current.TargetLabel)
	}
	words := recipientMailCopy(ctx, pool)
	local := func(at time.Time) time.Time { return recipientDeadline(ctx, pool, at) }
	switch {
	case use != forSingleEmail:
	case current.Kind == CommitmentTaskKind:
		var err error
		if facts, err = newApprovalPreviewReader(InstallationDB(pool)).commitmentMailFacts(ctx, current, words, local); err != nil {
			return attempt, facts, false, err
		}
	case current.Preview != nil:
		facts = changeMailFacts(current, words)
	}
	if !approvals.ExpiresNever(current.Kind) {
		facts.Deadline = words.MailDeadline + ": " + words.Instant(local(expires))
		attempt.Notice.Body += " · " + facts.Deadline
	}
	return attempt, facts, true, nil
}

// awaitsWiderSight is a preview the recipient cannot decide because its effect
// touches records they cannot open. The card tells them who must decide it, and
// so does the email, rather than leave the request unannounced.
func awaitsWiderSight(preview *commonapi.ApprovalPreview) bool {
	return preview != nil && preview.State == approvals.PreviewNeedsWiderSight
}

func mailNow(clock func() time.Time) time.Time {
	if clock != nil {
		return clock()
	}
	return time.Now()
}

// digestOrSubjectLine is the joined summary for a digest line and the sentence
// alone for the single email's subject.
func digestOrSubjectLine(approval commonapi.Approval, use approvalNoticeUse) string {
	if use == forSingleEmail {
		return approvalSentence(approval)
	}
	if display := approval.SystemDisplay; display != nil && display.Subject != nil {
		lines := []string{*display.Subject}
		lang := textlang.Lang(display.Locale)
		for _, field := range summaryMailLines(approval.SummaryParts, lang, nil) {
			lines = append(lines, field.Label+": "+field.Value)
		}
		if approval.SummaryParts != nil && approval.SummaryParts.MoreFields > 0 {
			lines = append(lines, fmt.Sprintf(agents.MoreFields(lang), approval.SummaryParts.MoreFields))
		}
		return strings.Join(lines, " · ")
	}
	if approval.Summary != nil {
		return *approval.Summary
	}
	return ""
}
