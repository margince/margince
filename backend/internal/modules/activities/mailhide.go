// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

// Hidden mail: a colleague's reversible choice that a thread leaves the team's
// timelines, lists, search and every AI pass while its stored content stays.
// hidden_at is the whole state. auth.ActivityAvailableClause reads it, so every
// reader that composes the activity gates skips hidden mail without asking.

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/platform/owndomain"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/provenance"
)

// What a selection names. A scope above one thread skips protected threads.
const (
	MailHideScopeThread = "thread"
	MailHideScopeSender = "sender"
	MailHideScopeDomain = "domain"
)

// MailHidePageMax is the most threads one preview page or one activation holds.
const MailHidePageMax = 50

// Why a thread is protected from a sender or domain scope.
const (
	MailProtectedFiled    = "filed"
	MailProtectedBusiness = "business_sender"
)

const (
	auditUpdate  = "update"
	auditRestore = "restore"
)

// MailHideSelect names mail by thread keys, one sender address or one domain.
// One of the three is set.
type MailHideSelect struct {
	// Any selects every thread the state allows, for the hidden-mail list.
	Any        bool
	ThreadKeys []string
	Sender     string
	Domain     string
}

// MailThread is one thread as a hide or restore page shows it.
type MailThread struct {
	ThreadKey       string
	Messages        int
	LastAt          time.Time
	Subject         *string
	Protected       bool
	ProtectedReason string
	HiddenAt        *time.Time
}

// MailHideOutcome is what a change reached and what it left alone.
type MailHideOutcome struct {
	Changed []MailThread
	Skipped []string
}

// Scope names the selection's scope.
func (sel MailHideSelect) Scope() string {
	switch {
	case sel.Sender != "":
		return MailHideScopeSender
	case sel.Domain != "":
		return MailHideScopeDomain
	default:
		return MailHideScopeThread
	}
}

// selector renders the thread filter on alias. Messages named by a sender or
// domain pull in their whole thread, because the thread is what is hidden.
func (sel MailHideSelect) selector(alias string, arg func(any) int) (string, error) {
	if sel.Any {
		return sqlAll, nil
	}
	named := 0
	for _, set := range []bool{len(sel.ThreadKeys) > 0, sel.Sender != "", sel.Domain != ""} {
		if set {
			named++
		}
	}
	if named != 1 || len(sel.ThreadKeys) > MailHidePageMax {
		return "", apperrors.ErrInvalidArgument
	}
	switch sel.Scope() {
	case MailHideScopeSender:
		sender := strings.ToLower(strings.TrimSpace(sel.Sender))
		if strings.Count(sender, "@") != 1 || strings.HasPrefix(sender, "@") || strings.HasSuffix(sender, "@") {
			return "", apperrors.ErrInvalidArgument
		}
		return alias + `.thread_key IN (SELECT m.thread_key FROM activity m WHERE m.kind = 'email'
		  AND m.thread_key IS NOT NULL AND m.counterparty_email = $` + itoa(arg(sender)) + `)`, nil
	case MailHideScopeDomain:
		domain := strings.TrimPrefix(strings.ToLower(strings.TrimSpace(sel.Domain)), "@")
		if domain == "" || strings.Contains(domain, "@") || !strings.Contains(domain, ".") {
			return "", apperrors.ErrInvalidArgument
		}
		folded := owndomain.StoredOfAddress("x@" + domain)
		if folded == nil {
			return "", apperrors.ErrInvalidArgument
		}
		return alias + `.thread_key IN (SELECT m.thread_key FROM activity m
		  JOIN activity_participant p ON p.activity_id = m.id AND p.address = m.counterparty_email
		 WHERE m.kind = 'email' AND m.thread_key IS NOT NULL AND p.address_domain_folded = $` + itoa(arg(*folded)) + `)`, nil
	}
	return alias + `.thread_key = ANY($` + itoa(arg(sel.ThreadKeys)) + `)`, nil
}

