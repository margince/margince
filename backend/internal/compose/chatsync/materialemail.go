// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package chatsync

// The one decision whether an email reaches a channel that posts Important
// changes. Every route of an email into a post (capture, later filing,
// completion, delivery preview) reaches it through nativeLine, so they cannot
// disagree. Provider adapters only receive the text it returns.

import (
	"context"
	"strings"

	"github.com/margince/margince/backend/internal/compose/chatsummary"
	"github.com/margince/margince/backend/internal/modules/chatlinks"
	"github.com/margince/margince/backend/internal/shared/kernel/textlang"
)

// postsMaterialEmailsOnly reports whether the link shares an email only when it
// adds a material change. The legacy Everything level keeps its whole feed.
func postsMaterialEmailsOnly(link chatlinks.Link, source sharedText) bool {
	return source.kind == emailKind && link.Verbosity == chatlinks.VerbosityImportant
}

// materialEmailOutcome reads what the sender newly wrote and answers the
// outcome to post, or posted=false when the email adds nothing the team must
// act on. Without the full text on record, or without a model answer, it
// returns an error. The item is then held and retried, never guessed.
func (w *Flusher) materialEmailOutcome(ctx context.Context, link chatlinks.Link, record chatRecord, item chatlinks.Item, source sharedText) (outcome string, posted bool, err error) {
	if !source.complete {
		return "", false, errIncompleteActivityBody
	}
	written := textlang.OwnWords(source.body)
	if written == "" {
		return "", false, nil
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
	if err != nil || !reply.Relevant {
		return "", false, err
	}
	return replyText(reply), true, nil
}
