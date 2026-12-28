// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/margince/margince/backend/internal/platform/blobstore"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/platform/keyvault"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/runtimeenv"
)

// Store owns this module's tables (data-seam ownership, ADR-0014 Am.1);
// every write rides the storekit audit+outbox shape in one transaction.
type Store struct {
	sourceAuthority    SourceAuthority
	meetingNotesAccess MeetingNotesAccessReader
	inquiryAssignment  InquiryAssignment
	taskTaken          TaskTakenHook
	taskWork           TaskWorkHook
	identityProver     AddressProver
	dealFilingResolver DealFilingResolver
	taskRecommendation TaskRecommendation
	calendar           SchedulingCalendar
	schedulingBrand    SchedulingBrand
	meetingVault       keyvault.Vault
	bookedCopyFolder   BookedCopyFolder
	mailInstructions   MailInstructions

	// db binds the workspace this store runs for (ADR-0091 §9 step 3).
	db *database.DB
	// ownDomains tells a colleague's message from a customer's for the waiting
	// queue. Nil in a deployment that has not wired it, and then no sender is
	// excluded for being one of ours (WithOwnDomains).
	ownDomains OwnDomains
	// consumerMail names the consumer mail domains, which never widen a
	// correspondence to a company domain (WithConsumerMail).
	consumerMail ConsumerMailReader
	// recordZone says which date is today and which day an instant falls on (WithRecordZone).
	recordZone RecordZone
	// transcriptEnqueue starts the reading of a transcript the moment it
	// lands, in the same transaction that stores it. Nil in a deployment with
	// no transcript brain wired, and then a transcript is simply stored —
	// the write is what the caller asked for, the reading is what this
	// installation can offer (WithTranscriptEnqueue).
	transcriptEnqueue TranscriptReadEnqueue
	enqueueTie        TieEnqueue
	// workingHours answers when a host is bookable. Nil in a deployment that
	// has not wired it, and then every host keeps the fallback hours in UTC —
	// see hoursOf, which degrades rather than refusing because the public
	// booking page reaches that path (WithWorkingHours).
	workingHours WorkingHoursResolver
	// blob backs the attachment endpoints; nil in a role that stores no
	// objects, in which case the attachment handlers answer 501 rather than
	// nil-deref (WithBlobstore is how a role opts in).
	blob blobstore.Store
	// unsubscribe mints the recipient's RFC 8058 preference token for a
	// marketing send; nil means no unsubscribe header (WithUnsubscribe).
	// It lives on the STORE, not on Handlers, because the MCP send tool
	// calls the store directly — deliverability on one transport only is
	// deliverability the other transport silently drops.
	unsubscribe UnsubscribeLinker
	// disclosures answers which legally required disclosures a message must
	// carry. Nil means none are appended, which is what every send did before
	// the seam existed (WithDisclosures).
	disclosures DisclosureResolver
	// draftContent checks an advertising draft against its recipients'
	// content rules. Nil checks nothing (WithDraftContent).
	draftContent DraftContentChecker
	// publicBaseURL is the canonical scheme+host the tokenized unsubscribe
	// link resolves to — configured at boot, never taken from the request
	// (WithPublicBaseURL wires it).
	publicBaseURL string
	// baseLanguage is the installation's own language, the tier the footer
	// falls back to when the message itself is too short to read
	// (WithBaseLanguage). Nil means English.
	baseLanguage BaseLanguageReader
	// env decides whether a loopback public origin is a working dev stack
	// or a link nobody outside this machine could open. The zero value is
	// production, which is the safe direction (WithRuntimeEnvironment).
	env runtimeenv.Environment
	// signature is the sender's own sign-off, appended to every message they
	// send; nil means unsigned, which is what every role did before the
	// signature existed (WithSignature wires it).
	signature SignatureReader
	// senderName resolves the display name the From header carries; nil sends a
	// bare address (WithSenderName wires it).
	senderName SenderNameReader
	// sendAuthority pre-flights the credential behind the transport a send is
	// about to use; nil skips the pre-flight (WithSendAuthority wires it) and
	// the delivery path still refuses at transmission.
	sendAuthority SendAuthority
	// reachability answers which channel account the contact behind a
	// conversation can be reached at; nil fails the channel send path CLOSED
	// (WithChannelReachability wires it), because a surface that cannot ask
	// must not send to a recipient it never resolved.
	reachability ChannelReachability
	// draftOutcome resolves the voice learning signal a served AI draft
	// opened; nil records nothing (WithDraftOutcome wires it). On the STORE
	// for the same reason unsubscribe is: the MCP send tool calls the store
	// directly, and a signal closed on one transport only is a corpus built
	// from half the sends.
	draftOutcome DraftOutcomeRecorder
	// recipients resolves an account-started send's addressees to contacts the
	// sender may read; nil fails that path CLOSED
	// (WithRecipientDirectory wires it). A reply never consults it — its
	// addressees come from the captured conversation it answers.
	recipients RecipientDirectory
	// recipientFiler makes a contact for a typed address no record holds.
	// Nil files nothing, and recipients then refuses the address.
	recipientFiler RecipientFiler
	// heldNotifier puts a stopped scheduled message in the rep's approval
	// inbox; nil holds silently (WithHeldNotifier wires it).
	heldNotifier HeldNotifier
	// reviewCloser closes the review a cancelled message leaves behind.
	// Injected because consent is a sibling; nil on a composition with no
	// review surface, and a cancel then proceeds as it always did.
	reviewCloser ReviewCloser
	// reviewLookup answers which review stands over a held message, so a row
	// can offer a route to the work that would unstop it.
	reviewLookup ReviewLookup
	// deliveryMaxAttempts is how many attempts one delivery gets before it
	// parks. Injected because comms and the job runner own the ladder.
	deliveryMaxAttempts int
	// ownerMailbox lets the quiet-record scan ask whether an owner's mail is
	// visible; nil scans without asking (WithOwnerMailbox).
	ownerMailbox *OwnerMailbox
	// clock reads the current instant. Injected so the scheduling suites can
	// pin a due moment and a missed window without sleeping (P3).
	clock func() time.Time
	// catalog answers the activity custom fields; nil reads and writes core
	// columns only (WithFieldCatalog).
	catalog FieldCatalog
	// leadQualifyTasks commits the owner follow-up with a lead's booking.
	leadQualifyTasks LeadQualifyTasks
	// invitationAttention tells a host, in the parking transaction, that their
	// invitations wait for them.
	invitationAttention InvitationAttention
	// teamRequests tells a colleague named on a booking link; nil tells nobody.
	teamRequests TeamRequestNotice
	// guestBookings tells the host and team colleagues what a meeting's guest
	// did on the booking page; nil tells nobody.
	guestBookings GuestBookingNotice
}

