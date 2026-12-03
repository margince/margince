// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package dealrooms

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	openapi_types "github.com/oapi-codegen/runtime/types"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/workforce"
)

// CreateRoomInput opens a room on a deal.
type CreateRoomInput struct {
	DealID         ids.DealID
	Title          string
	WelcomeMessage *string
	StewardUserID  *ids.UserID
	ExpiresAt      *time.Time
	Source         string
	SourceRoomID   *ids.DealRoomID
	// WelcomeCleared is a welcome message the caller sent as null: a copy
	// then takes none, rather than the source's.
	WelcomeCleared bool
}

// UpdateRoomInput edits a room's working copy. Every field is optional; a nil
// pointer leaves the column unchanged.
type UpdateRoomInput struct {
	Title          *string
	WelcomeMessage **string
	StewardUserID  **ids.UserID
	IfVersion      *int64
}

// CreateRoom opens a Deal Room on a deal.
func (s *Store) CreateRoom(ctx context.Context, in CreateRoomInput) (crmcontracts.DealRoom, error) {
	if err := auth.Require(ctx, roomObject, principal.ActionCreate); err != nil {
		return crmcontracts.DealRoom{}, err
	}
	by, err := storekit.CapturedBy(ctx)
	if err != nil {
		return crmcontracts.DealRoom{}, err
	}
	if in.SourceRoomID != nil {
		return s.copyRoom(ctx, in, by)
	}

	var out crmcontracts.DealRoom
	err = s.tx(ctx, func(tx pgx.Tx) error {
		var err error
		out, err = createRoomTx(ctx, tx, in, by)
		return err
	})
	return out, err
}

func createRoomTx(ctx context.Context, tx pgx.Tx, in CreateRoomInput, by string) (crmcontracts.DealRoom, error) {
	// Opening a room on a deal is a write against that deal's buyer-facing
	// surface, so the caller needs write authority on the deal — seeing it is
	// not enough to start showing it to an outside party.
	// The deal row is held too, so a merge that retires the deal cannot slip in
	// between this check and the room's insert.
	if err := auth.HoldWritableLive(ctx, tx, dealTable, in.DealID.UUID); err != nil {
		return crmcontracts.DealRoom{}, err
	}

	steward, hasSteward, err := resolveSteward(ctx, tx, in)
	if err != nil {
		return crmcontracts.DealRoom{}, err
	}
	var stewardArg *ids.UserID
	if hasSteward {
		stewardArg = &steward
	}

	// created_at defaults to this transaction's now(), the bound an expiry must clear.
	now, err := transactionNow(ctx, tx)
	if err != nil {
		return crmcontracts.DealRoom{}, err
	}
	expiresAt := storedExpiry(in.ExpiresAt, nil, now, now)

	id := ids.New[ids.DealRoomKind]()
	_, err = tx.Exec(ctx,
		// A room is LIVE from creation. There is no publish step to promote it
		// out of draft any more: the invitation is what decides who reads it,
		// and a room nobody has been invited to is already private.
		`INSERT INTO deal_room (id, deal_id, title, welcome_message, steward_user_id,
		                        expires_at, state, source, captured_by)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)`,
		id, in.DealID, in.Title, in.WelcomeMessage, stewardArg, expiresAt, stateLive, in.Source, by)
	if err != nil {
		if isOneOpenRoomClash(err) {
			return crmcontracts.DealRoom{}, errRoomAlreadyOpen
		}
		if storekit.IsForeignKeyViolation(err) {
			return crmcontracts.DealRoom{}, apperrors.ErrNotFound
		}
		return crmcontracts.DealRoom{}, fmt.Errorf("insert deal room: %w", err)
	}

	created := map[string]any{"deal_id": in.DealID.UUID, columnTitle: in.Title, "state": stateLive}
	if in.SourceRoomID != nil {
		created["copied_from_room_id"] = in.SourceRoomID.UUID
	}
	auditID, err := storekit.Audit(ctx, tx, "create", roomObject, id.UUID, nil, created)
	if err != nil {
		return crmcontracts.DealRoom{}, fmt.Errorf("audit deal room create: %w", err)
	}
	opened := crmcontracts.PublicEventDealRoomOpened{
		DealId: openapi_types.UUID(in.DealID.UUID),
		Title:  in.Title,
	}
	if hasSteward {
		u := openapi_types.UUID(steward.UUID)
		opened.StewardUserId = &u
	}
	if err := storekit.EmitEvent(ctx, tx, auditID, id.UUID, opened); err != nil {
		return crmcontracts.DealRoom{}, fmt.Errorf("emit deal_room.opened: %w", err)
	}
	return readRoom(ctx, tx, id)
}

