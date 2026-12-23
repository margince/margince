// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// Package mailshare is a colleague's request that the mailbox holding an email
// share its conversation. The holder answers it on their Worklist. Approving
// shares the conversation as the holder's own Share with the company does, and
// lifts that holder's hold only.
//
// activities says who holds a message, approvals holds the request and capture
// holds the thread decision. No module imports another, so they meet here.
package mailshare

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/recordowner"
	activitiesapi "github.com/margince/margince/backend/internal/contracts/activities"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/approvals"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/modules/identity"
	"github.com/margince/margince/backend/internal/modules/notices"
	"github.com/margince/margince/backend/internal/platform/approvalsubject"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/systemtext"
)

const (
	// Kind is the approval kind a mail share request is filed under.
	Kind = approvalsubject.KindMailShare
	// window keeps a request open across a week's absence, as a handover's.
	window = 7 * 24 * time.Hour
	// activityType names the activity table in a request's target and a grant.
	activityType = "activity"
	withdrawn    = "the colleague who asked withdrew it"
)

var (
	errNotHeld = &contacts.OwnerAskRefusal{
		Code:    "not_held",
		Message: "Nothing holds this email back from you, so there is nobody to ask.",
	}
	errDeclined = &contacts.OwnerAskRefusal{
		Code:    "declined",
		Message: "The colleague holding this email declined to share it, so it is not asked again. They can still share it themselves.",
	}
	errNobody = &contacts.OwnerAskRefusal{
		Code:    "owner_unavailable",
		Message: "Nobody can be asked. The mailbox is shared, or its owner left and nobody took over their mail. Ask an administrator to hand over the work.",
	}
)

// Engine files and withdraws a colleague's own requests.
type Engine struct {
	db *database.DB
	// staging files requests; the decisions run on the service Register is
	// called with.
	staging *approvals.Service
	now     func() time.Time
}

// New builds the engine over the installation's database.
func New(db *database.DB, staging *approvals.Service, now func() time.Time) Engine {
	if now == nil {
		now = time.Now
	}
	return Engine{db: db, staging: staging, now: now}
}

// Source is the record the colleague asked from. The zero value names none.
type Source struct {
	RecordType string
	RecordID   ids.UUID
}

// Result is what one press did and where each holder's request stands.
type Result struct {
	Holders []activitiesapi.EmailHolder
	// Filed is false when the caller had asked every holder who can be asked.
	Filed bool
}

// Ask puts the request in the inbox of every holder of the withheld email who
// can be asked. A request already open gets the caller added to it.
func (e Engine) Ask(ctx context.Context, message ids.UUID, from Source) (Result, error) {
	asker, err := requireAsker(ctx)
	if err != nil {
		return Result{}, err
	}
	var out Result
	err = e.db.Tx(ctx, func(tx pgx.Tx) error {
		mail, err := withheldMailTx(ctx, tx, message, from)
		if err != nil {
			return err
		}
		if !mail.Withheld {
			return errNotHeld
		}
		if from, err = e.sourceOf(ctx, tx, message, from, mail.Filed); err != nil {
			return err
		}
		held := mail.Holders
		filed, declined, asked := 0, 0, 0
		for _, holder := range held {
			switch {
			case holder.AskTo.IsZero():
			case holder.Declined:
				declined++
			case holder.Request == activitiesapi.EmailHolderRequestAsked:
				asked++
			default:
				result, err := e.fileTx(ctx, tx, asker, message, from, holder)
				if err != nil {
					return err
				}
				switch result {
				case filedRequest:
					filed++
				case declinedBefore:
					declined++
				}
			}
		}
		if filed == 0 && asked == 0 {
			return refusal(len(held), declined)
		}
		out.Filed = filed > 0
		reread, err := activities.WithheldMailTx(ctx, tx, ids.From[ids.ActivityKind](message))
		out.Holders = activities.HolderViews(ctx, reread.Holders)
		return err
	})
	return out, err
}

func refusal(holders, declined int) error {
	switch {
	case holders == 0:
		return errNotHeld
	case declined > 0:
		return errDeclined
	}
	return errNobody
}

// requireAsker admits a signed-in colleague whose seat may edit. An agent asks
// nothing for them: the operation is human-only.
func requireAsker(ctx context.Context) (principal.Principal, error) {
	asker, ok := principal.Actor(ctx)
	if !ok || asker.Type != principal.PrincipalHuman || asker.UserID.IsZero() || !asker.SeatType.CanMutate() {
		return principal.Principal{}, apperrors.ErrPermissionDenied
	}
	if err := auth.Require(ctx, activityType, principal.ActionUpdate); err != nil {
		return principal.Principal{}, err
	}
	return asker, nil
}

// withheldMailTx reads the holders of the email once admitTx let it through.
func withheldMailTx(ctx context.Context, tx pgx.Tx, message ids.UUID, from Source) (activities.WithheldMail, error) {
	if err := admitTx(ctx, tx, message, from); err != nil {
		return activities.WithheldMail{}, err
	}
	return activities.WithheldMailTx(ctx, tx, ids.From[ids.ActivityKind](message))
}