// sqlAll is the selector that names every thread.
const sqlAll = "true"

func itoa(n int) string { return storekit.SQLf("%d", n) }

// mailDoor is the way in: one thread from its open email, or a bulk page.
type mailDoor int

const (
	doorThread mailDoor = iota
	doorBulk
)

// mailProtect says whether a sender or domain scope leaves protected threads alone.
type mailProtect int

const (
	protectNone mailProtect = iota
	protectSkip
)

// mailHideGate admits a change or a read. A bulk call is an operator act on
// data tasks; the single-thread door asks for the activity grant.
func mailHideGate(ctx context.Context, door mailDoor, write bool) error {
	action, object := principal.ActionRead, linkEntityActivity
	bulk := door == doorBulk
	if bulk {
		object = "data_task"
	}
	if write {
		action = principal.ActionUpdate
		if !auth.SeatAdmitsWrites(ctx) {
			return apperrors.ErrPermissionDenied
		}
	}
	if bulk {
		if err := auth.RequireHumanOrItsAgent(ctx); err != nil {
			return err
		}
	}
	return auth.Require(ctx, object, action)
}

// mailOwnerSQL is "the seat imported this message", which makes the seat the
// owner of the mailbox it came through.
func mailOwnerSQL(alias, seat string) string {
	return `EXISTS (SELECT 1 FROM capture_import ci WHERE ci.activity_id = ` + alias + `.id AND ci.user_id = ` + seat + `)`
}

// mailState is the row state a page works on, and who may change it. Only the
// owner of the mailbox a message came through, or an operator who may change
// data tasks, hides it or brings it back. A hidden message fails every content
// gate. Restore reach is therefore the hider, the owner or the operator, never
// every row that shares a thread key. The seat is bound only where the SQL names it.
func mailState(ctx context.Context, restore bool, arg func(any) int) (string, error) {
	actor, ok := principal.Actor(ctx)
	if !ok || actor.UserID == ids.Nil {
		return "", apperrors.ErrPermissionDenied
	}
	operator := auth.Allows(ctx, "data_task", principal.ActionUpdate)
	if restore {
		base := `a.hidden_at IS NOT NULL AND ` + auth.ActivityAvailableClause("a")
		if operator {
			return base, nil
		}
		seat := "$" + itoa(arg(actor.UserID))
		return base + ` AND (a.hidden_by = ` + seat + ` OR ` + mailOwnerSQL("a", seat) + `)`, nil
	}
	content, err := auth.ActivityContentClause(ctx, "a", arg)
	if err != nil {
		return "", err
	}
	if operator {
		return content, nil
	}
	return `(` + content + `) AND ` + mailOwnerSQL("a", "$"+itoa(arg(actor.UserID))), nil
}

// mailProtectedColumns say whether a colleague filed the mail, or marked its
// sender as business. Either keeps it out of a sender or domain scope.
func mailProtectedColumns() string {
	return `coalesce(bool_or(` + mailFiledSQL("a") + `), false), coalesce(bool_or(` + mailBusinessSQL("a") + `), false)`
}

func mailFiledSQL(alias string) string {
	return provenance.HumanFiledSQL(alias+".id") + `
	    OR EXISTS (SELECT 1 FROM activity_link l WHERE l.activity_id = ` + alias + `.id AND l.relevance_source = 'human')`
}

func mailBusinessSQL(alias string) string {
	return `EXISTS (SELECT 1 FROM capture_sender_override o
	    WHERE o.address = ` + alias + `.counterparty_email AND o.decision = 'business')`
}

