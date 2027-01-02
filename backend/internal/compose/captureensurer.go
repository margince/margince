// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

// The adapter between capture's counterparty seam and the contacts module's
// auto-create engine. It lives in compose because a module never imports a
// sibling, and because what a captured counterparty is WORTH — a dossier for a
// new company, a triage read for an unjudged domain, an identity review for a
// conflicting lane — is the composition's business, not capture's.

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// newCounterpartyStore builds the contacts store every counterparty-creation path
// shares, with the consumer-mail reader wired in. The ensure ladder has to know
// which domains can never name a company, and capture owns that list — so the
// injection happens here, where a module reaching a sibling is allowed and a
// module importing one is not.
//
// Every route into EnsureCounterpartyTx builds its store here or through
// newCounterpartyStoreAt. A plain contacts.NewStore would silently fall back to
// the shipped baseline and ignore the workspace's own corrections. This one
// queues no follow-up work: the verdict engine and the held-contact data task
// use it.
func newCounterpartyStore(pool *pgxpool.Pool) *contacts.Store {
	return newCounterpartyStoreAt(pool, time.Now, nil)
}

// newCounterpartyStoreAt queues through queues, the composition's binding. A
// site read's accepted fields land through the approval effect's store, so
// without it the address and VAT lanes' main trigger would queue nothing.
func newCounterpartyStoreAt(pool *pgxpool.Pool, now func() time.Time, queues *storeQueues) *contacts.Store {
	tasks := newLeadWorkTasks(InstallationDB(pool), slog.Default())
	tasks.now = now
	// The cohort repair files a captured meeting under the contact it has just
	// resolved, so a meeting held for having no record has one now. activities
	// owns the audience derivation and contacts may not import it.
	return withContactMergeCarriers(InstallationDB(pool), newContactsStore(InstallationDB(pool))).
		WithLeadQualifyTasks(tasks).
		WithConsumerMail(capture.MatcherTx).
		WithAudienceRecompute(activities.RecomputeAudienceTx).
		WithVatCheckEnqueue(queues.vatCheckEnqueue()).
		WithGeocodeEnqueue(queues.geocodeEnqueue)
}

// contactsEnsurer adapts the contacts module's auto-create engine onto
// capture's resolver seams — the mail one and the channel one. Both land in the
// same module because both must resolve through the same dedupe chokepoint; the
// contracts differ because a mail counterparty is named by an address and a
// channel counterparty by a provider identity.
type contactsEnsurer struct {
	store *contacts.Store
	// pool runs the reply promotion's own transaction.
	pool *pgxpool.Pool
	// triage queues the read that decides whether a domain this ensure just met
	// deserves a company at all — and, when the answer is yes, creates it and
	// fills it from the same crawl. It lives HERE rather than in capture
	// because capture must not know that website reads exist: the seam it owns
	// says "make the counterparty real", and what a new domain is then worth is
	// the composition's business.
	triage *domainTriageTrigger
	// log reports a failed identity-review enqueue (raiseIdentityConflict) —
	// the one fault on this path that must never become a returned error,
	// because that would fail the capture that found it.
	log *slog.Logger
}

