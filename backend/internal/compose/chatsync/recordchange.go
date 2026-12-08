// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package chatsync

// A record change as a channel reads it: a plain sentence that names who
// changed what, from the audit row the change wrote. A deal rename reads as a
// rename of the deal, never of the channel.

import (
	"context"
	"errors"
	"log/slog"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/modules/chatlinks"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/kernel/events"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// The detail keys a record change keeps for its sentence.
const (
	detailActor  = "actor"
	detailBefore = "before"
	detailAfter  = "after"
	detailAudit  = "audit_id"
)

// unnamedActor stands in for a colleague whose name cannot be read.
const unnamedActor = "Someone"

// sentenceFields are the changed fields whose old and new values a sentence
// names. The amount is left out: the channel's members may not see it.
var sentenceFields = []string{fieldName, "expected_close_date", "target_end_date"}

// changedKind is the record kind each record-change event changed.
var changedKind = map[string]string{eventDealUpdated: chatlinks.RecordDeal, eventProjectUpdated: chatlinks.RecordProject}

// changeImage reads one audit row's images, pinned to the record type the
// event names, so it can never read an activity's content.
var changeImage = map[string]string{
	eventDealUpdated:    `SELECT coalesce(before, '{}'::jsonb), coalesce(after, '{}'::jsonb) FROM audit_log WHERE id = $1 AND entity_type = 'deal'`,
	eventProjectUpdated: `SELECT coalesce(before, '{}'::jsonb), coalesce(after, '{}'::jsonb) FROM audit_log WHERE id = $1 AND entity_type = 'project'`,
}

// recordChangeFacts adds who made the change and the old and new values of the
// fields a sentence names, read from the change's own audit row.
func recordChangeFacts(ctx context.Context, tx pgx.Tx, env events.Envelope, detail map[string]any) error {
	var before, after map[string]any
	err := tx.QueryRow(ctx, changeImage[env.Type], env.Trace.AuditLogID).Scan(&before, &after)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	from, to := map[string]any{}, map[string]any{}
	for _, field := range sentenceFields {
		if value, ok := before[field]; ok {
			from[field] = value
		}
		if value, ok := after[field]; ok {
			to[field] = value
		}
	}
	detail[detailBefore], detail[detailAfter] = from, to
	if !env.Trace.AuditLogID.IsZero() {
		detail[detailAudit] = env.Trace.AuditLogID.String()
	}
	detail[detailActor], err = actorName(ctx, tx, env.Actor)
	return err
}

// actorName is who a sentence says made the change: a colleague by name, an
// agent, or Margince for a system change.
func actorName(ctx context.Context, tx pgx.Tx, actor events.Actor) (string, error) {
	switch actor.Type {
	case "agent":
		return "An AI agent", nil
	case "human":
	default:
		return "Margince", nil
	}
	id, err := ids.Parse(strings.TrimPrefix(actor.ID, "human:"))
	if err != nil {
		// A bad actor id must not hold up the deal's channel posts for good.
		slog.Warn("chat: a record change names an actor that is no user id", "actor", actor.ID, "reason", err.Error())
		return unnamedActor, nil
	}
	var name string
	err = tx.QueryRow(ctx, `SELECT coalesce(nullif(display_name, ''), email) FROM app_user WHERE id = $1`, id).Scan(&name)
	if errors.Is(err, pgx.ErrNoRows) {
		return unnamedActor, nil
	}
	return name, err
}

// recordChangeLine is the sentence of one deal or project update, or "" when it
// changed no field a channel shows.
func recordChangeLine(kind string, detail map[string]any) string {
	fields, _ := detail[detailFields].(map[string]any)
	actor, _ := detail[detailActor].(string)
	if actor == "" {
		actor = unnamedActor
	}
	actor = chatSafe(actor)
	from, _ := detail[detailBefore].(map[string]any)
	to, _ := detail[detailAfter].(map[string]any)
	var sentences []string
	if _, ok := fields[fieldName]; ok {
		sentences = append(sentences, changeSentence(actor, "renamed the "+kind, "", quoted(textOf(from, fieldName)), quoted(textOf(to, fieldName))))
	}
	if _, ok := fields["expected_close_date"]; ok {
		sentences = append(sentences, changeSentence(actor, "", "close date", storedDay(textOf(from, "expected_close_date")), storedDay(textOf(to, "expected_close_date"))))
	}
	if _, ok := fields["target_end_date"]; ok {
		sentences = append(sentences, changeSentence(actor, "", "target end", storedDay(textOf(from, "target_end_date")), storedDay(textOf(to, "target_end_date"))))
	}
	_, amount := fields["amount_minor"]
	_, currency := fields[fieldCurrency]
	if amount || currency {
		sentences = append(sentences, actor+" changed the "+kind+" amount.")
	}
	if _, ok := fields["owner_id"]; ok {
		sentences = append(sentences, actor+" changed the "+kind+" owner.")
	}
	return strings.Join(sentences, " ")
}

// changeSentence reads "renamed the deal from X to Y" when verb is set, and
// "moved the close date from X to Y" otherwise. A missing side is left out.
func changeSentence(actor, verb, what, from, to string) string {
	if verb != "" {
		if from == "" {
			return actor + " " + verb + " to " + to + "."
		}
		return actor + " " + verb + " from " + from + " to " + to + "."
	}
	switch {
	case to == "":
		return actor + " removed the " + what + "."
	case from == "":
		return actor + " set the " + what + " to " + to + "."
	}
	return actor + " moved the " + what + " from " + from + " to " + to + "."
}

// textOf is a stored value as text, or "" when it is absent or not text.
func textOf(values map[string]any, key string) string {
	text, _ := values[key].(string)
	return text
}

func quoted(text string) string {
	if text = strings.TrimSpace(text); text == "" {
		return ""
	}
	return "‘" + chatSafe(text) + "’"
}

// storedDay is a stored date as the card shows it.
func storedDay(text string) string {
	if len(text) >= 10 {
		return text[:10]
	}
	return text
}

// withRecordChange runs recordChangeFacts for a deal or project update.
func (s *Sync) withRecordChange(ctx context.Context, env events.Envelope, detail map[string]any) error {
	if env.Type != eventDealUpdated && env.Type != eventProjectUpdated || detail == nil {
		return nil
	}
	return database.WithTx(ctx, s.pool, func(tx pgx.Tx) error {
		return recordChangeFacts(ctx, tx, env, detail)
	})
}
