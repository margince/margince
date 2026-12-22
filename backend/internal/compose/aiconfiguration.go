// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"context"
	"crypto/sha256"
	"encoding/hex"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/margince/margince/backend/internal/compose/dealverdict"
	"github.com/margince/margince/backend/internal/modules/ai"
	"github.com/margince/margince/backend/internal/shared/apperrors"
)

// reviewConfiguration names the AI instructions a reviewed re-run judged
// under. Version moves with every layer's text, so a review made under older
// instructions never activates against newer ones.
type reviewConfiguration struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

// aiConfigurationReader answers which instructions an AI task applies for the
// person acting in ctx. A layer that adds instructions per person implements
// it and joins through WithAIConfigurationReader; the core-only default below
// stands in until then.
type aiConfigurationReader interface {
	ConfigurationFor(ctx context.Context, task ai.Task) (reviewConfiguration, error)
}

// coreAIConfiguration is the configuration with no layer on top of the core
// prompt and rules.
type coreAIConfiguration struct{}

func (coreAIConfiguration) ConfigurationFor(_ context.Context, task ai.Task) (reviewConfiguration, error) {
	if task != ai.TaskDealVerdict {
		return reviewConfiguration{}, apperrors.ErrInvalidArgument
	}
	sum := sha256.Sum256([]byte(dealverdict.PromptVersion + "|" + dealVerdictRulesVersion))
	return reviewConfiguration{Name: "core", Version: hex.EncodeToString(sum[:8])}, nil
}

// WithAIConfigurationReader replaces the core-only configuration the reviewed
// deal re-run names and binds its review to.
func WithAIConfigurationReader(reader aiConfigurationReader) Option {
	return func(s *Server, _ *pgxpool.Pool) { s.configuration = reader }
}

func (h dataTaskHandlers) configurationFor(ctx context.Context, task ai.Task) (reviewConfiguration, error) {
	if h.configuration != nil {
		return h.configuration.ConfigurationFor(ctx, task)
	}
	return coreAIConfiguration{}.ConfigurationFor(ctx, task)
}

// WithHomeRepairDealClassifier judges reviewed deal verdicts on the deal verdict lane.
func WithHomeRepairDealClassifier(brain completer) Option {
	return func(s *Server, _ *pgxpool.Pool) { s.dealBrain = brain }
}
