// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package dealstatus

import (
	"context"
	"maps"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/systemtext"
)

func presentMove(ctx context.Context, f facts, card crmcontracts.DealStatusCard) crmcontracts.DealStatusCard {
	if card.Next == nil {
		return card
	}
	if systemtext.HasLocale(ctx) || f.say == "" {
		f.say = string(systemtext.Locale(ctx))
	}
	if f.say == f.lang {
		return card
	}
	rendered := nextMove(f)
	next := *card.Next
	next.Reason = rendered.Reason
	if rendered.Arguments != nil {
		arguments := map[string]any{}
		if next.Arguments != nil {
			arguments = maps.Clone(*next.Arguments)
		}
		maps.Copy(arguments, *rendered.Arguments)
		next.Arguments = &arguments
	}
	card.Next = &next
	return card
}

// reading is the deal as its card is written from it, and its fingerprint.
type reading struct {
	facts       facts
	move        crmcontracts.DealStatusCardMove
	input       StatusInput
	fingerprint string
}

// read gathers the deal and derives what the card is written from. The save
// runs it again, so both must derive the fingerprint the same way.
func (s *Service) read(ctx context.Context, userID ids.UserID, dealID ids.DealID) (reading, error) {
	f, err := s.gather(ctx, dealID)
	if err != nil {
		return reading{}, err
	}
	canonical := f
	canonical.say = f.lang
	mv, err := assessMove(canonical, decideMove(canonical))
	if err != nil {
		return reading{}, err
	}
	in := project(canonical, mv)
	fingerprint, err := Fingerprint(in, userID.UUID, s.routing(), f.now, f.loc, f.lang)
	return reading{facts: f, move: mv, input: in, fingerprint: fingerprint}, err
}

func (s *Service) cardAndTimeline(
	ctx context.Context, dealID ids.DealID, policy cardReadPolicy,
) (crmcontracts.DealStatusCard, []crmcontracts.Activity, error) {
	userID, err := actingUser(ctx)
	if err != nil {
		return crmcontracts.DealStatusCard{}, nil, err
	}
	// Authorize fresh facts before consulting a cached card.
	read, err := s.read(ctx, userID, dealID)
	if err != nil {
		return crmcontracts.DealStatusCard{}, nil, err
	}
	f, mv, in, fingerprint := read.facts, read.move, read.input, read.fingerprint
	verdict := s.decideFromCache(ctx, userID, dealID, fingerprint, policy, f.now)
	if verdict.serve {
		card := verdict.card
		card.MailCoverage = f.mailCoverage
		card.OurReply = ourReplyOnCard(f)
		if current, ok := unansweredInbound(f); ok {
			card.RequestBasis = requestBasis(f, current, basisCurrentRequest)
		}
		if card.Next != nil {
			next := *card.Next
			next.Basis = mv.Basis
			next.MailCoverage = f.mailCoverage
			next.Recommendation, next.Arguments = mv.Recommendation, mv.Arguments
			card.Next = &next
		}
		return presentMove(ctx, f, card), factActivities(f), nil
	}
	card, laneFailed := s.write(ctx, f, mv, in, verdict.askModel && !policy.factsOnly && mayWriteTheCard(ctx))
	if !mayWriteTheCard(ctx) {
		return presentMove(ctx, f, card), factActivities(f), nil
	}
	if laneFailed {
		// Caching a fallback would preserve a transient model failure
		// until the facts change.
		return presentMove(ctx, f, card), factActivities(f), nil
	}
	if err := s.save(ctx, userID, dealID, stored{
		Access:      accessForCard(f, in, mv),
		Fingerprint: fingerprint,
		GeneratedAt: card.GeneratedAt,
		GeneratedBy: card.GeneratedBy,
		Card:        card,
		FactsOnly:   policy.factsOnly && verdict.askModel && s.lane != nil,
	}, func(ctx context.Context) (string, error) {
		again, err := s.read(ctx, userID, dealID)
		return again.fingerprint, err
	}); err != nil {
		return crmcontracts.DealStatusCard{}, nil, err
	}
	return presentMove(ctx, f, card), factActivities(f), nil
}
