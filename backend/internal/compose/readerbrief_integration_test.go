// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package compose

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/compose/contactbrief"
	"github.com/margince/margince/backend/internal/compose/integration"
	"github.com/margince/margince/backend/internal/platform/generatedsummary"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/promptlang"
	"github.com/margince/margince/backend/internal/shared/ports/model"
)

type briefLanguageLane struct{ requests []model.Request }

func (l *briefLanguageLane) Complete(_ context.Context, req model.Request) (model.Response, error) {
	l.requests = append(l.requests, req)
	return model.Response{Text: `{"sentences":[{"text":"Anna Client.","nature":"fact","evidence":[{"entity_type":"contact","entity_id":"c1"}]}]}`}, nil
}

func TestContactBriefCachesTheReadersChosenLanguage(t *testing.T) {
	t.Parallel()
	f := newRelationshipFixture(t)
	f.now = time.Date(2026, 9, 1, 9, 0, 0, 0, time.UTC)
	lane := &briefLanguageLane{}
	svc := contactbrief.NewService(f.e.Pool, f.contactPages(), lane, func() string { return "test" }, func() time.Time { return f.now })
	contact := ids.From[ids.ContactKind](f.contact)
	reader := func(ctx context.Context, locale string) context.Context {
		p, ok := principal.Actor(ctx)
		if !ok {
			t.Fatal("reader absent")
		}
		p.Locale = locale
		return principal.WithActor(ctx, p)
	}
	chosen := reader(f.e.Admin(), "vi")
	fallback := reader(f.e.As(f.e.Rep1, []ids.UUID{f.e.Team1}, integration.AdminPerms), "")
	for i, ctx := range []context.Context{chosen, fallback, chosen, fallback, reader(chosen, "de"), reader(chosen, "de")} {
		out, err := svc.Get(ctx, contact, false)
		if err != nil {
			t.Fatalf("read %d: %v", i, err)
		}
		if out.GeneratedBy != "model" {
			t.Fatalf("read %d did not store a model answer: %s", i, out.GeneratedBy)
		}
	}
	if len(lane.requests) != 3 {
		t.Fatalf("model calls = %d, want three languages with cache hits", len(lane.requests))
	}
	for i, lang := range []string{"vi", "en", "de"} {
		want := promptlang.Rule(lang)
		if !strings.Contains(lane.requests[i].System, want) {
			t.Fatalf("request %d did not carry %s", i, lang)
		}
	}
	own, found, err := generatedsummary.Read(chosen, f.e.Pool, ids.From[ids.UserKind](f.e.AdminUser), generatedsummary.ContactBrief(contact), "")
	if err != nil || !found {
		t.Fatalf("own cache: %v, found %v", err, found)
	}
	otherCache, found, err := generatedsummary.Read(fallback, f.e.Pool, ids.From[ids.UserKind](f.e.Rep1), generatedsummary.ContactBrief(contact), "")
	if err != nil || !found {
		t.Fatalf("other cache: %v, found %v", err, found)
	}
	if own.Fingerprint == otherCache.Fingerprint {
		t.Fatal("different reader languages share a fingerprint")
	}
}