// LeadQualifyTasks writes the follow-up for a booking or a held meeting filed
// on a lead.
type LeadQualifyTasks interface {
	FileLeadBookingTx(context.Context, pgx.Tx, ids.LeadID, ids.UUID) error
	FileLeadMeetingHeldTx(context.Context, pgx.Tx, ids.LeadID, ids.UUID) error
}

// WithLeadQualifyTasks wires the booking follow-up writer.
func (s *Store) WithLeadQualifyTasks(tasks LeadQualifyTasks) *Store {
	s.leadQualifyTasks = tasks
	return s
}

// NewStore opens this module's store on a handle already bound to the
// workspace it serves.
func NewStore(db *database.DB) *Store {
	return &Store{db: db}
}

// WithHeldNotifier returns a store that tells a rep when their scheduled
// message stopped. It returns a copy so the base store stays unchanged.
func (s *Store) WithHeldNotifier(notifier HeldNotifier) *Store {
	clone := *s
	clone.heldNotifier = notifier
	return &clone
}

// WithDeliveryLadder returns a store that reports how many attempts a delivery
// gets. A row that has not reached the provider can then say which attempt
// is next.
func (s *Store) WithDeliveryLadder(maxAttempts int) *Store {
	clone := *s
	clone.deliveryMaxAttempts = maxAttempts
	return &clone
}

// WithReviewCloser wires the consent-side seam a cancelled message reaches, so
// the review it leaves behind is closed with it.
func (s *Store) WithReviewCloser(closer ReviewCloser) *Store {
	clone := *s
	clone.reviewCloser = closer
	return &clone
}

