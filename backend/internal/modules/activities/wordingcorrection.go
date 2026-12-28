// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	eventsapi "github.com/margince/margince/backend/internal/contracts/events"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/heldreason"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/values"
	"github.com/margince/margince/backend/internal/shared/ports/commsauthz"
)

// WordingCorrectionAuthority keeps decision changes in the message owner's transaction.
type WordingCorrectionAuthority interface {
	AuthorizeWordingCorrectionTx(context.Context, pgx.Tx, ids.UUID) error
	RecordWordingCorrectionTx(context.Context, pgx.Tx, ids.UUID, commsauthz.WordingCorrection) (commsauthz.WordingCorrectionReceipt, error)
}

// CorrectHeldWording preserves the envelope and the existing decision; the
// decision's owner checks and records the human's correction in this transaction.
func (s *Store) CorrectHeldWording(ctx context.Context, intent ids.UUID, in commsauthz.WordingCorrection, authority WordingCorrectionAuthority) (int64, error) {
	if err := auth.Require(ctx, "activity", principal.ActionUpdate); err != nil {
		return 0, err
	}
	if err := auth.Require(ctx, "activity", principal.ActionRead); err != nil {
		return 0, err
	}
	if authority == nil {
		return 0, apperrors.ErrInvalidArgument
	}
	if err := validateWordingCorrection(in); err != nil {
		return 0, err
	}
	markup, err := SanitizeOutboundHTML(in.HTMLBody)
	if err != nil {
		return 0, err
	}
	in.HTMLBody = markup
	var args []any
	arg := func(v any) int { args = append(args, v); return len(args) }
	own, err := ScheduledSendReadableSQL(ctx, "scheduled_send", arg)
	if err != nil {
		return 0, err
	}
	locate := fmt.Sprintf(`SELECT version, status, payload_version FROM scheduled_send WHERE id = $%d AND %s AND held_reason = ANY($%d) FOR UPDATE`,
		arg(intent), own, arg(heldreason.Reviewable()))
	var version int64
	err = s.tx(ctx, func(tx pgx.Tx) error {
		if err := authority.AuthorizeWordingCorrectionTx(ctx, tx, intent); err != nil {
			return err
		}
		var status string
		var shape int
		if err := tx.QueryRow(ctx, locate, args...).Scan(&version, &status, &shape); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return apperrors.ErrNotFound
			}
			return fmt.Errorf("scheduled send: reading the message for correction: %w", err)
		}
		if version != in.Version || status != ScheduledStatusHeld {
			return apperrors.ErrVersionSkew
		}
		if err := correctionFitsShape(in, markup, shape == payloadVersionChannel); err != nil {
			return err
		}
		receipt, err := authority.RecordWordingCorrectionTx(ctx, tx, intent, in)
		if err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `UPDATE scheduled_send
			SET payload=payload || jsonb_build_object('subject',@subject::text,'body',@body::text,'html_body',@html::text),
			version=version+1, updated_at=now() WHERE id=@id RETURNING version`, pgx.StrictNamedArgs{
			fieldSubject: in.Subject, fieldBody: in.Body, argHTML: markup, "id": intent,
		}).Scan(&version); err != nil {
			return fmt.Errorf("scheduled send: recording the wording correction: %w", err)
		}
		audit, err := storekit.AuditWithEvidence(ctx, tx, "update", "scheduled_send", intent,
			map[string]any{"wording_digest": receipt.BeforeDigest, fieldVersion: in.Version},
			map[string]any{"wording_digest": receipt.AfterDigest, fieldVersion: version},
			map[string]any{"instruction_id": receipt.InstructionID, "authorized_by": "activity.update"})
		if err != nil {
			return err
		}
		return storekit.EmitEvent(ctx, tx, audit, intent, eventsapi.InternalEventScheduledWordingCorrected{Version: version})
	})
	return version, err
}

func validateWordingCorrection(in commsauthz.WordingCorrection) error {
	if strings.TrimSpace(in.Body) == "" {
		return &RequiredFieldError{Field: fieldBody}
	}
	if in.Version < 1 {
		return apperrors.ErrInvalidArgument
	}
	if !in.MeaningUnchanged {
		return fmt.Errorf("confirm that only spelling or punctuation changed: %w", apperrors.ErrInvalidArgument)
	}
	if utf8.RuneCountInString(in.Subject) > maxDraftSubject {
		return &InvalidMailDraftError{Field: fieldSubject, Reason: "is too long"}
	}
	return nil
}

// correctionFitsShape holds a correction to the shape of the held message. A
// mail keeps a subject; a channel reply is text only, so it takes none.
func correctionFitsShape(in commsauthz.WordingCorrection, markup string, channel bool) error {
	if !channel {
		return RefuseBlankMail(in.Subject, in.Body)
	}
	if in.Subject != "" || markup != "" {
		return &values.ParseError{
			Field: fieldSubject, Code: "channel_reply_has_no_subject",
			Message: "a channel reply is text only; correct its body and leave the subject and markup empty",
		}
	}
	return nil
}
