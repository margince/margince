// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	activitiesapi "github.com/margince/margince/backend/internal/contracts/activities"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	eventsapi "github.com/margince/margince/backend/internal/contracts/events"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/systemtext"
	"github.com/margince/margince/backend/internal/shared/kernel/textlang"
)

const auditProposalStatus = "proposal_status"

type proposalRow struct {
	LinkRef    string
	ID         ids.UUID
	Host       ids.UserID
	Request    activitiesapi.MeetingProposalRequest
	Expires    time.Time
	Used       *time.Time
	Invitation *ids.UUID
}
type proposalLink struct {
	ID      ids.UUID  `json:"id"`
	URL     string    `json:"url"`
	Expires time.Time `json:"expires_at"`
}

// proposalLifetimeRefusal refuses a link with no usable lifetime: one that
// would be expired before a guest could open it. It is refused by name rather
// than by the column's own CHECK, so the host is told what to change.
func proposalLifetimeRefusal(created, expires time.Time) error {
	if expires.After(created) {
		return nil
	}
	return &SchedulingArgumentError{
		Field: optionsField, Code: "no_usable_lifetime",
		Message: "Offer a time far enough ahead that the link is still open when it arrives",
	}
}

// CreateProposal binds an expiring one-use link to a contact and optional times.
func (s *Store) CreateProposal(ctx context.Context, in activitiesapi.MeetingProposalRequest) (proposalLink, error) {
	host, err := schedulingHost(ctx)
	if err != nil {
		return proposalLink{}, err
	}
	// Read before the expiry is derived, and used for created_at below.
	//
	// The expiry can be an option's own start, and a host may set zero notice.
	// So a clock read after validation can land after a near-term option.
	created := s.now()
	expires, err := s.validateProposal(ctx, host, in)
	if err != nil {
		return proposalLink{}, err
	}
	if err := proposalLifetimeRefusal(created, expires); err != nil {
		return proposalLink{}, err
	}
	token, hash, err := storekit.MintToken()
	if err != nil {
		return proposalLink{}, err
	}
	ref, err := s.sealBookingLink(ctx, "proposal-", token)
	if err != nil {
		return proposalLink{}, err
	}
	var id ids.UUID
	err = s.tx(ctx, func(tx pgx.Tx) error {
		subject := fmt.Sprintf(systemtext.Copy("booking.proposed", textlang.English), in.Subject)
		row, _, err := s.LogActivityTx(ctx, tx, LogActivityInput{SystemText: &systemtext.Message{Subject: systemtext.Sentence("booking.proposed", systemtext.Text(in.Subject))}, Kind: "note", Subject: &subject, Body: &in.Description, Links: []ActivityLinkInput{{EntityType: linkEntityContact, EntityID: ids.UUID(in.ContactId)}}, Source: sourceManual})
		if err != nil {
			return err
		}
		id = ids.UUID(row.Id)
		// Read the clock again before writing. Sealing the link and logging the
		// activity take time, so a zero-notice option can clear the check above
		// and be gone by now. The row would still satisfy its CHECK, which
		// compares the expiry with the earlier created_at, while the link it
		// returns cannot be resolved. The caller's own error path deletes the
		// sealed link.
		if !expires.After(s.now()) {
			return &SchedulingArgumentError{
				Field:   optionsField,
				Code:    "no_usable_lifetime",
				Message: "Offer a time far enough ahead that the link is still open when it arrives",
			}
		}
		args := schedulingArgs{}
		// created_at comes from the one clock read above, not from the database
		// default. A row whose two timestamps come from two clocks can read as
		// expiring before it was created.
		values := []string{args.add(id), args.add(host), args.add(in), args.add(hash), args.add(expires), args.add(ref), args.add(created)}
		if _, err := tx.Exec(ctx, `INSERT INTO meeting_proposal(activity_id,host_user_id,request,token_hash,expires_at,link_ref,created_at) VALUES(`+strings.Join(values, ",")+`)`, args...); err != nil {
			return err
		}
		return auditProposal(ctx, tx, id, "created")
	})
	if err != nil {
		s.discardMeetingLink(ctx, err, ref)
		return proposalLink{}, err
	}
	return proposalLink{ID: id, URL: strings.TrimRight(s.publicBaseURL, "/") + "/#/book/proposal-" + token, Expires: expires}, err
}

