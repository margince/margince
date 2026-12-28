// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package reporting

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	openapi_types "github.com/oapi-codegen/runtime/types"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	reportsapi "github.com/margince/margince/backend/internal/contracts/reports"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/langcopy"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// edition reads one edition as owners, the reader's measurable owners, may see
// it today.
func (s *Service) edition(ctx context.Context, tx pgx.Tx, owners MeasurableOwners, id ids.UUID) (reportsapi.ReportingEdition, []Fact, error) {
	var out reportsapi.ReportingEdition
	if err := editionPublishedToReader(ctx, tx, id); err != nil {
		return out, nil, err
	}
	var b bindings
	var redacted *time.Time
	query := "SELECT manifest,redacted_at FROM report_edition WHERE id=" + b.add(id)
	err := tx.QueryRow(ctx, query, b.values...).Scan(&out, &redacted)
	if err != nil {
		return out, nil, storedError(err)
	}
	if _, err := s.report(ctx, tx, ids.UUID(out.ReportId), false); err != nil {
		return out, nil, err
	}
	if !s.evaluator.FeaturesAvailable(ctx, out.Evaluation.Selection) {
		return reportsapi.ReportingEdition{}, nil, errFeatureUnavailable
	}
	facts, err := editionFacts(ctx, tx, id)
	if err != nil {
		return out, nil, err
	}
	visible, withheld, err := s.authority.Visible(ctx, tx, owners, out.Evaluation.Context, facts)
	if err != nil {
		return out, nil, err
	}
	contextWithheld, err := s.editionContextWithheld(ctx, tx, out.Evaluation.Context.Scope)
	if err != nil {
		return out, nil, err
	}
	ownerNarrowed := slices.ContainsFunc(visible, func(f Fact) bool { return f.OwnerWithheld })
	withheld = withheld || contextWithheld || ownerNarrowed || rosterNarrowed(owners, out.Evaluation.Context.MemberIds)
	out.Redacted = redacted != nil
	out.Withheld = withheld || out.Redacted
	if out.Withheld {
		out.Evaluation, err = s.evaluator.ProjectFrozen(out.Evaluation, visible)
		if err != nil {
			return out, nil, err
		}
	}
	if err := distinguishOwnerNames(ctx, tx, out.Evaluation.Charts); err != nil {
		return out, nil, err
	}
	return out, visible, nil
}

// editionPublishedToReader refuses an edition the reader's audience does not
// reach. The audience is the one recorded at publication, so a later
// expansion cannot make an originally private edition public.
func editionPublishedToReader(ctx context.Context, tx pgx.Tx, id ids.UUID) error {
	var b bindings
	audience, err := audienceClause(ctx, b.add)
	if err != nil {
		return err
	}
	published := "(SELECT owner_id,publication_audience AS audience,publication_team_id AS audience_team_id FROM report_edition WHERE id=" + b.add(id) + ") d"
	var permitted bool
	if err := tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM "+published+" WHERE "+audience+")", b.values...).Scan(&permitted); err != nil {
		return err
	}
	if !permitted {
		return storedError(pgx.ErrNoRows)
	}
	return nil
}

// editionFacts reads the contributions frozen with an edition, in a stable order.
func editionFacts(ctx context.Context, tx pgx.Tx, id ids.UUID) ([]Fact, error) {
	var b bindings
	statement := "SELECT fact FROM report_edition_contribution WHERE edition_id=" + b.add(id) + " ORDER BY metric,context_id,contribution_key"
	rows, err := tx.Query(ctx, statement, b.values...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[Fact])
}

// GetEdition rechecks current disclosure authority before returning frozen data.
func (s *Service) GetEdition(ctx context.Context, id ids.UUID) (reportsapi.ReportingEdition, error) {
	var out reportsapi.ReportingEdition
	err := s.store.db.TxIsolated(ctx, pgx.RepeatableRead, func(tx pgx.Tx) error { var err error; out, err = s.GetEditionTx(ctx, tx, id); return err })
	return out, err
}

// EditionExport is GetEdition with the reader's language, read in its snapshot.
// A file built from it names catalog entries as the reader's screen does.
func (s *Service) EditionExport(ctx context.Context, id ids.UUID) (reportsapi.ReportingEdition, langcopy.Spoken, error) {
	var out reportsapi.ReportingEdition
	var names langcopy.Spoken
	err := s.store.db.TxIsolated(ctx, pgx.RepeatableRead, func(tx pgx.Tx) error {
		var err error
		out, err = s.GetEditionTx(ctx, tx, id)
		names = s.readerCopy(ctx, tx)
		return err
	})
	return out, names, err
}

// GetEditionTx shares the caller’s snapshot while applying edition read authority.
func (s *Service) GetEditionTx(ctx context.Context, tx pgx.Tx, id ids.UUID) (reportsapi.ReportingEdition, error) {
	if err := auth.Require(ctx, "report_edition", principal.ActionRead); err != nil {
		return reportsapi.ReportingEdition{}, err
	}
	owners, err := s.authority.MeasurableOwnerSet(ctx, tx)
	if err != nil {
		return reportsapi.ReportingEdition{}, err
	}
	out, _, err := s.edition(ctx, tx, owners, id)
	if err != nil {
		return out, err
	}
	return out, s.editionQuestions(ctx, tx, &out)
}

