// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"

	activitiesapi "github.com/margince/margince/backend/internal/contracts/activities"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

const (
	reviewQuestionsField = "questions"
	reviewActiveField    = "active"
	reviewMultipleChoice = "multiselect"
)

// ReviewDefinitionError identifies an invalid question or choice without
// accepting a partial template that would lose an administrator's intent.
type ReviewDefinitionError struct{ Field, Detail string }

func (e *ReviewDefinitionError) Error() string { return e.Detail }

// FieldFault connects definition errors to the standard validation response.
func (e *ReviewDefinitionError) FieldFault() (string, string, string) {
	return e.Field, "invalid_review_definition", e.Detail
}

func validateReviewQuestions(questions []ReviewQuestion) error {
	if len(questions) == 0 {
		return &ReviewDefinitionError{Field: reviewQuestionsField, Detail: "At least one question is required"}
	}
	seen := map[string]bool{}
	for _, q := range questions {
		if strings.TrimSpace(q.Key) == "" || strings.TrimSpace(q.Label) == "" || seen[q.Key] {
			return &ReviewDefinitionError{Field: reviewQuestionsField, Detail: "Questions need unique keys and non-empty labels"}
		}
		seen[q.Key] = true
		switch q.Type {
		case "text":
			if len(q.Options) != 0 {
				return &ReviewDefinitionError{Field: reviewQuestionsField, Detail: "Text questions cannot carry options"}
			}
		case reviewMultipleChoice:
			if len(q.Options) == 0 {
				return &ReviewDefinitionError{Field: reviewQuestionsField, Detail: "Multiple-choice questions need options"}
			}
			options := map[string]bool{}
			for _, option := range q.Options {
				if strings.TrimSpace(option) == "" || options[option] {
					return &ReviewDefinitionError{Field: reviewQuestionsField, Detail: "Options must be non-empty and unique"}
				}
				options[option] = true
			}
		default:
			return &ReviewDefinitionError{Field: reviewQuestionsField, Detail: "Unsupported question type"}
		}
	}
	return nil
}

func validateReviewAnswers(questions []ReviewQuestion, answers map[string]string, choices map[string][]string) error {
	var textQuestions []ReviewQuestion
	asked := map[string]ReviewQuestion{}
	for _, q := range questions {
		asked[q.Key] = q
		if q.Type == "text" {
			textQuestions = append(textQuestions, q)
		}
	}
	if err := validateAnswers(textQuestions, answers); err != nil {
		return err
	}
	for key, selected := range choices {
		q, ok := asked[key]
		if !ok || q.Type != reviewMultipleChoice {
			return &UnknownAnswerError{Key: key}
		}
		allowed := map[string]bool{}
		for _, option := range q.Options {
			allowed[option] = true
		}
		seen := map[string]bool{}
		for _, value := range selected {
			if !allowed[value] || seen[value] {
				return &ReviewDefinitionError{Field: "choice_answers", Detail: "Selected choices must be unique options from the question"}
			}
			seen[value] = true
		}
	}
	for _, q := range questions {
		if q.Type == reviewMultipleChoice && q.Required && len(choices[q.Key]) == 0 {
			return &MissingAnswerError{Key: q.Key, Label: q.Label}
		}
	}
	return nil
}