// ResolveProposalToken rejects expired capabilities without revealing recipient details.
func (s *Store) ResolveProposalToken(ctx context.Context, token string) (ids.UUID, ids.UserID, error) {
	if len(token) != 43 {
		return ids.Nil, ids.UserID{}, apperrors.ErrNotFound
	}
	var id ids.UUID
	var host ids.UserID
	err := database.WithInfraTx(ctx, s.db.Pool(), func(tx pgx.Tx) error {
		args := schedulingArgs{}
		return tx.QueryRow(ctx, `SELECT p.activity_id,p.host_user_id FROM meeting_proposal p JOIN activity a ON a.id=p.activity_id WHERE p.token_hash=`+args.add(storekit.TokenHash(token))+` AND a.archived_at IS NULL AND p.expires_at>`+args.add(s.now()), args...).Scan(&id, &host)
	})
	if errors.Is(err, pgx.ErrNoRows) {
		err = apperrors.ErrNotFound
	}
	return id, host, err
}

func (s *Store) readProposal(ctx context.Context, id ids.UUID) (proposalRow, error) {
	var row proposalRow
	err := s.tx(ctx, func(tx pgx.Tx) error {
		args := schedulingArgs{}
		return tx.QueryRow(ctx, `SELECT activity_id,host_user_id,request,expires_at,used_at,invitation_id,link_ref FROM meeting_proposal WHERE activity_id=`+args.add(id), args...).Scan(&row.ID, &row.Host, &row.Request, &row.Expires, &row.Used, &row.Invitation, &row.LinkRef)
	})
	return row, err
}

func (s *Store) lockOpenProposal(ctx context.Context, tx pgx.Tx, id ids.UUID) error {
	args := schedulingArgs{}
	var usable bool
	err := tx.QueryRow(ctx, `SELECT used_at IS NULL AND expires_at>`+args.add(s.now())+` FROM meeting_proposal WHERE activity_id=`+args.add(id)+` FOR UPDATE`, args...).Scan(&usable)
	if errors.Is(err, pgx.ErrNoRows) {
		return apperrors.ErrNotFound
	}
	if err != nil {
		return err
	}
	if !usable {
		return apperrors.ErrConflict
	}
	return nil
}

func consumeProposal(ctx context.Context, tx pgx.Tx, id, invitation ids.UUID) error {
	args := schedulingArgs{}
	if _, err := tx.Exec(ctx, `UPDATE meeting_proposal SET used_at=now(),invitation_id=`+args.add(invitation)+` WHERE activity_id=`+args.add(id), args...); err != nil {
		return err
	}
	return auditProposal(ctx, tx, id, "used")
}

func auditProposal(ctx context.Context, tx pgx.Tx, id ids.UUID, status string) error {
	var audit ids.UUID
	var err error
	if status == "created" {
		audit, err = storekit.AuditEvent(ctx, tx, "create", "activity", id, map[string]any{auditProposalStatus: status})
	} else {
		audit, err = storekit.Audit(ctx, tx, "update", "activity", id, map[string]any{auditProposalStatus: "created"}, map[string]any{auditProposalStatus: status})
	}
	if err != nil {
		return err
	}
	return storekit.EmitEvent(ctx, tx, audit, id, eventsapi.InternalEventMeetingProposalUpdated{Status: status})
}

func (s *Store) validateProposalOptions(ctx context.Context, host ids.UserID, in activitiesapi.MeetingProposalRequest) (time.Time, error) {
	proposed := make([]slot, 0, len(in.Options))
	for _, option := range in.Options {
		candidate := slot{Start: option.Start, End: option.End}
		if overlapsAny(candidate, proposed) {
			return time.Time{}, errProposalTimesOverlap
		}
		proposed = append(proposed, candidate)
	}
	expires := s.now().Add(7 * 24 * time.Hour)
	var last time.Time
	for _, option := range in.Options {
		if option.End.Sub(option.Start) != time.Duration(in.DurationMinutes)*time.Minute {
			return time.Time{}, errAvailabilityDurationOutOfRange
		}
		if _, err := s.validateInvitationTime(ctx, host, option.Start, option.End); err != nil {
			return time.Time{}, err
		}
		if option.Start.After(last) {
			last = option.Start
		}
	}
	if !last.IsZero() && last.Before(expires) {
		expires = last
	}
	return expires, nil
}

// ProposalLink recovers a host's capability from the vault after a lost response.
func (s *Store) ProposalLink(ctx context.Context, id ids.UUID) (proposalLink, error) {
	if err := auth.Require(ctx, "activity", principal.ActionRead); err != nil {
		return proposalLink{}, err
	}
	if err := s.tx(ctx, func(tx pgx.Tx) error {
		_, err := readActivity(ctx, tx, ids.From[ids.ActivityKind](id), storekit.LiveOnly)
		return err
	}); err != nil {
		return proposalLink{}, err
	}
	row, err := s.readProposal(ctx, id)
	if err != nil {
		return proposalLink{}, err
	}
	host, err := schedulingHost(ctx)
	if err != nil {
		return proposalLink{}, err
	}
	if row.Host != host {
		return proposalLink{}, apperrors.ErrNotFound
	}
	link, err := s.openMeetingLink(ctx, row.LinkRef)
	return proposalLink{ID: row.ID, URL: link, Expires: row.Expires}, err
}

