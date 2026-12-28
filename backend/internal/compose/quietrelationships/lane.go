// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// Package quietrelationships ranks worklist suggestions from relationship changes.
package quietrelationships

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"sort"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/margince/margince/backend/internal/compose/attention"
	"github.com/margince/margince/backend/internal/compose/contact360"
	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/modules/identity"
	"github.com/margince/margince/backend/internal/modules/search"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/relstrength"
)

// Look up likely candidates in the projection before reading interaction
// histories. The more expensive contact analysis runs once per candidate.
const decayCandidateCap = 40

// decayLaneCap is how many reconnects reach the reader. Five is what a rep can
// write in a morning; the candidate set above it is wider so the ranking has
// something to choose from.
const decayLaneCap = 5

// Lane asks the contact page's change engine which relationships went quiet.
// It needs a human reader so a missing principal cannot look like a clear day.
type Lane struct {
	pool  *pgxpool.Pool
	store *contacts.Store
	now   func() time.Time
	caps  scanCaps
}

// New shares the worklist clock with the contact change reader.
func New(pool *pgxpool.Pool, store *contacts.Store, now func() time.Time) Lane {
	return Lane{pool: pool, store: store, now: now}
}

// quietSuggestionCeilingDays: a silence longer than this leaves the Worklist;
// the contact's page still shows it. Day 180 stays, day 181 leaves.
const quietSuggestionCeilingDays = 180

// quietCeilingFrom is the candidate prefilter, two days loose for time of day
// and DST; quietSurvivors decides from the calendar day count.
func quietCeilingFrom(now time.Time) time.Time {
	return now.AddDate(0, 0, -(quietSuggestionCeilingDays + 2))
}

// Lapsed returns ranked reconnects and whether the scan left more candidates unread.
func (d Lane) Lapsed(
	ctx context.Context, scope attention.TaskScope, owner ids.UUID,
) ([]attention.QuietRelationship, bool, error) {
	actor, ok := principal.Actor(ctx)
	if !ok || actor.UserID.IsZero() {
		return nil, false, apperrors.ErrPermissionDenied
	}
	now := d.now()
	// One day looser than the rule. The derivation counts calendar days in the
	// installation zone, so it can reach QuietDays before the instant does.
	read := search.QuietRead{
		QuietBefore:  now.AddDate(0, 0, -(relstrength.QuietDays - 1)),
		TouchedAfter: quietCeilingFrom(now),
		AsOf:         now,
		Limit:        d.caps.decayPage() * d.caps.decayPageCount(),
		// Contacts this reader set aside, and senders capture judged
		// personal, an advisor or noise, are removed before the cap. Each
		// module renders the rule over its own table, and search takes it as
		// a hole because it never imports a sibling.
		Exclude: func(arg func(any) int) (string, error) {
			dismissed, err := contacts.NotDismissedClause(ctx, "e", now, arg)
			if err != nil {
				return "", err
			}
			reader := fmt.Sprintf("$%d", arg(actor.UserID))
			return dismissed + " AND " + capture.PrivateSenderClause("e", reader), nil
		},
	}
	switch scope {
	case attention.TasksMine:
		read.Owner = actor.UserID
	case attention.TasksOwnedBy:
		if owner.IsZero() {
			return nil, false, nil
		}
		read.Owner = owner
	case attention.TasksUnassigned:
		read.Unowned = true
	case attention.TasksVisible:
	}
	var lapsed []attention.QuietRelationship
	exhausted := false
	err := database.WithTx(ctx, d.pool, func(tx pgx.Tx) error {
		// Every page's candidates in one read; only the derivation goes page by page.
		quiet, err := search.QuietContacts(ctx, tx, read)
		if err != nil {
			return err
		}
		exhausted = len(quiet) < read.Limit
		for page := range slices.Chunk(quiet, d.caps.decayPage()) {
			if len(lapsed) >= decayLaneCap {
				exhausted = false
				break
			}
			found, err := d.quietPage(ctx, tx, page, now)
			if err != nil {
				return err
			}
			lapsed = append(lapsed, found...)
		}
		return nil
	})
	if err != nil {
		return nil, false, err
	}
	return rankReconnects(lapsed), !exhausted, nil
}

