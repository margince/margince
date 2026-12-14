// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package homeoutcome

// POST /home/call-outcomes: the write behind Home's outcome list.
//
// The modules own the writes. The activities store logs the call and moves the
// task, the deals store closes a deal and the contacts store closes a lead.
// This file orders them in one transaction (database.WithWriteTx). The answer
// is the row as that transaction left it. The attempt count is the number of
// unreached calls on the task. The next attempt is the task's due time.

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/margince/margince/backend/internal/compose/calloutcome"
	"github.com/margince/margince/backend/internal/compose/dayrule"
	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/modules/identity"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// The activity outcome values a call carries. The generated names for these
// are not stable across a reorder of the contract's enum, so the strings are named here.
const (
	callReached    = "reached"
	callNotReached = "not_reached"
	callVoicemail  = "voicemail"
	callBackLater  = "call_back_later"
	callPutThrough = "put_through"
)

// RowReader reads one deal's row as GET /home/deals draws it, or nil for a
// deal that is not on Home.
type RowReader interface {
	RowTx(ctx context.Context, tx pgx.Tx, reader, deal ids.UUID) (*crmcontracts.HomeDealRow, error)
	// CurrentTaskTx is the task that row cites now. It answers false when the row cites none.
	CurrentTaskTx(ctx context.Context, tx pgx.Tx, reader, deal ids.UUID) (ids.UUID, bool, error)
}

// Deps is what the outcome write is built from. The stores are the modules'
// own, wired the way their own handlers are.
type Deps struct {
	Pool       *pgxpool.Pool
	Activities *activities.Store
	Deals      *deals.Store
	Contacts   *contacts.Store
	Rows       RowReader
	// Restand stores the deal's new standing in the open transaction.
	Restand func(ctx context.Context, deal ids.UUID) error
	Now     func() time.Time
}

// Service writes and takes back a call outcome.
type Service struct {
	pool       *pgxpool.Pool
	activities *activities.Store
	deals      *deals.Store
	contacts   *contacts.Store
	rows       RowReader
	restandFn  func(ctx context.Context, deal ids.UUID) error
	now        func() time.Time
}

// New builds the service.
func New(d Deps) Service {
	return Service{
		pool: d.Pool, activities: d.Activities, deals: d.Deals, contacts: d.Contacts,
		rows: d.Rows, restandFn: d.Restand, now: d.Now,
	}
}

// callOutcomeInput is a request after its shape was checked.
type callOutcomeInput struct {
	outcome   crmcontracts.RecordCallOutcomeRequestOutcome
	item      crmcontracts.CallOutcomeItem
	taskID    *ids.UUID
	at        *time.Time
	hasTime   bool
	text      string
	contactID *ids.UUID
	windowEnd *time.Time
	confirmed bool
	openDeal  bool
	reasonID  *ids.UUID
}

func callOutcomeInputOf(body crmcontracts.RecordCallOutcomeRequest) callOutcomeInput {
	in := callOutcomeInput{
		outcome: body.Outcome, item: body.Item, at: body.At, windowEnd: body.BuyerWindowEndsAt,
		hasTime:   body.AtHasTime != nil && *body.AtHasTime,
		confirmed: body.Confirmed != nil && *body.Confirmed,
		openDeal:  body.OpenDeal != nil && *body.OpenDeal,
	}
	if body.Text != nil {
		in.text = *body.Text
	}
	if body.TaskId != nil {
		in.taskID = new(ids.UUID(*body.TaskId))
	}
	if body.ReasonId != nil {
		in.reasonID = new(ids.UUID(*body.ReasonId))
	}
	if body.ContactId != nil {
		in.contactID = new(ids.UUID(*body.ContactId))
	}
	return in
}

// RecordRequest runs one outcome as the request names it.
func (o Service) RecordRequest(ctx context.Context, body crmcontracts.RecordCallOutcomeRequest) (crmcontracts.CallOutcomeResult, error) {
	return o.Record(ctx, callOutcomeInputOf(body))
}

