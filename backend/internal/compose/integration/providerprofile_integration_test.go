// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration

// The fold agrees with the writer.
//
// The decode structs in contact360 are hand-written against a JSON shape a
// DIFFERENT module produces: the adapter normalizes a provider answer,
// contacts.WriteProviderClaims stores that value verbatim, and the fold reads
// it back. Nothing in the type system connects those three, so a renamed
// field or a changed shape renders a blank page in silence — the failure this
// test exists to make loud.
//
// It runs the OFFLINE provider's real result through the real writer, then
// reads the real Contact360 section, so all three agree or this fails.

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/contact360"
	"github.com/margince/margince/backend/internal/compose/providerwire"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	contactsapi "github.com/margince/margince/backend/internal/contracts/contacts"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/ai"
	"github.com/margince/margince/backend/internal/modules/comms"
	"github.com/margince/margince/backend/internal/modules/consent"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/modules/integrations"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/ports/provider"
)

// completeOneRun drives the offline provider end to end for a subject and
// writes what it returns through the real claim writer.
func completeOneRun(t *testing.T, e *Env, contactID ids.UUID) string {
	t.Helper()
	fake := integrations.NewOfflineProvider(0, time.Now)
	cred := provider.Credential("test-key")
	sub, err := fake.Submit(context.Background(), cred, provider.Request{
		CorrelationID: ids.NewV7().String(),
		Identifiers:   provider.ContactIdentifiers{FirstName: "Anna", LastName: "Muster", CompanyName: "Example GmbH"},
		Categories:    []provider.Category{"professional_email", "mobile"},
	})
	if err != nil {
		t.Fatal(err)
	}
	status, err := fake.Poll(context.Background(), cred, sub.ProviderJobID)
	if err != nil {
		t.Fatal(err)
	}
	if status.Outcome != provider.OutcomeCompleted || status.Result == nil {
		t.Fatalf("the offline provider answered %s with no result — the fixture cannot prove anything", status.Outcome)
	}

	// The configuration a run is admitted under, frozen the way the writer
	// freezes it. An empty object would pass a reader on a value no run carries.
	frozen, err := json.Marshal(provider.Snapshot{
		Mode:       "automatic_on_create",
		Categories: []provider.Category{"professional_email", "mobile"},
	})
	if err != nil {
		t.Fatal(err)
	}

	var runID string
	admin := e.Admin()
	if err := database.WithTx(admin, e.Pool, func(tx pgx.Tx) error {
		if err := tx.QueryRow(context.Background(), `
			INSERT INTO provider_run
			  (subject_kind, contact_id, provider, trigger, state, input_fingerprint,
			   external_correlation_id, connection_version, connection_epoch,
			   configuration_snapshot, requested_categories, completed_at)
			VALUES ('contact', $1, 'surfe', 'manual', 'completed', $2,
			        gen_random_uuid(), 1, 1, $3::jsonb,
			        ARRAY['professional_email','mobile'], now())
			RETURNING id::text`, contactID, "fp-fold-"+contactID.String(), string(frozen)).Scan(&runID); err != nil {
			return err
		}
		return contacts.WriteProviderClaims(admin, tx, runID, contactID.String(), "surfe",
			status.Result.Claims, time.Now().UTC())
	}); err != nil {
		t.Fatal(err)
	}
	return runID
}

// sectionFor is the page's section for one named provider. It asserts through
// the NAME rather than through a position, because the page carries one
// section per provider and a positional read would pass while showing another
// vendor's purchases under this one's heading.
// took only the page would read as "the one section", which is the thing
// these tests exist to deny.
//
//nolint:unparam // the provider is what each case is about; a helper that
func sectionFor(t *testing.T, page contactsapi.Contact360, name string) contactsapi.ContactProviderProfile {
	t.Helper()
	if page.ProviderProfiles == nil {
		t.Fatal("the contact page carries no provider sections at all")
	}
	for _, profile := range *page.ProviderProfiles {
		if string(profile.Provider) == name {
			return profile
		}
	}
	t.Fatalf("the contact page carries no section for %q", name)
	return contactsapi.ContactProviderProfile{}
}

// connectProvider puts the singleton connection into the connected state the
// section reads.
func connectProvider(t *testing.T, e *Env) {
	t.Helper()
	if err := database.WithTx(e.Admin(), e.Pool, func(tx pgx.Tx) error {
		_, err := tx.Exec(context.Background(), `
			INSERT INTO provider_connection
			       (id, provider, status, mode, preset, categories)
			VALUES (gen_random_uuid(), 'surfe', 'connected', 'automatic_on_create', 'full',
			        ARRAY['professional_email','mobile'])
			ON CONFLICT (provider) DO UPDATE SET status = 'connected'`)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := database.WithTx(e.Admin(), e.Pool, func(tx pgx.Tx) error {
			_, err := tx.Exec(context.Background(), `DELETE FROM provider_connection WHERE provider = 'surfe'`)
			return err
		}); err != nil {
			t.Errorf("cleaning the connection: %v", err)
		}
	})
}

