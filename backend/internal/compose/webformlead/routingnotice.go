// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package webformlead

import (
	"context"
	"errors"
	"strings"

	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/modules/notices"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/provenance"
	"github.com/margince/margince/backend/internal/shared/ports/workflow"
)

// websiteLeadRouting commits the first assignment and its arrival notice together.
// The wrapped handler declines already-owned leads, so reassignment cannot
// announce an old post again.
// A form whose leads wait for a team keeps its leads out of the assignment.
type websiteLeadRouting struct {
	workflow.Handler
	db       *database.DB
	announce *Announcer
}

// RoutingWithArrival adds the accepted post's owner notice to lead assignment.
//
//nolint:ireturn // Workflow registration accepts handlers; the wrapper keeps its delegate private.
func RoutingWithArrival(db *database.DB, handler workflow.Handler, announce *Announcer) workflow.Handler {
	return websiteLeadRouting{Handler: handler, db: db, announce: announce}
}

func (w websiteLeadRouting) Apply(ctx context.Context, ev workflow.Event, eff workflow.Effect, token *workflow.ApprovalToken) (workflow.RunResult, error) {
	var out workflow.RunResult
	var declined error
	err := database.WithWriteTx(ctx, w.db.Pool(), func(bound context.Context) error {
		// Form and post are server-owned facts. The arrival rechecks what the
		// colleague it tells may read.
		lookup := principal.SystemActing(bound, "system:website-lead-owner")
		post, err := w.postOf(lookup, ev.Entity.ID)
		if err != nil {
			return err
		}
		target := notices.Target{Type: leadType, ID: ev.Entity.ID}
		if post != nil && !post.planned {
			left, err := w.announce.LeaveToTeam(lookup, post.form, post.note, target)
			if err != nil {
				return err
			}
			if left {
				declined = workflow.Declined("the website form leaves this lead for its team to claim")
				return nil
			}
		}
		out, err = w.Handler.Apply(bound, ev, eff, token)
		if _, ok := errors.AsType[*workflow.DeclinedError](err); ok {
			declined = err
			return nil
		}
		if err != nil || post == nil || post.planned {
			return err
		}
		err = w.announce.Tell(lookup, post.form, post.note, target)
		if errors.Is(err, apperrors.ErrNotFound) {
			return nil
		}
		return err
	})
	if err != nil {
		return out, err
	}
	return out, declined
}

// landedPost is the accepted post a website lead was created from.
type landedPost struct {
	form, note ids.UUID
	// planned says a handling plan took the post when it landed.
	planned bool
}

// postOf reads the post behind a live lead; nil when no website form made it.
func (w websiteLeadRouting) postOf(ctx context.Context, leadID ids.UUID) (*landedPost, error) {
	lead, err := contacts.NewStore(w.db).GetLead(ctx, ids.From[ids.LeadKind](leadID), storekit.LiveOnly)
	if errors.Is(err, apperrors.ErrNotFound) || errors.Is(err, apperrors.ErrArchived) {
		return nil, nil //nolint:nilnil // a lead that is gone has no post to announce, and that is no failure
	}
	if err != nil {
		return nil, err
	}
	if lead.SourceSystem == nil || *lead.SourceSystem != provenance.WebFormSource || lead.SourceId == nil {
		return nil, nil //nolint:nilnil // not a website lead
	}
	formText, submission, found := strings.Cut(*lead.SourceId, ":")
	formID, err := ids.Parse(formText)
	if !found || submission == "" || err != nil {
		return nil, nil //nolint:nilnil,nilerr // a malformed historical source id names no form
	}
	notes, _, err := activities.NewStore(w.db).ListActivities(ctx, activities.ListActivitiesInput{
		Kind: new("note"), SourceSystem: new(provenance.WebFormSource), SourceIDs: []string{*lead.SourceId},
		EntityType: new(leadType), EntityID: &leadID, Limit: new(1),
	})
	if err != nil || len(notes) == 0 || notes[0].WebForm == nil {
		return nil, err
	}
	return &landedPost{form: formID, note: ids.UUID(notes[0].Id), planned: notes[0].WebForm.HandlingAutomationId != nil}, nil
}