// Record runs one outcome in one transaction and answers the changed row.
func (o Service) Record(ctx context.Context, in callOutcomeInput) (crmcontracts.CallOutcomeResult, error) {
	var out crmcontracts.CallOutcomeResult
	actor, ok := principal.Actor(ctx)
	if !ok || actor.UserID.IsZero() {
		return out, auth.RequireMember(ctx)
	}
	if err := admitOutcomeShape(in); err != nil {
		return out, err
	}
	err := database.WithWriteTx(ctx, o.pool, func(ctx context.Context) error {
		ctx = o.withOncePerWrite(ctx)
		run := &outcomeRun{o: o, in: in, user: actor.UserID, now: o.now().UTC()}
		var err error
		out, err = run.record(ctx)
		return err
	})
	return out, err
}

// admitOutcomeShape refuses a request that lacks what its outcome needs.
func admitOutcomeShape(in callOutcomeInput) error {
	switch in.outcome {
	case crmcontracts.RecordCallOutcomeRequestOutcomeNoAnswer, crmcontracts.RecordCallOutcomeRequestOutcomeVoicemail:
	case crmcontracts.RecordCallOutcomeRequestOutcomeNotInterested:
		if in.item.Kind == crmcontracts.CallOutcomeItemKindLead && in.reasonID == nil {
			return httperr.Validation("reason_id", "required", "choose why the lead is closed")
		}
	case crmcontracts.RecordCallOutcomeRequestOutcomeCallBackLater, crmcontracts.RecordCallOutcomeRequestOutcomeMeetingBooked:
		if in.at == nil {
			return httperr.Validation("at", "invalid_time", "enter the time that was agreed")
		}
	case crmcontracts.RecordCallOutcomeRequestOutcomeFollowUpSet:
		if in.text == "" {
			return httperr.Validation("text", "required", "say what was agreed")
		}
		if in.at == nil {
			return httperr.Validation("at", "invalid_time", "enter when it is due")
		}
	case crmcontracts.RecordCallOutcomeRequestOutcomeWrongContact:
		if in.contactID == nil {
			return httperr.Validation("contact_id", "required", "choose the right contact")
		}
	default:
		return httperr.Validation("outcome", "invalid", "this outcome is not known")
	}
	if in.item.Kind != crmcontracts.CallOutcomeItemKindDeal && in.item.Kind != crmcontracts.CallOutcomeItemKindLead {
		return httperr.Validation("item.kind", "invalid", "the item is a deal or a lead")
	}
	if in.openDeal && (in.outcome != crmcontracts.RecordCallOutcomeRequestOutcomeMeetingBooked || in.item.Kind != crmcontracts.CallOutcomeItemKindLead) {
		return httperr.Validation("open_deal", "invalid", "only a booked meeting on a lead can open a deal")
	}
	return nil
}

// workingHoursOf reads the seller's hours on the seller's own clock.
func (o Service) workingHoursOf(ctx context.Context, user ids.UUID) (calloutcome.Hours, error) {
	var out calloutcome.Hours
	err := database.WithTx(ctx, o.pool, func(tx pgx.Tx) error {
		hours, _, err := identity.WorkingHoursOf(ctx, tx, ids.From[ids.UserKind](user))
		if err != nil {
			return err
		}
		loc, err := hours.Location()
		if err != nil {
			return err
		}
		out = calloutcome.Hours{StartMinute: hours.StartMinute, EndMinute: hours.EndMinute, Days: hours.Days, Loc: loc}
		return nil
	})
	return out, err
}

// restand stores the deal's new standing in the open transaction, so the row
// this write answers is the row the next read of Home shows.
func (o Service) restand(ctx context.Context, deal ids.UUID) error {
	return o.restandFn(ctx, deal)
}

// rowOfDeal reads the deal's row as Home draws it, or nil for a deal that left Home.
func (o Service) rowOfDeal(ctx context.Context, reader, deal ids.UUID) (*crmcontracts.HomeDealRow, error) {
	var row *crmcontracts.HomeDealRow
	err := database.WithTx(ctx, o.pool, func(tx pgx.Tx) error {
		var err error
		row, err = o.rows.RowTx(ctx, tx, reader, deal)
		return err
	})
	return row, err
}

