// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// Package contact360 names section denials instead of presenting them as empty records.
// Record sections share a workspace transaction; mail coverage carries its own observation clock.
package contact360

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/margince/margince/backend/internal/compose/mailcoverage"
	"github.com/margince/margince/backend/internal/compose/standingline"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	contactsapi "github.com/margince/margince/backend/internal/contracts/contacts"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/ai"
	"github.com/margince/margince/backend/internal/modules/comms"
	"github.com/margince/margince/backend/internal/modules/consent"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/modules/projects"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/database/snapshotreads"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/ports/provider"
)

// sectionCap bounds every nested collection. These are summaries, not
// paging surfaces: page two comes from the endpoint that owns the
// collection, with its own cursor vocabulary.
const sectionCap = 25

// Service assembles the composite read from the module stores it composes.
type Service struct {
	pool     *pgxpool.Pool
	contacts *contacts.Store
	deals    *deals.Store
	projects *projects.Store
	consent  *consent.Store
	comms    *comms.Store
	// feedback is the correction ledger, consulted so a moment a human
	// dismissed does not come back.
	feedback *ai.FeedbackStore
	now      func() time.Time
	// providers is the adapter registry the provider section reads its
	// category vocabulary from. Nil where no adapter is compiled in.
	providers    providerDescriptors
	mailCoverage mailcoverage.Reader
	// activities reads the activity custom-field catalog. Nil leaves the
	// timeline rows without their custom-field values.
	activities *activities.Store
	// messages answers whether this reader may mark our last message done.
	// Nil offers no Done and hides no card for it.
	messages *activities.Store
}

// NewService binds the composite read to its module stores. now is the
// injected clock — a test pins a fixed instant so a strength half-life
// cannot flake between seeding and reading.
func NewService(
	pool *pgxpool.Pool,
	contactsStore *contacts.Store,
	dealsStore *deals.Store,
	projectStore *projects.Store,
	consentStore *consent.Store,
	commsStore *comms.Store,
	feedbackStore *ai.FeedbackStore,
	now func() time.Time,
) *Service {
	return &Service{
		pool: pool, contacts: contactsStore, deals: dealsStore, projects: projectStore,
		consent: consentStore, comms: commsStore, feedback: feedbackStore, now: now,
	}
}

// WithProviders binds the licensed-data-provider registry, which the provider
// section reads the category vocabulary from — what a run did NOT ask for is
// the difference between the provider's full offering and what it requested,
// and only the descriptor knows the first half.
//
// Optional: a deployment with no adapter shows the section in its
// "not connected" state, and a nil registry there simply leaves the
// not-requested list empty rather than asserting a vocabulary nobody offers.
func (s *Service) WithProviders(reg providerDescriptors) *Service {
	s.providers = reg
	return s
}

// WithActivityFields lets the timeline sections carry the activities' custom
// field values.
func (s *Service) WithActivityFields(store *activities.Store) *Service {
	s.activities = store
	return s
}

// WithMessageDone lets the waiting cards offer Done and honour one, through the
// store whose writer takes it.
func (s *Service) WithMessageDone(store *activities.Store) *Service {
	s.messages = store
	return s
}

// activityColumns reads the timeline's custom-field columns. The catalog opens
// a connection of its own, so this runs before the page's transaction.
func (s *Service) activityColumns(ctx context.Context) (activities.CustomColumns, error) {
	if s.activities == nil {
		return activities.CustomColumns{}, nil
	}
	return s.activities.ActiveActivityColumns(ctx)
}

// providerDescriptors is the slice of the adapter registry this package
// needs. Narrowed to one method so contact360 does not depend on the
// integrations module for a read that only wants a category list.
type providerDescriptors interface {
	Descriptor(name string) (provider.Descriptor, error)
}