// ListEditions projects retained editions through the current reader’s permissions.
func (s *Service) ListEditions(ctx context.Context, reportID ids.UUID, after *ids.UUID, limit int) (reportsapi.ReportingEditionList, error) {
	out := reportsapi.ReportingEditionList{Data: []reportsapi.ReportingEdition{}}
	if err := auth.Require(ctx, "report_edition", principal.ActionRead); err != nil {
		return out, err
	}
	// Every entry re-authorizes its evidence; bound the multiplied read cost.
	limit = max(1, min(5, limit))
	err := s.store.db.TxIsolated(ctx, pgx.RepeatableRead, func(tx pgx.Tx) error {
		if _, err := s.report(ctx, tx, reportID, false); err != nil {
			return err
		}
		var b bindings
		audience, err := audienceClause(ctx, b.add)
		if err != nil {
			return err
		}
		where := "report_id=" + b.add(reportID)
		if after != nil {
			where += " AND id<" + b.add(*after)
		}
		query := "SELECT d.id FROM (SELECT id,owner_id,publication_audience AS audience,publication_team_id AS audience_team_id FROM report_edition WHERE " + where + ") d WHERE " + audience + " ORDER BY d.id DESC LIMIT " + b.add(limit+1)
		rows, err := tx.Query(ctx, query, b.values...)
		if err != nil {
			return err
		}
		editionIDs, err := pgx.CollectRows(rows, pgx.RowTo[ids.UUID])
		if err != nil {
			return err
		}
		if len(editionIDs) > limit {
			cursor := editionIDs[limit-1].String()
			out.NextCursor = &cursor
			editionIDs = editionIDs[:limit]
		}
		owners, err := s.authority.MeasurableOwnerSet(ctx, tx)
		if err != nil {
			return err
		}
		for _, id := range editionIDs {
			edition, _, err := s.edition(ctx, tx, owners, id)
			if errors.Is(err, errFeatureUnavailable) {
				continue
			}
			if err != nil {
				return err
			}
			out.Data = append(out.Data, edition)
		}
		return nil
	})
	return out, err
}

// EditionEvidence returns only currently authorized contributions from the saved capture.
func (s *Service) EditionEvidence(ctx context.Context, id ids.UUID, metric commonapi.ReportingMetricID, contextID, group string, through *time.Time, cursor *string, limit int) (reportsapi.ReportingEvidence, error) {
	if err := auth.Require(ctx, "report_edition", principal.ActionRead); err != nil {
		return reportsapi.ReportingEvidence{}, err
	}
	var out reportsapi.ReportingEvidence
	err := s.store.db.TxIsolated(ctx, pgx.RepeatableRead, func(tx pgx.Tx) error {
		owners, err := s.authority.MeasurableOwnerSet(ctx, tx)
		if err != nil {
			return err
		}
		edition, facts, err := s.edition(ctx, tx, owners, id)
		if err != nil {
			return err
		}
		out, err = evidencePage(edition.Evaluation.Context, facts, metric, contextID, group, through, cursor, limit)
		return err
	})
	return out, err
}

// Compare withholds deltas when edition contexts cannot be compared honestly.
func (s *Service) Compare(ctx context.Context, left, right ids.UUID) (reportsapi.ReportingComparison, error) {
	out := reportsapi.ReportingComparison{Deltas: []reportsapi.ReportingDelta{}}
	if err := auth.Require(ctx, "report_edition", principal.ActionRead); err != nil {
		return out, err
	}
	err := s.store.db.TxIsolated(ctx, pgx.RepeatableRead, func(tx pgx.Tx) error {
		owners, err := s.authority.MeasurableOwnerSet(ctx, tx)
		if err != nil {
			return err
		}
		a, _, err := s.edition(ctx, tx, owners, left)
		if err != nil {
			return err
		}
		b, _, err := s.edition(ctx, tx, owners, right)
		if err != nil {
			return err
		}
		out.Left, out.Right = a, b
		reason := comparisonReason(a, b)
		out.Compatible = reason == ""
		if reason != "" {
			out.Reason = &reason
		} else {
			out.Deltas = comparisonDeltas(a, b)
		}
		return nil
	})
	return out, err
}

func (s *Service) editionContextWithheld(ctx context.Context, tx pgx.Tx, scope commonapi.ReportingScope) (bool, error) {
	if _, scopeErr := s.authority.Scope(ctx, tx, scope, false); scopeErr != nil {
		if !errors.Is(scopeErr, apperrors.ErrNotFound) && !errors.Is(scopeErr, apperrors.ErrPermissionDenied) {
			return false, scopeErr
		}
		return true, nil
	}
	if !auth.Allows(ctx, "sales_target", principal.ActionRead) {
		return true, nil
	}
	return false, nil
}

// rosterNarrowed answers whether a stored roster names owners the reader may
// not measure one by one. A company or team edition is open to every seat for
// totals, but its owner list and targets are not.
func rosterNarrowed(owners MeasurableOwners, roster []openapi_types.UUID) bool {
	return slices.ContainsFunc(roster, func(id openapi_types.UUID) bool {
		return !owners.Includes(ids.UUID(id))
	})
}