// hideCandidateThreads reads one page of threads in thread-key order. Subjects show
// only for mail the caller can read, or hid.
func hideCandidateThreads(ctx context.Context, tx pgx.Tx, restore bool, sel MailHideSelect, after string, limit int) ([]MailThread, error) {
	if limit < 1 || limit > MailHidePageMax {
		return nil, apperrors.ErrInvalidArgument
	}
	args := []any{}
	arg := func(v any) int { args = append(args, v); return len(args) }
	state, err := mailState(ctx, restore, arg)
	if err != nil {
		return nil, err
	}
	selector, err := sel.selector("a", arg)
	if err != nil {
		return nil, err
	}
	subject := `true`
	if restore {
		actor, _ := principal.Actor(ctx)
		seat := "$" + itoa(arg(actor.UserID))
		readable, err := auth.ActivityHiddenContentClause(ctx, "a", arg)
		if err != nil {
			return nil, err
		}
		subject = `(` + readable + ` AND (a.hidden_by = ` + seat + ` OR ` + mailOwnerSQL("a", seat) + `))`
	}
	query := `SELECT a.thread_key, count(*)::int, max(a.occurred_at),
	  (array_agg(a.subject ORDER BY a.occurred_at DESC) FILTER (WHERE ` + subject + `))[1],
	  ` + mailProtectedColumns() + `, min(a.hidden_at)
	  FROM activity a
	 WHERE a.kind = 'email' AND a.thread_key IS NOT NULL AND a.archived_at IS NULL
	   AND (` + state + `) AND ` + selector + ` AND a.thread_key > $` + itoa(arg(after)) + `
	 GROUP BY a.thread_key ORDER BY a.thread_key LIMIT $` + itoa(arg(limit))
	rows, err := tx.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []MailThread
	for rows.Next() {
		var t MailThread
		var filed, business bool
		if err := rows.Scan(&t.ThreadKey, &t.Messages, &t.LastAt, &t.Subject, &filed, &business, &t.HiddenAt); err != nil {
			return nil, err
		}
		t.Protected = filed || business
		switch {
		case filed:
			t.ProtectedReason = MailProtectedFiled
		case business:
			t.ProtectedReason = MailProtectedBusiness
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// MailHideDigest names a reviewed page: the action, the scope and each
// thread with whether it is protected. An activation recomputes it from the
// threads as they are now, so a page that changed since the preview is refused.
func MailHideDigest(restore bool, scope string, threads []MailThread) string {
	sorted := slices.Clone(threads)
	slices.SortFunc(sorted, func(a, b MailThread) int { return strings.Compare(a.ThreadKey, b.ThreadKey) })
	h := sha256.New()
	h.Write([]byte(storekit.SQLf("%t|%s", restore, scope)))
	for _, t := range sorted {
		h.Write([]byte(storekit.SQLf("\n%s|%t", t.ThreadKey, t.Protected)))
	}
	return hex.EncodeToString(h.Sum(nil))
}

// PreviewMailHide lists a page of threads a hide or restore would change,
// protected ones included, and changes nothing.
func (s *Store) PreviewMailHide(ctx context.Context, restore bool, sel MailHideSelect, after string, limit int) ([]MailThread, string, error) {
	if err := mailHideGate(ctx, doorBulk, false); err != nil {
		return nil, "", err
	}
	var threads []MailThread
	err := s.db.Tx(ctx, func(tx pgx.Tx) error {
		var err error
		threads, err = hideCandidateThreads(ctx, tx, restore, sel, after, limit)
		return err
	})
	return threads, MailHideDigest(restore, sel.Scope(), threads), err
}

// ActivateMailHide changes the reviewed page. The digest must match
// the threads as they stand, or the change is refused as stale.
func (s *Store) ActivateMailHide(ctx context.Context, restore bool, scope string, keys []string, digest, reason string) (MailHideOutcome, error) {
	if err := mailHideGate(ctx, doorBulk, true); err != nil {
		return MailHideOutcome{}, err
	}
	if len(keys) == 0 || !slices.Contains([]string{MailHideScopeThread, MailHideScopeSender, MailHideScopeDomain}, scope) {
		return MailHideOutcome{}, apperrors.ErrInvalidArgument
	}
	var out MailHideOutcome
	err := s.db.Tx(ctx, func(tx pgx.Tx) error {
		current, err := hideCandidateThreads(ctx, tx, restore, MailHideSelect{ThreadKeys: keys}, "", MailHidePageMax)
		if err != nil {
			return err
		}
		if MailHideDigest(restore, scope, current) != digest {
			return apperrors.ErrConflict
		}
		protect := protectNone
		if scope != MailHideScopeThread {
			protect = protectSkip
		}
		out, err = setMailHidden(ctx, tx, restore, current, protect, reason)
		return err
	})
	return out, err
}

// HideMailThread hides one thread from its open email, for the caller's own
// grant. The colleague chose this thread, so protection does not apply.
func (s *Store) HideMailThread(ctx context.Context, threadKey, reason string) (MailHideOutcome, error) {
	return s.changeOneThread(ctx, false, threadKey, reason)
}

// RestoreMailThread brings one hidden thread back.
func (s *Store) RestoreMailThread(ctx context.Context, threadKey string) (MailHideOutcome, error) {
	return s.changeOneThread(ctx, true, threadKey, "")
}

func (s *Store) changeOneThread(ctx context.Context, restore bool, threadKey, reason string) (MailHideOutcome, error) {
	if err := mailHideGate(ctx, doorThread, true); err != nil {
		return MailHideOutcome{}, err
	}
	var out MailHideOutcome
	err := s.db.Tx(ctx, func(tx pgx.Tx) error {
		current, err := hideCandidateThreads(ctx, tx, restore, MailHideSelect{ThreadKeys: []string{threadKey}}, "", 1)
		if err != nil {
			return err
		}
		if len(current) == 0 {
			return apperrors.ErrNotFound
		}
		out, err = setMailHidden(ctx, tx, restore, current, protectNone, reason)
		return err
	})
	return out, err
}

// ListHiddenMail pages the hidden threads the caller may restore.
func (s *Store) ListHiddenMail(ctx context.Context, after string, limit int) ([]MailThread, error) {
	if err := mailHideGate(ctx, doorThread, false); err != nil {
		return nil, err
	}
	var threads []MailThread
	err := s.db.Tx(ctx, func(tx pgx.Tx) error {
		var err error
		threads, err = hideCandidateThreads(ctx, tx, true, MailHideSelect{Any: true}, after, limit)
		return err
	})
	return threads, err
}

// setMailHidden writes the change and one audit row per thread, with the
// reason in the evidence. The audit row's entity is the thread's first message.
func setMailHidden(ctx context.Context, tx pgx.Tx, restore bool, threads []MailThread, protect mailProtect, reason string) (MailHideOutcome, error) {
	var out MailHideOutcome
	var keys []string
	for _, t := range threads {
		if t.Protected && protect == protectSkip {
			out.Skipped = append(out.Skipped, t.ThreadKey)
			continue
		}
		keys = append(keys, t.ThreadKey)
		out.Changed = append(out.Changed, t)
	}
	if len(keys) == 0 {
		return out, nil
	}
	if err := applyMailHidden(ctx, tx, restore, keys, protect, reason); err != nil {
		return MailHideOutcome{}, err
	}
	return out, nil
}

// applyMailHidden runs the change for the named threads and audits each one.
func applyMailHidden(ctx context.Context, tx pgx.Tx, restore bool, keys []string, protect mailProtect, reason string) error {
	actor, _ := principal.Actor(ctx)
	args := []any{}
	arg := func(v any) int { args = append(args, v); return len(args) }
	state, err := mailState(ctx, restore, arg)
	if err != nil {
		return err
	}
	set, verb := `hidden_at = now(), hidden_by = $`+itoa(arg(actor.UserID)), auditUpdate
	if restore {
		set, verb = `hidden_at = NULL, hidden_by = NULL`, auditRestore
	}
	// A mark made after the preview still keeps the thread out of a wide scope.
	unprotected := ``
	if protect == protectSkip {
		unprotected = ` AND NOT EXISTS (SELECT 1 FROM activity p WHERE p.thread_key = a.thread_key AND p.kind = 'email'
		  AND (` + mailFiledSQL("p") + ` OR ` + mailBusinessSQL("p") + `))`
	}
	update := `UPDATE activity a SET ` + set + `
	  WHERE a.kind = 'email' AND a.archived_at IS NULL AND a.thread_key = ANY($` + itoa(arg(keys)) + `) AND (` + state + `)` + unprotected + `
	  RETURNING a.thread_key, a.id`
	first, count, changed, err := scanChanged(ctx, tx, update, args)
	if err != nil {
		return err
	}
	if restore {
		// Brings a queued import back on the clock, as the privacy trigger does for a restricted mail.
		if _, err := tx.Exec(ctx, `UPDATE capture_import SET mail_waiting = false, mail_due_at = now()
		  WHERE activity_id = ANY($1) AND (mail_waiting OR mail_due_at IS NOT NULL)`, changed); err != nil {
			return err
		}
	}
	for key, id := range first {
		evidence := map[string]any{"thread_key": key, "messages": count[key], "hidden": !restore}
		if reason != "" {
			evidence["reason"] = reason
		}
		if _, err := storekit.AuditEventWithEvidence(ctx, tx, verb, linkEntityActivity, id, map[string]any{"hidden": !restore}, evidence); err != nil {
			return err
		}
	}
	return nil
}

// scanChanged runs the UPDATE and returns each thread's first message, its
// message count and every changed id.
func scanChanged(ctx context.Context, tx pgx.Tx, update string, args []any) (map[string]ids.UUID, map[string]int, []string, error) {
	rows, err := tx.Query(ctx, update, args...)
	if err != nil {
		return nil, nil, nil, err
	}
	defer rows.Close()
	first := map[string]ids.UUID{}
	count := map[string]int{}
	var changed []string
	for rows.Next() {
		var key string
		var id ids.UUID
		if err := rows.Scan(&key, &id); err != nil {
			return nil, nil, nil, err
		}
		count[key]++
		changed = append(changed, id.String())
		if cur, ok := first[key]; !ok || strings.Compare(id.String(), cur.String()) < 0 {
			first[key] = id
		}
	}
	return first, count, changed, rows.Err()
}

// inheritHiddenThread hides a message that arrives on a hidden thread. A reply
// then cannot bring the conversation back into the team's view or the AI.
// It copies no hider: that colleague may not be able to read the new message.
func inheritHiddenThread(ctx context.Context, tx pgx.Tx, id ids.ActivityID, in LogActivityInput) error {
	actor, ok := principal.Actor(ctx)
	if in.Kind != kindEmail || in.ThreadKey == "" || !ok || actor.UserID == ids.Nil {
		return nil
	}
	// A hide by this seat carries over, and so does a hide of mail through this
	// seat's mailbox. Another colleague's hide of a shared key stays theirs.
	// A fault fails the log and rolls it back: the reply is never left visible.
	tag, err := tx.Exec(ctx, `UPDATE activity n SET hidden_at = h.hidden_at, hidden_by = NULL
	  FROM (SELECT hidden_at FROM activity s
	         WHERE s.thread_key = $2 AND s.kind = 'email' AND s.hidden_at IS NOT NULL
	           AND (s.hidden_by = $3 OR `+mailOwnerSQL("s", "$3")+`)
	         ORDER BY s.hidden_at LIMIT 1) h
	 WHERE n.id = $1 AND n.archived_at IS NULL`, id, in.ThreadKey, actor.UserID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() > 0 {
		slog.DebugContext(ctx, "activities: a reply joined a hidden thread and is hidden", "thread", in.ThreadKey)
	}
	return nil
}
