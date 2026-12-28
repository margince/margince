// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contact360

// The "Provided by Surfe" snapshot (ADR-0101, PO-EXT-9): what a licensed data
// provider was paid to tell us about this contact, kept BESIDE the canonical
// record and never folded into it.
//
// The fold is a UNION over every retained completed run, not newest-per-key.
// After a merge the survivor holds both sides' purchases, and both were paid
// for (PI-AC-11) — newest-per-key would silently discard the losing side's
// answer, which is data the customer bought. Where two runs assert the same
// category they stand as peer assertions, each with its own provider and
// retrieval time, and contributing_runs names every run the section drew on.

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/providerwire"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	contactsapi "github.com/margince/margince/backend/internal/contracts/contacts"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/ports/provider"
)

// providerProfileSection assembles one snapshot per CONNECTED provider.
//
// One section per connection rather than one for "the provider": the reader
// decides who to spend money with, and a page that named nobody left them
// unable to tell who had already been paid for the number on screen. A
// provider nobody has run yet is present with never_run, because an absent
// section is a verb the reader cannot reach.
//
// The gate is the CONTACT read: a claim is a fact about this contact, bought
// about them, so seeing it requires seeing them. No separate grant exists and
// none should — a rep who may open the record may see what the installation
// paid to learn about it.
func (s *Service) providerProfileSection(ctx context.Context, tx pgx.Tx, contactID ids.ContactID, out *contactsapi.Contact360) error {
	if err := requireRead(ctx, "contact"); err != nil {
		return err
	}
	statuses, err := s.connectionStatuses(ctx, tx)
	if err != nil {
		return err
	}
	runs, err := s.providerRuns(ctx, tx, contactID)
	if err != nil {
		return err
	}
	claims, err := s.storedClaims(ctx, tx, contactID)
	if err != nil {
		return err
	}
	// A provider this contact has runs or purchases under, but which nobody is
	// connected to any more, still gets a section: disconnecting stops new
	// egress, it does not delete what was bought, and a page that dropped the
	// section would hide a purchase the customer paid for.
	//
	// Set even when empty — a pointer to no sections says "nobody is
	// connected", which is a different fact from the nil the grant check
	// leaves behind, and `sections_omitted` is what names the second.
	// What this record carries that a provider could match on. Resolved once
	// for the section and asked of each provider's own rules below, because a
	// failed run means something different depending on the answer: a vendor
	// that could not place a contact carrying a profile link had a bad day,
	// and one asked about a contact carrying nothing was never going to.
	//
	// The SAME function the queue asks, so the page and the lookup cannot
	// disagree about whether this contact is findable.
	//
	// It reads the employer as well as the name, and the employer lives behind
	// its own grant — every other section here that touches an edge asks
	// requireRead("relationship") first. A seat without it must not learn from
	// this sentence that the contact HAS an employer, so it is not read at
	// all, and the answer falls back to findable: reporting a record as
	// unlookupable on the strength of a field we were not allowed to see would
	// invent a fact from an absence.
	idents, err := s.matchIdentifiers(ctx, tx, contactID)
	if err != nil {
		return err
	}
	profiles, err := s.profilesFor(namesToShow(statuses, runs, claims), statuses, runs, claims, idents)
	if err != nil {
		return err
	}
	out.ProviderProfiles = &profiles
	return nil
}

// connectionStatuses is each provider's connection status, read from the same
// rows the settings card reads: a page that said "never run" while the card
// said "not connected" would have the reader looking for a button that is not
// there. No registry is consulted — a connection row exists only where an
// adapter registered one.
//
// The STATUS, not merely whether one is connected. A connection can be present
// and impaired — the key was refused, the credits ran out, the vendor asked us
// to slow down — and each of those is something an operator can act on. Read as
// a boolean they all collapsed into "not connected", which the page then
// reported as `stale`: "bought earlier, nobody is connected any more". That
// sends somebody looking at the contact for a problem that is in the settings.
func (s *Service) connectionStatuses(ctx context.Context, tx pgx.Tx) (map[string]string, error) {
	rows, err := tx.Query(ctx, `SELECT provider, status FROM provider_connection`)
	if err != nil {
		return nil, fmt.Errorf("contact360: reading the provider connection state: %w", err)
	}
	defer rows.Close()
	statuses := map[string]string{}
	for rows.Next() {
		var name, status string
		if err := rows.Scan(&name, &status); err != nil {
			return nil, fmt.Errorf("contact360: scanning a connected provider: %w", err)
		}
		statuses[name] = status
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("contact360: reading the provider connection state: %w", err)
	}
	return statuses, nil
}

