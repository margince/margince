// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capture

// The place an extension may adjust how a captured chat message is filed under
// its sender. Compose has already run every unit's hook in order, with its error
// and time limit. This file holds what core insists on afterwards: a hook may
// only narrow, so the contact is never created where core would not create one.

import (
	"context"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/threadverdict"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
	"github.com/margince/margince/backend/pkg/extension"
)

// ChatView is what a hook may read about one chat message. Text is empty
// unless the message is open to the whole workspace.
type ChatView struct {
	Provider string
	Channel  string
	Sender   string
	Text     string
}

// ChatCounterparty is how core will file a chat message under its sender.
type ChatCounterparty struct {
	DisplayName string
	LinkOnly    bool
	// Hold files the message held, as a seat's own hold does.
	Hold bool
	// LabelIDs are ids of existing labels, as the hook gave them.
	LabelIDs []string
}

// ChatHooks is the one hook point. A nil function is no hook, and a hook that
// reports itself not Active costs the capture nothing, not even a read.
type ChatHooks struct {
	Active       func() bool
	Counterparty func(context.Context, ChatView, ChatCounterparty) (ChatCounterparty, []HookChange)
	// BirthActive and BirthHold are the birth-time hook, which may only hold.
	BirthActive func() bool
	BirthHold   func(context.Context, ChatView) (hold bool, changes []HookChange)
}

// WithChatHooks returns a copy wired to the chat hook.
func (s *Sink) WithChatHooks(h ChatHooks) *Sink {
	c := *s
	c.chatHooks = h
	return &c
}

// adjustChatCounterparty runs the hook over the request core is about to make.
// Changes accepted before a later hook failed stay, and none clears LinkOnly.
// hold is true when a hook asked to hold the message; it also forces LinkOnly,
// so a held message never creates a contact. The changes are for the caller to
// record once it knows what took effect.
func (s *Sink) adjustChatCounterparty(ctx context.Context, rec connector.NormalizedRecord, ref ids.UUID, req EnsureChannelRequest) (_ EnsureChannelRequest, hold bool, _ []HookChange) {
	h := s.chatHooks
	if h.Counterparty == nil || h.Active == nil || !h.Active() {
		return req, false, nil
	}
	view := ChatView{
		Provider: req.Identity.Provider, Channel: rec.ThreadKey, Sender: req.DisplayName,
		Text: s.openChatText(ctx, rec, ref, req.Identity),
	}
	out, changes := h.Counterparty(ctx, view, ChatCounterparty{DisplayName: req.DisplayName, LinkOnly: req.LinkOnly, LabelIDs: idStrings(req.LabelIDs)})
	for _, c := range changes {
		slog.Info("capture: an extension hook answered for a chat message",
			"unit", c.Unit, "hook", c.Hook, "reason", c.Reason, "declared", c.Declared, "result", c.Result)
	}
	if len(hookChanges(changes)) == 0 {
		return req, false, changes
	}
	req.LinkOnly = req.LinkOnly || out.LinkOnly || out.Hold
	if name := strings.TrimSpace(out.DisplayName); name != "" {
		req.DisplayName = name
	}
	// A held message files no label: the contact is shared, and a label could reflect the held content.
	if !out.Hold {
		req.LabelIDs = parseLabelIDs(out.LabelIDs)
	}
	return req, out.Hold, changes
}

func idStrings(in []ids.UUID) []string {
	out := make([]string, 0, len(in))
	for _, id := range in {
		out = append(out, id.String())
	}
	return out
}

// parseLabelIDs keeps the well-formed ids, at most extension.ChatLabelLimit.
// Whether a label exists is checked when it is filed, not here.
func parseLabelIDs(raw []string) []ids.UUID {
	var out []ids.UUID
	for _, s := range raw {
		if id, err := ids.Parse(s); err == nil && len(out) < extension.ChatLabelLimit {
			out = append(out, id)
		}
	}
	return out
}

// chatTextSQL reads the stored, already redacted body of a message that is open
// to the whole workspace and still live. No verdict may hold its burst or still
// wait on it, because a hook must not talk over a pending or held verdict.
func chatTextSQL() string {
	return `
	SELECT left(coalesce(a.body, ''), $2)
	  FROM activity a
	 WHERE a.id = $1 AND a.audience = $3 AND a.restricted_at IS NULL AND a.archived_at IS NULL
	   AND ` + threadverdict.SettledUnheldSQL("a") + `
	   AND NOT ` + auth.ActivityRestrictedSQL("a.id") + `
	   AND NOT EXISTS (
	         SELECT 1 FROM contact_channel_identity sender
	          WHERE sender.archived_at IS NULL
	            AND ((sender.provider = $4 AND sender.channel_user_id = $5)
	              OR (sender.provider = $6 AND sender.channel_user_id = $7))
	            AND ` + auth.ContactRestrictedSQL("sender.contact_id") + `)
	   AND NOT EXISTS (
	         SELECT 1
	           FROM capture_import b
	           JOIN capture_thread_verdict tv ON tv.user_id = b.user_id AND tv.thread_key = ` + threadverdict.BurstKeySQL("b.burst_id") + `
	          WHERE b.activity_id = a.id AND ` + threadverdict.HoldsMessagesSQL("tv.status") + `)`
}