// resolveSteward settles who a buyer is pointed at for help: the caller's
// choice when they made one, otherwise the deal's owner.
//
// An explicitly named steward is checked for existence rather than trusted —
// an unknown id would otherwise land as a foreign-key violation reported as
// "deal not found", which sends the caller looking in the wrong place.
//
// The second return says whether a steward was found at all, so an unowned deal
// reads as "no steward" rather than as a nil that a caller might take for a
// failure. The room is still created: a room without a steward is a real state
// the schema admits (the column is nullable and a deleted user nulls it), and
// it is repaired by transferring one rather than by refusing to open the room.
//
// ELIGIBLE means live AND active, not merely un-archived. A deactivated seat is
// worse than no steward: the room LOOKS staffed, so a buyer waits on somebody
// who cannot answer and nobody is prompted to transfer it. Absence is at least
// visible.
//
// The two paths answer a deactivated seat differently, and the difference is
// whose mistake it is. A steward the caller NAMED is refused — they chose a
// contact who cannot act, and telling them so is what lets them choose again.
// A deal OWNER who has been deactivated is not a mistake anybody made in this
// request, so it reads as no steward and the room opens without one; refusing
// there would block opening a room over a staffing change, which is the outcome
// this function's own doc rejects.
func resolveSteward(ctx context.Context, tx pgx.Tx, in CreateRoomInput) (ids.UserID, bool, error) {
	if in.StewardUserID != nil {
		if err := requireEligibleSteward(ctx, tx, *in.StewardUserID); err != nil {
			return ids.UserID{}, false, err
		}
		return *in.StewardUserID, true, nil
	}

	var owner *ids.UUID
	if err := tx.QueryRow(ctx, `SELECT owner_id FROM deal WHERE id = $1`, in.DealID).Scan(&owner); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ids.UserID{}, false, apperrors.ErrNotFound
		}
		return ids.UserID{}, false, fmt.Errorf("read deal owner for steward: %w", err)
	}
	if owner == nil {
		return ids.UserID{}, false, nil
	}
	ownerID := ids.From[ids.UserKind](*owner)
	eligible, err := stewardIsEligible(ctx, tx, ownerID)
	if err != nil {
		return ids.UserID{}, false, err
	}
	if !eligible {
		return ids.UserID{}, false, nil
	}
	return ownerID, true, nil
}

// requireEligibleSteward refuses a steward the caller named who cannot be
// pointed a buyer at. Create and edit both ask it.
func requireEligibleSteward(ctx context.Context, tx pgx.Tx, user ids.UserID) error {
	eligible, err := stewardIsEligible(ctx, tx, user)
	if err != nil {
		return err
	}
	if !eligible {
		return errStewardUnknown
	}
	return nil
}

// stewardIsEligible reports whether a seat can actually be pointed a buyer at.
//
// Both halves, and neither implies the other: `archived_at` retires the record,
// `status` retires the contact's access. A seat deactivated but not archived is
// the ordinary shape of somebody who has left. A steward is a named human, so an
// agent seat is refused too. FOR SHARE holds a concurrent deactivation until this
// write commits.
func stewardIsEligible(ctx context.Context, tx pgx.Tx, user ids.UserID) (bool, error) {
	var eligible bool
	err := tx.QueryRow(ctx,
		`SELECT true FROM app_user
		  WHERE id = $1 AND `+workforce.LiveHumanSQL("")+`
		  FOR SHARE`,
		user).Scan(&eligible)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("check steward: %w", err)
	}
	return eligible, nil
}

// UpdateRoom edits the room's title and welcome message — the words a buyer
// reads at the top of the page, and reads AS SOON AS they are saved.
//
// The write reaches every invited buyer at once. Anything an outside party
// reads is the user's to say, or their agent's, never passportless work's.
func (s *Store) UpdateRoom(ctx context.Context, id ids.DealRoomID, in UpdateRoomInput) (crmcontracts.DealRoom, error) {
	if err := auth.Require(ctx, roomObject, principal.ActionUpdate); err != nil {
		return crmcontracts.DealRoom{}, err
	}
	if err := auth.RequireHumanOrItsAgent(ctx); err != nil {
		return crmcontracts.DealRoom{}, err
	}
	var out crmcontracts.DealRoom
	err := s.tx(ctx, func(tx pgx.Tx) error {
		if err := refuseArchivedRoom(ctx, tx, id); err != nil {
			return err
		}
		if _, err := storekit.LockRow(ctx, tx, roomObject, id.UUID, storekit.LiveOnly); err != nil {
			return err
		}
		current, err := readRoom(ctx, tx, id)
		if err != nil {
			return err
		}
		if err := ensureDealWritable(ctx, tx, current); err != nil {
			return err
		}
		if !acceptsContent(string(current.State)) {
			return notEditable(string(current.State))
		}
		if next := namedSteward(current, in); next != nil {
			if err := requireEligibleSteward(ctx, tx, *next); err != nil {
				return err
			}
		}
		p := buildRoomPatch(current, in)
		if p.Empty() {
			if err := storekit.EnsureIfMatch(ctx, tx, roomObject, id.UUID, in.IfVersion); err != nil {
				return err
			}
			out = current
			return nil
		}
		if err := p.ApplyGuarded(ctx, tx, roomObject, id.UUID, in.IfVersion); err != nil {
			return fmt.Errorf("apply deal room patch: %w", err)
		}
		auditID, err := storekit.Audit(ctx, tx, "update", roomObject, id.UUID, p.Before(), p.After())
		if err != nil {
			return fmt.Errorf("audit deal room update: %w", err)
		}
		updated := crmcontracts.PublicEventDealRoomUpdated{
			DealId:        current.DealId,
			ChangedFields: changedFields(p),
		}
		if err := storekit.EmitEvent(ctx, tx, auditID, id.UUID, updated); err != nil {
			return fmt.Errorf("emit deal_room.updated: %w", err)
		}
		out, err = readRoom(ctx, tx, id)
		return err
	})
	return out, err
}