// EnsureCounterpartyTx runs the ensure on the caller's transaction. What
// reaches past it (the domain read, the reply promotion, the vendor-mark lift)
// waits in AfterCommit, so a fault there never rolls back the records.
func (p contactsEnsurer) EnsureCounterpartyTx(ctx context.Context, tx pgx.Tx, in capture.EnsureRequest) (capture.EnsureOutcome, error) {
	res, err := p.store.EnsureCounterpartyTx(ctx, tx, contacts.EnsureCounterpartyInput{
		HoldAuthority:   in.HoldAuthority,
		Admission:       in.Admission,
		Email:           in.Email,
		DisplayName:     in.DisplayName,
		Domain:          in.Domain,
		OwnerID:         in.OwnerID,
		ActivityID:      ids.From[ids.ActivityKind](in.ActivityID),
		Source:          in.Source,
		CapturedBy:      in.CapturedBy,
		SuppressCompany: in.SuppressCompany,
		Replied:         in.Replied,
		LinkOnly:        in.LinkOnly,
		ReaderTeam:      in.ReaderTeam,
		ReaderAuthority: readAuthorityTx,
		// The SINK's ensure, which runs while the sender is still unjudged.
		// Owner-scoped until something says otherwise; the verdict path is the
		// only caller that asks for the workspace.
		OwnerScoped:     true,
		NarrowedBecause: contacts.NarrowedAwaitingVerdict,
	})
	if errors.Is(err, contacts.ErrCounterpartyIsSeat) {
		return capture.EnsureOutcome{}, nil
	}
	if errors.Is(err, contacts.ErrCounterpartySuppressed) {
		// A13: the erased address stays dead — a deliberate no-op, not a
		// fault for the reconcile queue, and nothing was created to count.
		return capture.EnsureOutcome{}, nil
	}
	if err != nil {
		return capture.EnsureOutcome{}, err
	}
	// The sender is a lead. Filing and its qualify task are in the ensure.
	if !res.LeadID.IsZero() {
		return capture.EnsureOutcome{}, nil
	}
	return capture.EnsureOutcome{
		ContactCreated: res.ContactCreated,
		ContactID:      res.ContactID.UUID,
		CompanyQueued:  res.TriagePending,
		QueuedDomain:   res.TriageDomain,
		AfterCommit:    func(ctx context.Context) { p.afterEnsure(ctx, in, res) },
	}, nil
}

func (p contactsEnsurer) afterEnsure(ctx context.Context, in capture.EnsureRequest, res contacts.EnsureCounterpartyResult) {
	// The ensure left this domain's company question open. Nothing is
	// created until it is answered, so queueing the read that answers it is not
	// an optimization here — it is the rest of the work.
	if res.TriagePending {
		p.triage.domainPending(ctx, res.TriageDomain)
	}
	if in.Replied {
		p.promoteOnReply(ctx, in, res.ContactID)
	}
	if !res.ContactCreated {
		p.liftVendorMark(ctx, in.Email, res.ContactID)
	}
}

// promoteOnReply publishes the contact a reply came from when the only thing
// keeping it the owner's was that the address had not answered yet.
//
// Its own transaction, after the ensure committed, and logged rather than
// returned: the message is already captured, and the verdict worker's
// PublishAnsweredContactsWorkspace makes any promotion this one loses.
func (p contactsEnsurer) promoteOnReply(ctx context.Context, in capture.EnsureRequest, contactID ids.ContactID) {
	err := database.WithTx(ctx, p.pool, func(tx pgx.Tx) error {
		return publishAnsweredTx(ctx, tx, p.store, contactID, in.Email)
	})
	if err != nil {
		p.log.ErrorContext(ctx, "capture: publishing a contact on their reply failed",
			"contact", contactID.String(), "err", err)
	}
}

// liftVendorMark clears the automatic vendor mark on a contact that later mail
// reached, when the workspace now corresponds with the address.
//
// Its own transaction and logged, like promoteOnReply: the message is already
// captured, and LiftVendorMarksWorkspace makes any clearing this one loses.
func (p contactsEnsurer) liftVendorMark(ctx context.Context, email string, contactID ids.ContactID) {
	err := database.WithTx(ctx, p.pool, func(tx pgx.Tx) error {
		return liftVendorMarkTx(ctx, tx, p.store, contactID, email)
	})
	if err != nil {
		p.log.ErrorContext(ctx, "capture: clearing a vendor mark on later mail failed",
			"contact", contactID.String(), "err", err)
	}
}

