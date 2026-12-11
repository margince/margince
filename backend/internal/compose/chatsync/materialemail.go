// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package chatsync

// The one decision what an email or WhatsApp message posts into a channel.
// Every route of one into a post (capture, later filing, completion, delivery
// preview) reaches it through nativeLine, so they cannot disagree. Provider
// adapters only receive the text it returns.

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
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

// materialAttemptLimit is how many times a message that cannot be summarized is
// held. At the five-minute retry it is about an hour, then the message stays in
// CRM History.
const materialAttemptLimit = 12

// copiedRunWords is the longest run of the email's own words an outcome may
// repeat. A longer run is the email text, not a short outcome.
const copiedRunWords = 8

var phoneShape = regexp.MustCompile(`\+?\(?\d[\d\s().\-/]{6,}\d`)

// summarizedOnly reports whether a channel gets the activity only as a short
// summary: an email, or a WhatsApp message.
func summarizedOnly(source sharedText) bool {
	return source.kind == emailKind || source.kind == messageKind && source.channel == whatsappChannel
}

// errUnusableSummary is a summary that is empty or carries the message text.
// The item is held and retried; its text is never posted instead.
var errUnusableSummary = errors.New("chat: no usable summary of the message")

// summaryLine is the line of one email or WhatsApp message. Important changes
// posts it only when it adds a material change; All updates always posts it.
// It is a short outcome and a link to the History entry, or a skipped item that
// is consumed without a post.
func (w *Flusher) summaryLine(ctx context.Context, link chatlinks.Link, record chatRecord, item chatlinks.Item, source sharedText, audience outboundAudience, budget int) (outboundLine, error) {
	skipped := outboundLine{state: lineSkipped, source: source}
	outcome, posts, err := w.sourceOutcome(ctx, link, record, item, source, audience)
	if err != nil {
		if !w.previewOnly && budget > 0 && item.Holds+1 >= materialAttemptLimit {
			slog.Warn("chat: a message could not be summarized and stays in CRM History", "link", link.ID, "item", item.ID, "reason", err.Error())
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
	label := "Email update: "
	if source.kind == messageKind {
		label = "WhatsApp update: "
	}
	return outboundLine{text: label + outcome, target: w.historyLink(record, *item.ActivityID), source: source, state: lineReady}, nil
}

// sourceOutcome reads what the sender newly wrote and answers the outcome to
// post. In Important changes it answers posted=false when the message adds
// nothing the team must act on. Without the full text on record, or without a
// usable model answer, it returns an error. The item is then held and retried,
// never guessed. The answer is kept on the item for its source text, audience
// and level. A preview and the delivery after it then agree.
func (w *Flusher) sourceOutcome(ctx context.Context, link chatlinks.Link, record chatRecord, item chatlinks.Item, source sharedText, audience outboundAudience) (outcome string, posted bool, err error) {
	if !source.complete {
		return "", false, errIncompleteActivityBody
	}
	written := textlang.OwnWords(source.body)
	if written == "" {
		return "", false, nil
	}
	material := link.Verbosity == chatlinks.VerbosityImportant
	fingerprint := judgementFingerprint(source.subject, written, audience.key, link.Verbosity)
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
		Record: record.kind + " " + record.name, Channel: link.ChannelName,
		FromCRM: true, Material: material, Outcome: !material, Brief: true,
		Messages: []chatsummary.Message{{ID: item.ActivityID.String(), Author: "CRM " + sourceName(source) + " record", At: item.CreatedAt, Text: written}},
	}
	if subject := strings.TrimSpace(source.subject); subject != "" {
		in.Facts = []string{"Subject, context only: " + subject}
	}
	reply, err := w.askSummary(ctx, in, item, source)
	if err != nil {
		return "", false, err
	}
	outcome = strings.Join(strings.Fields(reply.Summary), " ")
	if material && !reply.Relevant {
		return "", false, w.Store.SetItemJudgement(ctx, link.ID, item.ID, chatlinks.Judgement{Fingerprint: fingerprint})
	}
	if outcome == "" || leaksEmailText(outcome, written) {
		return "", false, errUnusableSummary
	}
	return outcome, true, w.Store.SetItemJudgement(ctx, link.ID, item.ID, chatlinks.Judgement{Fingerprint: fingerprint, Post: true, Outcome: outcome})
}

// sourceName is what the model is told the record is.
func sourceName(source sharedText) string {
	if source.kind == messageKind {
		return "WhatsApp message"
	}
	return "email"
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
	for _, span := range phoneShape.FindAllStringIndex(outcome, -1) {
		candidate := outcome[span[0]:span[1]]
		if isDateOrTime(withClockMinutes(outcome, span)) {
			continue
		}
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
// consecutively in source, ignoring case and punctuation. A combining mark
// stays inside its word, as Devanagari and Thai write them.
func copiesRun(outcome, source string, n int) bool {
	words := func(text string) []string {
		return strings.FieldsFunc(strings.ToLower(text), func(r rune) bool {
			return !unicode.IsLetter(r) && !unicode.IsDigit(r) && !unicode.IsMark(r)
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
