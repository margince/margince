// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capture

// A hide rule is a seat's standing choice. Later mail from one sender or one
// domain, arriving in that seat's own mailbox, is hidden as not relevant. It
// sets the same hidden state as hiding a thread by hand. Every reader that
// skips hidden mail skips it. Lifting the rule deletes the row.

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/platform/owndomain"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/correspondence"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/provenance"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

// What a rule matches: one sender address, or every address of one domain.
const (
	HideRuleSender = "sender"
	HideRuleDomain = "domain"
)

// HideRuleMax is the most rules one seat keeps. The list answers them all.
const HideRuleMax = 200

// HideRule is one standing rule as the list shows it.
type HideRule struct {
	ID        ids.UUID
	Scope     string
	Value     string
	CreatedAt time.Time
}

// InvalidHideRuleError is a malformed rule; it answers 422 naming the field.
type InvalidHideRuleError struct{ Field, Reason string }

func (e *InvalidHideRuleError) Error() string { return "capture hide rule: " + e.Reason }

// FieldFault maps the refusal onto the wire.
func (e *InvalidHideRuleError) FieldFault() (field, code, message string) {
	return e.Field, "invalid_hide_rule", e.Reason
}

// HideRuleStore holds the seats' standing hide rules.
type HideRuleStore struct{ db *database.DB }

// NewHideRuleStore builds the store.
func NewHideRuleStore(db *database.DB) *HideRuleStore { return &HideRuleStore{db: db} }

// foldHideRule gives the stored spelling of a rule's value, or says why it is
// not one. A sender is one address; a domain has a dot and no address part.
func foldHideRule(scope, raw string) (string, error) {
	switch scope {
	case HideRuleSender:
		folded, ok := parseSingleAddress(correspondence.Fold(raw))
		if !ok {
			return "", &InvalidHideRuleError{Field: fieldValue, Reason: "give one email address"}
		}
		return foldedSenderAddress(folded), nil
	case HideRuleDomain:
		domain := strings.TrimPrefix(strings.TrimSpace(raw), "@")
		// ParseDomain only judges the value; it drops a leading www, which ingest keeps.
		if _, err := owndomain.ParseDomain(domain); err != nil || strings.ContainsAny(domain, "@ \t/") || !strings.Contains(domain, ".") {
			return "", &InvalidHideRuleError{Field: fieldValue, Reason: "give one mail domain such as example.com"}
		}
		return owndomain.Fold(domain), nil
	}
	return "", &InvalidHideRuleError{Field: fieldScope, Reason: "scope is sender or domain"}
}

// hideRuleSeat admits a signed-in human whose seat may change mail. An agent
// never sets what leaves the team's view and the AI.
func hideRuleSeat(ctx context.Context, action principal.Action) (ids.UUID, error) {
	if err := auth.RequireHuman(ctx); err != nil {
		return ids.Nil, err
	}
	actor, ok := principal.Actor(ctx)
	if !ok || actor.UserID == ids.Nil {
		return ids.Nil, apperrors.ErrPermissionDenied
	}
	if action != principal.ActionRead && !auth.SeatAdmitsWrites(ctx) {
		return ids.Nil, apperrors.ErrPermissionDenied
	}
	if action == principal.ActionRead {
		return actor.UserID, auth.Require(ctx, "activity", principal.ActionRead)
	}
	return actor.UserID, auth.Require(ctx, "activity", principal.ActionUpdate)
}

const (
	fieldScope    = "scope"
	auditKeyScope = "scope"
	auditKeySeat  = seatMissing
)

// Add records the caller's rule. Asking for a rule that exists answers it again.
func (s *HideRuleStore) Add(ctx context.Context, scope, value string) (HideRule, error) {
	seat, err := hideRuleSeat(ctx, principal.ActionUpdate)
	if err != nil {
		return HideRule{}, err
	}
	folded, err := foldHideRule(scope, value)
	if err != nil {
		return HideRule{}, err
	}
	var out HideRule
	err = s.db.Tx(ctx, func(tx pgx.Tx) error {
		capturedBy, err := storekit.CapturedBy(ctx)
		if err != nil {
			return err
		}
		// One writer per seat at a time, so the cap below holds.
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, "capture_hide_rule:"+seat.String()); err != nil {
			return err
		}
		// An unchanged retry answers the rule it made, even at the cap.
		err = tx.QueryRow(ctx, `SELECT id, scope, value, created_at FROM capture_hide_rule
		  WHERE user_id = $1 AND scope = $2 AND value IN ($3, $4)`, seat, scope, folded, legacyHideRuleValue(scope, value)).
			Scan(&out.ID, &out.Scope, &out.Value, &out.CreatedAt)
		if err == nil {
			return nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		var inserted bool
		err = tx.QueryRow(ctx, `INSERT INTO capture_hide_rule (user_id, scope, value, captured_by)
		  SELECT $1, $2, $3, $4 WHERE (SELECT count(*) FROM capture_hide_rule WHERE user_id = $1) < $5
		  ON CONFLICT (user_id, scope, value) DO UPDATE SET value = EXCLUDED.value
		  RETURNING id, scope, value, created_at, (xmax = 0)`,
			seat, scope, folded, capturedBy, HideRuleMax).Scan(&out.ID, &out.Scope, &out.Value, &out.CreatedAt, &inserted)
		if errors.Is(err, pgx.ErrNoRows) {
			return &InvalidHideRuleError{Field: fieldValue, Reason: fmt.Sprintf("a seat keeps at most %d rules; lift one first", HideRuleMax)}
		}
		if err != nil || !inserted {
			return err
		}
		return auditHideRule(ctx, tx, "hide_rule_added", out.ID, scope)
	})
	return out, err
}

