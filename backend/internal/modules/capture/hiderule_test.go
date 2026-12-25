// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capture

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

func TestAHideRuleValueIsStoredFoldedOrRefusedNamingTheField(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, scope, raw, want, field string
	}{
		{"an address is lowercased", HideRuleSender, " News@Example.COM ", "news@example.com", ""},
		{"a domain loses its at sign and case", HideRuleDomain, "@Example.COM", "example.com", ""},
		{"a sender must be one address", HideRuleSender, "Name <a@example.com>", "", "value"},
		{"a sender needs an at sign", HideRuleSender, "example.com", "", "value"},
		{"a domain is not an address", HideRuleDomain, "a@example.com", "", "value"},
		{"a domain needs a dot", HideRuleDomain, "localhost", "", "value"},
		{"an empty domain is refused", HideRuleDomain, "  ", "", "value"},
		{"a sender is folded like ingest folds it", HideRuleSender, "E\u0301@Example.com", "\u00e9@example.com", ""},
		{"a sender spells its domain like a domain rule", HideRuleSender, "News@M\u00fcnchen.example", "news@xn--mnchen-3ya.example", ""},
		{"a domain keeps its www label", HideRuleDomain, "WWW.Example.com", "www.example.com", ""},
		{"a domain with a space is refused", HideRuleDomain, "bad domain.example", "", "value"},
		{"a scope is sender or domain", "thread", "a@example.com", "", "scope"},
	} {
		got, err := foldHideRule(tc.scope, tc.raw)
		if tc.field == "" {
			if err != nil || got != tc.want {
				t.Errorf("%s: foldHideRule = %q, %v; want %q", tc.name, got, err, tc.want)
			}
			continue
		}
		var invalid *InvalidHideRuleError
		if !errors.As(err, &invalid) {
			t.Errorf("%s: err = %v, want an InvalidHideRuleError", tc.name, err)
			continue
		}
		if field, code, msg := invalid.FieldFault(); field != tc.field || code == "" || msg == "" || invalid.Error() == "" {
			t.Errorf("%s: fault = %q %q %q", tc.name, field, code, msg)
		}
	}
}

func TestAHideRuleNeedsASignedInHumanSeatThatMayChangeMail(t *testing.T) {
	t.Parallel()
	store := NewHideRuleStore(nil)
	agent := principal.WithActor(context.Background(), principal.Principal{Type: principal.PrincipalAgent, UserID: ids.NewV7()})
	for name, ctx := range map[string]context.Context{"no actor": context.Background(), "an agent": agent} {
		if _, err := store.Add(ctx, HideRuleSender, "a@example.com"); err == nil {
			t.Errorf("%s: Add succeeded", name)
		}
		if _, err := store.List(ctx); err == nil {
			t.Errorf("%s: List succeeded", name)
		}
		if err := store.Remove(ctx, ids.NewV7()); err == nil {
			t.Errorf("%s: Remove succeeded", name)
		}
	}
	reader := principal.WithActor(context.Background(), principal.Principal{
		Type: principal.PrincipalHuman, UserID: ids.NewV7(), SeatType: principal.SeatRead,
		Permissions: principal.Permissions{Objects: map[string]principal.ObjectGrant{"activity": {Read: true, Update: true}}},
	})
	if _, err := store.Add(reader, HideRuleSender, "a@example.com"); !errors.Is(err, apperrors.ErrPermissionDenied) {
		t.Errorf("a read seat: Add = %v, want permission denied", err)
	}
}

type failingRowTx struct{ pgx.Tx }

type failingRow struct{}

func (failingRow) Scan(...any) error { return errHide }

func (failingRowTx) QueryRow(context.Context, string, ...any) pgx.Row { return failingRow{} }

func TestARuleLeavesSharedMailboxesAndFailedReadsAlone(t *testing.T) {
	t.Parallel()
	for _, want := range []string{"r.user_id = $2", "r.value = $3", "r.value = $4"} {
		if !strings.Contains(hideRuleMatchSQL, want) {
			t.Errorf("match clause lacks %q", want)
		}
	}
	for _, want := range []string{"activity_relink", "relevance_source = 'human'", "capture_sender_override", "p.thread_key = n.thread_key"} {
		if !strings.Contains(hideRuleProtectedSQL, want) {
			t.Errorf("protection clause lacks %q", want)
		}
	}
	id := ids.ActivityID{UUID: ids.NewV7()}
	seat := principal.WithActor(context.Background(), principal.Principal{Type: principal.PrincipalHuman, UserID: ids.NewV7()})
	shared := withSharedMailbox(principal.WithActor(context.Background(), sharedMailboxPrincipal("gmail")), ids.NewV7())
	if err := applyHideRules(shared, failingRowTx{}, id); err != nil {
		t.Errorf("a shared mailbox keeps no rules: %v", err)
	}
	if err := applyHideRules(context.Background(), failingRowTx{}, id); err != nil {
		t.Errorf("no importer: %v", err)
	}
	if err := applyHideRules(seat, failingRowTx{}, id); !errors.Is(err, errHide) {
		t.Errorf("a seat's failed read = %v, want the failure returned", err)
	}
}

func TestASenderDomainIsFoldedFromTheLastAtSign(t *testing.T) {
	t.Parallel()
	for address, want := range map[string]string{
		"a@Example.COM":              "example.com",
		`"a@evil.test"@good.example`: "good.example",
		"nobody":                     "",
	} {
		if got := foldedSenderDomain(address); got != want {
			t.Errorf("foldedSenderDomain(%q) = %q, want %q", address, got, want)
		}
	}
	unicode, err := foldHideRule(HideRuleDomain, "B\u00dcCHER.example")
	if err != nil || unicode != foldedSenderDomain("x@B\u00dcCHER.example") || unicode == "" {
		t.Errorf("a Unicode domain folds to %q, %v; want the spelling a sender folds to", unicode, err)
	}
	if _, err := foldHideRule(HideRuleDomain, "evil.test@good.example"); err == nil {
		t.Error("a domain holding an at sign was accepted")
	}
}
