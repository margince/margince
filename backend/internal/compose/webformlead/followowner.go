// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package webformlead

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/notices"
	"github.com/margince/margince/backend/internal/modules/webforms"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/provenance"
)

// newsFor is how long a post is news to the colleague given its record. After
// that, a new owner is ordinary record keeping, often of many records at once.
const newsFor = 14 * 24 * time.Hour

// assignment is who changed a record's owner, and when. A nil by is the
// product's own act, whose post Tell announces.
type assignment struct {
	by ids.UUID
	at time.Time
}

// arrivedPost is the newest website post on a record. A nil form was deleted.
type arrivedPost struct {
	post websitePost
	form *webforms.Form
	sent *crmcontracts.WebFormSubmission
	at   time.Time
}

// FollowOwner words every standing line about a website record for the owner it
// has now. Whoever else was told reads who has it. A colleague given the record
// by somebody else is told so. With no owner, the team's offer stands again. It
// counts the lines it changed.
func (a *Announcer) FollowOwner(ctx context.Context, target notices.Target, owner *ids.UUID, change assignment) (int64, error) {
	arrived, err := a.newestPost(ctx, target)
	if err != nil || arrived == nil {
		return 0, err
	}
	arrived.post.owner = owner
	if owner == nil {
		return a.offerAgain(ctx, *arrived)
	}
	news := arrived.newsTo(*owner, change)
	var changed int64
	err = a.db.Tx(ctx, func(tx pgx.Tx) error {
		lines, err := notices.NewStore(a.db).WebsiteLeadLines(ctx, tx, target)
		if err != nil {
			return err
		}
		changed, err = a.settle(ctx, tx, *arrived, lines, news)
		return err
	})
	if err != nil || !news {
		return changed, err
	}
	given := arrived.post
	if err := a.db.Tx(ctx, func(tx pgx.Tx) (err error) {
		given.assignedBy, err = a.named(ctx, tx, change.by)
		return err
	}); err != nil {
		return changed, err
	}
	told, err := a.notify(ctx, given, *owner)
	if told {
		changed++
	}
	return changed, err
}

// newsTo says the owner was given the record by somebody else, while the post
// is still fresh and its form announces its leads.
func (p arrivedPost) newsTo(owner ids.UUID, change assignment) bool {
	return !change.by.IsZero() && change.by != owner && change.at.Sub(p.at) < newsFor &&
		p.form != nil && (p.form.NotifyOwner || p.form.ClaimTeam() != nil)
}

// settle tells everybody but the owner who has the record now. An owner who took
// it reads the arrival again, in case their line named a colleague before. One
// who was given it is about to be told, so their line waits for that.
func (a *Announcer) settle(ctx context.Context, tx pgx.Tx, arrived arrivedPost, lines []notices.WebsiteLeadLine, news bool) (int64, error) {
	holder, err := a.named(ctx, tx, *arrived.post.owner)
	if err != nil {
		return 0, err
	}
	var changed int64
	for _, line := range lines {
		theirs := line.Recipient == *arrived.post.owner
		if theirs && news {
			continue
		}
		words, err := arrived.post.taken(line.Recipient, line.Key, holder, arrived.sent)
		if theirs {
			words, err = arrived.post.arrival(line.Recipient, line.Key, arrived.sent, line.Announces(arrived.post.source))
		}
		if err != nil {
			return changed, err
		}
		written, err := notices.NewStore(a.db).SettleTx(ctx, tx, words)
		if err != nil {
			return changed, err
		}
		if written {
			changed++
		}
	}
	return changed, nil
}

// offerAgain puts a record nobody owns any more in front of the form's team, as
// its access stands now. Everybody else's lines about it are taken back.
func (a *Announcer) offerAgain(ctx context.Context, arrived arrivedPost) (int64, error) {
	claimants := []ids.UUID{}
	if arrived.form != nil && arrived.form.ClaimTeam() != nil {
		var err error
		if claimants, err = a.forms.Claimants(ctx, *arrived.form.ClaimTeam()); err != nil {
			return 0, err
		}
	}
	var changed int64
	err := a.db.Tx(ctx, func(tx pgx.Tx) (err error) {
		changed, err = notices.NewStore(a.db).RetractWebsiteLeadLines(ctx, tx, arrived.post.target, arrived.post.source, claimants)
		return err
	})
	if err != nil {
		return 0, err
	}
	arrived.post.reoffered = true
	told, err := a.offer(ctx, arrived.post, claimants)
	return changed + told, err
}

// newestPost reads the last website post on a record; nil when it has none.
func (a *Announcer) newestPost(ctx context.Context, target notices.Target) (*arrivedPost, error) {
	notes, _, err := activities.NewStore(a.db).ListActivities(ctx, activities.ListActivitiesInput{
		Kind: new("note"), SourceSystem: new(provenance.WebFormSource),
		EntityType: &target.Type, EntityID: &target.ID, Limit: new(1),
	})
	if err != nil || len(notes) == 0 || notes[0].WebForm == nil {
		return nil, err
	}
	note := notes[0]
	out := &arrivedPost{post: websitePost{source: ids.UUID(note.Id), target: target}, sent: note.WebForm, at: note.OccurredAt}
	if note.SourceId == nil {
		return out, nil
	}
	formText, _, _ := strings.Cut(*note.SourceId, ":")
	formID, err := ids.Parse(formText)
	if err != nil {
		return out, nil //nolint:nilerr // a post with a malformed key names no form
	}
	form, err := a.forms.GetForm(ctx, formID)
	if errors.Is(err, apperrors.ErrNotFound) {
		return out, nil
	}
	if err != nil {
		return nil, err
	}
	out.form, out.post.form = &form, form.Name
	return out, nil
}
