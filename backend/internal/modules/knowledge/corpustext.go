// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package knowledge

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	knowledgeapi "github.com/margince/margince/backend/internal/contracts/knowledge"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/values"
)

// The contract's caps on a corpus's text, in characters.
const (
	maxCorpusName        = values.TextLabelCharacters
	maxCorpusTopic       = values.TextLineCharacters
	maxCorpusDescription = values.TextNoteCharacters
	maxAskQuestion       = 1000
)

// RequireQuestion is the rule for a question put to a corpus: visible text
// within the contract's cap. A blank one is refused rather than answered as
// "not covered", which would read as a verdict on the corpus.
func RequireQuestion(raw string) (string, error) {
	return requireCorpusText("question", raw, maxAskQuestion)
}

// requireCorpusText is the one rule for a corpus's name and topic statement,
// on create and edit alike: visible text, within the contract's cap. The topic
// is what the command palette routes a question by, so a blank one leaves a
// corpus nothing can be sent to.
func requireCorpusText(field, raw string, limit int) (string, error) {
	text, err := httperr.RequireNonBlank(field, raw)
	if err != nil {
		return "", err
	}
	return text, httperr.RequireWithin(field, text, limit)
}

// corpusNameIndex holds one live name across the sets users make, compared
// trimmed and case-folded. The shipped set stands outside it.
const (
	corpusNameIndex = "knowledge_corpus_name_once"
	corpusEntry     = "a document set"
)

// refuseShippedCorpusName refuses a name the live shipped set holds. For the
// shipped set it refuses any live set's name. The index leaves that pair out.
func refuseShippedCorpusName(ctx context.Context, tx pgx.Tx, id ids.UUID, shipped bool, name string) error {
	var held bool
	if err := tx.QueryRow(ctx, `
		SELECT EXISTS (SELECT 1 FROM knowledge_corpus
		  WHERE archived_at IS NULL AND id <> $1 AND (managed_source IS NOT NULL OR $3)
		    AND lower(btrim(name)) = lower(btrim($2)))`, id, name, shipped).Scan(&held); err != nil {
		return fmt.Errorf("check the shipped document set's name: %w", err)
	}
	if held {
		return &storekit.NameTakenError{Entry: corpusEntry, Name: name}
	}
	return nil
}

// checkCorpusEdit refuses a blank or over-long topic and an over-long
// description before the transaction opens, keeping the topic as checked.
func checkCorpusEdit(in *UpdateCorpus) error {
	if in.TopicStatement != nil {
		topic, err := requireCorpusText("topic_statement", *in.TopicStatement, maxCorpusTopic)
		if err != nil {
			return err
		}
		in.TopicStatement = &topic
	}
	if in.Description != nil {
		return httperr.RequireWithin("description", *in.Description, maxCorpusDescription)
	}
	return nil
}

// checkCorpusRename checks a new name and answers it as checked. A name equal
// to the stored one is no rename, so it passes as sent.
func checkCorpusRename(ctx context.Context, tx pgx.Tx, id ids.UUID, current knowledgeapi.KnowledgeCorpus, name *string) (*string, error) {
	if name == nil || *name == current.Name {
		return name, nil
	}
	checked, err := requireCorpusText("name", *name, maxCorpusName)
	if err != nil {
		return nil, err
	}
	if err := refuseShippedCorpusName(ctx, tx, id, current.Shipped, checked); err != nil {
		return nil, err
	}
	return &checked, nil
}
