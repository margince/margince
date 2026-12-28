// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package worksummary

import (
	"context"
	"errors"
	"maps"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/integration/recordfixture"
	"github.com/margince/margince/backend/internal/compose/integration/testworkspace"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/modules/signals"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// Archiving the limited mail a signal was drawn from must not widen the signal
// to readers the mail was kept from.
func TestASignalCitingAnArchivedLimitedMailStaysHiddenFromOthers(t *testing.T) {
	t.Parallel()
	e := recordfixture.Setup(t)
	acme := e.SeedCompany(t, "Acme GmbH", nil)
	rep1, rep3 := e.As(e.Rep1, []ids.UUID{e.Team1}, testworkspace.AccountRepPerms), e.As(e.Rep3, []ids.UUID{e.Team2}, signalRep())
	buyer := e.SeedContact(t, "Mira Buyer", nil)
	buyerID, employer := ids.From[ids.ContactKind](buyer), ids.From[ids.CompanyKind](acme)
	if _, err := e.Contacts.CreateRelationship(e.Admin(), contacts.CreateRelationshipInput{
		Kind: "employment", ContactID: &buyerID, CompanyID: &employer, Source: "manual",
	}); err != nil {
		t.Fatalf("employing the buyer: %v", err)
	}
	e.ShareForWriting(t, "contact", buyer, "user", e.Rep1)
	subject, inbound, at := "Next steps", "inbound", clocktest.Now(t).AddDate(0, 0, -6)
	mail, _, err := e.Activities.LogActivity(rep1, activities.LogActivityInput{
		Kind: "email", Subject: &subject, Direction: &inbound, OccurredAt: &at, Source: "manual",
		Links: []activities.ActivityLinkInput{{EntityType: "contact", EntityID: buyer}},
	})
	if err != nil {
		t.Fatalf("logging the mail: %v", err)
	}
	cited := ids.From[ids.ActivityKind](ids.UUID(mail.Id))
	signal := recordCommitment(t, e, acme, ids.UUID(mail.Id))
	if !signalShown(rep3, t, e, signal) {
		t.Fatal("before the limit a colleague is not shown the signal")
	}
	if _, err := e.Activities.SetAudience(rep1, cited, activities.SetAudienceInput{Audience: "participants"}); err != nil {
		t.Fatalf("limiting the mail: %v", err)
	}
	if signalShown(rep3, t, e, signal) {
		t.Fatal("a colleague who may not open the cited mail is shown the signal")
	}
	manager := maps.Clone(testworkspace.AccountRepPerms.Objects)
	grant := manager["activity"]
	grant.Delete = true
	manager["activity"] = grant
	archiver := testworkspace.AccountRepPerms
	archiver.Objects = manager
	if _, err := e.Activities.ArchiveActivity(e.As(e.Rep1, []ids.UUID{e.Team1}, archiver), cited, nil); err != nil {
		t.Fatalf("archiving the mail: %v", err)
	}
	if signalShown(rep3, t, e, signal) {
		t.Error("once the limited mail is archived, a colleague is shown the signal drawn from it")
	}
}

func signalRep() principal.Permissions {
	perms := testworkspace.AccountRepPerms
	perms.Objects = maps.Clone(perms.Objects)
	perms.Objects["signal"] = principal.ObjectGrant{Read: true}
	return perms
}

func recordCommitment(t *testing.T, e *recordfixture.Env, company, cited ids.UUID) ids.UUID {
	t.Helper()
	fingerprint := "commitment_made:" + cited.String()
	ctx := principal.SystemActing(context.Background(), "agent:signal-scan")
	if err := database.WithTx(ctx, e.Pool, func(tx pgx.Tx) error {
		_, err := signals.RecordDerived(ctx, tx, signals.DerivedSignal{
			Kind: "commitment_made", CompanyID: company, Summary: "A commitment on the account", Severity: "info",
			Fingerprint: fingerprint,
			Evidence:    []signals.DerivedEvidence{{Snippet: "commitment", ActivityID: cited}},
		}, clocktest.Now(t).AddDate(0, 0, -2))
		return err
	}); err != nil {
		t.Fatalf("recording the signal: %v", err)
	}
	var id ids.UUID
	if err := e.Pool.QueryRow(context.Background(), `SELECT id FROM signal WHERE fingerprint = $1`, fingerprint).Scan(&id); err != nil {
		t.Fatalf("reading back the signal: %v", err)
	}
	return id
}

func signalShown(ctx context.Context, t *testing.T, e *recordfixture.Env, signal ids.UUID) bool {
	t.Helper()
	err := database.WithTx(ctx, e.Pool, func(tx pgx.Tx) error { return auth.EnsureSignalVisible(ctx, tx, signal) })
	if errors.Is(err, apperrors.ErrNotFound) {
		return false
	}
	if err != nil {
		t.Fatalf("reading the signal's visibility: %v", err)
	}
	return true
}
