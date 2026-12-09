// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package chatsummary

import (
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/margince/margince/backend/internal/modules/approvals"
)

// Summary budgets bound input and output while quoted evidence stays grounded in its source.
const (
	maxMessages       = 1000
	maxInputRunes     = 120000
	BriefSummaryRunes = 1200
	// MaterialSummaryRunes bounds the outcome a material email posts.
	MaterialSummaryRunes = 400
)

// ErrIncompleteInput prevents a partial source from being presented as a complete recap.
var ErrIncompleteInput = errors.New("chat summary requires the complete source within its input budget")

func completeInput(in Input) error {
	if len(in.Messages) > maxMessages {
		return ErrIncompleteInput
	}
	total := utf8.RuneCountInString(in.Record) + utf8.RuneCountInString(in.Channel) + utf8.RuneCountInString(in.Earlier)
	for _, fact := range in.Facts {
		total += utf8.RuneCountInString(fact)
	}
	for _, message := range in.Messages {
		if message.Side < SideUnknown || int(message.Side) >= len(sideLabels) {
			return ErrIncompleteInput
		}
		total += utf8.RuneCountInString(message.Author) + utf8.RuneCountInString(message.Text)
		for _, file := range message.Files {
			total += utf8.RuneCountInString(file.Name) + utf8.RuneCountInString(file.Type)
		}
	}
	if total > maxInputRunes {
		return ErrIncompleteInput
	}
	return nil
}

// CheckForInput checks recap bounds and reconfirmation quotes against the supplied source.
func CheckForInput(reply Reply, in Input) error {
	if question := reply.Reconfirmation; question != nil {
		if !reply.Relevant || strings.TrimSpace(question.Question) == "" || strings.TrimSpace(question.Quote) == "" || utf8.RuneCountInString(question.Question) > maxItemRunes || utf8.RuneCountInString(question.Quote) > approvals.MaxEvidenceSnippet {
			return errors.New("a reconfirmation needs a bounded question and an exact source quote")
		}
		grounded := false
		for _, message := range in.Messages {
			if strings.Contains(message.Text, question.Quote) {
				grounded = true
				break
			}
		}
		if !grounded {
			return errors.New("the reconfirmation quote is absent from the allowed source")
		}
	}

	if !in.FromCRM && !in.Chosen && reply.Relevant {
		if err := verifyDecisionQuotes(reply, in.Messages); err != nil {
			return err
		}
	}
	if err := Check(reply); err != nil {
		return err
	}
	if (in.Material || in.Outcome) && utf8.RuneCountInString(reply.Summary) > MaterialSummaryRunes {
		return errors.New("the message outcome exceeds its length limit")
	}
	if (in.Brief || !in.FromCRM && !in.Chosen) && utf8.RuneCountInString(reply.Summary) > BriefSummaryRunes {
		return errors.New("the brief summary exceeds its length limit")
	}
	return nil
}

func verifyDecisionQuotes(reply Reply, messages []Message) error {
	if len(reply.Decisions) != len(reply.DecisionQuotes) {
		return errors.New("each recorded decision needs an exact source quote")
	}
	seen := map[string]bool{}
	for _, quote := range reply.DecisionQuotes {
		quote = strings.TrimSpace(quote)
		if quote == "" || utf8.RuneCountInString(quote) > approvals.MaxEvidenceSnippet {
			return errors.New("a decision quote must be non-empty and bounded")
		}
		if strings.HasSuffix(quote, "?") || seen[quote] {
			return errors.New("a decision needs its own evidence of acceptance")
		}
		seen[quote] = true
		grounded := false
		for _, message := range messages {
			if strings.Contains(message.Text, quote) {
				grounded = true
				break
			}
		}
		if !grounded {
			return errors.New("a decision quote is absent from the allowed source")
		}
	}
	return nil
}