// currentTask is the task Home's row of the deal cites now, read in the open transaction.
func (o Service) currentTask(ctx context.Context, reader, deal ids.UUID) (ids.UUID, bool, error) {
	var task ids.UUID
	var found bool
	err := database.WithTx(ctx, o.pool, func(tx pgx.Tx) error {
		var err error
		task, found, err = o.rows.CurrentTaskTx(ctx, tx, reader, deal)
		return err
	})
	return task, found, err
}

// countUnreached counts the calls that ended without the buyer and name the task as their source.
func (o Service) countUnreached(ctx context.Context, taskID *ids.UUID) (int, error) {
	if taskID == nil {
		return 0, nil
	}
	return o.activities.CountCallsOfTask(ctx, ids.From[ids.ActivityKind](*taskID), []string{callNotReached, callVoicemail})
}

// archivedOrNot answers a not found on the item the caller named as the shared
// policy does. That is 409 for an archived record the caller may change and 403
// for one they may only read. Otherwise the not found stays, as does any other refusal.
func (o Service) archivedOrNot(ctx context.Context, table string, id ids.UUID, refusal error) error {
	if !errors.Is(refusal, apperrors.ErrNotFound) {
		return refusal
	}
	out := refusal
	err := database.WithTx(ctx, o.pool, func(tx pgx.Tx) error {
		out = auth.ArchivedOrHidden(ctx, tx, table, id, refusal)
		return nil
	})
	if err != nil {
		return err
	}
	return out
}

// archivedNamed asks the shared archived policy about a record the request
// names beside the item. It asks only when ties says the record belongs to the
// item the caller acts on, so the answer tells nothing about other records. It
// answers nil for a live record, so the caller's own refusal follows. For an
// archived or hidden one it answers what the policy answers, unchanged.
func (o Service) archivedNamed(ctx context.Context, table string, id ids.UUID, ties func(pgx.Tx) (bool, error)) error {
	var out error
	err := database.WithTx(ctx, o.pool, func(tx pgx.Tx) error {
		tied, err := ties(tx)
		if err != nil || !tied {
			return err
		}
		out = auth.RefuseArchived(ctx, tx, table, id)
		return nil
	})
	if err != nil {
		return err
	}
	return out
}

// linkedToItem says whether the activity is filed on the deal or lead.
func linkedToItem(ctx context.Context, tx pgx.Tx, activity ids.UUID, item crmcontracts.CallOutcomeItem) (bool, error) {
	column := "deal_id"
	if item.Kind == crmcontracts.CallOutcomeItemKindLead {
		column = "lead_id"
	}
	var tied bool
	err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM activity_link WHERE activity_id = $1 AND `+column+` = $2)`,
		activity, ids.UUID(item.Id)).Scan(&tied)
	return tied, err
}

// archivedContact asks the shared archived policy about the contact a request
// names. A contact is row-scoped, so the policy answers only a caller who can
// see it. It answers nil for a live contact, and otherwise what the policy answers.
func (o Service) archivedContact(ctx context.Context, id ids.UUID) error {
	var out error
	err := database.WithTx(ctx, o.pool, func(tx pgx.Tx) error {
		out = auth.RefuseArchived(ctx, tx, "contact", id)
		return nil
	})
	if err != nil {
		return err
	}
	return out
}

// withOncePerWrite reads the base language once for the whole write, and binds
// a memo so each member's zone is read once. The standing recompute, the
// current-task read and the row read each ask for both, and no step of the
// write changes either.
func (o Service) withOncePerWrite(ctx context.Context) context.Context {
	memo := dayrule.WithZonesOncePerRead(ctx)
	bound := memo
	if err := database.WithTx(memo, o.pool, func(tx pgx.Tx) error {
		bound = identity.WithBaseLanguageResolved(memo, tx)
		return nil
	}); err != nil {
		return memo
	}
	return bound
}
