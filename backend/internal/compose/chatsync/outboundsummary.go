// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package chatsync

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/margince/margince/backend/internal/compose/chatsummary"
	"github.com/margince/margince/backend/internal/modules/ai"
	"github.com/margince/margince/backend/internal/modules/chatlinks"
	"github.com/margince/margince/backend/internal/platform/mailcopy"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/ports/model"
)

var errIncompleteActivityBody = errors.New("chat: a complete source body is unavailable")

func (w *Flusher) outboundSummary(ctx context.Context, link chatlinks.Link, record chatRecord, item chatlinks.Item, source sharedText) (string, error) {
	if source.kind == "email" && !source.complete {
		return "", errIncompleteActivityBody
	}
	body := strings.TrimSpace(source.body)
	if utf8.RuneCountInString(body) <= chatsummary.BriefSummaryRunes {
		return body, nil
	}
	in := chatsummary.Input{Record: record.kind + " " + record.name, Channel: link.ChannelName, FromCRM: true, Brief: true, Messages: []chatsummary.Message{{ID: item.ActivityID.String(), Author: "CRM " + source.kind + " record", At: item.CreatedAt, Text: source.subject + "\n\n" + body}}}
	reply, err := w.askSummary(ctx, in, item, source)
	if err != nil {
		return "", err
	}
	return replyText(reply), nil
}

// askSummary sends one CRM update to the chat_summary lane and returns the
// checked reply. An unconfigured lane reads as errNoModel.
func (w *Flusher) askSummary(ctx context.Context, in chatsummary.Input, item chatlinks.Item, source sharedText) (chatsummary.Reply, error) {
	if w.Lane == nil {
		return chatsummary.Reply{}, errNoModel
	}
	request, err := chatsummary.Request(in, model.AboutActivities(*item.ActivityID))
	if err != nil {
		return chatsummary.Reply{}, chatlinks.ErrThreadTooLong
	}
	check := func(raw string) error { return checkSummaryReply(raw, in) }
	ctx = ai.WithSubject(ctx, ids.Ref{Type: activityKind, ID: *item.ActivityID}, source.subject)
	response, err := ai.Ask(ctx, w.Lane, request, check)
	if errors.Is(err, ai.ErrUnconfiguredModel) {
		return chatsummary.Reply{}, errNoModel
	}
	if err != nil {
		return chatsummary.Reply{}, err
	}
	if err := check(response.Text); err != nil {
		return chatsummary.Reply{}, err
	}
	return chatsummary.Parse(response.Text)
}

// replyText is the summary and the decision and question lists of a reply, as
// the lines a post shows.
func replyText(reply chatsummary.Reply) string {
	summary, lists := recapContent(reply)
	decisions, questions := lists[0], lists[1]
	var parts []string
	if summary != "" {
		parts = append(parts, summary)
	}
	if len(decisions) > 0 {
		parts = append(parts, "Decisions: "+strings.Join(decisions, "; "))
	}
	if len(questions) > 0 {
		parts = append(parts, "Open questions: "+strings.Join(questions, "; "))
	}
	return strings.Join(parts, "\n")
}

type outboundLines struct {
	text    []string
	carried []ids.UUID
	// unfiled are carried items whose activity was filed on another record.
	unfiled  []chatlinks.Item
	sources  map[ids.UUID]sharedText
	audience outboundAudience
}

// delivered splits the carried items: those a delivery records, and the
// unfiled ones. An unfiled item never names a delivery. A recovered delivery
// leaves it pending for the next flush to judge.
func (l outboundLines) delivered() (delivered, unfiled []ids.UUID) {
	skip := map[ids.UUID]bool{}
	for _, item := range l.unfiled {
		skip[item.ID] = true
		unfiled = append(unfiled, item.ID)
	}
	for _, id := range l.carried {
		if !skip[id] {
			delivered = append(delivered, id)
		}
	}
	return delivered, unfiled
}

// postID names a post by its first delivered item. A post that carried only
// unfiled items takes the first carried one. An item preparation left pending
// is never carried, so it never names the post.
func (l outboundLines) postID() ids.UUID {
	if delivered, _ := l.delivered(); len(delivered) > 0 {
		return delivered[0]
	}
	return l.carried[0]
}

type outboundLineState uint8

const (
	lineDeferred outboundLineState = iota
	lineReady
	lineWithdrawn
	lineSkipped
)

type outboundLine struct {
	text    string
	source  sharedText
	state   outboundLineState
	unfiled bool
}