func contact360Service(e *Env) *contact360.Service {
	reg, _ := integrations.NewRegistry(integrations.NewOfflineProvider(0, time.Now))
	return contact360.NewService(e.Pool, contacts.NewStore(e.DB()), e.Deals, e.Projects,
		consent.NewStore(e.DB()), comms.NewStore(e.DB(), time.Now, activities.NewStore(e.DB())), ai.NewFeedbackStore(e.DB()), time.Now).WithProviders(reg)
}

// Everything the offline provider returns reaches the page. Each assertion
// names a claim key whose decode struct could silently stop matching.
func TestTheProviderSectionRendersWhatTheAdapterActuallyReturned(t *testing.T) {
	t.Parallel()
	e := Setup(t)
	connectProvider(t, e)
	contactID := seedSubject(t, e)
	runID := completeOneRun(t, e, contactID)

	page, err := contact360Service(e).Assemble(e.Admin(), ids.From[ids.ContactKind](contactID))
	if err != nil {
		t.Fatal(err)
	}
	profile := sectionFor(t, page, "surfe")
	if profile.State != "completed" {
		t.Errorf("the section state is %q, want completed", profile.State)
	}
	if len(profile.Emails) != 1 || string(profile.Emails[0].Value) != "a.muster@example.com" {
		t.Errorf("emails = %+v, want the one address the provider returned — the decode struct no longer matches what the writer stores", profile.Emails)
	}
	// The provider omits email_type even under the professional cascade, so
	// the platform labels it from the request and marks the source.
	if profile.Emails[0].EmailTypeSource == nil || *profile.Emails[0].EmailTypeSource != "requested_cascade" {
		t.Error("the address is not marked as labeled-from-request: a request-context label must never masquerade as one the provider returned")
	}
	if len(profile.MobilePhones) != 1 || profile.MobilePhones[0].Value != "+49 170 0000000" {
		t.Errorf("mobile_phones = %+v, want the one number the provider returned", profile.MobilePhones)
	}
	if profile.MobilePhones[0].Confidence == nil {
		t.Error("the mobile number lost its confidence: the reader cannot tell a certain number from a guessed one")
	}
	if profile.LinkedinUrl == nil {
		t.Error("the LinkedIn URL did not survive the fold")
	}
	if profile.CurrentEmployment == nil || profile.CurrentEmployment.JobTitle == nil {
		t.Errorf("current_employment = %+v, want the bought title", profile.CurrentEmployment)
	}
	if len(profile.JobHistory) != 1 {
		t.Fatalf("job_history has %d entries, want 1", len(profile.JobHistory))
	}
	// The provider sends "2019-01" and empty strings for what it lacks.
	if profile.JobHistory[0].StartedAt == nil {
		t.Error("the job-history start date was dropped: the provider sends YYYY-MM and the page shows an undated role")
	}
	if profile.JobHistory[0].LinkedinUrl != nil {
		t.Error("an empty-string LinkedIn URL became a value: the provider's empty string is an absent field, not a blank link")
	}
	if len(profile.Departments) != 1 || len(profile.Seniorities) != 1 {
		t.Errorf("departments=%v seniorities=%v, want one each", profile.Departments, profile.Seniorities)
	}
	if profile.Location == nil {
		t.Error("the location did not survive the fold")
	}

	// The run provenance the page shows: which run, and what nobody asked for.
	if profile.LatestRun == nil || profile.LatestRun.Id.String() != runID {
		t.Errorf("latest_run = %+v, want the run that bought this", profile.LatestRun)
	}
	if profile.ContributingRuns == nil || len(*profile.ContributingRuns) != 1 {
		t.Errorf("contributing_runs = %+v, want the one run the section drew on", profile.ContributingRuns)
	}
	// The contract requires the run's frozen configuration, and its mode is an
	// enum: a zero value is a string no client may parse.
	if snapshot := profile.LatestRun.ConfigurationSnapshot; !snapshot.Mode.Valid() || !snapshot.Categories["mobile"] {
		t.Errorf("latest_run.configuration_snapshot = mode %q categories %v, want the run's frozen mode and categories", snapshot.Mode, snapshot.Categories)
	}
	// The page serves no credit figures, but `reservations` is a required
	// array: it is written empty, not null.
	if wire, err := json.Marshal(profile.LatestRun); err != nil || !strings.Contains(string(wire), `"reservations":[]`) {
		t.Errorf("latest_run = %s (%v), want reservations written as an empty array", wire, err)
	}
	// The fixture requested two of the six categories, so four were not asked
	// for — the difference between "we asked and they had nothing" and "we
	// never asked".
	if len(profile.CategoriesNotRequested) == 0 {
		t.Error("categories_not_requested is empty, which asserts every category was requested — a blank field then reads as 'the provider had nothing'")
	}
}

