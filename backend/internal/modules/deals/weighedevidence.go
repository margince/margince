// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package deals

// One buyer message moves a deal's win probability once. What earlier
// corrections rested on is read from their audit rows, undone ones included:
// an Undo is no new word from the buyer.

import (
	"context"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

const (
	// QuotedWordsEvidenceKey holds the buyer's words a change rests on.
	QuotedWordsEvidenceKey = "quoted_words"
	// QuotedActivitiesEvidenceKey names the cited activities that hold those words.
	QuotedActivitiesEvidenceKey = "quoted_activity_ids"
)

// VerdictDroppedWeighed is a probability whose evidence already moved it.
const VerdictDroppedWeighed = "dropped:already_weighed"

// WeighedEvidence names the messages a deal's earlier probability corrections
// rested on.
type WeighedEvidence map[string]bool

// Covers reports whether every message that holds a change's words was
// weighed before. Another excerpt of a weighed message is no news.
func (w WeighedEvidence) Covers(sources []string) bool {
	for _, id := range sources {
		if !w[id] {
			return false
		}
	}
	return len(sources) > 0
}

// QuoteKey is a quote without its case and spacing.
func QuoteKey(text string) string {
	return strings.ToLower(strings.Join(strings.Fields(text), " "))
}

// QuotedIn lists the activities the change's quoted words were found in, or
// every cited one for evidence that does not say.
func (c VerdictChange) QuotedIn() []string {
	if sources, ok := c.Evidence[QuotedActivitiesEvidenceKey].([]string); ok {
		return sources
	}
	return c.Cited()
}

// QuotedWords is the buyer's words the change rests on, empty when it quotes none.
func (c VerdictChange) QuotedWords() string {
	quote, ok := c.Evidence[QuotedWordsEvidenceKey].(string)
	if !ok {
		return ""
	}
	return quote
}

// ProbabilityEvidenceWeighed reads what the deal's probability corrections
// rested on, in the caller's transaction.
func ProbabilityEvidenceWeighed(ctx context.Context, tx pgx.Tx, deal ids.DealID) (WeighedEvidence, error) {
	rows, err := tx.Query(ctx, `
		SELECT DISTINCT source.id
		  FROM deal_correction c JOIN audit_log a ON a.id = c.audit_log_id
		 CROSS JOIN LATERAL (SELECT coalesce(a.evidence->'`+QuotedActivitiesEvidenceKey+`',
		                                     a.evidence->'`+CitedActivitiesEvidenceKey+`') AS ids) cited
		 CROSS JOIN LATERAL jsonb_array_elements_text(
		       CASE WHEN jsonb_typeof(cited.ids) = 'array' THEN cited.ids ELSE '[]' END) source(id)
		 WHERE c.deal_id = $1 AND c.correction = $2`, deal, VerdictProbabilityCorrection)
	if err != nil {
		return nil, fmt.Errorf("deals: reading what moved the probability before: %w", err)
	}
	sources, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, fmt.Errorf("deals: reading what moved the probability before: %w", err)
	}
	weighed := make(WeighedEvidence, len(sources))
	for _, id := range sources {
		weighed[id] = true
	}
	return weighed, nil
}
