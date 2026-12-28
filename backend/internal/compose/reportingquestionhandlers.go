// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"errors"
	"net/http"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/analyticsquery"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	reportsapi "github.com/margince/margince/backend/internal/contracts/reports"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// errQuestionRestricted ends a card's transaction before any figure is read,
// for a reader the card is restricted for. It is answered, not refused.
var errQuestionRestricted = errors.New("compose: the question card is restricted for this reader")

// restrictedQuestionAnswer is a restricted card's answer: its binding and no figure.
func restrictedQuestionAnswer(binding *reportsapi.ReportingQuestionBinding) reportsapi.ReportingQuestionAnswer {
	return reportsapi.ReportingQuestionAnswer{Status: reportsapi.ReportingQuestionAnswerStatusRestricted, Binding: binding}
}

// AnswerReportingQuestionCard implements GET /analytics/reports/{id}/questions/{card_id}/answer.
func (h analyticsQueryHandlers) AnswerReportingQuestionCard(
	w http.ResponseWriter, r *http.Request, id commonapi.Id, cardID string, params reportsapi.AnswerReportingQuestionCardParams,
) {
	ctx := r.Context()
	var (
		query   analyticsquery.Query
		answer  AnalyticsAnswer
		binding *reportsapi.ReportingQuestionBinding
	)
	err := h.db.TxIsolated(ctx, pgx.RepeatableRead, func(tx pgx.Tx) error {
		card, scope, err := h.reportMetrics.QuestionCardIn(ctx, tx, ids.UUID(id), params.Revision, cardID)
		if err != nil {
			return err
		}
		binding = card.Binding
		var restricted bool
		query, restricted, err = resolveCard(ctx, tx, card, scope)
		if err != nil {
			return err
		}
		if restricted {
			return errQuestionRestricted
		}
		answer, err = RunAnalyticsQuery(ctx, tx, query, h.floor)
		return err
	})
	if errors.Is(err, errQuestionRestricted) {
		httperr.WriteJSON(w, http.StatusOK, restrictedQuestionAnswer(binding))
		return
	}
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	labelled := h.labelledAnswer(ctx, query, answer)
	httperr.WriteJSON(w, http.StatusOK, reportsapi.ReportingQuestionAnswer{
		Status: reportsapi.ReportingQuestionAnswerStatusAnswered, Binding: binding, Answer: &labelled,
	})
}

// ExplainReportingQuestionCard implements POST /analytics/reports/{id}/questions/{card_id}/explain.
// A reader the card is restricted for is answered as for a card that is not
// there.
func (h analyticsQueryHandlers) ExplainReportingQuestionCard(
	w http.ResponseWriter, r *http.Request, id commonapi.Id, cardID string, params reportsapi.ExplainReportingQuestionCardParams,
) {
	var body reportsapi.ReportRunCell
	if !httperr.Decode(w, r, &body) {
		return
	}
	ctx := r.Context()
	var out AnalyticsExplanation
	if err := h.db.TxIsolated(ctx, pgx.RepeatableRead, func(tx pgx.Tx) error {
		card, scope, err := h.reportMetrics.QuestionCardIn(ctx, tx, ids.UUID(id), params.Revision, cardID)
		if err != nil {
			return err
		}
		query, restricted, err := resolveCard(ctx, tx, card, scope)
		if err != nil {
			return err
		}
		if restricted {
			return apperrors.ErrNotFound
		}
		explain := analyticsquery.Explain{Query: query}
		if body.Group != nil {
			explain.Group = *body.Group
		}
		out, err = ExplainAnalyticsCell(ctx, tx, explain, h.floor)
		return err
	}); err != nil {
		httperr.Write(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, h.labelledExplanation(ctx, out))
}
