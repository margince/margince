// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package sellerday

import (
	"context"
	"slices"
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
	db      *database.DB
	actor   principal.Principal
	lines   map[string]AdviceProposal
	saved   map[string]savedDecision
	reused  map[string]homereview.Decision
	expired map[string]bool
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

// trialEvidence lists the subject first, then its documents, activities and
// contacts. A project is no evidence kind; the portfolio check guards its access.
func trialEvidence(f homereview.Fact, refs []string) ([]AdviceSource, error) {
	var sources []AdviceSource
	seen := map[ids.UUID]bool{}
	add := func(src AdviceSource) {
		if !seen[src.ID] {
			sources = append(sources, src)
			seen[src.ID] = true
		}
	}
	for _, ref := range refs {
		src, err := trialSource(ref)
		if err != nil {
			return nil, err
		}
		if src.Kind == projectKind {
			continue
		}
		add(src)
		if len(sources) == 1 {
			for _, doc := range f.ShownDocuments() {
				add(AdviceSource{Kind: attachmentEvidence, ID: doc.Version})
			}
		}
	}
	if len(sources) == 0 {
		return nil, apperrors.ErrInvalidArgument
	}
	slices.SortStableFunc(sources[1:], func(a, b AdviceSource) int { return a.contactRank() - b.contactRank() })
	return sources, nil
}

func (s AdviceSource) contactRank() int {
	if s.Kind == contactEvidence || s.Kind == companyEvidence {
		return 1
	}
	return 0
}

// citedSources fits a long history to one saved line. The subject and the
// record the decision cites always stay.
func citedSources(sources []AdviceSource, cited string) []AdviceSource {
	out := slices.Clone(sources)
	if i := slices.IndexFunc(out, func(s AdviceSource) bool { return s.ID.String() == cited }); i > 0 {
		src := out[i]
		out = slices.Insert(slices.Delete(out, i, i+1), 1, src)
	}
	return out[:min(len(out), adviceSources)]
}

func (w *trialWidgets) prepare(ctx context.Context, plan ComparisonPlan, in homereview.Input, local time.Time) error {
	proof := displayProof(in, w.actor.PassportID, homereview.Result{})
	facts := portfolio(in)
	if facts["context"] == "" {
		return apperrors.ErrInvalidArgument
	}
	linked := in.LinkedEvidence()
	w.reused = map[string]homereview.Decision{}
	w.expired = map[string]bool{}
	w.lines = make(map[string]AdviceProposal, len(in.Facts))
	ctx = principal.WithActor(ctx, w.actor)
	return w.db.Tx(ctx, func(tx pgx.Tx) error {
		var live, heads int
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
			moreLive, moreHeads := attempt.adds()
			live, heads = live+moreLive, heads+moreHeads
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
				Evidence: sources, Facts: homereview.AdviceFacts(append(linked[f.ID], facts[f.ID], facts["context"], local.Location().String()), homereview.AdviceTiming{}), Rules: "trial.v2", ReaderZone: local.Location().String(), Judged: local,
				MaxAge: homereview.AdviceDays * 24 * time.Hour, GoodUntil: plan.End,
			}
			if err := w.reuse(ctx, tx, f, w.lines[f.ID]); err != nil {
				return err
			}
		}
		// Every line must fit before the model call, or paid answers cannot be saved.
		return checkLineBudget(ctx, tx, pgx.NamedArgs{adviceReaderArg: w.actor.UserID}, live, heads)
	})
}

func (w *trialWidgets) readBack(ctx context.Context, d homereview.Decision, now time.Time) (homereview.Decision, error) {
	p, ok := w.lines[d.ID]
	if !ok {
		return homereview.Decision{}, apperrors.ErrNotFound
	}
	// A skip may omit its reason. Home shows no line for it, so none is saved.
	if strings.TrimSpace(d.Why) == "" {
		return d, nil
	}
	p.Evidence = citedSources(p.Evidence, d.Evidence)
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
	var revision ids.UUID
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
		revision = id
		answer = d
		answer.Action, answer.Why, answer.Review = v.Summary.Action, v.Summary.Reason, v.Summary.When.DueOn
		return nil
	})
	if err == nil {
		w.saved[d.ID] = savedDecision{revision: revision, decision: answer}
	}
	return answer, err
}