// Disconnecting stops new egress; it does not delete what was bought. The
// page must not claim the platform knows nothing while showing purchased
// data.
func TestDisconnectingLeavesThePurchasedDataVisibleAndCallsItStale(t *testing.T) {
	t.Parallel()
	e := Setup(t)
	connectProvider(t, e)
	contactID := seedSubject(t, e)
	completeOneRun(t, e, contactID)

	if err := database.WithTx(e.Admin(), e.Pool, func(tx pgx.Tx) error {
		_, err := tx.Exec(context.Background(),
			`UPDATE provider_connection SET status = 'disconnected', credential_ref = NULL WHERE provider = 'surfe'`)
		return err
	}); err != nil {
		t.Fatal(err)
	}

	page, err := contact360Service(e).Assemble(e.Admin(), ids.From[ids.ContactKind](contactID))
	if err != nil {
		t.Fatal(err)
	}
	profile := sectionFor(t, page, "surfe")
	if len(profile.Emails) == 0 {
		t.Error("the purchased address vanished on disconnect: disconnecting is not deleting")
	}
	if profile.State == "not_connected" {
		t.Error("the page says no provider is connected while showing purchased contact details — it must read stale, not deny what it is displaying")
	}
}

// A second purchase must not make the page deny the first one.
//
// Buying ONE detail is the ordinary case now that a rep can press "buy mobile"
// on a contact whose free facts were fetched last week. That second run
// requests only the mobile — and the "nobody asked for" line used to be read
// off the latest run alone, so it named the profile link and the employer that
// were printed directly above it. The page contradicted itself, and the reader
// who believed the line would buy something they already owned.
func TestASecondPurchaseDoesNotDenyWhatAnEarlierRunAskedFor(t *testing.T) {
	t.Parallel()
	e := Setup(t)
	connectProvider(t, e)
	contactID := seedSubject(t, e)
	completeOneRun(t, e, contactID)
	// The narrow follow-up: one category, nothing else. No claims — the
	// provider had no number, which is exactly the case that produced the
	// contradiction.
	seedNarrowRun(t, e, contactID, "mobile")

	page, err := contact360Service(e).Assemble(e.Admin(), ids.From[ids.ContactKind](contactID))
	if err != nil {
		t.Fatal(err)
	}
	profile := sectionFor(t, page, "surfe")
	for _, named := range profile.CategoriesNotRequested {
		if named == "professional_email" || named == "mobile" {
			t.Errorf("categories_not_requested names %q, which an earlier run DID ask for — "+
				"the line is read off the newest run while the values above it come from "+
				"every run, so the page denies what it is showing", named)
		}
	}
}

// seedNarrowRun writes a completed run that asked for one category and brought
// nothing back, the way a paid button press with no answer lands.
func seedNarrowRun(t *testing.T, e *Env, contactID ids.UUID, category string) {
	t.Helper()
	if err := database.WithTx(e.Admin(), e.Pool, func(tx pgx.Tx) error {
		_, err := tx.Exec(context.Background(), `
			INSERT INTO provider_run
			  (subject_kind, contact_id, provider, trigger, state, input_fingerprint,
			   external_correlation_id, connection_version, connection_epoch,
			   configuration_snapshot, requested_categories, completed_at)
			VALUES ('contact', $1, 'surfe', 'manual', 'completed', $2,
			        gen_random_uuid(), 1, 1, '{}'::jsonb, ARRAY[$3], now())`,
			contactID, "fp-narrow-"+contactID.String(), category)
		return err
	}); err != nil {
		t.Fatal(err)
	}
}

