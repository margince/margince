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
	"maps"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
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

// hiddenMailAsked honours include_hidden for a signed-in human alone. An agent
// or connector that sends it is served the ordinary list.
func hiddenMailAsked(ctx context.Context, asked *bool) bool {
	actor, ok := principal.Actor(ctx)
	return asked != nil && *asked && ok && actor.Type == principal.PrincipalHuman
}

// orHiddenMail widens a list's row gate by the hidden threads the seat may
// restore and read. Nothing else hidden joins, so the switch shows no colleague's
// hidden mail the seat could not bring back itself.
func orHiddenMail(ctx context.Context, in ListActivitiesInput, scope string, arg func(any) int) (string, error) {
	if !in.IncludeHidden {
		return scope, nil
	}
	actor, ok := principal.Actor(ctx)
	if !ok || actor.UserID == ids.Nil {
		return "", apperrors.ErrPermissionDenied
	}
	readable, err := auth.ActivityHiddenContentClause(ctx, "a", arg)
	if err != nil {
		return "", err
	}
	arm := `a.hidden_at IS NOT NULL AND a.kind = 'email' AND ` + readable
	if !auth.Allows(ctx, "data_task", principal.ActionUpdate) {
		seat := "$" + itoa(arg(actor.UserID))
		arm += ` AND (a.hidden_by = ` + seat + ` OR ` + mailOwnerSQL("a", seat) + `)`
	}
	return "(" + scope + " OR (" + arm + "))", nil
}

// mailProtectedColumns say whether a colleague filed the mail, or marked its
// sender as business. Either keeps it out of a sender or domain scope.
func mailProtectedColumns() string {
	return `coalesce(bool_or(` + mailFiledSQL("a") + `), false), coalesce(bool_or(` + mailBusinessSQL("a") + `), false)`
}

func mailFiledSQL(alias string) string { return provenance.MailFiledSQL(alias) }

func mailBusinessSQL(alias string) string { return provenance.MailBusinessSenderSQL(alias) }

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
	subject := sqlAll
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
	if len(keys) == 0 || len(keys) > MailHidePageMax || !slices.Contains([]string{MailHideScopeThread, MailHideScopeSender, MailHideScopeDomain}, scope) {
		return MailHideOutcome{}, apperrors.ErrInvalidArgument
	}
	var out MailHideOutcome
	err := s.db.Tx(ctx, func(tx pgx.Tx) error {
		// Capture holds these locks while it stores a reply, so queue first.
		if err := storekit.WaitThreadKeysTx(ctx, tx, keys); err != nil {
			return err
		}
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
		if err := storekit.WaitThreadKeysTx(ctx, tx, []string{threadKey}); err != nil {
			return err
		}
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
	}
	if len(keys) == 0 {
		return out, nil
	}
	reached, err := applyMailHidden(ctx, tx, restore, keys, protect, reason)
	if err != nil {
		return MailHideOutcome{}, err
	}
	// The outcome is what the UPDATE reached. A thread it left alone is
	// skipped under a wide scope, and absent for one the colleague named.
	for _, t := range threads {
		switch {
		case reached[t.ThreadKey]:
			out.Changed = append(out.Changed, t)
		case !t.Protected && protect == protectSkip:
			out.Skipped = append(out.Skipped, t.ThreadKey)
		}
	}
	return out, nil
}

// applyMailHidden runs the change for the named threads and audits each one.
func applyMailHidden(ctx context.Context, tx pgx.Tx, restore bool, keys []string, protect mailProtect, reason string) (map[string]bool, error) {
	update, args, err := mailUpdateSQL(ctx, restore, keys, protect)
	if err != nil {
		return nil, err
	}
	first, count, err := scanChanged(ctx, tx, update, args)
	if err != nil {
		return nil, err
	}
	reached := map[string]bool{}
	for key := range first {
		reached[key] = true
	}
	if restore {
		if err := clearArchivedHidden(ctx, tx, slices.Collect(maps.Keys(reached))); err != nil {
			return nil, err
		}
	}
	extra := map[string]any{}
	if reason != "" {
		extra["reason"] = reason
	}
	return reached, auditMailHidden(ctx, tx, restore, first, count, extra)
}