// namesToShow collects the providers the page owes the reader a section for:
// the connected ones, plus any that already hold a run or a purchase here.
// Sorted, so the sections keep their order between reads rather than
// reshuffling under somebody mid-click.
//
// Held by: TestAPurchaseSurvivesItsProviderBeingDisconnected and
// TestSectionsKeepAStableOrderBetweenReads
// (internal/compose/contact360/providerpartition_test.go) — the first pins that
// a provider with history but no connection is still named, the second the
// order.
func namesToShow(statuses map[string]string, runs []providerRunRow, claims []storedClaim) []string {
	seen := map[string]bool{}
	for name := range statuses {
		seen[name] = true
	}
	for _, r := range runs {
		seen[r.Provider] = true
	}
	for _, c := range claims {
		seen[c.provider] = true
	}
	names := make([]string, 0, len(seen))
	for name := range seen {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// profilesFor builds one snapshot per named provider, each seeing only its own
// runs and its own claims. The partition is the whole point: a value bought
// from one vendor must never appear under another's name.
func (s *Service) profilesFor(names []string, statuses map[string]string, runs []providerRunRow, claims []storedClaim, idents provider.ContactIdentifiers) ([]contactsapi.ContactProviderProfile, error) {
	profiles := make([]contactsapi.ContactProviderProfile, 0, len(names))
	for _, name := range names {
		profile, err := s.profileFor(name, statuses[name], runsOf(name, runs), claimsOf(name, claims), idents)
		if err != nil {
			return nil, err
		}
		profiles = append(profiles, profile)
	}
	return profiles, nil
}

// profileFor is one provider's section: what it was asked, what it answered,
// and what it sold us.
func (s *Service) profileFor(name string, status string, runs []providerRunRow, claims []storedClaim, idents provider.ContactIdentifiers) (contactsapi.ContactProviderProfile, error) {
	runs = withoutDeferrals(runs)
	profile := contactsapi.ContactProviderProfile{
		Provider:               commonapi.Provider(name),
		State:                  resolveProviderState(runs, status, s.lookupable(name, idents)),
		CategoriesNotRequested: []string{},
		Emails:                 []contactsapi.ContactProviderEmail{},
		MobilePhones:           []contactsapi.ContactProviderPhone{},
		JobHistory:             []contactsapi.ContactProviderJobHistory{},
		Departments:            []string{},
		Seniorities:            []string{},
		Attributes:             &[]contactsapi.ContactProviderAttribute{},
	}
	if len(runs) > 0 {
		latest := runs[0]
		profile.RetrievedAt = latest.CompletedAt
		if latest.SafeStatusCode != "" {
			profile.SafeStatusCode = new(latest.SafeStatusCode)
		}
		profile.LatestRun = new(providerwire.Run(latest))
		profile.ContributingRuns = new(contributingRuns(runs))
		if s.providers != nil {
			if desc, err := s.providers.Descriptor(name); err == nil {
				profile.CategoriesNotRequested = categoriesNotRequested(desc, runs, claims)
				if answerable(latest) {
					delivered := deliveredKeys(latest.ID, claims)
					profile.CategoriesAsked = new(asked(desc, requestedNames(latest), delivered))
					profile.CategoriesWithoutAnswer = new(categoriesWithoutAnswer(
						desc, requestedNames(latest), delivered))
				}
			}
		}
	}
	if err := foldClaims(claims, &profile); err != nil {
		return contactsapi.ContactProviderProfile{}, err
	}
	return profile, nil
}

// withoutDeferrals drops the runs refused because another live run was
// already buying one of their categories. Such a refusal says nothing about
// this contact: the run it deferred to does, and the page shows and watches
// that one. The refusal stays in the contact's run history.
func withoutDeferrals(runs []providerRunRow) []providerRunRow {
	out := make([]providerRunRow, 0, len(runs))
	for _, r := range runs {
		if r.SkipReason != provider.SkipCategoryInFlight {
			out = append(out, r)
		}
	}
	return out
}

// runsOf and claimsOf narrow the contact's history to one provider, preserving
// the order the reads established: runs newest-first, claims oldest-first.
func runsOf(name string, runs []providerRunRow) []providerRunRow {
	var out []providerRunRow
	for _, r := range runs {
		if r.Provider == name {
			out = append(out, r)
		}
	}
	return out
}

func claimsOf(name string, claims []storedClaim) []storedClaim {
	var out []storedClaim
	for _, c := range claims {
		if c.provider == name {
			out = append(out, c)
		}
	}
	return out
}

// providerRunRow is one run as this section reads it. Reservations are not read.
// What a run cost belongs to the settings card, since a credit figure beside a
// mobile number reads as its price. The run endpoint serves them.
type providerRunRow = provider.Run

// providerRuns reads this contact's run history, newest first. Scrubbed runs
// are gone from it by construction: an erasure nulls contact_id, so a run that
// no longer names anybody cannot be read back onto their page.
func (s *Service) providerRuns(ctx context.Context, tx pgx.Tx, contactID ids.ContactID) ([]providerRunRow, error) {
	rows, err := tx.Query(ctx, `
		SELECT id::text, subject_kind, contact_id::text, provider, trigger, state,
		       coalesce(skip_reason, ''), claims_unwritten, applied_at IS NOT NULL,
		       connection_version, configuration_snapshot, requested_categories,
		       coalesce(last_safe_status_code, ''), submitted_at, completed_at,
		       created_at, updated_at
		  FROM provider_run
		 WHERE contact_id = $1 AND subject_kind = 'contact'
		 ORDER BY created_at DESC`, contactID)
	if err != nil {
		return nil, fmt.Errorf("contact360: reading the provider runs: %w", err)
	}
	defer rows.Close()
	var out []providerRunRow
	for rows.Next() {
		var r providerRunRow
		var frozen []byte
		var requested []string
		if err := rows.Scan(&r.ID, &r.SubjectKind, &r.ContactID, &r.Provider, &r.Trigger, &r.State,
			&r.SkipReason, &r.ClaimsUnwritten, &r.Applied, &r.ConnectionVersion, &frozen, &requested,
			&r.SafeStatusCode, &r.SubmittedAt, &r.CompletedAt, &r.CreatedAt, &r.UpdatedAt); err != nil {
			return nil, fmt.Errorf("contact360: scanning a provider run: %w", err)
		}
		if err := json.Unmarshal(frozen, &r.Snapshot); err != nil {
			return nil, fmt.Errorf("contact360: reading a run's frozen configuration: %w", err)
		}
		for _, name := range requested {
			r.RequestedCategories = append(r.RequestedCategories, provider.Category(name))
		}
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("contact360: reading the provider runs: %w", err)
	}
	return out, nil
}

// contributingRuns names every run whose claims this snapshot drew on: the
// completed ones that delivered values. Normally the single latest run; after
// a merge it spans BOTH sides, because both were paid for and the section
// shows both (PI-AC-11).
func contributingRuns(runs []providerRunRow) []commonapi.ProviderRun {
	out := []commonapi.ProviderRun{}
	for _, r := range runs {
		if r.State == provider.RunCompleted && !r.ClaimsUnwritten {
			out = append(out, providerwire.Run(r))
		}
	}
	return out
}

// categoriesNotRequested is what nobody asked for — the difference between the
// provider's full vocabulary and what has been requested for this contact. It
// is the page's answer to a blank field: "we never asked" is a different fact
// from "we asked and they had nothing", and only this list tells them apart.
//
// Two things take a category off this list, and they answer the question from
// opposite ends. The LATEST run's own requests count whatever they returned,
// because its receipt is rendered beside this list and already says what came
// back empty. And any category whose value is ON THE PAGE counts, whatever the
// run history says.
//
// The second is what stops the section contradicting itself. Reading runs alone
// printed "never asked for: mobile number" directly above a mobile number,
// because claims outlive the runs that fetched them: a merge relinks the losing
// side's purchases to the survivor, and a seeded or imported installation holds
// claims with no run at all.
//
// Counting every earlier RUN instead would open the opposite gap:
// categories_without_answer is the latest run's receipt by contract, so a
// category an older run asked about and got nothing for would leave this list
// without entering that one, and vanish from the page entirely.
func categoriesNotRequested(desc provider.Descriptor, runs []providerRunRow, claims []storedClaim) []string {
	// Claim KEYS, which are not category names — `professional_email` is asked
	// for and `professional_emails` comes back. desc.Answers owns that mapping
	// and answeredBy applies it; comparing the two vocabularies directly
	// matches nothing and silently reports every category as unanswered.
	delivered := map[string]bool{}
	for _, c := range claims {
		delivered[c.key] = true
	}
	asked := map[string]bool{}
	for _, r := range runs {
		for _, c := range r.RequestedCategories {
			// The latest run's own requests count whatever it returned: its
			// receipt is rendered beside this list, so a category it asked
			// about and got nothing for is already accounted for there.
			if r.ID == runs[0].ID {
				asked[string(c)] = true
			}
		}
	}
	out := []string{}
	for _, c := range desc.Categories {
		// A category whose value is ON THE PAGE is never one nobody asked for,
		// whatever the run history says. Claims outlive the runs that fetched
		// them — a merge relinks the losing side's purchases to the survivor,
		// and a seeded or imported installation holds claims with no run at all
		// — so deciding this from runs alone printed "never asked for: mobile
		// number" directly above the mobile number.
		if asked[string(c)] || answeredBy(desc.Answers[c], delivered) {
			continue
		}
		out = append(out, string(c))
	}
	sort.Strings(out)
	return out
}
