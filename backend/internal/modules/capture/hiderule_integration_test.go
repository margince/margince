// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package capture_test

import (
	"context"
	"errors"
	"testing"

	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

func hideRuleSeat(ctx context.Context, user ids.UUID) context.Context {
	ctx = principal.WithActor(ctx, principal.Principal{
		Type: principal.PrincipalHuman, ID: "human:" + user.String(), UserID: user, SeatType: principal.SeatFull,
		Permissions: principal.Permissions{
			RoleKeys: []string{"rep"},
			Objects: map[string]principal.ObjectGrant{
				"activity": {Create: true, Read: true, Update: true},
				"contact":  {Create: true},
			},
			RowScope: principal.RowScopeAll,
		},
	})
	return principal.WithCorrelationID(ctx, ids.NewV7())
}

// A standing rule hides what arrives after it, for the seat that made it and
// nobody else, and leaves a protected sender alone. Lifting it stops the hiding
// and a replayed message does not hide again what the seat restored.
func TestAStandingRuleHidesLaterMailOfTheSeatThatMadeIt(t *testing.T) {
	t.Parallel()
	ctx, db := bootstrapInternalMailWorkspace(t)
	owner, _ := setupCaptureDB(t)
	seat, other := ids.NewV7(), ids.NewV7()
	for _, user := range []ids.UUID{seat, other} {
		if _, err := owner.Exec(ctx, `INSERT INTO app_user (id, email, display_name) VALUES ($1, $2, 'Seat')`, user, user.String()+"@seat.test"); err != nil {
			t.Fatal(err)
		}
	}
	mine, theirs := hideRuleSeat(ctx, seat), hideRuleSeat(ctx, other)
	rules := capture.NewHideRuleStore(db)
	sender, err := rules.Add(mine, capture.HideRuleSender, " News@Promo.example ")
	if err != nil {
		t.Fatalf("a sender rule: %v", err)
	}
	if again, err := rules.Add(mine, capture.HideRuleSender, "news@promo.example"); err != nil || again.ID != sender.ID {
		t.Fatalf("asking again = %v, %v; want rule %v", again.ID, err, sender.ID)
	}
	if _, err := rules.Add(mine, capture.HideRuleDomain, "@Bulk.example"); err != nil {
		t.Fatalf("a domain rule: %v", err)
	}
	if _, err := rules.Add(mine, capture.HideRuleDomain, "protected.example"); err != nil {
		t.Fatalf("a second domain rule: %v", err)
	}
	if _, err := rules.Add(mine, capture.HideRuleDomain, "nodot"); err == nil {
		t.Error("a domain with no dot was accepted")
	}
	if listed, err := rules.List(mine); err != nil || len(listed) != 3 {
		t.Fatalf("List = %d rules, %v; want 3", len(listed), err)
	}
	if listed, err := rules.List(theirs); err != nil || len(listed) != 0 {
		t.Fatalf("another seat lists %d rules, %v; want none", len(listed), err)
	}
	if _, err := owner.Exec(ctx, `INSERT INTO capture_sender_override (user_id, address, decision) VALUES ($1, 'boss@protected.example', 'business')`, seat); err != nil {
		t.Fatal(err)
	}

	sink := capture.NewSink(db)
	// A sync runs as a connector acting for the seat whose mailbox it reads.
	hidden := func(sourceID, from string, user ids.UUID) bool {
		t.Helper()
		as := principal.WithActor(ctx, principal.Principal{
			Type: principal.PrincipalConnector, ID: "connector:imap", UserID: user, OnBehalfOf: user,
			Permissions: principal.Permissions{
				RoleKeys: []string{"capture"},
				Objects:  map[string]principal.ObjectGrant{"activity": {Create: true}, "contact": {Create: true}},
				RowScope: principal.RowScopeAll,
			},
		})
		if _, err := sink.Upsert(as, mailRecord(sourceID, from, from)); err != nil {
			t.Fatalf("capturing %s: %v", sourceID, err)
		}
		var at *string
		if err := owner.QueryRow(ctx, `SELECT hidden_at::text FROM activity WHERE source_id = $1`, sourceID).Scan(&at); err != nil {
			t.Fatal(err)
		}
		return at != nil
	}
	for _, tc := range []struct {
		id, from string
		as       ids.UUID
		want     bool
	}{
		{"rule-sender", "news@promo.example", seat, true},
		{"rule-other-sender", "sales@promo.example", seat, false},
		{"rule-domain", "anyone@bulk.example", seat, true},
		{"rule-protected", "boss@protected.example", seat, false},
		{"rule-unprotected", "clerk@protected.example", seat, true},
		{"rule-other-seat", "news@promo.example", other, false},
	} {
		if got := hidden(tc.id, tc.from, tc.as); got != tc.want {
			t.Errorf("%s from %s: hidden = %v, want %v", tc.id, tc.from, got, tc.want)
		}
	}

	if _, err := owner.Exec(ctx, `UPDATE activity SET hidden_at = NULL WHERE source_id = 'rule-sender'`); err != nil {
		t.Fatal(err)
	}
	if hidden("rule-sender", "news@promo.example", seat) {
		t.Error("a replayed message hid again what the seat restored")
	}

	if err := rules.Remove(theirs, sender.ID); !errors.Is(err, apperrors.ErrNotFound) {
		t.Errorf("another seat lifting the rule = %v, want not found", err)
	}
	if err := rules.Remove(mine, sender.ID); err != nil {
		t.Fatalf("lifting the rule: %v", err)
	}
	if hidden("rule-after-lift", "news@promo.example", seat) {
		t.Error("mail arriving after the rule was lifted was hidden")
	}
	if err := rules.Remove(mine, sender.ID); !errors.Is(err, apperrors.ErrNotFound) {
		t.Errorf("lifting a lifted rule = %v, want not found", err)
	}
}

func TestAnUnchangedRetryAnswersItsRuleEvenWhenTheSeatIsFull(t *testing.T) {
	t.Parallel()
	ctx, db := bootstrapInternalMailWorkspace(t)
	owner, _ := setupCaptureDB(t)
	seat := ids.NewV7()
	if _, err := owner.Exec(ctx, `INSERT INTO app_user (id, email, display_name) VALUES ($1, $2, 'Seat')`, seat, seat.String()+"@seat.test"); err != nil {
		t.Fatal(err)
	}
	mine := hideRuleSeat(ctx, seat)
	rules := capture.NewHideRuleStore(db)
	first, err := rules.Add(mine, capture.HideRuleSender, "first@full.example")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := owner.Exec(ctx, `INSERT INTO capture_hide_rule (user_id, scope, value, captured_by)
	  SELECT $1, 'sender', 'n' || g || '@full.example', 'test' FROM generate_series(1, $2 - 1) g`, seat, capture.HideRuleMax); err != nil {
		t.Fatal(err)
	}
	if again, err := rules.Add(mine, capture.HideRuleSender, "first@full.example"); err != nil || again.ID != first.ID {
		t.Fatalf("a retry at the cap = %v, %v; want rule %v", again.ID, err, first.ID)
	}
	if _, err := rules.Add(mine, capture.HideRuleSender, "new@full.example"); err == nil {
		t.Error("a new rule was accepted past the cap")
	}
}

// A seat that hid a thread still gets a later reply hidden. This holds when a
// colleague's mailbox stored that reply first, because the seat's first delivery inherits.
func TestAFirstDeliveryOfAStoredReplyStillJoinsTheSeatsHiddenThread(t *testing.T) {
	t.Parallel()
	ctx, db := bootstrapInternalMailWorkspace(t)
	owner, _ := setupCaptureDB(t)
	first, second := ids.NewV7(), ids.NewV7()
	emails := map[ids.UUID]string{first: first.String() + "@seat.test", second: second.String() + "@seat.test"}
	for user, email := range emails {
		if _, err := owner.Exec(ctx, `INSERT INTO app_user (id, email, display_name) VALUES ($1, $2, 'Seat')`, user, email); err != nil {
			t.Fatal(err)
		}
		if _, err := owner.Exec(ctx, `INSERT INTO capture_owner_identity (user_id, kind, value, created_by) VALUES ($1, 'address', $2, 'test')`, user, email); err != nil {
			t.Fatal(err)
		}
	}
	sink := capture.NewSink(db)
	capturedBy := func(sourceID string, user ids.UUID) {
		t.Helper()
		as := principal.WithActor(ctx, principal.Principal{
			Type: principal.PrincipalConnector, ID: "connector:imap", UserID: user, OnBehalfOf: user,
			Permissions: principal.Permissions{
				RoleKeys: []string{"capture"},
				Objects:  map[string]principal.ObjectGrant{"activity": {Create: true}, "contact": {Create: true}},
				RowScope: principal.RowScopeAll,
			},
		})
		rec := mailRecord(sourceID, "writer@thread.example", "writer@thread.example", emails[user])
		rec.ThreadKey = "thread-first-delivery"
		if _, err := sink.Upsert(as, rec); err != nil {
			t.Fatalf("capturing %s: %v", sourceID, err)
		}
	}
	capturedBy("thread-root", second)
	if _, err := owner.Exec(ctx, `UPDATE activity SET hidden_at = now(), hidden_by = $1 WHERE source_id = 'thread-root'`, second); err != nil {
		t.Fatal(err)
	}
	capturedBy("thread-reply", first)
	capturedBy("thread-reply", second)
	var at *string
	if err := owner.QueryRow(ctx, `SELECT hidden_at::text FROM activity WHERE source_id = 'thread-reply'`).Scan(&at); err != nil {
		t.Fatal(err)
	}
	if at == nil {
		t.Error("a reply the seat first received after a colleague stored it came back visible")
	}
}

// A rule is one seat's choice about its own mailbox. The mail it hid stays
// hidden for that seat's own sync, but a colleague's mailbox that holds the same
// message shows it, and a hidden message does not hide the replies of others.
func TestAStandingRuleNeverHidesAColleaguesMailOrTheRestOfAThread(t *testing.T) {
	t.Parallel()
	ctx, db := bootstrapInternalMailWorkspace(t)
	owner, _ := setupCaptureDB(t)
	seat, other := ids.NewV7(), ids.NewV7()
	for _, user := range []ids.UUID{seat, other} {
		email := user.String() + "@seat.test"
		if _, err := owner.Exec(ctx, `INSERT INTO app_user (id, email, display_name) VALUES ($1, $2, 'Seat')`, user, email); err != nil {
			t.Fatal(err)
		}
		if _, err := owner.Exec(ctx, `INSERT INTO capture_owner_identity (user_id, kind, value, created_by) VALUES ($1, 'address', $2, 'test')`, user, email); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := capture.NewHideRuleStore(db).Add(hideRuleSeat(ctx, seat), capture.HideRuleSender, "news@promo.example"); err != nil {
		t.Fatal(err)
	}
	sink := capture.NewSink(db)
	captured := func(sourceID, from, thread string, user ids.UUID) {
		t.Helper()
		as := principal.WithActor(ctx, principal.Principal{
			Type: principal.PrincipalConnector, ID: "connector:imap", UserID: user, OnBehalfOf: user,
			Permissions: principal.Permissions{
				RoleKeys: []string{"capture"},
				Objects:  map[string]principal.ObjectGrant{"activity": {Create: true}, "contact": {Create: true}},
				RowScope: principal.RowScopeAll,
			},
		})
		rec := mailRecord(sourceID, from, from, user.String()+"@seat.test")
		rec.ThreadKey = thread
		if _, err := sink.Upsert(as, rec); err != nil {
			t.Fatalf("capturing %s: %v", sourceID, err)
		}
	}
	hiddenNow := func(sourceID string) bool {
		t.Helper()
		var at *string
		if err := owner.QueryRow(ctx, `SELECT hidden_at::text FROM activity WHERE source_id = $1`, sourceID).Scan(&at); err != nil {
			t.Fatal(err)
		}
		return at != nil
	}

	captured("shared-news", "news@promo.example", "thread-news", seat)
	if !hiddenNow("shared-news") {
		t.Fatal("the rule did not hide the mail the seat received")
	}
	captured("shared-news", "news@promo.example", "thread-news", other)
	if hiddenNow("shared-news") {
		t.Error("a colleague's copy of the same mail stayed hidden by the first seat's rule")
	}
	var importers int
	if err := owner.QueryRow(ctx, `SELECT count(*) FROM capture_import ci JOIN activity a ON a.id = ci.activity_id WHERE a.source_id = 'shared-news'`).Scan(&importers); err != nil || importers != 2 {
		t.Errorf("importers = %d, %v; want both mailboxes linked", importers, err)
	}

	if _, err := capture.NewHideRuleStore(db).Add(hideRuleSeat(ctx, other), capture.HideRuleSender, "both@promo.example"); err != nil {
		t.Fatal(err)
	}
	if _, err := capture.NewHideRuleStore(db).Add(hideRuleSeat(ctx, seat), capture.HideRuleSender, "both@promo.example"); err != nil {
		t.Fatal(err)
	}
	captured("both-rules", "both@promo.example", "thread-both", seat)
	captured("both-rules", "both@promo.example", "thread-both", other)
	if !hiddenNow("both-rules") {
		t.Error("a mail the second mailbox's own rule names was shown")
	}

	captured("only-news", "news@promo.example", "thread-only", seat)
	captured("thread-reply", "customer@client.example", "thread-only", seat)
	if !hiddenNow("only-news") || hiddenNow("thread-reply") {
		t.Errorf("rule-hidden = %v, customer reply hidden = %v; want true, false", hiddenNow("only-news"), hiddenNow("thread-reply"))
	}
}