// admitTx admits an email the caller may discover, and the record they name
// when they name one, as an edit of either would. An archived one is refused as
// archived and one the caller cannot see stays not found. Activity is no
// owner-scoped table, so RefuseArchived asks no scope of it: the discover gate
// runs first.
func admitTx(ctx context.Context, tx pgx.Tx, message ids.UUID, from Source) error {
	if err := auth.EnsureActivityVisible(ctx, tx, message); err != nil {
		return err
	}
	if err := auth.RefuseArchived(ctx, tx, activityType, message); err != nil {
		return err
	}
	if from.RecordType == "" {
		return nil
	}
	if !recordowner.Known(from.RecordType) {
		return &contacts.InvalidRecordTypeError{RecordType: from.RecordType}
	}
	if err := auth.EnsureVisibleExisting(ctx, tx, from.RecordType, from.RecordID); err != nil {
		return err
	}
	archived, err := auth.RowArchived(ctx, tx, from.RecordType, from.RecordID)
	if err != nil || !archived {
		return err
	}
	return auth.Archived(from.RecordType)
}

// sourceOf is the record the request names. A record the colleague gave must be
// one the email is filed under, so a request never names a record picked to
// show the holder. Without one, the first record the email is filed under.
func (e Engine) sourceOf(ctx context.Context, tx pgx.Tx, message ids.UUID, from Source, filed []commonapi.ActivityLink) (Source, error) {
	if from.RecordType == "" {
		for _, link := range filed {
			if recordowner.Known(string(link.EntityType)) {
				return Source{RecordType: string(link.EntityType), RecordID: ids.UUID(link.EntityId)}, nil
			}
		}
		return Source{}, nil
	}
	linked, err := activities.LinkedToTx(ctx, tx, message, from.RecordType, from.RecordID)
	if err != nil {
		return Source{}, err
	}
	if !linked {
		return Source{}, apperrors.ErrNotFound
	}
	return from, nil
}

// filing is how one holder's request ended when the caller pressed ask.
type filing int

const (
	// filedRequest means the request is open on the holder's Worklist.
	filedRequest filing = iota
	// declinedBefore means the holder declined this conversation already.
	declinedBefore
	// nobodyToAsk means the holder or their stand-in left or was suspended
	// since the census, so nothing was filed.
	nobodyToAsk
)

// fileTx files the caller's request to one holder, joining the open one.
func (e Engine) fileTx(ctx context.Context, tx pgx.Tx, asker principal.Principal, message ids.UUID, from Source, holder activities.HeldHolder) (filing, error) {
	if err := recordowner.AskableTx(ctx, tx, holder.AskTo); err != nil {
		if errors.Is(err, recordowner.ErrOwnerCannotBeAsked) {
			return nobodyToAsk, nil
		}
		return 0, err
	}
	if err := lockHolderTx(ctx, tx, holder); err != nil {
		return 0, err
	}
	key, err := conversationKeyTx(ctx, tx, holder.Anchor)
	if err != nil {
		return 0, err
	}
	ask := approvalsubject.MailShare{
		ActivityID: holder.Anchor, ThreadKey: key, HolderID: *holder.Seat, OwnerID: holder.AskTo,
		FromRecordType: from.RecordType, FromRecordID: from.RecordID,
	}
	open, found, err := e.openTx(ctx, tx, holder)
	if err != nil {
		return 0, err
	}
	if found {
		ask.Requesters = open.ask.Requesters
		ask.FromRecordType, ask.FromRecordID = open.ask.FromRecordType, open.ask.FromRecordID
		if ask.FromRecordType == "" {
			ask.FromRecordType, ask.FromRecordID = from.RecordType, from.RecordID
		}
	}
	ask.Requesters = append(ask.Requesters, approvalsubject.MailShareAsk{UserID: asker.UserID, At: e.now().UTC(), ActivityID: message})
	staged, err := e.stageTx(ctx, tx, ask)
	switch {
	case errors.Is(err, recordowner.ErrOwnerCannotBeAsked):
		return nobodyToAsk, nil
	case err != nil:
		return 0, err
	case !staged:
		return declinedBefore, nil
	}
	return filedRequest, nil
}