// AssembleOptions narrows what the page reads. The zero value is the whole
// record.
type AssembleOptions struct {
	// ProjectID scopes the timeline sections — recent activity, next steps,
	// last touch, since-last-visit — to one body of work: rows filed under
	// this project or under none, never rows filed under another project.
	// The rule is activities.ActivityWithinProject; the identity, employment
	// and network sections describe the contact, not a project, and stay whole.
	ProjectID *ids.ProjectID
	// DealID pins the commercial section to this deal instead of the open deal
	// closing soonest. A deal the contact holds no seat on leaves it empty.
	DealID *ids.DealID
	// WrittenByHumanOnly narrows the recent timeline to rows a human wrote
	// (relstrength.WrittenByHumanSQL) before its cap, for the briefs and
	// drafts. The page itself keeps every record.
	WrittenByHumanOnly bool
	// PartyOnly narrows the recent timeline to rows the contact is a party to
	// (activities.ContactIsPartySQL) before its cap, for a draft written to them.
	// A link alone files a colleague's mail here too.
	PartyOnly bool
	// AsOf is the instant LastTouchFor measures from: an activity dated after
	// it has not happened yet. Zero reads the database's own now(), which is
	// what the page wants. A reader with its own clock, the quiet lane, passes
	// that clock so its window and its touches agree.
	AsOf time.Time
	// activityColumns are the activity custom fields the timeline rows carry,
	// read above the page's transaction.
	activityColumns activities.CustomColumns
}

// Assemble keeps denied sections distinct from empty records.
func (s *Service) Assemble(ctx context.Context, contactID ids.ContactID) (contactsapi.Contact360, error) {
	return s.AssembleScoped(ctx, contactID, AssembleOptions{})
}

// AssembleScoped is Assemble narrowed by opts.
func (s *Service) AssembleScoped(ctx context.Context, contactID ids.ContactID, opts AssembleOptions) (contactsapi.Contact360, error) {
	// The contact half of the same admission company360.AssembleScoped states, and
	// for the same reason: GetContactTx below asks it, and that read is still
	// what refuses an unreadable contact, but an admission living entirely in
	// another package is one refactor from living nowhere.
	if err := auth.Require(ctx, "contact", principal.ActionRead); err != nil {
		return contactsapi.Contact360{}, err
	}
	var out contactsapi.Contact360
	err := database.WithReadAdmission(ctx, s.pool, func(ctx context.Context) error {
		var err error
		out, err = s.assembleAdmitted(ctx, contactID, opts)
		return err
	})
	return out, err
}

func (s *Service) assembleAdmitted(ctx context.Context, contactID ids.ContactID, opts AssembleOptions) (contactsapi.Contact360, error) {
	now := s.now().UTC()
	if opts.AsOf.IsZero() {
		opts.AsOf = now
	}
	out := contactsapi.Contact360{
		AsOf:            now,
		SectionsOmitted: []contactsapi.Contact360SectionsOmitted{},
	}
	// The custom-field catalog is read above the transaction, not inside it:
	// it opens one of its own, and this page holds the only connection its
	// sections have for as long as it runs.
	active, err := s.contacts.ActiveContactColumns(ctx)
	if err != nil {
		return contactsapi.Contact360{}, err
	}
	if opts.activityColumns, err = s.activityColumns(ctx); err != nil {
		return contactsapi.Contact360{}, err
	}
	err = database.WithSnapshot(ctx, s.pool, func(ctx context.Context) error {
		return database.WithTx(ctx, s.pool, func(tx pgx.Tx) error {
			ctx, release, err := snapshotreads.OpenChecked(ctx, tx)
			if err != nil {
				return err
			}
			defer release()
			contact, err := s.contacts.GetContactTx(ctx, tx, contactID, storekit.LiveOnly, active)
			if err != nil {
				return err
			}
			out.Contact = contact
			out.CreatedBy = contact.CreatedBy
			if err := attachProjectScope(ctx, tx, contactID, opts, &out); err != nil {
				return err
			}
			ctx, err = storekit.WithMailSeatIdentitySnapshot(ctx, tx)
			if err != nil {
				return err
			}
			if err := database.ReuseGenericPlansTx(ctx, tx, func() error {
				return s.readSections(ctx, tx, contactID, now, opts, &out)
			}); err != nil {
				return err
			}
			return standingline.AttachTx(ctx, tx, standingline.KindContact, contactID.UUID, &out.StandingLine)
		})
	})
	if err != nil {
		return contactsapi.Contact360{}, err
	}
	if s.mailCoverage != nil {
		var from *time.Time
		if out.LastContactPrecision != nil && *out.LastContactPrecision == commonapi.OccurredPrecisionOccurredPrecisionInstant {
			from = out.LastContactAt
		}
		coverage := mailcoverage.Read(ctx, s.mailCoverage, from, s.now().UTC())
		out.MailCoverage = &coverage
	}
	return out, nil
}