// namedSteward returns the steward an edit sets to somebody other than the
// standing one, or nil. Repeating the standing steward is not checked, so
// saving a title is not refused because that steward has left since.
func namedSteward(current crmcontracts.DealRoom, in UpdateRoomInput) *ids.UserID {
	if in.StewardUserID == nil || *in.StewardUserID == nil {
		return nil
	}
	next := *in.StewardUserID
	if current.StewardUserId != nil && current.StewardUserId.String() == next.String() {
		return nil
	}
	return next
}

func buildRoomPatch(current crmcontracts.DealRoom, in UpdateRoomInput) *storekit.Patch {
	p := storekit.NewPatch()
	if in.Title != nil {
		p.Set(columnTitle, current.Title, *in.Title)
	}
	if in.WelcomeMessage != nil {
		p.Set("welcome_message", current.WelcomeMessage, *in.WelcomeMessage)
	}
	if in.StewardUserID != nil {
		p.Set("steward_user_id", current.StewardUserId, *in.StewardUserID)
	}
	return p
}

// SetExpiry moves — or removes — the moment a buyer loses access.
//
// Widening the window in which an outside party reads the deal's material is
// the user's act, or their agent's for them, never automatic work's.
//
// A nil expiry removes the bound. A past instant takes effect at once, which
// cuts access short without ending the room. One at or before creation is
// stored as the time of the call; a standing expiry already passed is kept.
func (s *Store) SetExpiry(ctx context.Context, id ids.DealRoomID, expiresAt *time.Time, ifVersion *int64) (crmcontracts.DealRoom, error) {
	if err := auth.Require(ctx, roomObject, principal.ActionUpdate); err != nil {
		return crmcontracts.DealRoom{}, err
	}
	if err := auth.RequireHumanOrItsAgent(ctx); err != nil {
		return crmcontracts.DealRoom{}, err
	}
	var out crmcontracts.DealRoom
	err := s.tx(ctx, func(tx pgx.Tx) error {
		if err := refuseArchivedRoom(ctx, tx, id); err != nil {
			return err
		}
		// Locked before the read: the empty-patch answer and a write without an
		// If-Match both decide from the row as it stands when this lands.
		if _, err := storekit.LockRow(ctx, tx, roomObject, id.UUID, storekit.LiveOnly); err != nil {
			return err
		}
		current, err := readRoom(ctx, tx, id)
		if err != nil {
			return err
		}
		now, err := transactionNow(ctx, tx)
		if err != nil {
			return err
		}
		stored := storedExpiry(expiresAt, current.ExpiresAt, current.CreatedAt, now)
		// The probe follows the DIRECTION of the change, not the method. Pulling
		// an expiry in is the retraction this method's own doc describes, and an
		// archived deal must not freeze it; pushing one out or removing it hands
		// more buyer access out, which an archived deal must refuse.
		if grantsNoMoreAccess(current.ExpiresAt, stored) {
			err = ensureDealRetractable(ctx, tx, current)
		} else {
			err = ensureDealWritable(ctx, tx, current)
		}
		if err != nil {
			return err
		}
		p := storekit.NewPatch()
		p.Set("expires_at", current.ExpiresAt, stored)
		if err := dropRetiredSteward(ctx, tx, p, current, stored, now); err != nil {
			return err
		}
		if p.Empty() {
			if err := storekit.EnsureIfMatch(ctx, tx, roomObject, id.UUID, ifVersion); err != nil {
				return err
			}
			out = current
			return nil
		}
		if err := p.ApplyGuarded(ctx, tx, roomObject, id.UUID, ifVersion); err != nil {
			if isOneOpenRoomClash(err) {
				return errNewerRoomOpen
			}
			return fmt.Errorf("set deal room expiry: %w", err)
		}
		auditID, err := storekit.Audit(ctx, tx, "update", roomObject, id.UUID, p.Before(), p.After())
		if err != nil {
			return fmt.Errorf("audit deal room expiry: %w", err)
		}
		updated := crmcontracts.PublicEventDealRoomUpdated{
			DealId:        current.DealId,
			ChangedFields: changedFields(p),
		}
		if err := storekit.EmitEvent(ctx, tx, auditID, id.UUID, updated); err != nil {
			return fmt.Errorf("emit deal_room.updated: %w", err)
		}
		out, err = readRoom(ctx, tx, id)
		return err
	})
	return out, err
}

