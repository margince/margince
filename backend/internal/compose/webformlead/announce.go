// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package webformlead

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/modules/notices"
	"github.com/margince/margince/backend/internal/modules/webforms"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// Announcer tells colleagues about an accepted website post.
type Announcer struct {
	db    *database.DB
	forms *webforms.Store
	// seat is a colleague's own authority, false once they have left.
	seat func(ctx context.Context, user ids.UUID) (context.Context, bool, error)
	// named answers a colleague's display name.
	named func(ctx context.Context, tx pgx.Tx, user ids.UUID) (string, error)
	// stageMail queues the email for one written notice.
	stageMail func(ctx context.Context, tx pgx.Tx, notice ids.UUID) error
	// local puts a moment on the clock of the colleague ctx acts as.
	local func(ctx context.Context, at time.Time) time.Time
}

// NewAnnouncer wires the announcements over the forms they follow.
func NewAnnouncer(
	db *database.DB, forms *webforms.Store,
	seat func(context.Context, ids.UUID) (context.Context, bool, error),
	named func(context.Context, pgx.Tx, ids.UUID) (string, error),
	stageMail func(context.Context, pgx.Tx, ids.UUID) error,
	local func(context.Context, time.Time) time.Time,
) *Announcer {
	return &Announcer{db: db, forms: forms, seat: seat, named: named, stageMail: stageMail, local: local}
}

// Tell announces an accepted post. A record with an owner tells that owner,
// never the form's fallback or the coordinator who only holds a task. A record
// nobody owns is offered to each colleague who hands out the form's leads.
func (a *Announcer) Tell(ctx context.Context, formID, source ids.UUID, target notices.Target) error {
	form, err := a.forms.GetForm(ctx, formID)
	if err != nil {
		return err
	}
	waits, err := a.waitsForForm(ctx, form, source)
	if err != nil || !waits && !form.NotifyOwner {
		return err
	}
	return database.WithWriteTx(ctx, a.db.Pool(), func(bound context.Context) error {
		owner, err := recordOwner(bound, a.db, target)
		if err != nil {
			return err
		}
		post := websitePost{form: form.Name, source: source, target: target, owner: owner}
		if owner != nil {
			_, err := a.notify(bound, post, *owner)
			return err
		}
		if !waits {
			return nil
		}
		claimants, err := a.forms.Claimants(bound, form)
		if err != nil {
			return err
		}
		_, err = a.offer(bound, post, claimants)
		return err
	})
}