func attachProjectScope(ctx context.Context, tx pgx.Tx, contactID ids.ContactID, opts AssembleOptions, out *contactsapi.Contact360) error {
	// Every section depends on the project filter, so a refusal applies to the whole page.
	if opts.ProjectID == nil {
		return nil
	}
	if err := activities.RequireProjectScope(ctx, tx, *opts.ProjectID); err != nil {
		return err
	}
	scope, err := activities.ReadProjectScope(ctx, tx, *opts.ProjectID, func(arg func(any) int) string {
		return fmt.Sprintf(contactReachesActivity, bind(arg(contactID)))
	})
	if err != nil {
		return err
	}
	wired := scope.Wire()
	out.Scope = &wired
	return nil
}

// readSections runs every section in order. A section the caller may not read
// is named, not returned empty. Any other failure fails the whole read, because
// a reader of half a page cannot tell which half is missing.
func (s *Service) readSections(ctx context.Context, tx pgx.Tx, contactID ids.ContactID, now time.Time, opts AssembleOptions, out *contactsapi.Contact360) error {
	touch := sync.OnceValues(func() (LastTouch, error) {
		rows, err := LastTouchFor(ctx, tx, []ids.ContactID{contactID}, opts)
		return rows[contactID], err
	})
	for _, section := range s.sections(contactID, now, opts, touch) {
		if err := section.read(ctx, tx, out); err != nil {
			if errors.Is(err, apperrors.ErrPermissionDenied) {
				out.SectionsOmitted = append(out.SectionsOmitted, section.name)
				continue
			}
			return fmt.Errorf("contact 360 section %q: %w", section.name, err)
		}
	}
	return nil
}

// section is one independently-authorized part of the page.
type section struct {
	name contactsapi.Contact360SectionsOmitted
	read func(ctx context.Context, tx pgx.Tx, out *contactsapi.Contact360) error
}

