// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capture

// Google's meeting-notes mail: the notes Gemini writes and the list of a
// meeting's records. Both are about a meeting, not about the colleague who
// received them. So the mail is held to its participants and filed under no
// contact. The text of a Gemini mail goes to the activities module, which lands
// it as the transcript of the meeting the mail names.

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/correspondence"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

// actionMeetingNotesMailFault is the system_log action of a notes mail whose
// transcript could not be landed. The mail itself is still kept.
const actionMeetingNotesMailFault = "capture_meeting_notes_mail_fault"

// actionMeetingNotesMailUnmatched is the system_log action of a notes mail that
// named no single meeting. The mail stays held under no record, so this row is
// the only sign of why its notes reached no meeting.
const actionMeetingNotesMailUnmatched = "capture_meeting_notes_mail_unmatched"

// meetingNotesMailSenders are the Google senders whose mail is about a meeting.
// The calendar sender is left out: an invitation is not notes.
var meetingNotesMailSenders = []string{geminiNotesSender, meetingRecordsSender}

// MeetingNotesMail is a Gemini notes mail, for the meeting it names.
type MeetingNotesMail struct {
	// MessageID is the mail's own identity, which keys the transcript it becomes.
	MessageID string
	Owner     ids.UserID
	Subject   string
	SentAt    time.Time
	Text      string
}

// isMeetingNotesMail reports whether rec is authenticated Google mail about a
// meeting. The sender stamp is what makes the address count.
func isMeetingNotesMail(rec connector.NormalizedRecord) bool {
	fields, ok := rec.Fields.(ActivityFields)
	if !ok || fields.Kind != kindEmail || !recordIsGoogleMeetingMail(rec, fields) {
		return false
	}
	return slices.Contains(meetingNotesMailSenders, correspondence.Fold(rec.Counterparty.Email))
}

// withNotesMailHold marks the decision for a notes mail. It creates no record
// and files the mail under no contact. The mail stays with its participants
// however the sender is judged.
func withNotesMailHold(rec connector.NormalizedRecord, decision counterpartyDecision) counterpartyDecision {
	if isMeetingNotesMail(rec) {
		decision.create, decision.linkOnly, decision.notesMail = false, false, true
	}
	return decision
}

// landNotesMail hands a Gemini notes mail to the meeting it names. A fault rolls
// back to a savepoint and is logged, and the mail is kept.
func (s *Sink) landNotesMail(
	ctx context.Context, tx pgx.Tx, rec connector.NormalizedRecord, fields ActivityFields, decision counterpartyDecision,
) error {
	owner := actorUserID(ctx)
	// A notes mail that arrives before its meeting has synced stays held and is
	// not matched later. The reading needs the meeting's guests, and none are known.
	if !decision.notesMail || s.meetingNotes == nil || owner.IsZero() ||
		correspondence.Fold(rec.Counterparty.Email) != geminiNotesSender {
		return nil
	}
	if direct, err := deliveredDirectlyTx(ctx, tx, rec, fields); err != nil || !direct {
		return err
	}
	sp, err := tx.Begin(ctx)
	if err != nil {
		return fmt.Errorf("capture: opening the notes-mail savepoint: %w", err)
	}
	_, miss, landErr := s.meetingNotes.LandMailTx(ctx, sp, MeetingNotesMail{
		MessageID: rec.NaturalKey.SourceID, Owner: ids.From[ids.UserKind](owner),
		Subject: fields.Subject, SentAt: fields.OccurredAt, Text: notesText(fields.Body),
	})
	if landErr == nil {
		if err := sp.Commit(ctx); err != nil || miss == "" {
			return err
		}
		slog.InfoContext(ctx, "capture: a notes mail names no single meeting", "reason", miss)
		return s.logBreadcrumbTx(ctx, tx, actionMeetingNotesMailUnmatched, rec, miss)
	}
	if rbErr := sp.Rollback(ctx); rbErr != nil {
		return errors.Join(landErr, rbErr)
	}
	if storekit.IsLockCycle(landErr) {
		return landErr
	}
	return s.logBreadcrumbTx(ctx, tx, actionMeetingNotesMailFault, rec, landErr.Error())
}

// deliveredDirectlyTx reports whether Google addressed the mail to the mailbox
// owner itself. A forwarded copy, a list relay or a mail the owner only received
// as a copy proves nothing about the owner's own meetings.
func deliveredDirectlyTx(ctx context.Context, tx pgx.Tx, rec connector.NormalizedRecord, fields ActivityFields) (bool, error) {
	forwardedSubject := func(subject string) bool {
		folded := strings.ToLower(strings.TrimSpace(subject))
		return strings.HasPrefix(folded, "fwd:") || strings.HasPrefix(folded, "fw:")
	}
	if fields.Envelope == nil || rec.Forwarded != nil || fields.forwardedFrom != nil ||
		rec.SenderAuthentication.GroupRelayed || forwardedSubject(fields.Subject) {
		return false, nil
	}
	self, err := ownerIdentitiesTx(ctx, tx)
	if err != nil {
		return false, err
	}
	// Delivered-To names the address the owner's provider delivered to. When it
	// is not one the owner holds, the mail came through an alias or a forward.
	if rec.DeliveredTo != "" && !self.CoversAddressExactly(rec.DeliveredTo) {
		return false, nil
	}
	return slices.ContainsFunc(fields.Envelope.DirectRecipients, self.CoversAddressExactly), nil
}

// notesText is the body of a stored mail without the From and To lines the mail
// mapper puts above the text. The transcript carries the notes alone.
func notesText(body string) string {
	if !strings.HasPrefix(body, "From: ") {
		return body
	}
	_, text, found := strings.Cut(body, "\n\n")
	if !found {
		return ""
	}
	return text
}
