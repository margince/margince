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
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/provenance"
)

// newsFor is how long a post is news to the colleague given its record. After
// that, a new owner is ordinary record keeping, often of many records at once.
const newsFor = 14 * 24 * time.Hour

// arrivedPost is one website post on a record. A nil form was deleted.
type arrivedPost struct {
	post websitePost
	form *webforms.Form
	sent *crmcontracts.WebFormSubmission
	at   time.Time
	// filed is when the database took the post, on the clock that also stamps
	// a change of owner.
	filed time.Time
}

// FollowOwner words every standing line about a website record for the owner it
// has now. Whoever else was told reads who has it. A colleague given the record
// by somebody else is told so, unless a merge followed: it brings posts along and
// gives nobody anything. With no owner, the team's offer stands again. It counts
// the lines it changed.
func (a *Announcer) FollowOwner(ctx context.Context, target notices.Target, owner *ids.UUID) (int64, error) {
	reminded, err := a.settleReminders(ctx, target, owner)
	if err != nil {
		return 0, err
	}
	announced, err := a.followPosts(ctx, target, owner)
	return reminded + announced, err
}

// followPosts is FollowOwner for the lines about the record's website posts.
func (a *Announcer) followPosts(ctx context.Context, target notices.Target, owner *ids.UUID) (int64, error) {
	arrived, found, err := a.newestPost(ctx, target)
	if err != nil || !found {
		return 0, err
	}
	given, err := a.lastHandOver(ctx, target, owner)
	if err != nil {
		return 0, err
	}
	arrived.post.owner, arrived.post.changedAt = owner, given.at
	if owner == nil {
		return a.offerAgain(ctx, arrived)
	}
	news := arrived.newsTo(*owner, given)
	var changed int64
	err = a.db.Tx(ctx, func(tx pgx.Tx) error {
		lines, err := notices.NewStore(a.db).WebsiteLeadLines(ctx, tx, target)
		if err != nil {
			return err
		}
		if arrived.post.assignedBy, err = a.giver(ctx, tx, news, given); err != nil {
			return err
		}
		changed, err = a.settle(ctx, tx, arrived, lines, given, news)
		return err
	})
	if err != nil || !news || given.merged {
		return changed, err
	}
	told, err := a.notify(ctx, arrived.post, *owner)
	if told {
		changed++
	}
	return changed, err
}

// giver names the colleague behind an assignment that is news.
func (a *Announcer) giver(ctx context.Context, tx pgx.Tx, news bool, given handOver) (string, error) {
	if !news {
		return "", nil
	}
	return a.named(ctx, tx, given.by)
}

// newsTo says the owner was given the record by somebody else after the post,
// while it is still fresh and its form announces its leads.
func (p arrivedPost) newsTo(owner ids.UUID, given handOver) bool {
	return !given.by.IsZero() && given.by != owner && !given.at.Before(p.filed) && given.at.Sub(p.at) < newsFor &&
		p.form != nil && (p.form.NotifyOwner || p.form.HandsOutPost(p.filed))
}

// settle tells everybody but the owner who has the record now. An owner who took
// it has answered their line, which says the arrival again in case it named a
// colleague before. The line about the post they were given is left for the
// notice of that. Each line repeats only its own post, so a merge tells nobody
// of a visitor's other post.
func (a *Announcer) settle(ctx context.Context, tx pgx.Tx, newest arrivedPost, lines []notices.WebsiteLeadLine, given handOver, news bool) (int64, error) {
	store := notices.NewStore(a.db)
	holder, err := a.named(ctx, tx, *newest.post.owner)
	if err != nil {
		return 0, err
	}
	// A post that is gone is kept without what was sent, so it is read once.
	posts := map[ids.UUID]arrivedPost{newest.post.source: newest}
	var changed int64
	for _, line := range lines {
		source, _ := line.Post()
		theirs := line.Recipient == *newest.post.owner
		if theirs && news && source == newest.post.source {
			continue
		}
		own, read := posts[source]
		if !read {
			if own, _, err = a.post(ctx, newest.post.target, source); err != nil {
				return changed, err
			}
			posts[source] = own
		}
		if own.sent == nil {
			taken, err := store.RetractCopy(ctx, tx, line.ID)
			if err != nil {
				return changed, err
			}
			changed += taken
			continue
		}
		written, err := settleLine(ctx, tx, store, line, own, holder, given, theirs)
		if err != nil {
			return changed, err
		}
		if written {
			changed++
		}
	}
	return changed, nil
}

