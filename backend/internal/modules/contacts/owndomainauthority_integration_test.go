// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package contacts

// The own company's domains decide which mail is stored, so every door that
// changes them asks capture_settings:update.

import (
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

func (e *dedupeEnv) seedOwnCompany(t *testing.T) ids.CompanyID {
	t.Helper()
	var id ids.CompanyID
	ctx := e.asAdmin()
	if err := e.store.tx(ctx, func(tx pgx.Tx) error {
		var err error
		id, err = createAnchorCompany(ctx, tx, "Own Works GmbH", "human:"+e.rep.String())
		return err
	}); err != nil {
		t.Fatalf("seeding the own company: %v", err)
	}
	domains := []CompanyDomainInput{{Domain: "own-works.test", IsPrimary: true}}
	if _, err := e.store.UpdateCompany(ctx, id, UpdateCompanyInput{Domains: &domains}); err != nil {
		t.Fatalf("seeding the own domain: %v", err)
	}
	return id
}

func TestChangingTheOwnCompanysDomainsTakesCaptureSettings(t *testing.T) {
	t.Parallel()
	e := setupDedupe(t)
	anchor := e.seedOwnCompany(t)

	for name, domains := range map[string][]CompanyDomainInput{
		"adding":    {{Domain: "own-works.test", IsPrimary: true}, {Domain: "customer.test"}},
		"replacing": {{Domain: "customer.test", IsPrimary: true}},
		"removing":  {},
	} {
		_, err := e.store.UpdateCompany(e.as(), anchor, UpdateCompanyInput{Domains: &domains})
		if !errors.Is(err, apperrors.ErrPermissionDenied) {
			t.Errorf("%s answered %v, want ErrPermissionDenied", name, err)
		}
	}
	if got := e.liveDomainsOf(e.as(), t, anchor); len(got) != 1 || !got["own-works.test"] {
		t.Fatalf("own domains = %v, want only own-works.test", got)
	}

	same := []CompanyDomainInput{{Domain: "own-works.test", IsPrimary: true}}
	if _, err := e.store.UpdateCompany(e.as(), anchor, UpdateCompanyInput{Domains: &same}); err != nil {
		t.Errorf("re-submitting the same set answered %v, want it admitted", err)
	}
	more := []CompanyDomainInput{{Domain: "own-works.test", IsPrimary: true}, {Domain: "own-second.test"}}
	if _, err := e.store.UpdateCompany(e.asAdmin(), anchor, UpdateCompanyInput{Domains: &more}); err != nil {
		t.Errorf("a capture_settings holder was refused: %v", err)
	}
}

func TestAnsweringADomainQuestionWithTheOwnCompanyTakesCaptureSettings(t *testing.T) {
	t.Parallel()
	e := setupDedupe(t)
	anchor := e.seedOwnCompany(t)
	e.openTriageFirst(e.as(), t, "someone@customer.test", "Some One", "customer.test")
	verdict := ResolveDomainTriageInput{
		Domain: "customer.test", Status: DomainCompany, Source: DomainSourceHuman, CompanyID: &anchor,
		ReadID: e.startTriageRead(e.as(), t, "customer.test"), DossierName: "Own Works GmbH",
		SeedURL: "https://customer.test",
	}

	if _, err := e.store.ResolveDomainTriage(e.as(), verdict); !errors.Is(err, apperrors.ErrPermissionDenied) {
		t.Fatalf("the verdict answered %v, want ErrPermissionDenied", err)
	}
	refused := e.liveDomainsOf(e.as(), t, anchor)
	if _, added := refused["customer.test"]; added {
		t.Fatalf("own domains = %v, want customer.test refused", refused)
	}
	if _, err := e.store.ResolveDomainTriage(e.asAdmin(), verdict); err != nil {
		t.Fatalf("a capture_settings holder was refused: %v", err)
	}
	got := e.liveDomainsOf(e.as(), t, anchor)
	if _, added := got["customer.test"]; !added {
		t.Fatalf("own domains = %v, want customer.test adopted", got)
	}
}