// EnsureChannelCounterparty adapts channel identity and any corroborating work address.
func (p contactsEnsurer) EnsureChannelCounterparty(ctx context.Context, in capture.EnsureChannelRequest) (capture.EnsureOutcome, error) {
	ensure := p.store.EnsureChannelCounterparty
	if in.RequireHeld {
		ensure = func(ctx context.Context, in contacts.EnsureChannelCounterpartyInput) (contacts.EnsureChannelCounterpartyResult, error) {
			return p.store.EnsureHeldChannelCounterparty(ctx, in, activities.SeparateForwardTx)
		}
	}
	var chooser *principal.Principal
	if !in.Chosen.IsZero() {
		member, err := p.chooserOf(ctx, in.ChosenBy)
		if err != nil {
			return capture.EnsureOutcome{}, err
		}
		chooser = &member
	}
	res, err := ensure(ctx, contacts.EnsureChannelCounterpartyInput{
		Identity:            in.Identity,
		DisplayName:         in.DisplayName,
		CorroboratingEmail:  in.CorroboratingEmail,
		ActivityID:          ids.From[ids.ActivityKind](in.ActivityID),
		Source:              in.Source,
		CapturedBy:          in.CapturedBy,
		LinkOnly:            in.LinkOnly,
		ReviewNameCollision: in.ReviewNameCollision,
		Chosen:              ids.From[ids.ContactKind](in.Chosen),
		BindChosen:          in.BindChosen,
		Decided:             in.Decided,
		ChosenBy:            chooser,
	})
	if errors.Is(err, contacts.ErrActivityNotHeld) {
		return capture.EnsureOutcome{}, capture.ErrHeldForwardGone
	}
	if errors.Is(err, contacts.ErrChosenContactGone) {
		return capture.EnsureOutcome{}, capture.ErrChosenContactGone
	}
	if errors.Is(err, contacts.ErrCounterpartyIsSeat) {
		return capture.EnsureOutcome{}, nil
	}
	if errors.Is(err, contacts.ErrCounterpartySuppressed) {
		// A13 on the channel key: an erased subject stays dead — a deliberate
		// no-op, not a fault for the reconcile queue, and nothing was created
		// to count.
		return capture.EnsureOutcome{}, nil
	}
	if err != nil {
		return capture.EnsureOutcome{}, err
	}
	if !res.LeadID.IsZero() {
		return capture.EnsureOutcome{}, nil
	}
	if res.Conflict != nil {
		p.raiseIdentityConflict(ctx, *res.Conflict, in.Source, in.CapturedBy)
	}
	var filed []ids.UUID
	if !res.ContactID.IsZero() {
		filed = p.fileChatLabels(ctx, res.ContactID, in.LabelIDs)
	}
	return capture.EnsureOutcome{ContactCreated: res.ContactCreated, ContactID: res.ContactID.UUID, IdentityWithheld: res.IdentityWithheld, LabelsFiled: filed}, nil
}

// raiseIdentityConflict is the D8 identity-review half of routing (design
// §7.3): the ensure above already routed the message deterministically and
// wrote nothing onto the rival, so what remains is telling a human "these two
// records may be one contact." It runs in its own transaction (EnqueueIdentityConflict),
// AFTER the ensure's own commit, and deliberately swallows nothing into
// silence — a failure is logged with the pair and both lanes so it is
// actionable — but never returns an error: the message that surfaced this
// conflict is already on the timeline, and it must stay there even when this
// write does not succeed. Every later message from the same conflicting
// identity retries this call, and dedupequeue's own pair index absorbs the
// repeat (EnqueueIdentityConflict's own contract), so a transient failure
// here self-heals on the next message rather than needing a retry queue.
func (p contactsEnsurer) raiseIdentityConflict(ctx context.Context, conflict contacts.LaneConflict, source, capturedBy string) {
	if _, err := p.store.EnqueueIdentityConflict(ctx, conflict, source, capturedBy); err != nil {
		p.log.ErrorContext(ctx, "capture: identity-conflict review failed to enqueue",
			"routed_to", conflict.RoutedTo.String(), "routed_lane", conflict.RoutedLane,
			"rival", conflict.Rival.String(), "rival_lane", conflict.RivalLane, "err", err)
	}
}

// chooserOf is the member who picked the contact a filing names, with their own
// rights. A member who has left picks nothing.
func (p contactsEnsurer) chooserOf(ctx context.Context, member ids.UUID) (principal.Principal, error) {
	var chooser principal.Principal
	var live bool
	if err := database.WithTx(ctx, p.pool, func(tx pgx.Tx) (err error) {
		chooser, live, err = memberPrincipalTx(ctx, tx, member)
		return err
	}); err != nil {
		return principal.Principal{}, fmt.Errorf("compose: reading the rights of the colleague who chose a contact: %w", err)
	}
	if !live {
		return principal.Principal{}, capture.ErrChosenContactGone
	}
	return chooser, nil
}