// List answers the caller's own rules, oldest first.
func (s *HideRuleStore) List(ctx context.Context) ([]HideRule, error) {
	seat, err := hideRuleSeat(ctx, principal.ActionRead)
	if err != nil {
		return nil, err
	}
	out := []HideRule{}
	err = s.db.Tx(ctx, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT id, scope, value, created_at FROM capture_hide_rule
		  WHERE user_id = $1 ORDER BY created_at, id LIMIT $2`, seat, HideRuleMax)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var r HideRule
			if err := rows.Scan(&r.ID, &r.Scope, &r.Value, &r.CreatedAt); err != nil {
				return err
			}
			out = append(out, r)
		}
		return rows.Err()
	})
	return out, err
}

// Remove lifts one of the caller's rules. Mail already hidden stays hidden
// until it is restored. Another seat's rule answers not found.
func (s *HideRuleStore) Remove(ctx context.Context, id ids.UUID) error {
	seat, err := hideRuleSeat(ctx, principal.ActionUpdate)
	if err != nil {
		return err
	}
	return s.db.Tx(ctx, func(tx pgx.Tx) error {
		var scope string
		err := tx.QueryRow(ctx, `DELETE FROM capture_hide_rule WHERE id = $1 AND user_id = $2 RETURNING scope`, id, seat).Scan(&scope)
		if errors.Is(err, pgx.ErrNoRows) {
			return apperrors.ErrNotFound
		}
		if err != nil {
			return err
		}
		return auditHideRule(ctx, tx, "hide_rule_lifted", id, scope)
	})
}

// auditHideRule records the change without the address, which the audit trail
// has no need to hold. It is audit-only like the other capture lists.
func auditHideRule(ctx context.Context, tx pgx.Tx, change string, rule ids.UUID, scope string) error {
	installation, err := storekit.Workspace(ctx, tx)
	if err != nil {
		return err
	}
	_, err = storekit.AuditEventWithEvidence(ctx, tx, "update", "capture_settings", installation,
		map[string]any{auditKeyKind: change}, map[string]any{"rule_id": rule.String(), auditKeyScope: scope})
	return err
}

// hideRuleMatchSQL is the rule of the importing seat $2 that names the sender
// $3 or the folded domain $4 of a message. The newest of two matches wins.
const hideRuleMatchSQL = `SELECT r.id, r.scope FROM capture_hide_rule r WHERE r.user_id = $2
	  AND ((r.scope = 'sender' AND (r.value = $3 OR r.value = $5)) OR (r.scope = 'domain' AND r.value = $4))
	ORDER BY r.created_at DESC, r.id LIMIT 1`

// hideRuleProtectedSQL is a message or thread a colleague filed, or whose
// sender they marked as business. A rule leaves it alone, as a bulk sender or
// domain hide does.
var hideRuleProtectedSQL = `EXISTS (SELECT 1 FROM activity p
	 WHERE p.kind = 'email' AND p.archived_at IS NULL AND (p.id = n.id OR p.thread_key = n.thread_key)
	   AND ` + provenance.MailProtectedSQL("p") + `)`

// foldedSenderDomain is the folded domain after the last at sign of an
// address, the spelling a domain rule stores. A quoted local part may hold
// an at sign, so the first one is not the split.
func foldedSenderDomain(address string) string {
	if folded := owndomain.StoredOfAddress(address); folded != nil {
		return *folded
	}
	return ""
}

// legacyHideRuleValue is the spelling a sender rule had before its domain was
// folded, so asking again for a rule saved then answers that rule.
func legacyHideRuleValue(scope, raw string) string {
	if scope != HideRuleSender {
		return ""
	}
	legacy, _ := parseSingleAddress(correspondence.Fold(raw))
	return legacy
}

// foldedSenderAddress spells the domain part of an address as a domain rule
// does. A sender rule then meets mail whichever spelling of the domain it used.
func foldedSenderAddress(address string) string {
	at := strings.LastIndex(address, "@")
	domain := foldedSenderDomain(address)
	if at < 0 || domain == "" {
		return address
	}
	return address[:at+1] + domain
}

// liftRuleHideForNewImporter shows a mail that only a standing rule hid once
// another mailbox imports it. The rule is one seat's choice about its own
// mailbox. The row is shared, so the rule must not hide the colleague's copy.
// It stays hidden when a colleague hid another message of its thread by hand.
// The caller then applies the new importer's own rules.
func liftRuleHideForNewImporter(ctx context.Context, tx pgx.Tx, id ids.ActivityID) (bool, error) {
	importer, shared := currentImporter(ctx)
	if importer == ids.Nil {
		return false, nil
	}
	tag, err := tx.Exec(ctx, `UPDATE activity n SET hidden_at = NULL
	  WHERE n.id = $1 AND n.hidden_at IS NOT NULL AND `+provenance.MailHiddenByRuleSQL("n")+`
	    AND NOT EXISTS (SELECT 1 FROM capture_import ci WHERE ci.activity_id = n.id AND `+importerSQL(shared)+`)
	    AND NOT EXISTS (SELECT 1 FROM activity t WHERE t.thread_key = n.thread_key AND t.id <> n.id
	                      AND t.kind = 'email' AND t.hidden_at IS NOT NULL AND NOT `+provenance.MailHiddenByRuleSQL("t")+`)`,
		id, importer)
	if err != nil || tag.RowsAffected() == 0 {
		return false, err
	}
	_, err = storekit.AuditEventWithEvidence(ctx, tx, "restore", "activity", id.UUID,
		map[string]any{"hidden": false}, map[string]any{fieldReason: "second_mailbox"})
	return err == nil, err
}

// shownAfterRuleLift answers visibility of the incumbent a replay resolved onto.
// A hide that only a standing rule set is lifted for a new importer. That
// importer must hold the same message and be one the import row will record.
func (s *Sink) shownAfterRuleLift(
	ctx context.Context, tx pgx.Tx, id ids.ActivityID, fields ActivityFields, rec connector.NormalizedRecord,
) error {
	err := auth.EnsureActivityVisible(ctx, tx, id.UUID)
	if !errors.Is(err, apperrors.ErrNotFound) {
		return err
	}
	proven, err := replayClaimIsProvenTx(ctx, tx, id, fields, rec.Parts)
	if err != nil || !proven {
		return apperrors.ErrNotFound
	}
	if delivered, err := seatDeliveredTx(ctx, tx, id, rec, false); err != nil || !delivered {
		return apperrors.ErrNotFound
	}
	// A savepoint keeps a lift that still leaves the row unreadable from standing.
	sp, err := tx.Begin(ctx)
	if err != nil {
		return err
	}
	lifted, err := liftRuleHideForNewImporter(ctx, sp, id)
	if err == nil && lifted {
		if err = auth.EnsureActivityVisible(ctx, sp, id.UUID); err == nil {
			err = applyHideRules(ctx, sp, id)
		}
	}
	if err != nil || !lifted {
		if rbErr := sp.Rollback(ctx); rbErr != nil {
			return rbErr
		}
		if err == nil || errors.Is(err, apperrors.ErrNotFound) {
			return apperrors.ErrNotFound
		}
		return err
	}
	return sp.Commit(ctx)
}

// applyHideRules hides a newly captured inbound email that one of the
// importing seat's rules names, unless the thread is protected. It runs in the
// ingest transaction, so a fault rolls the capture back instead of leaving the
// mail visible. A shared mailbox has no owner and keeps no rules. It is called
// only for a row this ingest created, so another seat's fetch of the same
// message never applies this seat's rule.
func applyHideRules(ctx context.Context, tx pgx.Tx, id ids.ActivityID) error {
	seat := actorUserID(ctx)
	if _, shared := sharedMailboxOf(ctx); shared || seat == ids.Nil {
		return nil
	}
	var sender *string
	err := tx.QueryRow(ctx, `SELECT counterparty_email FROM activity
	  WHERE id = $1 AND kind = 'email' AND direction = 'inbound' AND archived_at IS NULL AND hidden_at IS NULL`, id).Scan(&sender)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && (sender == nil || *sender == "")) {
		return nil
	}
	if err != nil {
		return err
	}
	var rule ids.UUID
	var scope string
	err = tx.QueryRow(ctx, `UPDATE activity n SET hidden_at = now(), hidden_by = NULL
	  FROM (`+hideRuleMatchSQL+`) m
	  WHERE n.id = $1 AND n.hidden_at IS NULL AND NOT `+hideRuleProtectedSQL+`
	  RETURNING m.id, m.scope`, id, seat, *sender, foldedSenderDomain(*sender), foldedSenderAddress(*sender)).Scan(&rule, &scope)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	_, err = storekit.AuditEventWithEvidence(ctx, tx, "update", "activity", id.UUID,
		map[string]any{"hidden": true}, map[string]any{"rule_id": rule.String(), auditKeyScope: scope, auditKeySeat: seat.String()})
	return err
}
