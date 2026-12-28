// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package reporting

import (
	"context"

	"github.com/jackc/pgx/v5"
	openapi_types "github.com/oapi-codegen/runtime/types"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	reportsapi "github.com/margince/margince/backend/internal/contracts/reports"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// PublishGoalPlan makes the draft the agreed goals. Twelve monthly targets, the
// publication and their audit rows commit together. If one fails, none does and
// the previous publication stays in force.
func (s *Service) PublishGoalPlan(ctx context.Context, owner ids.UUID, year int, version int64, in reportsapi.SalesGoalPublishInput) (reportsapi.SalesGoalPlan, error) {
	if !in.ConfirmAgreed {
		return reportsapi.SalesGoalPlan{}, refuse("confirm_agreed", "required", "confirm these are the goals you agreed together")
	}
	if err := checkGoalReason(in.Reason); err != nil {
		return reportsapi.SalesGoalPlan{}, err
	}
	author, err := actorID(ctx)
	if err != nil {
		return reportsapi.SalesGoalPlan{}, err
	}
	var out reportsapi.SalesGoalPlan
	err = s.store.db.Tx(ctx, func(tx pgx.Tx) error {
		before, err := s.planForWrite(ctx, tx, owner, year, version)
		if err != nil {
			return err
		}
		if before == nil || before.Draft == nil {
			return refuse("plan", "no_draft", "save a draft before you publish")
		}
		history, err := goalRevisions(ctx, tx, before.ID)
		if err != nil {
			return err
		}
		draft := revisionAt(history, before.Draft)
		if err := s.checkPublishable(ctx, tx, *before, *draft); err != nil {
			return err
		}
		links, err := s.writeGoalMonths(ctx, tx, *before, draft.Months, in.Reason)
		if err != nil {
			return err
		}
		revision := goalRevision{Revision: nextRevision(history), Kind: goalKindPublished, Months: draft.Months, Declared: draft.Declared, Origin: draft.Origin, Reason: in.Reason, Targets: links, CreatedBy: author, CreatedAt: s.now()}
		if err := insertGoalRevision(ctx, tx, before.ID, revision); err != nil {
			return err
		}
		after := *before
		after.Published, after.Draft, after.Withdrawn = &revision.Revision, nil, nil
		after.Version, after.UpdatedAt = after.Version+1, s.now()
		if err := updateGoalPlan(ctx, tx, after); err != nil {
			return err
		}
		out, err = s.afterWrite(ctx, tx, before, after, "publish")
		return err
	})
	return out, err
}

// checkPublishable holds the rules a draft may break and a publication may not.
func (s *Service) checkPublishable(ctx context.Context, tx pgx.Tx, plan goalPlan, draft goalRevision) error {
	total, complete, err := monthTotal(draft.Months)
	if err != nil {
		return err
	}
	if !complete {
		return refuse("months", "incomplete", "set every month before you publish; a month may be zero")
	}
	if total <= 0 {
		return refuse("months", "zero_total", "the yearly goal must be more than zero")
	}
	if draft.Declared != nil && *draft.Declared != total {
		return refuse("declared_total_minor", "mismatch", "the months must add up to the yearly goal")
	}
	calendar, err := s.calendar(ctx, tx)
	if err != nil {
		return err
	}
	if calendar.Currency != plan.Currency {
		return refuse("currency", "other_currency", "this plan is kept in "+plan.Currency+" and reporting now uses "+calendar.Currency+"; start a new draft after the reporting currency is settled")
	}
	return nil
}

// writeGoalMonths writes each month through the target writers and returns the
// twelve revisions the publication links to.
func (s *Service) writeGoalMonths(ctx context.Context, tx pgx.Tx, plan goalPlan, months []*int64, reason string) ([]goalTargetLink, error) {
	existing, err := yearTargets(ctx, tx, []ids.UUID{plan.OwnerID}, plan.Year, true)
	if err != nil {
		return nil, err
	}
	links := make([]goalTargetLink, 0, goalMonths)
	for index, value := range months {
		month := index + 1
		if cell, ok := existing[plan.OwnerID][month]; ok && cell.Unit != plan.Currency {
			return nil, refuse("months", "other_currency", "a target for this month is kept in "+cell.Unit+"; correct it before you publish")
		}
		link, err := s.publishMonth(ctx, tx, plan.OwnerID, plan.Year, month, *value, false, reason, existing[plan.OwnerID])
		if err != nil {
			return nil, err
		}
		links = append(links, link)
	}
	return links, nil
}

// ListGoalSellers lists the caller and every colleague whose goals they may read.
func (s *Service) ListGoalSellers(ctx context.Context, year int) (reportsapi.SalesGoalRoster, error) {
	var out reportsapi.SalesGoalRoster
	err := s.store.db.Tx(ctx, func(tx pgx.Tx) error {
		self, err := actorID(ctx)
		if err != nil {
			return err
		}
		if _, err := s.goalAccess(ctx, tx, self); err != nil {
			return err
		}
		calendar, err := s.calendar(ctx, tx)
		if err != nil {
			return err
		}
		owners, err := s.authority.MembersFor(ctx, tx, commonapi.ReportingScope{})
		if err != nil {
			return err
		}
		measured, err := s.authority.MeasurableOwners(ctx, tx, owners)
		if err != nil {
			return err
		}
		out = reportsapi.SalesGoalRoster{Year: year, Currency: calendar.Currency}
		out.Data, err = s.rosterSellers(ctx, tx, self, measured, year)
		return err
	})
	return out, err
}

// rosterRow is one seller of the roster with the plan they hold for the year.
type rosterRow struct {
	id                                  ids.UUID
	name                                string
	exists, draft, published, withdrawn bool
	drafted                             []*int64
	currency                            string
}

// header is the plan's revisions as the state reading needs them.
func (r rosterRow) header() goalPlan {
	header := goalPlan{}
	one := int64(1)
	if r.draft {
		header.Draft = &one
	}
	if r.published {
		header.Published = &one
	}
	if r.withdrawn {
		header.Withdrawn = &one
	}
	return header
}

func (s *Service) rosterSellers(ctx context.Context, tx pgx.Tx, self ids.UUID, measured []ids.UUID, year int) ([]reportsapi.SalesGoalSeller, error) {
	sellers := append([]ids.UUID{self}, measured...)
	rows, err := tx.Query(ctx, `SELECT u.id, COALESCE(u.display_name,''), p.version IS NOT NULL, p.draft_revision IS NOT NULL, p.published_revision IS NOT NULL, p.withdrawn_revision IS NOT NULL, d.months, COALESCE(p.currency,'')
		FROM app_user u LEFT JOIN sales_goal_plan p ON p.owner_id=u.id AND p.year=$2
		LEFT JOIN sales_goal_plan_revision d ON d.plan_id=p.id AND d.revision=p.draft_revision
		WHERE u.id=ANY($1) ORDER BY u.id=$3 DESC, u.display_name, u.id`, sellers, year, self)
	if err != nil {
		return nil, err
	}
	found, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (rosterRow, error) {
		var out rosterRow
		return out, r.Scan(&out.id, &out.name, &out.exists, &out.draft, &out.published, &out.withdrawn, &out.drafted, &out.currency)
	})
	if err != nil {
		return nil, err
	}
	drift, err := s.GoalPlanDrift(ctx, tx, sellers, year)
	if err != nil {
		return nil, err
	}
	live, err := yearTargets(ctx, tx, sellers, year, false)
	if err != nil {
		return nil, err
	}
	calendar, err := s.calendar(ctx, tx)
	if err != nil {
		return nil, err
	}
	out := make([]reportsapi.SalesGoalSeller, 0, len(found))
	for _, seller := range found {
		edit, err := s.goalWriteReachesCaller(ctx, tx, seller.id)
		if err != nil {
			return nil, err
		}
		entry := reportsapi.SalesGoalSeller{OwnerId: openapi_types.UUID(seller.id), Name: seller.name, State: goalPlanState(seller.header(), drift[seller.id]), CanEdit: edit}
		if total, complete, err := monthTotal(liveMonths(live[seller.id], calendar.Currency)); err == nil && complete {
			entry.TotalMinor = &total
		}
		// A draft is read by the seller it is for and by whoever may edit it.
		// Its months are kept in the plan currency, so only that one is totalled.
		if total, complete, err := monthTotal(seller.drafted); err == nil && complete && (edit || seller.id == self) && seller.currency == calendar.Currency {
			entry.DraftTotalMinor = &total
		}
		out = append(out, entry)
	}
	return out, nil
}
