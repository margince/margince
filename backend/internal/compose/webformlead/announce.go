// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package webformlead

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/modules/notices"
	"github.com/margince/margince/backend/internal/modules/webforms"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/platform/mailcopy"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/systemtext"
	"github.com/margince/margince/backend/internal/shared/kernel/textlang"
)

// Announcer tells colleagues about an accepted website post.
type Announcer struct {
	db    *database.DB
	forms *webforms.Store
	// seat is a colleague's own authority, false once they have left.
	seat func(ctx context.Context, user ids.UUID) (context.Context, bool, error)
	// stageMail queues the email for one written notice.
	stageMail func(ctx context.Context, tx pgx.Tx, notice ids.UUID) error
}

// NewAnnouncer wires the announcements over the forms they follow.
func NewAnnouncer(
	db *database.DB, forms *webforms.Store,
	seat func(context.Context, ids.UUID) (context.Context, bool, error),
	stageMail func(context.Context, pgx.Tx, ids.UUID) error,
) *Announcer {
	return &Announcer{db: db, forms: forms, seat: seat, stageMail: stageMail}
}

// Tell announces an accepted post. A record with an owner tells that owner,
// never the form's fallback or the coordinator who only holds a task. A record
// nobody owns is offered to the form's team, for the first to claim.
func (a *Announcer) Tell(ctx context.Context, formID, source ids.UUID, target notices.Target) error {
	form, err := a.forms.GetForm(ctx, formID)
	if err != nil {
		return err
	}
	team := form.ClaimTeam()
	if !form.NotifyOwner && team == nil {
		return nil
	}
	return database.WithWriteTx(ctx, a.db.Pool(), func(bound context.Context) error {
		owner, err := recordOwner(bound, a.db, target)
		if err != nil {
			return err
		}
		post := websitePost{form: form.Name, source: source, target: target, owner: owner}
		if owner != nil {
			return a.notify(bound, post, *owner)
		}
		if team == nil {
			return nil
		}
		claimants, err := a.forms.Claimants(bound, *team)
		if err != nil {
			return err
		}
		return a.offer(bound, post, claimants)
	})
}

// LeaveToTeam says a form leaves a new lead for its team to claim, so lead
// routing hands it to nobody. The team is told here too, because the form may
// have got its team after the post landed. A member already told hears nothing
// new. A team that has lost everyone who could claim leaves its leads to the
// routing again.
func (a *Announcer) LeaveToTeam(ctx context.Context, formID, source ids.UUID, target notices.Target) (bool, error) {
	form, err := a.forms.GetForm(ctx, formID)
	if errors.Is(err, apperrors.ErrNotFound) {
		return false, nil
	}
	team := form.ClaimTeam()
	if err != nil || team == nil {
		return false, err
	}
	var left bool
	err = database.WithWriteTx(ctx, a.db.Pool(), func(bound context.Context) error {
		claimants, err := a.forms.Claimants(bound, *team)
		if err != nil || len(claimants) == 0 {
			return err
		}
		left = true
		owner, err := recordOwner(bound, a.db, target)
		if err != nil || owner != nil {
			return err
		}
		return a.offer(bound, websitePost{form: form.Name, source: source, target: target}, claimants)
	})
	return left, err
}

// offer tells each of the team's claimants about a record nobody owns.
func (a *Announcer) offer(ctx context.Context, post websitePost, claimants []ids.UUID) error {
	for _, claimant := range claimants {
		if err := a.notify(ctx, post, claimant); err != nil {
			return err
		}
	}
	return nil
}

// websitePost is one accepted post and the record it landed on.
type websitePost struct {
	form   string
	source ids.UUID
	target notices.Target
	// owner is the record's owner as the post landed; nil offers it for claiming.
	owner *ids.UUID
}

// notify writes one colleague's notice, unless their own access hides the record
// or the post from them.
func (a *Announcer) notify(ctx context.Context, post websitePost, recipient ids.UUID) error {
	seat, live, err := a.seat(ctx, recipient)
	if err != nil || !live {
		return err
	}
	seen, err := recordOwner(seat, a.db, post.target)
	if hiddenFromSeat(err) {
		return nil
	}
	if err != nil || !sameSeat(seen, post.owner) {
		return err
	}
	note, err := activities.NewStore(a.db).GetActivity(seat, ids.From[ids.ActivityKind](post.source), storekit.LiveOnly)
	if hiddenFromSeat(err) {
		return nil
	}
	if err != nil || note.WebForm == nil {
		return err
	}
	return a.db.Tx(ctx, func(tx pgx.Tx) error {
		noticeID, fresh, err := notices.NewStore(a.db).CreateTxNew(ctx, tx, post.notice(recipient, note.WebForm))
		if err != nil || !fresh {
			return err
		}
		delivery, err := notices.DeliveryFor(ctx, tx, ids.From[ids.UserKind](recipient), notices.ClassWebsiteLead)
		if err != nil || delivery != notices.DeliveryEmail {
			return err
		}
		return a.stageMail(ctx, tx, noticeID)
	})
}

// notice words the post for one colleague: as theirs, or as theirs to claim.
func (p websitePost) notice(recipient ids.UUID, sent *commonapi.WebFormSubmission) notices.NewNotice {
	contactName, company := "", ""
	if sent.FullName != nil {
		contactName = *sent.FullName
	}
	if sent.Company != nil {
		company = *sent.Company
	}
	headline, key := "form.owner_subject", notices.WebsiteLeadNoticeKey(p.source)
	if p.owner == nil {
		headline, key = "form.claim_subject", notices.WebsiteLeadClaimNoticeKey(p.source)
	}
	return notices.NewNotice{
		Recipient: ids.From[ids.UserKind](recipient), Kind: notices.KindWebsiteLead, Target: p.target, DedupeKey: key,
		Subject: fmt.Sprintf(systemtext.Copy(headline, textlang.English), mailcopy.OneLine(p.form)),
		Body:    fmt.Sprintf(systemtext.Copy("form.owner_body", textlang.English), mailcopy.OneLine(contactName), mailcopy.OneLine(company), mailcopy.OneLine(sent.Email)),
		SystemText: &systemtext.Message{
			Subject: systemtext.Sentence(headline, systemtext.Label(p.form)),
			Body:    systemtext.Sentence("form.owner_body", systemtext.Label(contactName), systemtext.Label(company), systemtext.Label(sent.Email)),
		},
	}
}

// NoticeStands keeps a queued email from a former owner, and from a team once
// somebody else has claimed the record.
func NoticeStands(ctx context.Context, db *database.DB, attempt notices.EmailAttempt) (bool, error) {
	owner, err := recordOwner(ctx, db, attempt.Notice.Target)
	if hiddenFromSeat(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if owner == nil {
		return attempt.WebsiteClaim, nil
	}
	return *owner == attempt.Recipient.UUID, nil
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
