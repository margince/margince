// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package accountviews

import (
	"slices"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/integration"
	"github.com/margince/margince/backend/internal/compose/integration/viewfixture"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	contactsapi "github.com/margince/margince/backend/internal/contracts/contacts"
	"github.com/margince/margince/backend/internal/modules/consent"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

func TestContactPrivacyWorkUsesTheSameVisibleAgendaAsHome(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	contact := e.SeedContact(t, "Referred Contact", &e.Rep1)
	other := e.SeedContact(t, "Other Contact", &e.Rep1)
	for _, id := range []ids.UUID{contact, other} {
		if err := e.DB().Tx(e.Admin(), func(tx pgx.Tx) error {
			var acquisition ids.UUID
			if err := tx.QueryRow(e.Admin(), `INSERT INTO contact_acquisition_evidence (contact_id, kind, occurred_at, captured_by) VALUES (@contact, 'referral', @at, 'human:seed') RETURNING id`, pgx.NamedArgs{"contact": id, "at": viewfixture.FixedNow}).Scan(&acquisition); err != nil {
				return err
			}
			return consent.OpenNoticeCaseTx(e.Admin(), tx, consent.NoticeCaseInput{ContactID: ids.From[ids.ContactKind](id), AcquisitionID: acquisition, Rule: consent.RuleArt14, DueAt: viewfixture.FixedNow, State: consent.NoticeOpen})
		}); err != nil {
			t.Fatal(err)
		}
	}
	svc := viewfixture.Contact(&e.Env)
	page, err := svc.Assemble(e.Admin(), ids.From[ids.ContactKind](contact))
	if err != nil {
		t.Fatal(err)
	}
	if page.PrivacyNoticeDuties == nil || len(*page.PrivacyNoticeDuties) != 1 || page.Moment == nil || page.Moment.Rule != commonapi.ContactMomentRulePrivacyNoticeDue {
		t.Fatalf("open privacy work is absent from contact: %+v", page)
	}
	// Contact authority alone must not expose the compliance case.
	rep := e.As(e.Rep1, []ids.UUID{e.Team1}, integration.AccountRepPerms)
	hidden, err := svc.Assemble(rep, ids.From[ids.ContactKind](contact))
	if err != nil {
		t.Fatal(err)
	}
	if hidden.PrivacyNoticeDuties != nil || !slices.Contains(hidden.SectionsOmitted, contactsapi.Contact360SectionsOmittedContact360SectionsOmittedPrivacyNoticeDuties) {
		t.Fatal("privacy work leaked without privacy-request authority")
	}
	caseID := ids.UUID((*page.PrivacyNoticeDuties)[0].Id)
	if _, err := consent.NewStore(e.DB()).ExcuseNoticeCase(e.Admin(), caseID, consent.ExcuseInput{State: consent.NoticeExemptWithReason, Note: "Already disclosed", Now: viewfixture.FixedNow}); err != nil {
		t.Fatal(err)
	}

	resolved, err := svc.Assemble(e.Admin(), ids.From[ids.ContactKind](contact))
	if err != nil {
		t.Fatal(err)
	}
	if resolved.PrivacyNoticeDuties == nil || len(*resolved.PrivacyNoticeDuties) != 0 || resolved.Moment.Rule == commonapi.ContactMomentRulePrivacyNoticeDue {
		t.Fatal("closed privacy work remains on the contact")
	}
}

func TestContactSourceReviewRequiresPrivacyAndContactVisibility(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	contact := e.SeedContact(t, "Unconfirmed Source Example", &e.Rep1)
	if err := e.DB().Tx(e.Admin(), func(tx pgx.Tx) error {
		var acquisition ids.UUID
		if err := tx.QueryRow(e.Admin(), `INSERT INTO contact_acquisition_evidence (contact_id,kind,captured_by) VALUES (@contact,'unknown_legacy','human:fixture') RETURNING id`, pgx.NamedArgs{"contact": contact}).Scan(&acquisition); err != nil {
			return err
		}
		return consent.OpenNoticeCaseTx(e.Admin(), tx, consent.NoticeCaseInput{ContactID: ids.From[ids.ContactKind](contact), AcquisitionID: acquisition, Rule: consent.RuleArt14, DueAt: viewfixture.FixedNow})
	}); err != nil {
		t.Fatal(err)
	}
	svc := viewfixture.Contact(&e.Env)
	page, err := svc.Assemble(e.Admin(), ids.From[ids.ContactKind](contact))
	if err != nil || page.PrivacySourceReviews == nil || len(*page.PrivacySourceReviews) != 1 {
		t.Fatalf("source review missing: %+v err=%v", page, err)
	}
	if page.Moment.Rule == commonapi.ContactMomentRulePrivacyNoticeDue || len(*page.PrivacyNoticeDuties) != 0 {
		t.Fatal("unconfirmed source claimed a legal duty")
	}
	if page.PrivacyConfirmedSource != nil {
		t.Fatalf("an unreviewed source reads as confirmed: %+v", page.PrivacyConfirmedSource)
	}
	reviewID := (*page.PrivacySourceReviews)[0]
	obtained := viewfixture.FixedNow.AddDate(0, 0, -8)
	if _, err := consent.NewStore(e.DB()).AssessNoticeSource(e.Admin(), ids.UUID(reviewID), consent.SourceAssessment{
		Kind: "referral", ObtainedAt: &obtained, Note: "Introduced by a client", Now: viewfixture.FixedNow,
	}); err != nil {
		t.Fatal(err)
	}
	confirmed, err := svc.Assemble(e.Admin(), ids.From[ids.ContactKind](contact))
	if err != nil {
		t.Fatal(err)
	}
	source := confirmed.PrivacyConfirmedSource
	if source == nil || source.CaseId != reviewID || source.SourceKind != "referral" ||
		source.SourceObtainedAt == nil || !source.SourceObtainedAt.Equal(obtained) {
		t.Fatalf("the confirmed source reads %+v, want referral on case %s obtained %s", source, reviewID, obtained)
	}
	if source.ConfirmedBy == nil || source.ConfirmedBy.ActorType != "human" || source.ConfirmedBy.PassportId != nil {
		t.Fatalf("the confirmed source names %+v, want the human whose confirm wrote it", source.ConfirmedBy)
	}
	if len(*confirmed.PrivacySourceReviews) != 0 {
		t.Fatalf("a confirmed source still reads as open review %v", *confirmed.PrivacySourceReviews)
	}
	rep := e.As(e.Rep1, []ids.UUID{e.Team1}, integration.AccountRepPerms)
	hidden, err := svc.Assemble(rep, ids.From[ids.ContactKind](contact))
	if err != nil || hidden.PrivacySourceReviews != nil || hidden.PrivacyConfirmedSource != nil {
		t.Fatalf("source work leaked without privacy authority: %+v err=%v", hidden, err)
	}
	e.MakeCapturePrivate(t, "contact", contact, e.Rep1)
	other := e.As(e.Rep3, []ids.UUID{e.Team2}, integration.AccountRepPerms)
	if _, err := svc.Assemble(other, ids.From[ids.ContactKind](contact)); err == nil {
		t.Fatal("contact outside row scope was exposed")
	}
}