// The page must not say nobody asked for a value it is showing.
//
// Claims outlive the runs that fetched them: a merge relinks the losing side's
// purchases onto the survivor, and a seeded or imported installation holds
// claims with no run at all. Deciding "never asked for" from the run history
// alone printed that sentence directly above the mobile number it was denying.
func TestACategoryOnThePageIsNeverCalledUnrequested(t *testing.T) {
	t.Parallel()
	e := Setup(t)
	connectProvider(t, e)
	contactID := seedSubject(t, e)
	// A purchase with NO run behind it, which is what a merge or a seed leaves.
	seedOrphanClaim(t, e, contactID, "mobile_phones",
		`[{"value": "+49 170 0000000"}]`)
	// Plus a run that asked for something else entirely, so the list is built
	// from a run history that never mentions the mobile.
	seedNarrowRun(t, e, contactID, "linkedin_profile")

	page, err := contact360Service(e).Assemble(e.Admin(), ids.From[ids.ContactKind](contactID))
	if err != nil {
		t.Fatal(err)
	}
	profile := sectionFor(t, page, "surfe")
	if len(profile.MobilePhones) == 0 {
		t.Fatal("the seeded number is not on the page, so this case cannot prove anything")
	}
	for _, named := range profile.CategoriesNotRequested {
		if named == "mobile" {
			t.Error("categories_not_requested names \"mobile\" while the page shows a mobile " +
				"number — the reader is told nobody bought the thing they are looking at")
		}
	}
}

// seedOrphanClaim writes a stored claim with no run of its own, the way a merge
// relink and a seeded installation both leave one.
func seedOrphanClaim(t *testing.T, e *Env, contactID ids.UUID, key, value string) {
	t.Helper()
	if err := database.WithTx(e.Admin(), e.Pool, func(tx pgx.Tx) error {
		var runID string
		if err := tx.QueryRow(context.Background(), `
			INSERT INTO provider_run
			  (subject_kind, contact_id, provider, trigger, state, input_fingerprint,
			   external_correlation_id, connection_version, connection_epoch,
			   configuration_snapshot, requested_categories, completed_at)
			VALUES ('contact', $1, 'surfe', 'manual', 'completed', $2,
			        gen_random_uuid(), 1, 1, '{}'::jsonb, ARRAY['job_history'], now())
			RETURNING id::text`, contactID, "fp-orphan-"+contactID.String()).Scan(&runID); err != nil {
			return err
		}
		// The claim names a category that run never requested — which is exactly
		// the shape a relink leaves behind.
		_, err := tx.Exec(context.Background(), `
			INSERT INTO contact_provider_claim
			  (contact_id, run_id, provider, claim_key, value_json, source, captured_by, retrieved_at)
			VALUES ($1, $2, 'surfe', $3, $4::jsonb, 'provider', 'connector:surfe', now())`,
			contactID, runID, key, value)
		return err
	}); err != nil {
		t.Fatal(err)
	}
}

// A run that sent nothing says why on both doors that serve it. The contact
// page and the run endpoint map the same stored run through one function.
func TestASkippedRunShowsItsReasonOnTheContactPageAndTheRunEndpoint(t *testing.T) {
	t.Parallel()
	e := Setup(t)
	connectProvider(t, e)
	contactID := seedSubject(t, e)
	frozen, err := json.Marshal(provider.Snapshot{Mode: "automatic_on_create"})
	if err != nil {
		t.Fatal(err)
	}
	var runID string
	if err := database.WithTx(e.Admin(), e.Pool, func(tx pgx.Tx) error {
		return tx.QueryRow(context.Background(), `
			INSERT INTO provider_run
			  (subject_kind, contact_id, provider, trigger, state, skip_reason, input_fingerprint,
			   external_correlation_id, connection_version, connection_epoch,
			   configuration_snapshot, requested_categories, completed_at)
			VALUES ('contact', $1, 'surfe', 'automatic_create', 'skipped', 'already_fresh', $2,
			        gen_random_uuid(), 1, 1, $3::jsonb, ARRAY['professional_email'], now())
			RETURNING id::text`, contactID, "fp-skip-"+contactID.String(), string(frozen)).Scan(&runID)
	}); err != nil {
		t.Fatal(err)
	}

	page, err := contact360Service(e).Assemble(e.Admin(), ids.From[ids.ContactKind](contactID))
	if err != nil {
		t.Fatal(err)
	}
	onPage := sectionFor(t, page, "surfe").LatestRun
	endpoint, err := providerStoreFor(t, e).GetRun(e.Admin(), contactID.String(), runID)
	if err != nil {
		t.Fatal(err)
	}
	onEndpoint := providerwire.Run(endpoint)

	for door, run := range map[string]*commonapi.ProviderRun{"contact page": onPage, "run endpoint": &onEndpoint} {
		if run == nil || run.SkipReason == nil || *run.SkipReason != commonapi.ProviderRunSkipReasonAlreadyFresh {
			t.Errorf("%s: run = %+v, want skip_reason already_fresh", door, run)
			continue
		}
		if run.ContactId == nil || run.ContactId.String() != contactID.String() {
			t.Errorf("%s: contact_id = %v, want %s", door, run.ContactId, contactID)
		}
		if run.UpdatedAt.IsZero() {
			t.Errorf("%s: updated_at is unset, want the run's own", door)
		}
	}
}
