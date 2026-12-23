// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/ports/commsauthz"
)

// SchedulePreflight asks the send engine about a prepared message without
// staging it. It decides as staging does at send time, under the authority the
// fire rebuilds. It answers nil when the message may go, else the refusal.
//
// It sits on the delivery stager because compose builds the one stager that
// owns the engine. A stager that cannot preflight fails closed, so no schedule
// is accepted unchecked.
type SchedulePreflight interface {
	// FireAuthority is ctx acting as the fire will act for this scheduler.
	FireAuthority(ctx context.Context, who Scheduler) (context.Context, error)
	// PreflightSend asks on tx, which the caller rolls back.
	PreflightSend(ctx context.Context, tx pgx.Tx, req commsauthz.Request) error
}

// Scheduler is who a scheduled message fires as, in the terms the row stores.
type Scheduler struct {
	UserID       ids.UUID
	Agent        bool
	AgentActorID string
	Passport     ids.UUID
	OnBehalfOf   ids.UUID
}

// schedulerOfActor describes the principal that is scheduling, as the row
// would record it.
func schedulerOfActor(p principal.Principal) Scheduler {
	if p.Type == principal.PrincipalHuman {
		return Scheduler{UserID: p.UserID}
	}
	return Scheduler{UserID: p.UserID, Agent: true, AgentActorID: p.ID, Passport: p.PassportID, OnBehalfOf: p.OnBehalfOf}
}

// ResumingPreflight is PreflightSend for a message a recorded exception
// may stand over. It answers nil when the message may go. It also answers nil
// when the engine refuses and a live exception still answers that refusal.
// The fire checks that exception again and spends it; this read spends nothing.
type ResumingPreflight interface {
	PreflightResuming(ctx context.Context, tx pgx.Tx, intent ids.UUID, req commsauthz.Request) error
}

// errPreflightDone rolls the preflight transaction back once it has its answer.
var errPreflightDone = errors.New("activities: preflight complete")

var errNoSchedulePreflight = errors.New("activities: scheduling has no send authorization check wired")

// preflightPrepared asks what the send asks, in the order the send asks it:
// the addressees the sender may see first, then the engine. A refusal about an
// address the sender cannot see would otherwise tell them what the engine
// knows of that contact.
func (s *Store) preflightPrepared(ctx context.Context, origin SendOrigin, stager DeliveryStager, prepared PreparedSend) error {
	preflight, ok := stager.(SchedulePreflight)
	if !ok {
		return errNoSchedulePreflight
	}
	// Safe to run again: this transaction always rolls back.
	err := s.txRetryingLockCycles(ctx, pgx.ReadCommitted, func(tx pgx.Tx) error {
		if err := s.fileTypedRecipientsTx(ctx, tx, origin, prepared.in.Recipients); err != nil {
			return err
		}
		if err := s.resolveRecipients(ctx, tx, origin, prepared.in.Recipients); err != nil {
			return err
		}
		if err := preflightEngine(ctx, tx, stager, preflight, prepared); err != nil {
			return err
		}
		return errPreflightDone
	})
	if errors.Is(err, errPreflightDone) {
		return nil
	}
	return err
}

// preflightEngine puts the prepared message to the engine, through the
// exception lookup when the message is a held or scheduled one being resumed.
func preflightEngine(ctx context.Context, tx pgx.Tx, stager DeliveryStager, preflight SchedulePreflight, prepared PreparedSend) error {
	if resuming, ok := stager.(ResumingPreflight); ok && !prepared.in.ResumingIntentID.IsZero() {
		return resuming.PreflightResuming(ctx, tx, prepared.in.ResumingIntentID, prepared.Authorization())
	}
	return preflight.PreflightSend(ctx, tx, prepared.Authorization())
}

// PreflightWaiting runs the schedule-time check over a message that is already
// waiting, scheduled or held, before it is moved to a new moment. A message
// with a recorded exception passes only while that exception still answers the
// refusal; the fire spends it. A refusal names the stopped recipients, as a
// refused new schedule does.
func (s *Store) PreflightWaiting(ctx context.Context, id ids.UUID, gate ConsentGate, stager DeliveryStager) error {
	var (
		row   claimedSend
		found bool
	)
	if err := s.tx(ctx, func(tx pgx.Tx) error {
		var err error
		row, found, err = s.rowWhere(ctx, tx, id, "", "status IN ('scheduled','held')")
		return err
	}); err != nil {
		return err
	}
	if !found {
		return apperrors.ErrNotFound
	}
	if err := refuseAnotherSeatsHold(ctx, row); err != nil {
		return err
	}
	origin, in, err := row.replay()
	if err != nil {
		return err
	}
	in.ResumingIntentID = id
	who, err := s.schedulerOfRow(ctx, id)
	if err != nil {
		return err
	}
	return refuseWithoutReview(stager, s.checkAs(ctx, who, stager, func(ctx context.Context, quiet *Store) (PreparedSend, error) {
		return quiet.PrepareSend(ctx, origin, in, gate, stager)
	}, origin))
}

// checkAs prepares a message and asks the engine about it under the authority
// rebuilt for who scheduled it. The answer at scheduling is then the fire's.
func (s *Store) checkAs(
	ctx context.Context, who Scheduler, stager DeliveryStager,
	prepare func(context.Context, *Store) (PreparedSend, error), origin SendOrigin,
) error {
	preflight, ok := stager.(SchedulePreflight)
	if !ok {
		return errNoSchedulePreflight
	}
	fireCtx, err := preflight.FireAuthority(ctx, who)
	if err != nil {
		return err
	}
	prepared, err := prepare(fireCtx, s.withoutFiling())
	if err != nil {
		return err
	}
	return s.preflightPrepared(fireCtx, origin, stager, prepared)
}

// schedulerOfRow reads who a waiting message fires as.
func (s *Store) schedulerOfRow(ctx context.Context, id ids.UUID) (Scheduler, error) {
	var (
		who                Scheduler
		kind               string
		actorID            *string
		passport, onBehalf *ids.UUID
	)
	err := s.tx(ctx, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `
			SELECT scheduled_by, principal_kind, agent_actor_id, agent_passport_id, agent_on_behalf_of
			  FROM scheduled_send WHERE id = $1`, id).Scan(&who.UserID, &kind, &actorID, &passport, &onBehalf)
	})
	if err != nil {
		return Scheduler{}, err
	}
	who.Agent = kind == principalKindAgent
	if actorID != nil {
		who.AgentActorID = *actorID
	}
	if passport != nil {
		who.Passport = *passport
	}
	if onBehalf != nil {
		who.OnBehalfOf = *onBehalf
	}
	return who, nil
}