func (s *Service) sections(contactID ids.ContactID, now time.Time, opts AssembleOptions, touch func() (LastTouch, error)) []section {
	return []section{
		{name: contactsapi.Contact360SectionsOmittedContact360SectionsOmittedStrength, read: func(ctx context.Context, tx pgx.Tx, out *contactsapi.Contact360) error {
			return s.strengthSection(ctx, tx, contactID, now, opts.ProjectID, out)
		}},
		{name: contactsapi.Contact360SectionsOmittedContact360SectionsOmittedRelationshipChanges, read: func(ctx context.Context, tx pgx.Tx, out *contactsapi.Contact360) error {
			return s.relationshipChangesSection(ctx, tx, contactID, now, opts, touch, out)
		}},
		{name: contactsapi.Contact360SectionsOmittedContact360SectionsOmittedEmployments, read: func(ctx context.Context, tx pgx.Tx, out *contactsapi.Contact360) error {
			return s.employmentsSection(ctx, tx, contactID, out)
		}},
		{name: contactsapi.Contact360SectionsOmittedContact360SectionsOmittedDealRoles, read: func(ctx context.Context, tx pgx.Tx, out *contactsapi.Contact360) error {
			return s.dealRolesSection(ctx, tx, contactID, out)
		}},
		{name: contactsapi.Contact360SectionsOmittedContact360SectionsOmittedBillingRoles, read: func(ctx context.Context, tx pgx.Tx, out *contactsapi.Contact360) error {
			return s.billingRolesSection(ctx, tx, contactID, out)
		}},
		{name: contactsapi.Contact360SectionsOmittedContact360SectionsOmittedProjects, read: func(ctx context.Context, tx pgx.Tx, out *contactsapi.Contact360) error {
			return s.projectsSection(ctx, tx, contactID, out)
		}},
		{name: contactsapi.Contact360SectionsOmittedContact360SectionsOmittedActivities, read: func(ctx context.Context, tx pgx.Tx, out *contactsapi.Contact360) error {
			return s.activitiesSection(ctx, tx, contactID, opts, out)
		}},
		{name: contactsapi.Contact360SectionsOmittedContact360SectionsOmittedNextSteps, read: func(ctx context.Context, tx pgx.Tx, out *contactsapi.Contact360) error {
			return s.nextStepsSection(ctx, tx, contactID, opts, out)
		}},
		{name: contactsapi.Contact360SectionsOmittedContact360SectionsOmittedLastTouch, read: func(ctx context.Context, tx pgx.Tx, out *contactsapi.Contact360) error {
			return lastTouchSection(touch, out)
		}},
		{name: contactsapi.Contact360SectionsOmittedContact360SectionsOmittedNetwork, read: func(ctx context.Context, tx pgx.Tx, out *contactsapi.Contact360) error {
			return s.networkSection(ctx, tx, contactID, now, out)
		}},
		{name: contactsapi.Contact360SectionsOmittedContact360SectionsOmittedPrivacyNoticeDuties, read: func(ctx context.Context, tx pgx.Tx, out *contactsapi.Contact360) error {
			return s.noticeDutiesSection(ctx, tx, contactID, out)
		}},
		{name: contactsapi.Contact360SectionsOmittedContact360SectionsOmittedConsent, read: func(ctx context.Context, tx pgx.Tx, out *contactsapi.Contact360) error {
			return s.consentSection(ctx, tx, contactID, out)
		}},
		{name: contactsapi.Contact360SectionsOmittedContact360SectionsOmittedDeadAddresses, read: func(ctx context.Context, tx pgx.Tx, out *contactsapi.Contact360) error {
			return s.deadAddressesSection(ctx, tx, out)
		}},
		{name: contactsapi.Contact360SectionsOmittedContact360SectionsOmittedProfileFields, read: func(ctx context.Context, tx pgx.Tx, out *contactsapi.Contact360) error {
			return s.profileFieldsSection(ctx, tx, contactID, out)
		}},
		{name: contactsapi.Contact360SectionsOmittedContact360SectionsOmittedSinceLastVisit, read: func(ctx context.Context, tx pgx.Tx, out *contactsapi.Contact360) error {
			return s.sinceLastVisitSection(ctx, tx, contactID, opts, out)
		}},
		// Both of these run BEFORE the moments below, because the ladder's
		// rules read them: the meeting-prep rung asks what is booked, and the
		// missing-next-step rung asks whether an open deal has nothing
		// scheduled on it.
		{name: contactsapi.Contact360SectionsOmittedContact360SectionsOmittedClaims, read: func(ctx context.Context, tx pgx.Tx, out *contactsapi.Contact360) error {
			return s.claimsSection(ctx, tx, contactID, opts, out)
		}},
		{name: contactsapi.Contact360SectionsOmittedContact360SectionsOmittedCommercial, read: func(ctx context.Context, tx pgx.Tx, out *contactsapi.Contact360) error {
			return s.commercialSection(ctx, tx, contactID, opts.DealID, out)
		}},
		// What a licensed provider was PAID to tell us about this contact
		// (ADR-0101). Beside the canonical record, never folded into it.
		{name: contactsapi.Contact360SectionsOmittedContact360SectionsOmittedProviderProfile, read: func(ctx context.Context, tx pgx.Tx, out *contactsapi.Contact360) error {
			return s.providerProfileSection(ctx, tx, contactID, out)
		}},
		{name: contactsapi.Contact360SectionsOmittedContact360SectionsOmittedNextMeeting, read: func(ctx context.Context, tx pgx.Tx, out *contactsapi.Contact360) error {
			return s.nextMeetingSection(ctx, tx, contactID, now, opts, out)
		}},
		// LAST, and it has to be: the moments are derived from what the
		// sections above gathered, so a moment can never cite evidence this
		// page is not showing, and a section withheld for want of a grant
		// contributes no moments rather than leaking through one.
		{name: contactsapi.Contact360SectionsOmittedContact360SectionsOmittedMoments, read: func(ctx context.Context, tx pgx.Tx, out *contactsapi.Contact360) error {
			return s.momentsSection(ctx, tx, contactID, now, opts, out)
		}},
	}
}

// requireRead is the object grant for a section. A denial returns the
// sentinel unchanged so Assemble can name the section rather than fail.
func requireRead(ctx context.Context, object string) error {
	return auth.Require(ctx, object, principal.ActionRead)
}

// edgeAlias is the alias every statement in this package gives the
// relationship table. Named rather than passed, because it is a property of how
// these statements are written and not a choice a caller makes — and a caller
// free to pass a different one could bound the wrong table.
const edgeAlias = "r"

// edgeScope resolves the relationship edge's read admission and its row bound
// together, answering the narrows-nothing predicate for an unbounded caller.
//
// The sections that read an edge already ask requireRead for it, so this is
// where the ENDPOINT CONJUNCTION arrives: an edge names two records and is
// bounded by both, where a single endpoint's scope clause bounds it by one. A
// denial still returns the sentinel unchanged, so a section reached without the
// grant is named rather than failed.
func edgeScope(ctx context.Context, arg func(any) int) (string, error) {
	clause, err := auth.EdgeReadScope(ctx, edgeAlias, arg)
	if err != nil {
		return "", err
	}
	if clause == "" {
		return scopeAll, nil
	}
	return clause, nil
}
