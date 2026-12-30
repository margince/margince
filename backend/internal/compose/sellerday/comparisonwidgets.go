// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package sellerday

import (
	"context"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/homereview"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// A trial uses a dedicated fixture database. Only the host can turn a model
// decision into a revision. The provider never receives the database handle.
type trialWidgets struct {
	db    *database.DB
	actor principal.Principal
	lines map[string]AdviceProposal
}

func trialSource(ref string) (AdviceSource, error) {
	kind, raw, _ := strings.Cut(ref, ":")
	switch kind {
	case "mail", sentKind, "history":
		kind = activityKind
	}
	id, err := ids.Parse(raw)
	if err != nil {
		return AdviceSource{}, err
	}
	return AdviceSource{Kind: kind, ID: id}, nil
}

func trialEvidence(f homereview.Fact, refs []string) ([]AdviceSource, error) {
	var sources []AdviceSource
	seen := map[ids.UUID]bool{}
	for _, ref := range refs {
		src, err := trialSource(ref)
		if err != nil {
			return nil, err
		}
		if !seen[src.ID] {
			sources = append(sources, src)
			seen[src.ID] = true
		}
	}
	for _, doc := range f.ShownDocuments() {
		if !seen[doc.Version] {
			sources = append(sources, AdviceSource{Kind: attachmentEvidence, ID: doc.Version})
			seen[doc.Version] = true
		}
	}
	if len(sources) == 0 || len(sources) > 32 {
		return nil, apperrors.ErrInvalidArgument
	}
	return sources, nil
}

func (w *trialWidgets) prepare(ctx context.Context, plan ComparisonPlan, in homereview.Input, local time.Time) error {
	proof := displayProof(in, w.actor.PassportID, homereview.Result{})
	facts := portfolio(in)
	w.lines = make(map[string]AdviceProposal, len(in.Facts))
	ctx = principal.WithActor(ctx, w.actor)
	return w.db.Tx(ctx, func(tx pgx.Tx) error {
		for _, f := range in.Facts {
			sources, err := trialEvidence(f, proof.Items[f.ID])
			if err != nil {
				return err
			}
			subject := sources[0]
			line := AdviceLine{Widget: "trial." + plan.ID.String(), SubjectType: subject.Kind, Subject: subject.ID, Source: subject.ID, Purpose: "priority"}
			attempt, err := PrepareAdvice(ctx, tx, line, local)
			if err != nil {
				return err
			}
			versions, err := adviceVersions(ctx, tx, line, sources, false)
			if err != nil {
				return err
			}
			for i, source := range sources {
				sources[i].Version = versions[sourceKey{source.Kind, source.ID}]
				if sources[i].Version == 0 {
					return apperrors.ErrNotFound
				}
			}
			w.lines[f.ID] = AdviceProposal{
				Line: line, Generation: attempt.Generation, Expected: attempt.Expected, Access: attempt.Access,
				Evidence: sources, Facts: facts[f.ID], Rules: "trial.v1", ReaderZone: local.Location().String(), Judged: local,
				MaxAge: 24 * time.Hour, GoodUntil: local.Add(min(24*time.Hour, plan.End.Sub(local))),
			}
		}
		return nil
	})
}

func (w *trialWidgets) readBack(ctx context.Context, d homereview.Decision, now time.Time) (homereview.Decision, error) {
	p, ok := w.lines[d.ID]
	if !ok {
		return homereview.Decision{}, apperrors.ErrNotFound
	}
	refs := make([]ids.UUID, 0, len(p.Evidence))
	for _, source := range p.Evidence {
		refs = append(refs, source.ID)
	}
	p.Summary = AdviceSummary{Action: d.Action, Reason: d.Why, ActionSources: refs, ReasonSources: refs}
	if d.Review != "" {
		p.Summary.When.DueOn = d.Review
		p.Summary.WhenSources = refs
	}
	ctx = principal.WithActor(ctx, w.actor)
	var answer homereview.Decision
	err := w.db.Tx(ctx, func(tx pgx.Tx) error {
		id, err := PublishAdvice(ctx, tx, p, now)
		if err != nil {
			return err
		}
		at := AdviceRead{Now: now, Zone: p.ReaderZone, Rules: p.Rules, Facts: p.Facts, When: p.Summary.When}
		v, err := CurrentAdvice(ctx, tx, p.Line, at)
		if err != nil {
			return err
		}
		if v.ID != id || !v.Validity.AllowAction {
			return apperrors.ErrConflict
		}
		// The saved line has no place for a lead's context and next step.
		answer = d
		answer.Action, answer.Why, answer.Review = v.Summary.Action, v.Summary.Reason, v.Summary.When.DueOn
		return nil
	})
	return answer, err
}
