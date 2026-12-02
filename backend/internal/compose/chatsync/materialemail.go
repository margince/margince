// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package chatsync

// The one decision whether an email reaches a channel that posts Important
// changes. Every route of an email into a post (capture, later filing,
// completion, delivery preview) reaches it through nativeLine, so they cannot
// disagree. Provider adapters only receive the text it returns.

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"log/slog"
	"regexp"
	"strings"
	"unicode"

	"github.com/margince/margince/backend/internal/compose/chatsummary"
	"github.com/margince/margince/backend/internal/modules/chatlinks"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/specifics"
	"github.com/margince/margince/backend/internal/shared/kernel/textlang"
)

// materialAttemptLimit is how many times an email that cannot be judged is
// held. At the five-minute retry it is about an hour, then the email stays in
// CRM History.
const materialAttemptLimit = 12

// copiedRunWords is the longest run of the email's own words an outcome may
// repeat. A longer run is the email text, not a short outcome.
const copiedRunWords = 8

var phoneShape = regexp.MustCompile(`\+?\(?\d[\d\s().\-/]{6,}\d`)

// dateShape is an ISO or numeric date or a clock time. Its digits would
// otherwise join the phone shape, and a moved deadline would read as a number.
var dateShape = regexp.MustCompile(`\b\d{4}-\d{1,2}-\d{1,2}\b|\b\d{1,2}[./-]\d{1,2}[./-]\d{4}\b|\b\d{1,2}:\d{2}\b`)

// postsMaterialEmailsOnly reports whether the link shares an email only when it
// adds a material change. The legacy Everything level keeps its whole feed.
func postsMaterialEmailsOnly(link chatlinks.Link, source sharedText) bool {
	return source.kind == emailKind && link.Verbosity == chatlinks.VerbosityImportant
}

// materialLine is the line of one email in Important changes. It is a short
// outcome with no subject, or a skipped item that is consumed without a post.
func (w *Flusher) materialLine(ctx context.Context, link chatlinks.Link, record chatRecord, item chatlinks.Item, source sharedText, audience outboundAudience, budget int) (outboundLine, error) {
	skipped := outboundLine{state: lineSkipped, source: source}
	if !source.filed {
		return skipped, nil
	}
	outcome, posts, err := w.materialEmailOutcome(ctx, link, record, item, source, audience)
	if err != nil {
		if !w.previewOnly && budget > 0 && item.Holds+1 >= materialAttemptLimit {
			slog.Warn("chat: an email could not be judged and stays in CRM History", "link", link.ID, "item", item.ID, "reason", err.Error())
			return skipped, nil
		}
		return outboundLine{state: lineDeferred}, w.deferSummaryFailure(ctx, link, item.ID, err, budget, true)
	}
	if !posts {
		return skipped, nil
	}
	if link.Provider != chatlinks.ProviderTeams {
		outcome = chatSafe(outcome)
	}
	return outboundLine{text: "Email update: " + outcome, source: source, state: lineReady}, nil
}

// materialEmailOutcome reads what the sender newly wrote and answers the
// outcome to post, or posted=false when the email adds nothing the team must
// act on. Without the full text on record, or without a model answer, it
// returns an error. The item is then held and retried, never guessed.
// The answer is kept on the item for the source text and audience it was made
// for. A preview and the delivery after it then agree.
func (w *Flusher) materialEmailOutcome(ctx context.Context, link chatlinks.Link, record chatRecord, item chatlinks.Item, source sharedText, audience outboundAudience) (outcome string, posted bool, err error) {
	if !source.complete {
		return "", false, errIncompleteActivityBody
	}
	written := textlang.OwnWords(source.body)
	if written == "" {
		return "", false, nil
	}
	fingerprint := judgementFingerprint(source.subject, written, audience.key)
	if kept, ok := chatlinks.JudgementOf(item.Detail); ok && kept.Fingerprint == fingerprint && (!kept.Post || kept.Outcome != "") {
		return kept.Outcome, kept.Post, nil
	}
	// The text is read again right before it goes to the model.
	// A source narrowed or moved since the batch read it never reaches it.
	live, err := w.outboundSource(ctx, link, *item.ActivityID, audience)
	if err != nil {
		return "", false, err
	}
	if live != source {
		return "", false, apperrors.ErrConflict
	}
	in := chatsummary.Input{
		Record:   record.kind + " " + record.name,
		Facts:    []string{"Email subject, context only: " + strings.TrimSpace(source.subject)},
		Channel:  link.ChannelName,
		FromCRM:  true,
		Material: true,
		Brief:    true,
		Messages: []chatsummary.Message{{ID: item.ActivityID.String(), Author: "CRM email record", At: item.CreatedAt, Text: written}},
	}
	reply, err := w.askSummary(ctx, in, item, source)
	if err != nil {
		return "", false, err
	}
	outcome = strings.Join(strings.Fields(reply.Summary), " ")
	posted = reply.Relevant && outcome != "" && !leaksEmailText(outcome, written)
	if !posted {
		outcome = ""
	}
	return outcome, posted, w.Store.SetItemJudgement(ctx, link.ID, item.ID, chatlinks.Judgement{Fingerprint: fingerprint, Post: posted, Outcome: outcome})
}

func judgementFingerprint(parts ...string) string {
	sum := sha256.Sum256([]byte(strings.Join(parts, "\x00")))
	return hex.EncodeToString(sum[:16])
}

// leaksEmailText reports an outcome that carries what a post must never show.
// That is an address, a link, a phone number, or a run of the email's words.
func leaksEmailText(outcome, written string) bool {
	if specifics.EmailPattern.MatchString(outcome) || specifics.LinkPattern.MatchString(outcome) {
		return true
	}
	for _, candidate := range phoneShape.FindAllString(dateShape.ReplaceAllString(outcome, ";"), -1) {
		if digits := digitCount(candidate); digits >= 9 || digits >= 7 && strings.HasPrefix(candidate, "+") {
			return true
		}
	}
	return copiesRun(outcome, written, copiedRunWords)
}

func digitCount(text string) int {
	n := 0
	for _, r := range text {
		if r >= '0' && r <= '9' {
			n++
		}
	}
	return n
}

// copiesRun reports whether n consecutive words of outcome also run
// consecutively in source, ignoring case and punctuation.
func copiesRun(outcome, source string, n int) bool {
	words := func(text string) []string {
		return strings.FieldsFunc(strings.ToLower(text), func(r rune) bool {
			return !unicode.IsLetter(r) && !unicode.IsDigit(r)
		})
	}
	out, from := words(outcome), " "+strings.Join(words(source), " ")+" "
	for i := 0; i+n <= len(out); i++ {
		if strings.Contains(from, " "+strings.Join(out[i:i+n], " ")+" ") {
			return true
		}
	}
	return false
}
