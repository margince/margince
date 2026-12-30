// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package attention

import (
	"context"
	"slices"

	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// DealPanel keeps the list context. A single-row refresh cannot say whether
// a colleague touched the deal or the reader has seen it in the morning brief.
func (s *Service) DealPanel(ctx context.Context) (HomeDealsRead, error) {
	if err := auth.RequireMember(ctx); err != nil {
		return HomeDealsRead{}, err
	}
	var read HomeDealsRead
	err := s.inSnapshot(ctx, ReadHomeDeals, func(ctx context.Context) error {
		rows, err := s.readHomeDeals(ctx)
		if err != nil {
			return err
		}
		day, err := s.readHomeDay(ctx, rows.MailCovered)
		if err != nil {
			rows.Failed = append(rows.Failed, "tasks")
		} else {
			rows.Failed = append(rows.Failed, unavailableNames(day)...)
			homeTaskInstructions(day.Queue, rows.Rows)
			carryReviewMoves(rows.Rows, day.Queue)
		}
		read = rows
		read.PanelReadAt = s.now()
		return ctx.Err()
	})
	if err != nil {
		return HomeDealsRead{}, err
	}
	return read, nil
}

// LeadPanel keeps lead ranks tied to the list the reader can see.
type LeadPanel struct {
	Rows            []contacts.HomeLead
	Order           []ids.UUID
	Folded, Dormant int
}

// LeadPanel returns leads in the reader's existing attention order.
func (s *Service) LeadPanel(ctx context.Context, page contacts.LeadCardWindow) (LeadPanel, error) {
	if err := auth.RequireMember(ctx); err != nil {
		return LeadPanel{}, err
	}
	var out LeadPanel
	err := s.inSnapshot(ctx, ReadHomeDeals, func(ctx context.Context) error {
		loc, err := s.forReader().location(ctx)
		if err != nil {
			return err
		}
		review := s.independentReview(ctx)
		page.Reviewed = slices.Clone(page.Reviewed)
		for id := range leadDecisions(review) {
			if !slices.Contains(page.Reviewed, id) {
				page.Reviewed = append(page.Reviewed, id)
			}
		}
		rows, err := s.readHomeLeads(ctx, &page)
		if err != nil {
			return err
		}
		out = LeadPanel{Rows: rows, Order: LeadOrder(rows, s.now().In(loc), review), Folded: page.Folded, Dormant: page.Dormant}
		return ctx.Err()
	})
	if err != nil {
		return LeadPanel{}, err
	}
	return out, nil
}