// openChatText is the start of the stored message text. It is empty whenever
// core would hide the message from a colleague. That covers a marker, a held
// burst, a pending verdict, a narrower audience and a restricted sender. The
// sender is checked by channel identity, because no contact is linked yet.
func (s *Sink) openChatText(ctx context.Context, rec connector.NormalizedRecord, activity ids.UUID, sender connector.ChannelIdentity) string {
	fields, ok := rec.Fields.(ActivityFields)
	if !ok || ExplicitlyConfidential(fields.Subject) || ExplicitlyConfidential(fields.Body) {
		return ""
	}
	// A record may name the sender by a second identity too, such as a business-scoped id.
	var alias connector.ChannelIdentity
	if sender.Alias != nil {
		alias = *sender.Alias
	}
	var text string
	err := s.db.Tx(ctx, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, chatTextSQL(), activity, extension.ChatTextCharacters, audienceWorkspace,
			sender.Provider, sender.ChannelUserID, alias.Provider, alias.ChannelUserID).Scan(&text)
	})
	if err != nil {
		return ""
	}
	return text
}

// chatFilingWrite bounds the trace write that settles a chat hook answer.
const chatFilingWrite = 5 * time.Second

// hookCounterparty names the chat counterparty hook in a recorded change.
const hookCounterparty = "counterparty"

// What a chat hook answer asked for, recorded as the result of its filing.
const (
	EffectRenamed  = "renamed"
	EffectLinkOnly = "link_only"
	EffectHeld     = "held"
	// EffectLabeled is a labels-only answer, shown only when one of its labels was filed.
	EffectLabeled = "labeled"
)

// chatApplied is what core did with a hook's answer. A rename is stored only on
// a contact the message created, and a hold needs a seat that imported it.
type chatApplied struct {
	named, held bool
	labels      []ids.UUID
}

// filedLabelOf is whether a label this answer added was filed. Another unit's
// filed label says nothing about it.
func (a chatApplied) filedLabelOf(c HookChange) bool {
	return slices.ContainsFunc(parseLabelIDs(c.LabelIDs), func(id ids.UUID) bool { return slices.Contains(a.labels, id) })
}

// chatFilingOf is the answer Settings > Capture shows for a chat message. A
// failed hook outranks a refused answer, and a refused answer outranks a change.
// Only a declared reason is kept: an undeclared one is the hook's own text and
// may quote the message. A rename or hold that did not take effect shows as
// ignored.
func chatFilingOf(changes []HookChange, applied chatApplied) *Filing {
	var pick *HookChange
	changes = slices.DeleteFunc(slices.Clone(changes), func(c HookChange) bool {
		return c.Result == HookChanged && c.Effect == EffectLabeled && !applied.filedLabelOf(c)
	})
	rank := func(c HookChange) int {
		return map[HookResult]int{HookFailed: 3, HookIgnored: 2, HookChanged: 1}[c.Result]
	}
	for i := range changes {
		if pick == nil || rank(changes[i]) >= rank(*pick) {
			pick = &changes[i]
		}
	}
	if pick == nil {
		return nil
	}
	f := &Filing{Actor: pick.Unit, Hook: hookCounterparty, Result: string(pick.Result)}
	if pick.Declared {
		f.Reason = pick.Reason
	}
	if pick.Result != HookChanged {
		return f
	}
	f.Result = orElse(pick.Effect, EffectRenamed)
	if (f.Result == EffectRenamed && !applied.named) || (f.Result == EffectHeld && !applied.held) {
		f.Result = string(HookIgnored)
	}
	return f
}

// recordChatFiling stores the answer on the message's trace rows so Settings >
// Capture can show it. A message with no trace row, because the day's window
// passed or capture traces are off, has nothing to update. A fault is logged
// and never fails the capture.
func (s *Sink) recordChatFiling(ctx context.Context, activity ids.UUID, changes []HookChange, applied chatApplied) {
	filing := chatFilingOf(changes, applied)
	if filing == nil || s.db == nil {
		return
	}
	// The write comes after the ensure, so it must outlive a caller context the ensure spent.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), chatFilingWrite)
	defer cancel()
	err := s.db.Tx(ctx, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `UPDATE capture_trace SET filing = $2 WHERE activity_id = $1`, activity, filing)
		return err
	})
	if err != nil {
		slog.Warn("capture: recording a chat hook answer on the trace failed", "activity", activity, "err", err)
	}
}