func (s *Store) validateProposal(ctx context.Context, host ids.UserID, in activitiesapi.MeetingProposalRequest) (time.Time, error) {
	if err := s.publicOriginUsable(); err != nil {
		return time.Time{}, err
	}
	if err := validateInvitation(activitiesapi.MeetingInvitationRequest{ContactId: in.ContactId, AttendeeEmail: in.AttendeeEmail, Subject: in.Subject, Description: in.Description, Location: in.Location}); err != nil {
		return time.Time{}, err
	}
	if in.DurationMinutes < 15 || in.DurationMinutes > 480 || len(in.Options) > 3 {
		return time.Time{}, errAvailabilityDurationOutOfRange
	}
	profile, err := s.hostSchedulingProfile(ctx, host)
	if err != nil {
		return time.Time{}, err
	}
	if s.calendar == nil {
		return time.Time{}, apperrors.ErrPermissionDenied
	}
	if err := s.checkCalendarConnected(ctx, host, string(profile.Provider)); err != nil {
		return time.Time{}, err
	}
	if err := s.calendar.CheckRecipient(ctx, host, ids.UUID(in.ContactId), string(in.AttendeeEmail)); err != nil {
		return time.Time{}, err
	}
	return s.validateProposalOptions(ctx, host, in)
}

// maxOpenProposals bounds the list a contact page shows; a host with more open
// links to one contact than this has stopped using them as proposals.
const maxOpenProposals = 20

type openProposal struct {
	view    activitiesapi.MeetingProposal
	linkRef string
}

// OpenProposals lists the acting host's links to one contact that a guest can
// still book through, newest first. Withdrawing one archives its activity. The
// list is read off the contact, so it needs the contact grant as well.
func (s *Store) OpenProposals(ctx context.Context, contact ids.UUID) ([]activitiesapi.MeetingProposal, error) {
	if err := auth.Require(ctx, "activity", principal.ActionRead); err != nil {
		return nil, err
	}
	if err := auth.Require(ctx, "contact", principal.ActionRead); err != nil {
		return nil, err
	}
	host, err := schedulingHost(ctx)
	if err != nil {
		return nil, err
	}
	var open []openProposal
	err = s.tx(ctx, func(tx pgx.Tx) error {
		if err := auth.EnsureVisibleExisting(ctx, tx, linkEntityContact, contact); err != nil {
			return err
		}
		var err error
		open, err = openProposalRows(ctx, tx, host, contact, s.now())
		return err
	})
	if err != nil {
		return nil, err
	}
	out := make([]activitiesapi.MeetingProposal, 0, len(open))
	for _, proposal := range open {
		if proposal.view.Url, err = s.openMeetingLink(ctx, proposal.linkRef); err != nil {
			return nil, err
		}
		out = append(out, proposal.view)
	}
	return out, nil
}

func openProposalRows(ctx context.Context, tx pgx.Tx, host ids.UserID, contact ids.UUID, now time.Time) ([]openProposal, error) {
	var args []any
	arg := func(v any) int { args = append(args, v); return len(args) }
	hostPos, contactPos, nowPos, limitPos := arg(host), arg(contact), arg(now), arg(maxOpenProposals)
	scope, err := auth.ActivityContentClause(ctx, "a", arg)
	if err != nil {
		return nil, err
	}
	// A proposal stored without options reads as an empty list, never null.
	rows, err := tx.Query(ctx, fmt.Sprintf(`SELECT p.activity_id, p.request->>'subject', (p.request->>'duration_minutes')::int,
		coalesce(nullif(p.request->'options', 'null'::jsonb), '[]'::jsonb), p.created_at, p.expires_at, p.link_ref
		FROM meeting_proposal p JOIN activity a ON a.id = p.activity_id
		WHERE p.host_user_id = $%d AND (p.request->>'contact_id')::uuid = $%d
		  AND p.used_at IS NULL AND p.expires_at > $%d AND a.archived_at IS NULL AND %s
		ORDER BY p.created_at DESC, p.activity_id DESC LIMIT $%d`, hostPos, contactPos, nowPos, scope, limitPos), args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (openProposal, error) {
		var proposal openProposal
		var id ids.UUID
		err := row.Scan(&id, &proposal.view.Subject, &proposal.view.DurationMinutes, &proposal.view.Options,
			&proposal.view.CreatedAt, &proposal.view.ExpiresAt, &proposal.linkRef)
		proposal.view.Id = commonapi.Id(id)
		return proposal, err
	})
}
