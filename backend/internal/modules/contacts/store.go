// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contacts

import (
	"context"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/config"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/platform/extprivacy"
	"github.com/margince/margince/backend/internal/platform/freemail"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/ports/companytypes"
)

// ownerIDColumn is the owner reference column contact and company
// rows share — their sortable vocabularies (DM-VOCAB-1/2) and ownership
// patches name it in one spelling.
const ownerIDColumn = "owner_id"

// Store owns this module's tables (data-seam ownership, ADR-0014 Am.1);
// every write rides the storekit audit+outbox shape in one transaction.
type Store struct {
	leadReview              leadReviewFunc
	leadOrder               leadOrderFunc
	participantCohortFiler  ParticipantCohortFiler
	companyReferenceCarrier CompanyReferenceCarrier
	privacyReviewer         PrivacyReviewer
	signaturePreview        func(string) (string, error)
	floorCarry              FloorCarry
	mergeSignalReader       MergeSignalReader
	signalCarrier           SignalCarrier
	initiativeCarrier       InitiativeCarrier
	mergeCommitmentReader   MergeCommitmentReader
	mergeNoticeReader       MergeNoticeReader
	mergeContentReader      MergeContentReader
	providerRunReader       ProviderRunReader
	feedbackCarryReader     FeedbackCarryReader
	profileVerdictReader    ProfileVerdictReader
	participantRosterReader ParticipantRosterReader
	clock                   func() time.Time
	// beforeTechnicalWrite runs between reading a contact and writing it. Tests
	// set it to edit the contact in that window; production leaves it nil.
	beforeTechnicalWrite func(ctx context.Context, id ids.ContactID)
	// db binds the workspace this store runs for (ADR-0091 §9 step 3).
	db *database.DB
	// catalog is the fieldcatalog seam (custom-field columns); nil means
	// no catalog is wired and every read/write runs core-columns-only.
	catalog storekit.FieldCatalog
	// geocodeEnqueue queues a coordinate lookup when an address is written.
	// Nil is a real composition — a deployment with no geocoder writes the
	// address and queues nothing; the coordinates are what an installation can
	// offer, the address is what the caller asked for.
	geocodeEnqueue GeocodeEnqueue
	// recomputeAudience re-derives a captured activity's audience after this
	// store has filed it under a record. The activities module owns the
	// activity table and so owns that derivation; compose injects it, because
	// contacts never imports a sibling. Nil files links and derives nothing —
	// which is what every fixture is until it says otherwise.
	recomputeAudience AudienceRecompute
	// stampSenders names a newly filed contact the sender where the stated
	// address proves it. activities owns that rule and compose injects it.
	stampSenders SenderStamp
	// seatWorksLeads answers whether another seat may work leads; see the
	// type below. Nil is a composition that did not wire it.
	seatWorksLeads SeatWorksLeads
	// vatCheckEnqueue queues a VIES consultation when a VAT number is written.
	// Nil is a real composition, for geocodeEnqueue's reason: the number is
	// what the page stated, the verification is what an installation can offer.
	vatCheckEnqueue VatCheckEnqueue
	// consumerMail answers which domains can never name a company. The
	// counterparty ensure needs the same answer capture's tier ladder does — the
	// verdict engine and the review-queue accept enter the ensure without
	// passing through that ladder — and the two modules cannot import each
	// other, so compose injects the one reader. It takes the CALLER's
	// transaction: the ensure is already inside one, and the list is workspace
	// config that must not be cached into staleness. Nil falls back to the
	// shipped baseline with no workspace overlay.
	consumerMail ConsumerMailReader
	// settings is the configuration the lead and signature-template settings
	// are read and saved through; nil means they are read-only on this store.
	settings *config.Config
	// warnings is where a read reports a setting it cannot honour; nil is slog.Default().
	warnings *slog.Logger
	// dealOpener opens the deal a qualify call asks for, inside the promote
	// transaction; compose binds the deals store. Nil refuses such calls.
	dealOpener LeadDealOpener
	// stopCarrier moves a retiring subject's recorded stops onto the record
	// that survives them, inside the merge or promote transaction; compose
	// binds the consent store. Nil REFUSES the merge — see stopcarry.go: a
	// merge that quietly dropped a stop resumes mail somebody refused.
	stopCarrier StopCarrier
	// consentCarrier and introCarrier move the links, bases and asks other
	// modules keep about a retiring subject; nil refuses a merge that would
	// strand one — see satellitecarry.go.
	consentCarrier ConsentSatelliteCarrier
	introCarrier   IntroCarrier
	// grantCarrier moves the shares on a retiring record; nil refuses a merge
	// that would strand one (grantcarry.go).
	grantCarrier GrantCarrier
	// promotionWitness dates what a promoted lead belonged to; nil records nothing.
	promotionWitness PromotionWitness
	// shareRequests files the request a held address raises; nil asks nobody.
	shareRequests ShareRequests
	// leadArrivals tells a contact's owner about a lead refused for them; nil tells nobody.
	leadArrivals LeadArrivals
	// partnerNextSteps writes a partner's next step as a task; nil refuses one.
	partnerNextSteps PartnerNextSteps
	// leadQualifyTasks files the durable follow-up when captured work lands on a lead.
	leadQualifyTasks LeadQualifyTasks
	// extensions declares the extension tables whose rows depend on a record; a
	// merge of a record they name is refused (mergedependents.go).
	extensions extprivacy.Registry
	// renameInstallation keeps the installation's name on the anchor's display
	// name (anchorname.go); nil refuses an anchor rename.
	renameInstallation InstallationRenamer
	// companyTypes is the extension company types the composition declares; the
	// zero value declares none (company_relationship_types.go).
	companyTypes companytypes.Registry
	// employerChanges asks a contact's owner about a newer employer; nil asks nobody.
	employerChanges EmployerChangeProposer
	// archivedLinks puts a reopened lead's tags and memberships back; the zero value refuses a reopen.
	archivedLinks storekit.RestoreWith
}