// dropRetiredSteward clears a retired steward from an expired room that a
// later end makes live again. The steward retirement guard refuses a live room
// that names a retired member, and an expired room takes no edit to change its
// steward first. So the later end takes the steward off in the same write. The
// room then reads as needing a contact, as any room without one does.
func dropRetiredSteward(ctx context.Context, tx pgx.Tx, p *storekit.Patch, current crmcontracts.DealRoom, stored *time.Time, now time.Time) error {
	if string(current.State) != stateExpired || current.StewardUserId == nil {
		return nil
	}
	if stored != nil && !stored.After(now) {
		return nil
	}
	var retired bool
	err := tx.QueryRow(ctx,
		`SELECT removed_at IS NOT NULL FROM app_user WHERE id = $1`,
		*current.StewardUserId).Scan(&retired)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("check the room's steward: %w", err)
	}
	if retired {
		p.Set("steward_user_id", current.StewardUserId, nil)
	}
	return nil
}

// storedExpiry writes an expiry at or before the room's creation, which
// deal_room_expires_after_creation refuses, as the time of the call: access still
// ends at once. A standing expiry already passed is kept, so a repeat changes
// nothing. The microsecond keeps the stored instant after a same-tick creation.
func storedExpiry(want, standing *time.Time, createdAt, now time.Time) *time.Time {
	if want == nil || want.After(createdAt) {
		return want
	}
	if standing != nil && !standing.After(now) {
		return standing
	}
	at := now
	if !at.After(createdAt) {
		at = createdAt.Add(time.Microsecond)
	}
	return &at
}

// transactionNow reads the clock created_at and the buyer-credential checks run
// on, so a clamped expiry is ordered against creation on one clock.
func transactionNow(ctx context.Context, tx pgx.Tx) (time.Time, error) {
	var now time.Time
	if err := tx.QueryRow(ctx, `SELECT now()`).Scan(&now); err != nil {
		return time.Time{}, fmt.Errorf("read the transaction clock: %w", err)
	}
	return now, nil
}

// grantsNoMoreAccess reports whether the new expiry ends buyer access no later
// than the standing one. An unchanged expiry grants nothing, removing a bound
// always grants more, and setting one where there was none never does.
func grantsNoMoreAccess(standing, next *time.Time) bool {
	if next == nil {
		return standing == nil
	}
	return standing == nil || !next.After(*standing)
}

// changedFields names the editorial columns this patch moved, sorted so a
// subscriber comparing two events is not reading map iteration order.
//
// It publishes NAMES only. The welcome text a rep is drafting is unpublished
// editorial content — the whole reason a room has releases at all — and putting
// it on the bus would hand every subscriber the words before the buyer has
// them, past the human-publishes gate.
func changedFields(p *storekit.Patch) []string {
	out := slices.Collect(maps.Keys(p.After()))
	slices.Sort(out)
	return out
}

// ensureDealWritable holds the rule that authority over a room follows
// authority over its deal: reading the room proved the deal is visible, and a
// mutation additionally needs write authority on it.
//
// LIVE, because everything gated on this ADDS to the room — an invitation, a
// release, a preview seat, a longer term. An archived deal takes nothing new,
// and a room is the sharpest form of that: it is buyer-facing access, and
// handing out more of it after the deal was retired is what retiring the deal
// meant to stop.
//
// It holds the deal row before the room's own write takes the room's. The deal
// merge locks the deal first and then moves the room. Every room write that
// adds access takes the two in that order.
func ensureDealWritable(ctx context.Context, tx pgx.Tx, room crmcontracts.DealRoom) error {
	return auth.HoldWritableLive(ctx, tx, dealTable, ids.UUID(room.DealId))
}

// ensureDealRetractable is its twin for the moves that TAKE ACCESS AWAY —
// revoking a seat, pausing or closing the room, archiving it. Same authority,
// no liveness, because archiving the deal is the moment somebody most wants to
// cut off a buyer who is still reading its room. auth.EnsureRetractable states
// the rule the pair implements.
func ensureDealRetractable(ctx context.Context, tx pgx.Tx, room crmcontracts.DealRoom) error {
	return auth.EnsureRetractable(ctx, tx, dealTable, ids.UUID(room.DealId))
}