// settleLine words one line about own for the owner, or for somebody who is told
// that holder has the record. An owner who took it after the post answered it.
func settleLine(ctx context.Context, tx pgx.Tx, store *notices.Store, line notices.WebsiteLeadLine, own arrivedPost, holder string, given handOver, theirs bool) (bool, error) {
	if !theirs {
		words, err := own.post.taken(line.Recipient, line.Key, holder, own.sent)
		if err != nil {
			return false, err
		}
		return store.SettleTx(ctx, tx, words)
	}
	words, err := own.post.arrival(line.Recipient, line.Key, own.sent)
	if err != nil {
		return false, err
	}
	if given.by == line.Recipient && !given.at.Before(own.filed) {
		return store.AnswerTx(ctx, tx, words)
	}
	return store.SettleTx(ctx, tx, words)
}

// offerAgain puts a record nobody owns any more in front of the form's team, as
// its access stands now. Everybody else's lines about it are taken back.
func (a *Announcer) offerAgain(ctx context.Context, arrived arrivedPost) (int64, error) {
	claimants := []ids.UUID{}
	if arrived.form != nil && arrived.form.HandsOutPost(arrived.filed) {
		var err error
		if claimants, err = a.forms.Claimants(ctx, *arrived.form); err != nil {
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

// newestPost reads the last website post on a record. False means it has none.
func (a *Announcer) newestPost(ctx context.Context, target notices.Target) (arrivedPost, bool, error) {
	notes, _, err := activities.NewStore(a.db).ListActivities(ctx, activities.ListActivitiesInput{
		Kind: new("note"), SourceSystem: new(provenance.WebFormSource),
		EntityType: &target.Type, EntityID: &target.ID, Limit: new(1),
	})
	if err != nil || len(notes) == 0 {
		return arrivedPost{}, false, err
	}
	return a.arrived(ctx, target, notes[0])
}

// post reads one accepted post. False means it is gone.
func (a *Announcer) post(ctx context.Context, target notices.Target, source ids.UUID) (arrivedPost, bool, error) {
	note, err := activities.NewStore(a.db).GetActivity(ctx, ids.From[ids.ActivityKind](source), storekit.LiveOnly)
	if recordGone(err) {
		return arrivedPost{}, false, nil
	}
	if err != nil {
		return arrivedPost{}, false, err
	}
	return a.arrived(ctx, target, note)
}

// arrived reads the form behind an accepted post, and false for any other note.
func (a *Announcer) arrived(ctx context.Context, target notices.Target, note crmcontracts.Activity) (arrivedPost, bool, error) {
	if note.WebForm == nil {
		return arrivedPost{}, false, nil
	}
	out := arrivedPost{post: websitePost{source: ids.UUID(note.Id), target: target}, sent: note.WebForm, at: note.OccurredAt, filed: note.CreatedAt}
	if note.SourceId == nil {
		return out, true, nil
	}
	formText, _, _ := strings.Cut(*note.SourceId, ":")
	formID, err := ids.Parse(formText)
	if err != nil {
		return out, true, nil //nolint:nilerr // a post with a malformed key names no form
	}
	form, err := a.forms.GetForm(ctx, formID)
	if errors.Is(err, apperrors.ErrNotFound) {
		return out, true, nil
	}
	if err != nil {
		return out, false, err
	}
	out.form, out.post.form = &form, form.Name
	return out, true, nil
}