// ConsumerMailReader builds the workspace's consumer-mail matcher on a
// transaction the caller owns. Compose injects capture's implementation.
type ConsumerMailReader func(context.Context, pgx.Tx) (*freemail.Matcher, error)

// LeadQualifyTasks writes the owner follow-up in the transaction that files
// the arrival, so a committed message never outruns its task.
type LeadQualifyTasks interface {
	FileLeadReplyTx(context.Context, pgx.Tx, ids.LeadID, ids.UUID) error
}

// WithLeadQualifyTasks wires the shared lead-arrival follow-up writer.
func (s *Store) WithLeadQualifyTasks(tasks LeadQualifyTasks) *Store {
	s.leadQualifyTasks = tasks
	return s
}

// NewStore opens this module's store on a handle already bound to the
// workspace it serves.
func NewStore(db *database.DB) *Store {
	return &Store{db: db, clock: time.Now}
}

// WithConsumerMail wires the reader for the workspace's own consumer-mail
// additions and carve-outs. Omitting it leaves the shipped baseline, which is
// the correct answer for every domain the workspace has said nothing about.
func (s *Store) WithConsumerMail(read ConsumerMailReader) *Store {
	s.consumerMail = read
	return s
}

// consumerMailMatcher builds the matcher for this transaction, or the bare
// baseline when no reader was wired.
func (s *Store) consumerMailMatcher(ctx context.Context, tx pgx.Tx) (*freemail.Matcher, error) {
	if s.consumerMail == nil {
		return freemail.New(nil, nil), nil
	}
	return s.consumerMail(ctx, tx)
}

// WithFieldCatalog wires the workspace custom-field catalog in
// (compose injects modules/customfields' Service here — ADR-0054: a
// module never imports a sibling), making active cf_* columns
// participate in person/company reads and writes.
func (s *Store) WithFieldCatalog(catalog storekit.FieldCatalog) *Store {
	s.catalog = catalog
	return s
}

// WithGeocodeEnqueue wires the coordinate lookup an address write queues.
//
// It is held on the STORE rather than passed per call, unlike SiteReadEnqueue,
// because an address is written from inside the patch path — six columns deep
// in a generic builder that has no room to carry a seam through it. Held here,
// every writer gets it without any of them having to remember.
func (s *Store) WithGeocodeEnqueue(enqueue GeocodeEnqueue) *Store {
	s.geocodeEnqueue = enqueue
	return s
}

// SeatWorksLeads answers whether ANOTHER seat's grants admit opening and
// changing a lead.
//
// Compose binds it, because the answer lives in identity's role tables. A
// caller treats nil as "cannot confirm": a seat that may not open the records
// must not be named to receive them.
type SeatWorksLeads func(ctx context.Context, tx pgx.Tx, seat ids.UUID) (bool, error)

// WithSeatWorksLeads wires the grant read the escalation-seat check makes.
func (s *Store) WithSeatWorksLeads(reads SeatWorksLeads) *Store {
	s.seatWorksLeads = reads
	return s
}

// AudienceRecompute re-derives one captured activity's audience. See the
// field above for why it is injected rather than called directly.
type AudienceRecompute func(ctx context.Context, tx pgx.Tx, activityID ids.ActivityID) error