// lockHolderTx serializes everyone who asks or withdraws for one holder and
// conversation. The open request is then read after the last writer committed,
// so no asker's name is lost.
func lockHolderTx(ctx context.Context, tx pgx.Tx, holder activities.HeldHolder) error {
	_, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`,
		fmt.Sprintf("%s:%s:%s", Kind, holder.Seat, holder.Anchor))
	if err != nil {
		return fmt.Errorf("mailshare: locking a holder's request: %w", err)
	}
	return nil
}

// stageTx files ask. A second request for the same holder replaces the open
// one with the longer list of names. The record is named as the colleague who
// answers sees it, so a record they cannot read is never named to them.
func (e Engine) stageTx(ctx context.Context, tx pgx.Tx, ask approvalsubject.MailShare) (bool, error) {
	names, err := requesterNames(ctx, tx, ask)
	if err != nil {
		return false, err
	}
	record := systemtext.Copy("editAccess.UnnamedRecord", identity.BaseLanguageForRecord(ctx, tx))
	if ask.FromRecordType != "" {
		record, err = recordowner.NameForTx(ctx, tx, ask.OwnerID, ask.FromRecordType, ask.FromRecordID, identity.BaseLanguageForRecord(ctx, tx))
		if err != nil {
			return false, err
		}
	}
	return recordowner.FileTx(ctx, tx, e.staging, recordowner.Request{
		Kind: Kind, RecordType: activityType, RecordID: ask.ActivityID,
		Payload:      ask,
		Identity:     map[string]ids.UUID{"holder_id": ask.HolderID},
		Summary:      fmt.Sprintf(systemtext.Copy("mailShare.Asked", identity.BaseLanguageForRecord(ctx, tx)), names, record),
		SystemText:   &systemtext.Message{Version: 1, Subject: systemtext.Sentence("mailShare.Asked", systemtext.Label(names), systemtext.Label(record))},
		TTL:          window,
		OnceDeclined: true,
	})
}

func requesterNames(ctx context.Context, tx pgx.Tx, ask approvalsubject.MailShare) (string, error) {
	names := make([]string, 0, len(ask.Requesters))
	for _, requester := range ask.Requesters {
		name, err := recordowner.ColleagueNameTx(ctx, tx, requester.UserID)
		if err != nil {
			return "", err
		}
		names = append(names, name)
	}
	return strings.Join(names, ", "), nil
}

// openRequest is the pending request of one holder and conversation.
type openRequest struct {
	id  ids.ApprovalID
	ask approvalsubject.MailShare
}

// openTx reads the pending request filed to this holder for the conversation,
// locked so a decision waits for the caller.
func (e Engine) openTx(ctx context.Context, tx pgx.Tx, holder activities.HeldHolder) (openRequest, bool, error) {
	open, err := approvals.OpenRequestsForTargetTx(ctx, tx, Kind, activityType, holder.Anchor)
	if err != nil {
		return openRequest{}, false, err
	}
	for _, request := range open {
		var ask approvalsubject.MailShare
		if err := json.Unmarshal(request.ProposedChange, &ask); err != nil {
			return openRequest{}, false, fmt.Errorf("mailshare: decoding a request: %w", err)
		}
		if ask.HolderID == *holder.Seat {
			return openRequest{id: request.ID, ask: ask}, true, nil
		}
	}
	return openRequest{}, false, nil
}

// Withdraw takes the caller's name off every open request for the email's
// conversation. A request nobody else joined leaves the holder's Worklist.
func (e Engine) Withdraw(ctx context.Context, message ids.UUID) error {
	asker, err := requireAsker(ctx)
	if err != nil {
		return err
	}
	return e.db.Tx(ctx, func(tx pgx.Tx) error {
		mail, err := withheldMailTx(ctx, tx, message, Source{})
		if err != nil {
			return err
		}
		if !mail.Withheld {
			return apperrors.ErrNotFound
		}
		taken := 0
		for _, holder := range mail.Holders {
			if holder.Request != activitiesapi.EmailHolderRequestAsked {
				continue
			}
			if err := e.takeBackTx(ctx, tx, asker.UserID, holder); err != nil {
				return err
			}
			taken++
		}
		if taken == 0 {
			return apperrors.ErrNotFound
		}
		return nil
	})
}

func (e Engine) takeBackTx(ctx context.Context, tx pgx.Tx, who ids.UUID, holder activities.HeldHolder) error {
	if err := lockHolderTx(ctx, tx, holder); err != nil {
		return err
	}
	open, found, err := e.openTx(ctx, tx, holder)
	if err != nil || !found {
		return err
	}
	open.ask.Requesters = slices.DeleteFunc(open.ask.Requesters, func(r approvalsubject.MailShareAsk) bool { return r.UserID == who })
	if len(open.ask.Requesters) > 0 {
		_, err = e.stageTx(ctx, tx, open.ask)
		return err
	}
	if _, err := e.staging.WithdrawInTx(ctx, tx, open.id, withdrawn); err != nil {
		return err
	}
	_, err = notices.NewStore(nil).Retract(ctx, tx, notices.ApprovalNoticeKey(open.id.UUID))
	return err
}

// RequestedOfHolderTx says a request about the conversation of message was put
// to the holder and is open or was declined. The deal review that asks the same
// holder about the same mail stays quiet then.
func RequestedOfHolderTx(ctx context.Context, tx pgx.Tx, message, holder ids.UUID) (bool, error) {
	anchor, found, err := activities.ConversationAnchorTx(ctx, tx, message, holder)
	if err != nil || !found {
		return false, err
	}
	var asked bool
	err = tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM approval
		 WHERE kind = $1 AND target_entity_type = 'activity' AND target_entity_id = $2
		   AND proposed_change->>'holder_id' = $3
		   AND (status = 'rejected' OR (status = 'pending' AND expires_at > now())))`,
		Kind, anchor, holder.String()).Scan(&asked)
	if err != nil {
		return false, fmt.Errorf("mailshare: reading whether a holder was asked: %w", err)
	}
	return asked, nil
}