// UpdateReviewTemplate changes the questions future reviews ask, or retires or
// restores the template. Submitted responses keep their own snapshot; version
// checking prevents overwriting a concurrent edit.
func (s *Store) UpdateReviewTemplate(ctx context.Context, id ids.UUID, req activitiesapi.UpdateActivityReviewTemplateRequest) (activitiesapi.ActivityReviewTemplate, error) {
	if err := auth.Require(ctx, "custom_field", principal.ActionUpdate); err != nil {
		return activitiesapi.ActivityReviewTemplate{}, err
	}
	// The table's trigger names a built-in question's catalog key while the
	// question reads as shipped, so the save carries no key of its own.
	raw, err := encodedReviewQuestions(req.Questions)
	if err != nil {
		return activitiesapi.ActivityReviewTemplate{}, err
	}
	var result activitiesapi.ActivityReviewTemplate
	err = s.tx(ctx, func(tx pgx.Tx) error {
		before, err := scanReviewTemplate(tx.QueryRow(ctx, `SELECT `+reviewTemplateColumns+` FROM activity_review_template WHERE id=$1 FOR UPDATE`, id))
		if errors.Is(err, pgx.ErrNoRows) {
			return apperrors.ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("read template: %w", err)
		}
		if before.Version == nil || *before.Version != req.Version {
			return apperrors.ErrConflict
		}
		if raw, err = unlessStoredQuestions(ctx, tx, id, raw); err != nil {
			return err
		}
		// The audit pair holds only the fields the request changed.
		was, now := map[string]any{}, map[string]any{}
		if raw != nil {
			was[reviewQuestionsField] = before.Questions
		}
		if err := noteActiveChange(ctx, tx, req.Active, before, was, now); err != nil {
			return err
		}
		if len(was) == 0 {
			result = before
			return nil
		}
		result, err = scanReviewTemplate(tx.QueryRow(ctx,
			`UPDATE activity_review_template SET questions = COALESCE($2, questions), active = COALESCE($3, active)
			  WHERE id=$1 RETURNING `+reviewTemplateColumns, id, raw, req.Active))
		if storekit.IsUniqueViolation(err) {
			return apperrors.ErrConflict
		}
		if err != nil {
			return fmt.Errorf("update template: %w", err)
		}
		if raw != nil {
			now[reviewQuestionsField] = result.Questions
		}
		return recordReviewTemplateUpdate(ctx, tx, id, was, now)
	})
	return result, err
}

// encodedReviewQuestions is the validated questions as stored, or nil when the
// request leaves the questions alone.
func encodedReviewQuestions(wire *[]commonapi.ReviewQuestion) ([]byte, error) {
	if wire == nil {
		return nil, nil
	}
	questions := reviewQuestionsFromWire(*wire)
	if err := validateReviewQuestions(questions); err != nil {
		return nil, err
	}
	encoded, err := json.Marshal(questions)
	if err != nil {
		return nil, fmt.Errorf("encode template: %w", err)
	}
	return encoded, nil
}

// noteActiveChange puts a retire or restore in the audit pair. A restore first
// retires the template the outcome asked until now.
func noteActiveChange(ctx context.Context, tx pgx.Tx, active *bool, before activitiesapi.ActivityReviewTemplate, was, now map[string]any) error {
	if active == nil || *active == before.Active {
		return nil
	}
	was[reviewActiveField], now[reviewActiveField] = before.Active, *active
	if !*active {
		return nil
	}
	return retireAskedTemplate(ctx, tx, string(before.Outcome))
}

// unlessStoredQuestions is raw, or nil when the template already holds those
// questions. The stored side is read into the question shape and written out
// again. The comparison is then of questions, not of JSON spelling.
func unlessStoredQuestions(ctx context.Context, tx pgx.Tx, id ids.UUID, raw []byte) ([]byte, error) {
	if raw == nil {
		return nil, nil
	}
	var stored []byte
	if err := tx.QueryRow(ctx, `SELECT questions FROM activity_review_template WHERE id = $1`, id).Scan(&stored); err != nil {
		return nil, fmt.Errorf("compare template questions: %w", err)
	}
	held, readable := storedQuestions(stored)
	if !readable {
		// Questions this shape cannot read are not the ones being saved.
		return raw, nil
	}
	// The catalog key is the table trigger's to name, and a save never carries it.
	for i := range held {
		held[i].LabelKey = ""
	}
	canonical, err := json.Marshal(held)
	if err != nil {
		return nil, fmt.Errorf("compare template questions: %w", err)
	}
	if bytes.Equal(canonical, raw) {
		return nil, nil
	}
	return raw, nil
}

func reviewQuestionsFromWire(wire []commonapi.ReviewQuestion) []ReviewQuestion {
	questions := make([]ReviewQuestion, len(wire))
	for i, q := range wire {
		questions[i] = ReviewQuestion{Key: q.Key, Label: q.Label, Type: string(q.Type), Required: q.Required}
		if q.Options != nil {
			questions[i].Options = *q.Options
		}
	}
	return questions
}

// storedQuestions reads a template's stored questions, and reports whether they
// were in the question shape at all.
func storedQuestions(stored []byte) ([]ReviewQuestion, bool) {
	var held []ReviewQuestion
	return held, json.Unmarshal(stored, &held) == nil
}