// WithAudienceRecompute wires the derivation the cohort repair runs over the
// activities it has just filed under a contact.
func (s *Store) WithAudienceRecompute(recompute AudienceRecompute) *Store {
	s.recomputeAudience = recompute
	return s
}

// SenderStamp makes contact the proven sender of the held activities it
// proves, and answers the activities it wrote (activities.StampProvenSendersTx).
type SenderStamp func(ctx context.Context, tx pgx.Tx, activityIDs []ids.UUID, contact ids.UUID) ([]ids.UUID, error)

// WithSenderStamp wires the proven-sender rule every link this store writes
// applies. A store that links or promotes without it returns an error.
func (s *Store) WithSenderStamp(stamp SenderStamp) *Store {
	s.stampSenders = stamp
	return s
}

// WithSenderStamp wires the rule on the store behind the agent provider.
func (p *Provider) WithSenderStamp(stamp SenderStamp) *Provider {
	p.store.WithSenderStamp(stamp)
	return p
}

// WithConsumerMail wires the consumer-mail reader on the store behind the agent provider.
func (p *Provider) WithConsumerMail(read ConsumerMailReader) *Provider {
	p.store.WithConsumerMail(read)
	return p
}

// WithSenderStamp wires the rule on the store behind the handlers.
func (h Handlers) WithSenderStamp(stamp SenderStamp) Handlers {
	h.store.WithSenderStamp(stamp)
	return h
}

// WithVatCheckEnqueue wires the VIES consultation a VAT-number write queues.
func (s *Store) WithVatCheckEnqueue(enqueue VatCheckEnqueue) *Store {
	s.vatCheckEnqueue = enqueue
	return s
}

func (s *Store) tx(ctx context.Context, fn func(pgx.Tx) error) error {
	return s.db.Tx(ctx, fn)
}

// txRetryingLockCycles is tx for a write that files under shared records and
// has no effect outside its transaction, so a deadlock victim is run again.
func (s *Store) txRetryingLockCycles(ctx context.Context, fn func(pgx.Tx) error) error {
	return storekit.RetryLockCycles(ctx, func() error { return s.db.Tx(ctx, fn) })
}

// txSnapshot is tx for a read whose answer is COMPOSED from more than one
// statement — here, a list page and the total that labels it.
//
// READ COMMITTED takes a fresh snapshot per statement, so sharing a
// transaction is not sharing an instant: a concurrent insert or delete landing
// between the page and its count produces a pair that never existed together,
// and the visible form of that is a total of 0 printed over rows the same
// response returned. REPEATABLE READ takes ONE snapshot at the first statement,
// which is what makes "the count and the page describe one moment" true rather
// than intended.
//
// At BEGIN through TxIsolated rather than as a statement inside the closure:
// Postgres refuses the level once a query has taken a snapshot, and Tx runs one
// of its own on a bounded handle. Read-only work at this level cannot
// serialize-fail, so it costs a list read nothing but the guarantee.
func (s *Store) txSnapshot(ctx context.Context, fn func(pgx.Tx) error) error {
	return s.db.TxIsolated(ctx, pgx.RepeatableRead, fn)
}

// scopeAllRows is the row-scope predicate for an actor bounded by nothing.
// ScopeClauseFor yields the EMPTY clause for them, which is not valid SQL on
// its own, so every caller that embeds a scope in a larger WHERE needs this
// substitute. The site read's system worker is one such actor.
const scopeAllRows = "TRUE"

// scopeNoRows is the predicate for a read the caller may make of no row at all.
const scopeNoRows = "FALSE"

// scopeOrAllRows renders one table's row-scope clause as a predicate that
// always composes into a larger WHERE.
func scopeOrAllRows(ctx context.Context, table, alias string, arg func(any) int) (string, error) {
	clause, err := auth.ScopeClauseFor(ctx, table, alias, arg)
	if err != nil || clause != "" {
		return clause, err
	}
	return scopeAllRows, nil
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func uuidPtr(id *ids.UUID) *openapi_types.UUID {
	if id == nil {
		return nil
	}
	converted := openapi_types.UUID(*id)
	return &converted
}

// workspaceID is the installation's company as tx proves it, for the helpers
// that carry it as an entity parameter.
func workspaceID(ctx context.Context, tx pgx.Tx) (ids.WorkspaceID, error) {
	ws, err := storekit.Workspace(ctx, tx)
	return ids.From[ids.WorkspaceKind](ws), err
}

// SetClock keeps event timestamps reproducible for reporting attribution.
func (s *Store) SetClock(clock func() time.Time) *Store { s.clock = clock; return s }