// LeaveToTeam says a form leaves a new lead for its colleagues or team to hand
// out, so lead routing hands it to nobody. They are told here too, because the
// form may have named them after the post landed. A colleague already told hears
// nothing new. A form that has lost everyone who could claim leaves its leads to
// the routing again.
func (a *Announcer) LeaveToTeam(ctx context.Context, formID, source ids.UUID, target notices.Target) (bool, error) {
	form, err := a.forms.GetForm(ctx, formID)
	if errors.Is(err, apperrors.ErrNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if waits, err := a.waitsForForm(ctx, form, source); err != nil || !waits {
		return false, err
	}
	var left bool
	err = database.WithWriteTx(ctx, a.db.Pool(), func(bound context.Context) error {
		claimants, err := a.forms.Claimants(bound, form)
		if err != nil || len(claimants) == 0 {
			return err
		}
		left = true
		owner, err := recordOwner(bound, a.db, target)
		if err != nil || owner != nil {
			return err
		}
		_, err = a.offer(bound, websitePost{form: form.Name, source: source, target: target}, claimants)
		return err
	})
	return left, err
}

// waitsForForm says an unowned record of this post waits for whoever hands out
// the form's leads. The form may have gone to one owner since.
func (a *Announcer) waitsForForm(ctx context.Context, form webforms.Form, source ids.UUID) (bool, error) {
	if form.HandsOut() || form.HandedOutUntil == nil {
		return form.HandsOut(), nil
	}
	note, err := activities.NewStore(a.db).GetActivity(ctx, ids.From[ids.ActivityKind](source), storekit.LiveOnly)
	if recordGone(err) {
		return false, nil
	}
	return err == nil && form.HandsOutPost(note.CreatedAt), err
}

// offer tells each claimant about a record nobody owns, and
// counts the lines it wrote.
func (a *Announcer) offer(ctx context.Context, post websitePost, claimants []ids.UUID) (int64, error) {
	var written int64
	for _, claimant := range claimants {
		told, err := a.notify(ctx, post, claimant)
		if err != nil {
			return written, err
		}
		if told {
			written++
		}
	}
	return written, nil
}

// notify writes one colleague's notice, unless their own access hides the record
// or the post from them. It says whether the notice is new to them.
func (a *Announcer) notify(ctx context.Context, post websitePost, recipient ids.UUID) (told bool, err error) {
	seat, live, err := a.seat(ctx, recipient)
	if err != nil || !live {
		return false, err
	}
	seen, err := recordOwner(seat, a.db, post.target)
	if hiddenFromSeat(err) {
		return false, nil
	}
	if err != nil || !sameSeat(seen, post.owner) {
		return false, err
	}
	note, err := activities.NewStore(a.db).GetActivity(seat, ids.From[ids.ActivityKind](post.source), storekit.LiveOnly)
	if hiddenFromSeat(err) {
		return false, nil
	}
	if err != nil || note.WebForm == nil {
		return false, err
	}
	line, err := post.notice(recipient, note.WebForm)
	if err != nil {
		return false, err
	}
	err = a.db.Tx(ctx, func(tx pgx.Tx) error {
		noticeID, fresh, err := a.write(ctx, tx, post, line)
		if err != nil || !fresh {
			return err
		}
		told = true
		return a.mail(ctx, tx, noticeID, line.Recipient, notices.ClassWebsiteLead)
	})
	return told, err
}

// mail queues the email of one new line, for a colleague who wants its class by
// email.
func (a *Announcer) mail(ctx context.Context, tx pgx.Tx, notice ids.UUID, recipient ids.UserID, class string) error {
	delivery, err := notices.DeliveryFor(ctx, tx, recipient, class)
	if err != nil || delivery != notices.DeliveryEmail {
		return err
	}
	return a.stageMail(ctx, tx, notice)
}

// write records one colleague's line. An arrival is told once. A record offered
// again opens the colleague's earlier line. So does each assignment, which
// replaces the offer they had.
func (a *Announcer) write(ctx context.Context, tx pgx.Tx, post websitePost, line notices.NewNotice) (ids.UUID, bool, error) {
	store := notices.NewStore(a.db)
	if post.reoffered {
		return store.ReopenTx(ctx, tx, line, post.changedAt)
	}
	if post.assignedBy == "" {
		return store.CreateTxNew(ctx, tx, line)
	}
	if err := store.RetractWebsiteLeadOffer(ctx, tx, line.Recipient, post.source); err != nil {
		return ids.Nil, false, err
	}
	return store.TellAgainTx(ctx, tx, line, post.changedAt)
}

// NoticeStands keeps a queued email from a former owner, from the form's
// colleagues once somebody has the record, and from one who left the form.
func NoticeStands(ctx context.Context, db *database.DB, attempt notices.EmailAttempt) (bool, error) {
	owner, err := recordOwner(ctx, db, attempt.Notice.Target)
	if hiddenFromSeat(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if owner == nil {
		if !attempt.WebsiteClaim {
			return false, nil
		}
		return stillOffered(ctx, db, attempt.Notice.Target, attempt.Recipient.UUID)
	}
	return *owner == attempt.Recipient.UUID, nil
}

// stillOffered says the form behind an unowned lead still leaves it to reader,
// who acts in ctx and may still work it. A contact has no such read, so its
// offer stands.
func stillOffered(ctx context.Context, db *database.DB, target notices.Target, reader ids.UUID) (offered bool, err error) {
	if target.Type != leadType {
		return true, nil
	}
	if err := auth.Require(ctx, "lead", principal.ActionRead); err != nil {
		return false, err
	}
	if member, ok := principal.Actor(ctx); !ok || !auth.MayClaimLeads(ctx, member) {
		return false, nil
	}
	err = db.Tx(ctx, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM lead WHERE id = $1 AND "+auth.OfferedWebsiteLeadSQL("lead", "$2")+")", target.ID, reader).Scan(&offered)
	})
	return offered, err
}

// recordOwner reads ownership through the same scoped record readers used by
// the API. A notice cannot give a seat facts their record hides.
func recordOwner(ctx context.Context, db *database.DB, target notices.Target) (*ids.UUID, error) {
	store := contacts.NewStore(db)
	switch target.Type {
	case leadType:
		lead, err := store.GetLead(ctx, ids.From[ids.LeadKind](target.ID), storekit.LiveOnly)
		if err != nil || lead.OwnerId == nil {
			return nil, err
		}
		return new(ids.UUID(*lead.OwnerId)), nil
	case "contact":
		contact, err := store.GetContact(ctx, ids.From[ids.ContactKind](target.ID), storekit.LiveOnly)
		if err != nil || contact.OwnerId == nil {
			return nil, err
		}
		return new(ids.UUID(*contact.OwnerId)), nil
	default:
		return nil, fmt.Errorf("website lead notice has unsupported target %q", target.Type)
	}
}

// hiddenFromSeat says a read failed because the seat may not have the row.
func hiddenFromSeat(err error) bool {
	return errors.Is(err, apperrors.ErrPermissionDenied) || recordGone(err)
}

func recordGone(err error) bool {
	return errors.Is(err, apperrors.ErrNotFound) || errors.Is(err, apperrors.ErrArchived)
}

func sameSeat(a, b *ids.UUID) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}