// auditMailHidden writes one audit row per changed thread, on its first message.
// A later thread merge recognises a restore by these rows.
func auditMailHidden(ctx context.Context, tx pgx.Tx, restore bool, first map[string]ids.UUID, count map[string]int, extra map[string]any) error {
	verb := auditUpdate
	if restore {
		verb = auditRestore
	}
	for key, id := range first {
		evidence := map[string]any{"thread_key": key, "messages": count[key], "hidden": !restore}
		maps.Copy(evidence, extra)
		if _, err := storekit.AuditEventWithEvidence(ctx, tx, verb, linkEntityActivity, id, map[string]any{"hidden": !restore}, evidence); err != nil {
			return err
		}
	}
	return nil
}

// mailUpdateSQL builds the hide or restore UPDATE and its arguments. Every
// placeholder it numbers is used in the text.
func mailUpdateSQL(ctx context.Context, restore bool, keys []string, protect mailProtect) (string, []any, error) {
	actor, _ := principal.Actor(ctx)
	args := []any{}
	arg := func(v any) int { args = append(args, v); return len(args) }
	state, err := mailState(ctx, restore, arg)
	if err != nil {
		return "", nil, err
	}
	set := `hidden_at = NULL, hidden_by = NULL`
	if !restore {
		set = `hidden_at = now(), hidden_by = $` + itoa(arg(actor.UserID))
	}
	// A mark made after the preview still keeps the thread out of a wide scope.
	unprotected := ``
	if protect == protectSkip {
		unprotected = ` AND NOT EXISTS (SELECT 1 FROM activity p WHERE p.thread_key = a.thread_key AND p.kind = 'email'
		  AND p.archived_at IS NULL AND ` + provenance.MailProtectedSQL("p") + `)`
	}
	update := `UPDATE activity a SET ` + set + `
	  WHERE a.kind = 'email' AND a.archived_at IS NULL AND a.thread_key = ANY($` + itoa(arg(keys)) + `) AND (` + state + `)` + unprotected + `
	  RETURNING a.thread_key, a.id`
	return update, args, nil
}

// scanChanged runs the UPDATE and returns each thread's first message and its
// message count.
func scanChanged(ctx context.Context, tx pgx.Tx, update string, args []any) (map[string]ids.UUID, map[string]int, error) {
	rows, err := tx.Query(ctx, update, args...)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	first := map[string]ids.UUID{}
	count := map[string]int{}
	for rows.Next() {
		var key string
		var id ids.UUID
		if err := rows.Scan(&key, &id); err != nil {
			return nil, nil, err
		}
		count[key]++
		if cur, ok := first[key]; !ok || strings.Compare(id.String(), cur.String()) < 0 {
			first[key] = id
		}
	}
	return first, count, rows.Err()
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
	 WHERE n.id = $1 AND n.archived_at IS NULL
	   AND NOT EXISTS (SELECT 1 FROM activity p WHERE p.thread_key = $2 AND p.id <> $1
	                      AND `+provenance.MailKeepsThreadShownSQL("p", mailOwnerSQL("p", "$3"))+`)`, id, in.ThreadKey, actor.UserID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() > 0 {
		slog.DebugContext(ctx, "activities: a reply joined a hidden thread and is hidden", "thread", in.ThreadKey)
	}
	return nil
}

// clearArchivedHidden lets go of the hidden state an archived message keeps
// after its thread is restored. A reply to the thread would otherwise copy that
// stale state and be hidden again. It reaches only what the restore itself may
// reach: the seat's own hides and mailbox, or any mail for an admin.
func clearArchivedHidden(ctx context.Context, tx pgx.Tx, keys []string) error {
	args := []any{}
	arg := func(v any) int { args = append(args, v); return len(args) }
	state, err := mailState(ctx, true, arg)
	if err != nil {
		return err
	}
	update := `UPDATE activity a SET hidden_at = NULL, hidden_by = NULL
	  WHERE a.kind = 'email' AND a.archived_at IS NOT NULL AND a.thread_key = ANY($` + itoa(arg(keys)) + `) AND (` + state + `)`
	tag, err := tx.Exec(ctx, update, args...)
	if err != nil {
		return err
	}
	if tag.RowsAffected() > 0 {
		slog.DebugContext(ctx, "activities: a restore cleared the hidden state of archived mail")
	}
	return nil
}