// decayCandidatePages is how many candidate pages one read may derive before
// it stops and reports the lane as possibly incomplete. Candidates the
// derivation rejects would otherwise hide a valid contact behind them.
const decayCandidatePages = 3

// quietPage derives one page of candidates and keeps the derived silences.
func (d Lane) quietPage(
	ctx context.Context, tx pgx.Tx, quiet []search.QuietContact, now time.Time,
) ([]attention.QuietRelationship, error) {
	candidates := make([]ids.ContactID, 0, len(quiet))
	for _, found := range quiet {
		candidates = append(candidates, ids.From[ids.ContactKind](found.Edge.ContactID))
	}
	touched, err := contact360.LastTouchFor(ctx, tx, candidates, contact360.AssembleOptions{AsOf: now})
	if err != nil {
		return nil, err
	}
	touches := make(map[ids.ContactID]relstrength.Touches, len(touched))
	for id, touch := range touched {
		touches[id] = touch.Touches()
	}
	zone, err := identity.ZoneAppliedTx(ctx, tx)
	if err != nil {
		return nil, err
	}
	changed, err := d.store.RelationshipChangesForContacts(ctx, tx, candidates, now, touches, zone)
	if err != nil {
		return nil, err
	}
	// Which of them still carries money, read in the same transaction. A
	// reader without the deal grant loses this one fact and keeps the row.
	funded, err := deals.OpenDealContacts(ctx, tx, candidates)
	if err != nil && !errors.Is(err, apperrors.ErrPermissionDenied) {
		return nil, err
	}
	return quietSurvivors(quiet, changed, funded, now), nil
}

func quietSurvivors(
	quiet []search.QuietContact,
	changed []contacts.ContactChanges,
	funded map[ids.UUID]bool,
	now time.Time,
) []attention.QuietRelationship {
	byContact := make(map[ids.UUID]contacts.ContactChanges, len(changed))
	for _, row := range changed {
		byContact[row.ContactID.UUID] = row
	}
	lapsed := make([]attention.QuietRelationship, 0, len(changed))
	for _, found := range quiet {
		edge := found.Edge
		row, ok := byContact[edge.ContactID]
		if !ok {
			continue
		}
		for _, change := range row.Changes {
			if change.Kind != relstrength.ChangeWentQuiet {
				continue
			}
			// Calendar days in the installation zone, the derivation's own unit.
			if change.Days > quietSuggestionCeilingDays {
				break
			}
			lapsed = append(lapsed, attention.QuietRelationship{
				ContactID:   row.ContactID.UUID,
				Name:        row.DisplayName,
				OwnerID:     found.OwnerID,
				QuietDays:   change.Days,
				LastAt:      change.At,
				Strength:    edge.StrengthOf(now),
				HasOpenDeal: funded[edge.ContactID],
			})
			break
		}
	}
	return lapsed
}

// The projection favors frequent exchanges. Rank the surviving contacts by
// open deals, relationship strength and time since the last exchange.
func rankReconnects(lapsed []attention.QuietRelationship) []attention.QuietRelationship {
	sort.SliceStable(lapsed, func(i, j int) bool {
		a, b := lapsed[i], lapsed[j]
		if a.HasOpenDeal != b.HasOpenDeal {
			return a.HasOpenDeal
		}
		if a.Strength.Strength != b.Strength.Strength {
			return a.Strength.Strength > b.Strength.Strength
		}
		return a.QuietDays > b.QuietDays
	})
	if len(lapsed) > decayLaneCap {
		return lapsed[:decayLaneCap]
	}
	return lapsed
}

type scanCaps struct{ candidates, pages int }

func (c scanCaps) decayPage() int      { return cmp.Or(c.candidates, decayCandidateCap) }
func (c scanCaps) decayPageCount() int { return cmp.Or(c.pages, decayCandidatePages) }