func (w *Flusher) nativeLines(ctx context.Context, chat chatlinks.Chat, link chatlinks.Link, record chatRecord, items []chatlinks.Item, budget int) (outboundLines, error) {
	audience, err := w.outboundAudience(ctx, chat, link)
	if err != nil {
		return outboundLines{}, err
	}
	out := outboundLines{audience: audience, sources: map[ids.UUID]sharedText{}}
	length := 0
	seenLines := map[string]bool{}
	for _, item := range channelTransitions(items) {
		line, err := w.nativeLine(ctx, link, record, item, audience, budget)
		if err != nil {
			return outboundLines{}, err
		}
		switch line.state {
		case lineSkipped:
			// A skip was decided on this text, so a change before the post
			// must reach the recheck like a posted line does.
			if item.ActivityID != nil && line.source.ok {
				out.sources[*item.ActivityID] = line.source
			}
			out.carried = append(out.carried, item.ID)
			if line.unfiled {
				out.unfiled = append(out.unfiled, item)
			}
			continue
		case lineWithdrawn:
			out.carried = append(out.carried, item.ID)
			continue
		case lineDeferred:
			continue
		}
		if line.text == "" || item.ActivityID == nil && seenLines[line.text] {
			out.carried = append(out.carried, item.ID)
			continue
		}
		if budget > 0 && length+len(line.text) > budget && len(out.text) > 0 {
			break
		}
		length += len(line.text)
		if item.ActivityID == nil {
			seenLines[line.text] = true
		}
		out.text = append(out.text, line.text)
		out.carried = append(out.carried, item.ID)
		if item.ActivityID != nil {
			out.sources[*item.ActivityID] = line.source
		}
	}
	if err := w.recheckNativeSources(ctx, chat, link, out); err != nil {
		return outboundLines{}, err
	}
	return out, nil
}

func (w *Flusher) nativeLine(ctx context.Context, link chatlinks.Link, record chatRecord, item chatlinks.Item, audience outboundAudience, budget int) (outboundLine, error) {
	var source sharedText
	if item.ActivityID != nil {
		var err error
		source, err = w.outboundSource(ctx, link, *item.ActivityID, audience)
		if err != nil {
			return outboundLine{}, err
		}
		if !source.ok {
			if err := w.withdrawUnreadableSource(ctx, *item.ActivityID); err != nil {
				return outboundLine{}, err
			}
			return outboundLine{state: lineWithdrawn}, nil
		}
		if unfiledSource(item, source) {
			return outboundLine{state: lineSkipped, source: source, unfiled: true}, nil
		}
	}
	if summarizedOnly(source) {
		return w.summaryLine(ctx, link, record, item, source, audience, budget)
	}
	line := chatItemLine(item, source)
	if item.ActivityID == nil {
		if line != "" {
			line += w.changeLink(record, item)
		}
		return outboundLine{text: line, state: lineReady}, nil
	}
	summary, err := w.outboundSummary(ctx, link, record, item, source)
	if err != nil {
		return outboundLine{state: lineDeferred}, w.deferSummaryFailure(ctx, link, item.ID, err, budget, false)
	}
	if summary != "" {
		if link.Provider != chatlinks.ProviderTeams {
			summary = chatSafe(summary)
		}
		line += "\n" + summary
	}
	return outboundLine{text: line + w.historyLink(record, *item.ActivityID), source: source, state: lineReady}, nil
}

// historyLink opens the activity's entry in its record's History, or is empty
// when the installation has no address to link to.
func (w *Flusher) historyLink(record chatRecord, activity ids.UUID) string {
	target := mailcopy.Destination(w.Origin, mailcopy.HistoryEntryFragment(record.kind, record.id.String(), activity.String()))
	if target == "" {
		return ""
	}
	return "\nOpen in History: " + target
}

// changeLink opens the change a record-change item recorded in its record's
// History, or is empty for any other item. A deal's change posted into its
// project's channel has no entry in the project's History, so it gets none.
func (w *Flusher) changeLink(record chatRecord, item chatlinks.Item) string {
	audit, _ := item.Detail[detailAudit].(string)
	if audit == "" || changedKind[item.EventType] != record.kind {
		return ""
	}
	target := mailcopy.Destination(w.Origin, mailcopy.HistoryChangeFragment(record.kind, record.id.String(), audit))
	if target == "" {
		return ""
	}
	return "\nOpen in History: " + target
}

// deferSummaryFailure holds one item for a retry. A material email is held even
// when no model answers, so the other items of the batch still go out.
// The delivery preview leaves it out instead of failing.
func (w *Flusher) deferSummaryFailure(ctx context.Context, link chatlinks.Link, item ids.UUID, failure error, budget int, material bool) error {
	reason, global := nativeRootFailure(failure)
	if errors.Is(failure, errIncompleteActivityBody) {
		reason, global = "source_incomplete", false
	}
	if material && reason == "model_unavailable" {
		global = false
	}
	if material && !global && (w.previewOnly || budget <= 0) {
		return nil
	}
	if budget <= 0 || global || w.previewOnly {
		return failure
	}
	return w.Store.DeferPostItem(ctx, link, item, reason, 5*time.Minute)
}

func (w *Flusher) withdrawUnreadableSource(ctx context.Context, activity ids.UUID) error {
	if w.previewOnly {
		return nil
	}
	return w.Store.Withdraw(ctx, activity)
}

func (w *Flusher) recheckNativeSources(ctx context.Context, chat chatlinks.Chat, link chatlinks.Link, prepared outboundLines) error {
	current, err := w.outboundAudience(ctx, chat, link)
	if err != nil {
		return err
	}
	if current.key != prepared.audience.key {
		return apperrors.ErrConflict
	}
	for id, prior := range prepared.sources {
		live, err := w.outboundSource(ctx, link, id, current)
		if err != nil {
			return err
		}
		if live != prior {
			return apperrors.ErrConflict
		}
	}
	return nil
}
