// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

// The capture path, assembled: the one Sink over the pool (with the
// approvals engine as its merge-stager — dedupe collisions become 🟡
// proposals, never auto-merges), the connector registry with identity
// as the live-authority resolver — composed here so capture never
// imports identity or approvals (ADR-0054 §9).

import (
	"context"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/margince/margince/backend/internal/compose/businessreplyecho"
	"github.com/margince/margince/backend/internal/compose/capturedeals"
	"github.com/margince/margince/backend/internal/compose/capturetimeline"
	"github.com/margince/margince/backend/internal/compose/chathooks"
	"github.com/margince/margince/backend/internal/compose/chatmembers"
	"github.com/margince/margince/backend/internal/compose/duequestion"
	"github.com/margince/margince/backend/internal/compose/historyfile"
	"github.com/margince/margince/backend/internal/compose/mailhooks"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/modules/capture/gmail"
	"github.com/margince/margince/backend/internal/modules/capture/googleconn"
	"github.com/margince/margince/backend/internal/modules/capture/graph"
	"github.com/margince/margince/backend/internal/modules/capture/imap"
	"github.com/margince/margince/backend/internal/modules/capture/offlinedemo"
	"github.com/margince/margince/backend/internal/modules/capture/telegram"
	"github.com/margince/margince/backend/internal/modules/capture/testmailbox"
	"github.com/margince/margince/backend/internal/modules/comms"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/platform/blobstore"
	"github.com/margince/margince/backend/internal/platform/config"
	"github.com/margince/margince/backend/internal/platform/keyvault"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

// gmailScopes are the Google scopes a Gmail connection requests: mail read for
// capture, and send for the governed outbound path. They ride ONE consent
// because Google will not add a scope to an existing refresh token — a second
// grant would mean a second connection for the same mailbox.
//
// The send scope permits transmission only; it cannot read, modify, or delete.
// The list is least-privilege: no gmail.modify, no settings, no delete.
// The calendar connector owns its own calendar-read scope inside the gcal
// package.
//
// The send entry is the connector's OWN constant, not a copy of its text: what
// the consent requests and what the connector re-checks are then one string by
// construction. The second literal — the scope comms demands at the authority
// gate — cannot be imported by either (comms must not reach into a capture
// provider), so a fitness test binds it here instead: sendscope_test.go.
var gmailScopes = []string{
	"https://www.googleapis.com/auth/gmail.readonly",
	gmail.SendScope,
	googleconn.ProfileScope,
}

// graphScopes are the Microsoft identity platform permissions a Graph mailbox
// connection requests: mail read for capture, the signed-in user's profile (the
// mailbox owner lookup), offline_access (the refresh token), and send for the
// governed outbound path. No modify, no delete, no shared mailboxes.
//
// They ride ONE consent for the same reason Gmail's pair does — Microsoft will
// not add a permission to an existing refresh token, so asking later would mean
// a second connection for the same mailbox. A mailbox connected before the send
// permission landed captures normally and refuses every send by name until it
// is reconnected.
//
// The send entry is the connector's OWN constant, not a copy of its text: what
// the consent requests and what the connector re-checks are then one string by
// construction. The second literal — the permission comms demands at the
// authority gate — cannot be imported by either (comms must not reach into a
// capture provider), so a fitness test binds it here instead: sendscope_test.go.
var graphScopes = []string{"offline_access", "User.Read", "Mail.Read", graph.SendScope}

// CaptureConfig is the deployment's capture list-config, threaded from
// margince.yaml's `capture:` block into the Sink's suppression gates: the
// CAP-PARAM-6 transactional/ESP additions plus its allowlist (ADR-0072) — plus
// the process logger the Sink's post-commit steps report through. The zero
// value is the pinned baseline with no deployment additions and the default
// logger.
//
// The consumer-mail list (CAP-PARAM-5) is deliberately NOT here: it is the
// workspace's own, edited in the settings surface and read per transaction, so
// a correction takes effect on the next message instead of the next restart.
type CaptureConfig struct {
	// queues is the composition's store queues; a role that binds none has nil.
	queues             *storeQueues
	TransactionalExtra []string // capture.transactional_extra (CAP-PARAM-6 infra eSLDs)
	TransactionalNever []string // capture.transactional_never (CAP-PARAM-6 allowlist)
	// TracePayloads is capture.trace_payloads, already resolved against its
	// default by CaptureConfigFromDeploy: the 24-hour trace keeps each message's
	// sender and subject. ON unless the deployment file turns it off, because a
	// trace of decisions naming nobody cannot answer why a message did not
	// arrive. Settable only in that file — a member must not be able to change
	// retention of their colleagues' subjects in either direction.
	//
	// Every zero value below this line — the site_lead accept path's
	// `CaptureConfig{}`, the registry enumerations — means no deployment config
	// at all, and those keep the off behaviour they have today rather than
	// inheriting a default meant for a booted role.
	TracePayloads bool
	// MaxBackfillMonths caps how far back a mailbox import may reach, already
	// resolved against its default by CaptureConfigFromDeploy. Zero is no cap,
	// which is both the shipped behaviour and what the zero-value
	// constructions below mean.
	MaxBackfillMonths  int
	HistoryConcurrency int
	HistoryHold        bool
	// HistoryPageSize, HistoryFetchWorkers, HistoryLookahead and HistoryPageDelay
	// are already resolved against their defaults by CaptureConfigFromDeploy. A
	// zero value, as in a bare construction, keeps the built-in behaviour.
	HistoryPageSize, HistoryFetchWorkers, HistoryLookahead int
	HistoryPageDelay                                       time.Duration
	GmailMailboxQuota                                      int
	GmailProjectQuota                                      int
	// Now is the clock the deal question judges a mail's currentness by. Nil
	// is the wall clock.
	Now func() time.Time
	// DealTopicBrain is the capture_classify lane the deal topic check asks
	// before capture files a mail on a suggested deal. Nil files no suggested
	// deal; the worker's refile pass files it once a model answers.
	DealTopicBrain completer
	// SkipReservedDomainProposals is capture.skip_reserved_domain_proposals,
	// already resolved: the review sweep raises no contact proposal for a
	// sender on an RFC 2606 reserved name. ON for a booted role; the zero value
	// is off, so every test that builds this struct by hand keeps proposing the
	// .test and .example senders it uses as ordinary customers.
	SkipReservedDomainProposals bool
	// Logger carries the process logger to the post-commit steps the Sink
	// drives, where a fault is reported rather than returned (nothing may fail
	// a capture). Nil falls back to the default logger — the site_lead accept
	// path composes a Sink without a deployment config at all.
	Logger *slog.Logger
	// Blob is the object store a captured message's files are written to. Nil
	// is a role that keeps no files: the messages still land, and their
	// attachments do not — an unconfigured store must not cost correspondence.
	//
	// Held as the STORE rather than as a built keeper so that whoever sets this
	// last still wins: an option that assigns this whole struct cannot silently
	// drop a separately-assigned keeper, which is a failure with no error and
	// no missing file to notice.
	Blob blobstore.Store
	// AllowTestMailbox is operations.allow_test_mailbox, a kill switch rather
	// than a capture.* tuning knob, so CaptureConfigFromDeploy leaves it and
	// each boot path (cmd/api/main.go, cmd/worker/main.go) sets it. The zero
	// value is false: NewCaptureRegistry registers the test_mailbox connector
	// only when this is true.
	AllowTestMailbox bool
	// TranscriptEnqueue queues the reading of meeting notes a sync landed. Nil
	// lands the notes and leaves them unread until somebody asks.
	TranscriptEnqueue activities.TranscriptReadEnqueue
}

// logger is the configured logger, or the process default.
func (c CaptureConfig) logger() *slog.Logger {
	if c.Logger != nil {
		return c.Logger
	}
	return slog.Default()
}

// WarnStaleRates says once, at boot, which `rates:` settings the file still
// carries and nothing acts on. Both roles call it: the api serves the request
// the operator believed the key governed, and the worker used to run the job.
func WarnStaleRates(c *config.Config, log *slog.Logger) {
	if len(config.Val(c, RatesModelPricing)) > 0 {
		log.Warn("rates configuration: rates.model_pricing is ignored: model prices are refreshed from the provider's own " +
			"catalogue with Refresh model prices under Settings. Remove it from margince.yaml.")
	}
}

// RatesModelPricing is accepted so files that carry it still load; model
// prices come from the provider's catalogue.
var RatesModelPricing = config.Define(config.Spec[map[string]string]{
	Key: "rates.model_pricing", Env: "MARGINCE_RATES_MODEL_PRICING", Type: config.Map(config.String), Roles: bothRoles,
	Doc: "Ignored, with a warning at boot; kept so existing files load.",
})

// historyTuning is the history import's page size and fetching, as the
// connectors take them.
func (c CaptureConfig) historyTuning() connector.BackfillTuning {
	return connector.BackfillTuning{PageSize: c.HistoryPageSize, FetchWorkers: c.HistoryFetchWorkers, Lookahead: c.HistoryLookahead}
}

// NewCaptureRegistry builds the connector registry; process roles register
// their compiled-in connectors on it and drive SyncOnce. The vault seals and
// resolves each connection's credential (nil is valid for a role that only
// runs the transient one-shot pull, which persists no credential). cfg carries
// the deployment's suppression-list additions and the logger; the zero value is
// the baselines and the default logger.
//
// A nil pool builds the registry for ENUMERATION only: nothing here queries, so
// the construction is complete without one, and only a caller that goes on to
// sync or send needs a real pool. CoreChannelProviders is the shipped caller
// that takes it that way — asking which transports this binary compiled in is a
// question about the binary, not about any database.
func NewCaptureRegistry(pool *pgxpool.Pool, vault keyvault.Vault, cfg CaptureConfig) *capture.Registry {
	db := InstallationDB(pool)
	r := capture.NewRegistry(db, newCaptureSink(pool, cfg), IdentityService(pool), vault).
		// How far back this installation lets a mailbox import reach. Zero
		// leaves the product's own ceiling, which is what an enumerate-only
		// construction and every deployment that has not set one get.
		WithMaxBackfillMonths(cfg.MaxBackfillMonths).
		WithBackfillAdmission(cfg.HistoryConcurrency, cfg.HistoryHold).
		WithBackfillPageDelay(cfg.HistoryPageDelay)
	if cfg.Blob != nil {
		r.WithFilePager(historyfile.NewPager(cfg.Blob))
	}
	// The standing IMAP connector needs no deployment config — credentials
	// are per-connection, vault-sealed — so every capture-capable role
	// carries it. With a pool it also records the delivery reports the
	// mailbox receives; enumerate-only constructions keep the old
	// drop-everything behaviour, because there is no database to record into.
	standingIMAP := imap.NewStanding()
	if pool != nil {
		standingIMAP = standingIMAP.WithBounceSink(newBounceSink(pool, cfg.Blob))
	}
	r.Register(standingIMAP)
	// Telegram is registered on the same terms and for the same reason: a bot
	// binding's token is per-connection and vault-sealed, so there is no
	// deployment-wide app to configure. It is the registration that lets the send
	// path resolve the workspace's bot at all — Registry.ChannelSenderFor
	// type-asserts the message seam off this map, so an unregistered connector
	// reads as "this installation has no Telegram integration" and parks every
	// reply a rep writes.
	r.Register(capture.TelegramConnector(telegram.NewAPI(nil, "")))
	// The offline demo connector, registered unconditionally and INERT until a
	// capture_connection names it — which only the demo seeder and
	// scripts/seed-dev.sql do. It reaches no network and holds no credential,
	// so there is nothing to configure and nothing to gate on. The finance-demo
	// unit's accounting source is inert on the same terms.
	r.Register(offlinedemo.New(offlineDemoDirectory{pool: pool}))
	// The QC-only test_mailbox connector — unlike offline_demo, it is NOT
	// registered unconditionally: it can both capture AND send, so a stray
	// registration on a real deployment would let a fake send look real.
	// Gated on the same deployment flag mailAppConfigured reads
	// (s.captureConfig.AllowTestMailbox), so a production install with no
	// such flag set has no test_mailbox connector to reach at all — not
	// merely one absent from the UI.
	if cfg.AllowTestMailbox {
		r.Register(testmailbox.New(capture.NewTestMailboxLedger(db)))
	}
	// The derived channel vocabulary is NOT reconciled here. Constructing this
	// registry is config-gated — a role builds it only when a keyvault root key
	// is configured — and the registry write is not, so it runs as its own boot
	// step (ReconcileChannelProviders) that every role reaches. See there.
	return r
}

// NewCaptureSink is newCaptureSink for callers outside compose: the
// integration suite captures through the sink production composes.
func NewCaptureSink(pool *pgxpool.Pool, cfg CaptureConfig) *capture.Sink {
	return newCaptureSink(pool, cfg)
}

// newCaptureSink assembles the ONE fully-guarded Sink over the pool — the
// merge-stager and the counterparty auto-create resolver attached. Every
// capture path shares this spelling: the connector
// registry above, and the site_lead accept effect (siteleadaccept.go),
// which captures through the Sink directly without needing a registry.
func newCaptureSink(pool *pgxpool.Pool, cfg CaptureConfig) *capture.Sink {
	ensurer := contactsEnsurer{
		store:  newCounterpartyStoreAt(pool, cfg.clock(), cfg.queues),
		pool:   pool,
		triage: newDomainTriageTrigger(pool, cfg.logger(), cfg.SkipReservedDomainProposals),
		log:    cfg.logger(),
	}
	// Acting on a message the owner deleted at the provider destroys attachment
	// BLOBS with the rows that name them, so it is composed from the store for
	// the reason WithBlobstore builds the purge from it: a role that keeps no
	// objects has no destruction, which is honest — destroying the rows and
	// leaving the files would report mail as gone while its attachments sat in
	// the bucket.
	//
	// Nil is therefore a sink that captures mail and acts on no deletions, and
	// that is what the enumerate-only constructions get (CaptureConfig{} with no
	// store). Asking which transports a binary compiled in must not hand
	// anything the power to destroy mail.
	var purgeRemoved capture.MessagePurger
	var purgeRemovedChat capture.ChatPurger
	if purger := capturePurgerFor(pool, cfg.Blob, cfg.logger()); purger != nil {
		purgeRemoved = purger.PurgeRemovedAdmitted
		purgeRemovedChat = purger.PurgeRemovedChat
	}
	return capture.NewSink(InstallationDB(pool)).
		WithPartyAuthority(identityServiceFor(InstallationDB(pool))).
		// A seat's own sent echo re-keys the send it copies when the send's
		// read-back failed, through the module that owns the deliveries.
		WithSentEchoAdoption(comms.NewStore(InstallationDB(pool), time.Now, sentIdentity(InstallationDB(pool))).AdoptEchoIdentityTx).
		WithHandSentReconcile(func(ctx context.Context, tx pgx.Tx, sentCopy capture.HandSentCopy) error {
			return comms.NewStore(InstallationDB(pool), time.Now, sentIdentity(InstallationDB(pool))).AdoptHandSentTx(ctx, tx, comms.HandSentCopy(sentCopy))
		}).
		WithBusinessReplyEcho(businessreplyecho.New(cfg.clock())).
		WithPartyReceiptSettlement(sentPartySettlement(pool)).
		WithMessagePurger(purgeRemoved).
		// A chat message the provider edited or deleted after it was filed. The
		// text is written by the module that owns it; a deletion follows the
		// rules a mailbox deletion does.
		WithChatEditor(activities.ApplyProviderEditTx).
		WithChatPurger(purgeRemovedChat).
		WithMemberIdentities(chatmembers.New(pool, installedRbacObjects())).WithChatCodeRedeemer(chatmembers.New(pool, installedRbacObjects())).
		// The files a captured message carried, written by the module that owns
		// the attachment table. Built here, from the store, so every role that
		// composes a sink gets the same one — the worker runs mail capture and
		// never sees the api's options.
		WithFileKeeper(capturetimeline.FileKeeper{Store: activities.NewStore(InstallationDB(pool)).WithBlobstore(cfg.Blob)}).
		// The meeting-notes reader lands a Doc as a transcript, which starts
		// its reading only where the role wired an enqueue.
		WithNotesLanding(capturetimeline.NotesWriter{
			Store: activities.NewStore(InstallationDB(pool)).WithTranscriptEnqueue(cfg.TranscriptEnqueue).WithLeadQualifyTasks(newLeadWorkTasks(InstallationDB(pool), slog.Default())),
		}).
		WithClock(cfg.clock()).
		WithStager(mergeStager{svc: NewApprovalsService(InstallationDB(pool))}).
		WithDueAsker(duequestion.Asker{Approvals: NewApprovalsService(InstallationDB(pool))}).
		WithTaskAssigneeCheck(activities.CheckNewTaskAssignee).
		WithContactArrivals(contactArrivalTeller{
			store: newContactsStore(InstallationDB(pool)).
				WithLeadArrivals(newLeadWorkTasks(InstallationDB(pool), cfg.logger())),
			log: cfg.logger(),
		}).
		WithBaseLanguage(installationLanguage(pool)).
		// The ADR-0063 auto-create pipeline: every captured mail ensures
		// its counterparty exists, through the contacts module's ONE dedupe
		// chokepoint — composed here so capture never imports contacts. The
		// free-mail (CAP-PARAM-5) and transactional/ESP (CAP-PARAM-6, ADR-0072)
		// gates decide which senders derive no company / no counterparty.
		WithEnsurer(ensurer,
			capture.NewTransactionalList(cfg.TransactionalExtra, cfg.TransactionalNever)).
		// The channel twin of the line above (telegram-oa design §6.4): an
		// inbound channel message reaches the SAME module through its own
		// contract — one adapter serving two seams, so the two ensures cannot
		// drift onto different dedupe implementations.
		WithChannelEnsurer(ensurer).
		WithChatHooks(chathooks.New(installedUnits)).
		WithBusinessChatWork(activities.NewStore(InstallationDB(pool))).
		// The project attribution ladder's subject-key rung, answered by the
		// module that owns the project table — composed here for the same
		// reason the counterparty resolver is: capture must not import a
		// sibling, and which project a subject names is a question about
		// another module's records.
		// The stamp beside it comes from activities, which owns `activity` —
		// filing an activity under a project qualifies its correspondence as
		// a Handelsbrief (D5), and that classification commits with the link.
		WithProjectAttribution(capture.ProjectAttribution{
			Keys:  ProjectsStore(pool),
			Stamp: activities.StampCorrespondenceForProject,
			File:  activities.FileOnProjectTx,
		}).
		// The deal rule reads its candidates from the module that owns `deal`,
		// and asks its one question through the store that owns tasks.
		WithDealAttribution(capture.DealAttribution{
			Candidates: capturedeals.Candidates{OpenDeals: deals.NewStore(InstallationDB(pool), DealsInstallation())},
			Ask:        newWhichDealAsker(pool, cfg.clock()).Ask,
			Filer:      ActivityDealFiler{},
			Check:      NewDealTopicCheck(pool, cfg.DealTopicBrain),
			Hooks:      mailhooks.New(installedUnits, pool),
		}).
		// The audience derivation, from the module that owns `activity`. It
		// runs INSIDE the capture transaction because the audience it derives
		// is the answer to "may a colleague read this", and a message that is
		// briefly readable before a later pass narrows it has already been
		// readable.
		WithAudienceRecompute(activities.RecomputeAudienceTx).
		WithInternalMailRecorder(activities.MarkInternalMailTx).
		// The attendee naming, from the module that owns `contact`. Inside the
		// capture transaction for a plainer reason than the audience above: the
		// name it completes is read off the participant rows this same
		// transaction has just written.
		WithParticipantNamer(contacts.FillParticipantNamesTx).
		// The opening score and its history point, from the module that owns
		// `lead`, so a captured lead scores as a hand-created one does.
		WithLeadScorer(contacts.ScoreCapturedLead).
		// The activity module owns organizer cancellations and their history.
		//
		// Without it a cancelled meeting stays on the timeline as booked: the
		// provider stops listing an event once it is off, so the pull that
		// carries the cancellation is the only one that will ever mention it.
		WithMeetingCloser(
			// The standing check replayClaimIsProvenTx already applies for a
			// replay. Without it a connection stating another seat's event id
			// closes that seat's meeting: admitCalendarVerb binds the key to the
			// acting connector, never to the calendar it came off.
			activities.CancelCapturedMeetingFor(capture.SeatHoldsActivityTx),
			activities.CancelMeetingByIDTx,
		).
		WithMeetingMover(activities.MoveCapturedMeetingFor(capture.SeatHoldsActivityTx)).
		WithMeetingFolder(foldCapturedMeeting(activities.NewStore(InstallationDB(pool)))).
		WithBookedCopyFolder(capture.BookedCopyFolder(foldBookedCopy(activities.NewStore(InstallationDB(pool))))).
		WithReplacedSeries(foldCapturedSeriesSplits(activities.NewStore(InstallationDB(pool)))).
		WithMeetingHostKeeper(keepOrganizerHost(activities.NewStore(InstallationDB(pool)))).
		WithCalendarInvitations(resolveCapturedInvitation).
		// Writing a connector's own reading of a message over a row an importer
		// ASSERTED. From the module that owns `activity`, for the reason every
		// seam above travels this way.
		//
		// Without it an imported row wins on content, which is the wrong way
		// round twice over: an exporting CRM keeps its own stripped rendering,
		// and a row planted under a guessed Message-ID would make the real
		// message unreachable.
		WithAssertedTakeOver(activities.TakeOverAssertedActivityTx, activities.AssertedMailTakenOverTx).
		WithOwnSentMailClaim(activities.ClaimOwnSentMailTx).
		// The identity both ingestion doors agree on. Without it each door
		// files under its own natural key, those keys never meet, and a
		// customer who imports their history and THEN connects the mailbox
		// that held it gets two rows for every message.
		// ResolveBindableIdentity rather than ResolveIdentity: the resolve is what
		// decides whether this mailbox joins a row somebody else's door filed, so
		// the seat rule and the liveness rule belong inside it. Capture never
		// learns the predicate, and nothing a request body can set crosses the
		// seam.
		WithMessageIdentity(
			activities.IdentityKindMail,
			// Meetings resolve on the iCal UID plus the occurrence, because a
			// provider's own event id differs per calendar: two colleagues on one
			// meeting sync two ids for it, and without this it lands twice.
			activities.IdentityKindMeeting,
			activities.MeetingIdentityKey,
			// The cross-seat arm, injected HERE and only here: an import filed by
			// one seat binds to the mailbox of the seat whose PROVEN address it
			// names. The addresses come from the import and are forgeable, so they
			// are only the lookup key; the answer comes from capture's own
			// connection and delivery evidence, which an importer cannot write.
			//
			// capture answers it because capture owns those tables, activities
			// asks it because activities owns the binding decision, and neither
			// module may import the other — so the edge is this injection.
			activities.ResolveBindableIdentityProving(capture.ProvedUnambiguouslyTx),
			activities.ClaimIdentity,
		).
		// One conversation under one thread key, however a mail program
		// shortened the References chain and whichever door filed each
		// message (threadmerge.go).
		WithThreadJoin(threadJoiner()).
		// The 24-hour trace's payload posture. It rides the Sink because the
		// Sink is where a payload would be written, and it is a deployment
		// decision rather than a workspace one -- there is no API that flips it.
		WithTracePayloads(cfg.TracePayloads)
}

// clock is the configured clock, or the wall clock.
func (c CaptureConfig) clock() func() time.Time {
	if c.Now != nil {
		return c.Now
	}
	return time.Now
}
