// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	publicapi "github.com/margince/margince/backend/internal/contracts/public"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

type invitationIntent struct {
	ProposalID ids.UUID
	Public     *publicBookingIntent
	// DescriptionFromBooker keeps what an anonymous booker typed on the meeting
	// record and out of the invitation, whose address is only what they typed.
	// The door sets it because Public is nil whenever a request carries no key.
	DescriptionFromBooker bool
	// Lead is the live lead a public booking lands on when no contact holds
	// the booker's address. The meeting is filed on it instead of a contact.
	Lead ids.LeadID
	// Team is the members of a team booking link, each invited and each
	// holding the booked time beside the host.
	Team []teamCalendar
	// Page is the booking page the public door booked through, Nil for the
	// host's personal page.
	Page ids.UUID
}
type publicBookingIntent struct {
	KeyHash   string           `json:"key_hash"`
	Digest    string           `json:"digest"`
	Marketing MarketingOutcome `json:"marketing"`
}

// The browser's random request key is a recovery capability; only its hash is stored.
//
//nolint:nilnil // Old callers without a key request no recovery capability.
func publicBookingRequestIntent(r *http.Request, slug string, body publicapi.BookPublicMeetingJSONRequestBody) (*publicBookingIntent, error) {
	key := r.Header.Get("Idempotency-Key")
	if key == "" {
		return nil, nil
	}
	id, err := ids.Parse(key)
	if err != nil || id[6]>>4 != 4 || id[8]>>6 != 2 {
		return nil, &publicBookingKeyError{}
	}
	encoded, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}
	sum, digest := sha256.Sum256([]byte(slug+"\x00"+key)), sha256.Sum256(encoded)
	return &publicBookingIntent{KeyHash: hex.EncodeToString(sum[:]), Digest: hex.EncodeToString(digest[:])}, nil
}

//nolint:nilnil // A missing intent is a fresh booking, not a missing public resource.
func (s *Store) recoverPublicBooking(ctx context.Context, host ids.UserID, intent *publicBookingIntent) (*commonapi.MeetingInvitation, error) {
	if intent == nil {
		return nil, nil
	}
	var row invitationRow
	err := s.tx(ctx, func(tx pgx.Tx) error {
		args := schedulingArgs{}
		var id ids.UUID
		var created time.Time
		err := tx.QueryRow(ctx, `SELECT activity_id,created_at FROM meeting_invitation WHERE host_user_id=`+args.add(host)+` AND public_intent->>'key_hash'=`+args.add(intent.KeyHash), args...).Scan(&id, &created)
		if err != nil {
			return err
		}
		if !created.Add(24 * time.Hour).After(s.now()) {
			return apperrors.ErrConflict
		}
		row, err = readInvitation(ctx, tx, id, false)
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if row.PublicIntent == nil || row.PublicIntent.Digest != intent.Digest {
		return nil, apperrors.ErrConflict
	}
	out, err := s.recoverProposalInvitation(ctx, proposalRow{Host: host, Invitation: &row.ID})
	if err != nil {
		return nil, err
	}
	intent.Marketing = row.PublicIntent.Marketing
	return &out, nil
}

func admitPublicBookingIntent(ctx context.Context, tx pgx.Tx, intent *publicBookingIntent) error {
	if intent == nil {
		return nil
	}
	args := schedulingArgs{}
	var exists bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM meeting_invitation WHERE public_intent->>'key_hash'=`+args.add(intent.KeyHash)+`)`, args...).Scan(&exists); err != nil {
		return err
	}
	if exists {
		return apperrors.ErrConflict
	}
	return nil
}

type publicBookingKeyError struct{}

func (*publicBookingKeyError) Error() string {
	return "Use a fresh random UUID in Idempotency-Key for each booking request"
}

func (e *publicBookingKeyError) MessageFault() (string, string) {
	return "invalid_idempotency_key", e.Error()
}

// pausedBookingBodyLimit bounds what a paused page reads before it refuses.
const pausedBookingBodyLimit = 1 << 16

// answerPausedBooking answers a booking on a paused page as an unknown slug
// is answered. The one exception is a retry of a booking the page already
// took: that caller holds its own key and already knows the page.
func (h Handlers) answerPausedBooking(w http.ResponseWriter, r *http.Request, page BookingPage, slug string) {
	if retried, intent := h.pausedRetry(r, w, page, slug); retried != nil {
		writePublicInvitation(w, *retried, intent.Marketing)
		return
	}
	httperr.Write(w, r, apperrors.ErrNotFound)
}

// pausedRetry is the booking a paused page already took for this request's
// key, or nil. Nothing it finds wrong is answered: a paused page says nothing.
func (h Handlers) pausedRetry(r *http.Request, w http.ResponseWriter, page BookingPage, slug string) (*commonapi.MeetingInvitation, *publicBookingIntent) {
	var req publicapi.BookPublicMeetingJSONRequestBody
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, pausedBookingBodyLimit)).Decode(&req) != nil {
		return nil, nil
	}
	intent, err := publicBookingRequestIntent(r, slug, req)
	if err != nil {
		return nil, nil
	}
	recovered, err := h.store.recoverPublicBooking(r.Context(), page.HostUserID, intent)
	if err != nil {
		slog.WarnContext(r.Context(), "booking: a retry on a paused page could not be recovered", "err", err)
		return nil, nil
	}
	return recovered, intent
}