// WithClock returns a store reading time from the given function. It returns a
// copy so the base store stays unchanged.
func (s *Store) WithClock(now func() time.Time) *Store {
	clone := *s
	clone.clock = now
	return &clone
}

// now is the store's clock, defaulting to the wall clock for every caller that
// never injected one.
func (s *Store) now() time.Time {
	if s.clock == nil {
		return time.Now()
	}
	return s.clock()
}

// HasBlobstore reports whether this store can reach document bytes at all.
//
// It exists for one wiring test, and the bug it guards is invisible at runtime
// in the worst way: a store built without a blobstore answers every document
// read with "this installation stores no document bytes", which is a true
// sentence about the STORE and a false one about the installation — the bytes
// are there, and the role that was supposed to read them was assembled without
// a handle to them.
func (s *Store) HasBlobstore() bool { return s.blob != nil }

// ErrBlobstoreUnconfigured reports that this process role wired no object
// store. It carries its own 501 so the REST handler and the tool surface,
// which both classify through httperr, give one answer.
var ErrBlobstoreUnconfigured error = &httperr.DetailedError{
	Status: http.StatusNotImplemented, Code: "not_implemented",
	Detail: "This server has no object store configured, so files cannot be stored or read here.",
}

// WithBlobstore returns a store that backs the attachment endpoints with the
// given object store. It returns a copy so the base store stays unchanged.
func (s *Store) WithBlobstore(blob blobstore.Store) *Store {
	clone := *s
	clone.blob = blob
	return &clone
}

func (s *Store) tx(ctx context.Context, fn func(pgx.Tx) error) error {
	return s.db.Tx(ctx, fn)
}

// txRetryingLockCycles is tx for a write that files under shared records and
// has no effect outside its transaction, so a deadlock victim is run again.
func (s *Store) txRetryingLockCycles(ctx context.Context, isolation pgx.TxIsoLevel, fn func(pgx.Tx) error) error {
	return storekit.RetryLockCycles(ctx, func() error { return s.db.TxIsolated(ctx, isolation, fn) })
}

// txQueuedForThread is txRetryingLockCycles that first waits for the anchor's
// thread. Staging refuses a busy thread, so replies sent together line up here.
// The transaction holds no row yet that a cancel or a move could need.
func (s *Store) txQueuedForThread(ctx context.Context, anchor ids.ActivityID, fn func(pgx.Tx) error) error {
	return s.txRetryingLockCycles(ctx, pgx.ReadCommitted, func(tx pgx.Tx) error {
		if err := storekit.WaitActivityThreadTx(ctx, tx, anchor.UUID); err != nil {
			return err
		}
		return fn(tx)
	})
}

// sprintf keeps SQL assembly lines readable; arguments are always
// placeholder indexes or clamped ints, never user input.
func sprintf(format string, a ...any) string { return fmt.Sprintf(format, a...) }

func uuidPtr(id *ids.UUID) *openapi_types.UUID {
	if id == nil {
		return nil
	}
	converted := openapi_types.UUID(*id)
	return &converted
}

// storedKeyWorkspace is the id every object key of this installation is
// scoped by. It is read from the installation, never from the caller, so a key
// minted now matches the objects already stored.
func (s *Store) storedKeyWorkspace(ctx context.Context) (ids.WorkspaceID, error) {
	id, err := storekit.StoredKeyWorkspaceOn(ctx, s.db)
	return ids.From[ids.WorkspaceKind](id), err
}

// WithTranscriptEnqueue wires the reading a landed transcript starts.
func (s *Store) WithTranscriptEnqueue(enqueue TranscriptReadEnqueue) *Store {
	s.transcriptEnqueue = enqueue
	return s
}

// WithWorkingHours binds the resolver that answers when a host is bookable.
// Identity owns the setting and this module may not import it, so compose
// injects the edge.
func (s *Store) WithWorkingHours(resolve WorkingHoursResolver) *Store {
	s.workingHours = resolve
	return s
}

// WithIdentityProver supplies the ownership evidence required to combine imported mail.
func (s *Store) WithIdentityProver(prover AddressProver) *Store { s.identityProver = prover; return s }
