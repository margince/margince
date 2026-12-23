// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package companyscan

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/margince/margince/backend/internal/compose/briefevidence"
	"github.com/margince/margince/backend/internal/compose/company360"
	"github.com/margince/margince/backend/internal/compose/companybrief"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	companiesapi "github.com/margince/margince/backend/internal/contracts/companies"
	"github.com/margince/margince/backend/internal/modules/ai"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/modules/identity"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/langcopy"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/systemtext"
	"github.com/margince/margince/backend/internal/shared/kernel/textlang"
	"github.com/margince/margince/backend/internal/shared/ports/model"
)

// Completer is the model seam: the account-scan lane, or nil.
type Completer interface {
	Complete(ctx context.Context, req model.Request) (model.Response, error)
}

// Assembler is the composite read, run as the caller.
type Assembler interface {
	AssembleScoped(ctx context.Context, companyID ids.CompanyID, opts company360.AssembleOptions) (companiesapi.Company360, error)
}

// Advice is the 360's own rules and the reader's dismissals, which the
// merged answer is built with rather than around.
type Advice interface {
	UndismissedAdvice(ctx context.Context, companyID ids.CompanyID) ([]companiesapi.Company360Suggestion, error)
	KeepUndismissed(ctx context.Context, companyID ids.CompanyID, found []companiesapi.Company360Suggestion) ([]companiesapi.Company360Suggestion, error)
}

// Queued is the read a row describes, as the job that runs it needs it.
type Queued struct {
	ScanID    ids.UUID
	CompanyID ids.CompanyID
	ViewerID  ids.UserID
}

// Enqueue queues the read inside the transaction that wrote its row, so the
// two either both commit or both disappear. Nil is a role with no job
// runner, which settles the floor in-request instead.
type Enqueue func(ctx context.Context, tx pgx.Tx, scan Queued) error

// RescanFloor is how soon after a settled read the same reader's next open
// may read the account again. Under it a changed account is served stale
// rather than re-read: a busy inbox must not re-read the account on every
// message.
const RescanFloor = time.Hour

// maxAdvice caps the merged list. Five is three rule rows and two of the
// model's, or the reverse; past it the card is an inventory.
const maxAdvice = 5

// Service reads, stores and serves the scan.
type Service struct {
	pool    *pgxpool.Pool
	view    Assembler
	advice  Advice
	lane    Completer
	enqueue Enqueue
	// routingVersion identifies the model binding in the fingerprint, read
	// live so a rebinding re-reads accounts rather than serving findings
	// attributed to a lane that no longer writes them.
	routingVersion func() string
	now            func() time.Time
	log            *slog.Logger
	// emailRows opens the messages the findings cite. Held rather than read
	// inline because findings are STORED: a summary is assembled out of one
	// reader's own grants, so it is attached to the merged list on the way out
	// and never to the rows that get settled.
	emailRows briefevidence.Reader
}

// WithEmailSummaries binds the reader that opens a cited message.
func (s *Service) WithEmailSummaries(reader briefevidence.Reader) *Service {
	s.emailRows = reader
	return s
}

// NewService binds the scan to the composite read it is written from, the
// advice it is merged with, the lane that reads, and the job that runs it.
func NewService(
	pool *pgxpool.Pool, view Assembler, advice Advice, lane Completer, enqueue Enqueue,
	routingVersion func() string, now func() time.Time, log *slog.Logger,
) *Service {
	if log == nil {
		log = slog.Default()
	}
	if routingVersion == nil {
		routingVersion = func() string { return "" }
	}
	return &Service{
		pool: pool, view: view, advice: advice, lane: lane, enqueue: enqueue,
		routingVersion: routingVersion, now: now, log: log,
	}
}

// Get is the reader's scan as it stands. Read-only: nothing here starts a read.
func (s *Service) Get(ctx context.Context, companyID ids.CompanyID) (companiesapi.CompanyScan, error) {
	userID, err := s.caller(ctx)
	if err != nil {
		return companiesapi.CompanyScan{}, err
	}
	stored, err := s.load(ctx, userID, companyID)
	if err != nil {
		return companiesapi.CompanyScan{}, err
	}
	stale := false
	if stored != nil && stored.settled() && !stored.live() {
		// The fingerprint is computed only for a settled read the page will
		// hold on to: a poll of a live read wants the state, not a second
		// assembly of the account per three seconds.
		language := s.readerLanguage(ctx)
		_, fingerprint, err := s.assemble(ctx, companyID, language)
		if err != nil {
			return companiesapi.CompanyScan{}, err
		}
		stale = stored.Fingerprint != nil && *stored.Fingerprint != fingerprint
	}
	return s.wire(ctx, companyID, stored, stale)
}

// readerLanguage is the language the reader's scan is written and fingerprinted
// in: their saved display language, else the installation's. The request and
// the worker both ask it, because the worker's principal carries no locale.
// A fingerprint that differed between them would mark every scan stale.
func (s *Service) readerLanguage(ctx context.Context) string {
	actor, ok := principal.Actor(ctx)
	if !ok {
		return identity.BaseLanguageForPrompt(ctx, s.pool)
	}
	var lang textlang.Lang
	err := database.WithTx(ctx, s.pool, func(tx pgx.Tx) error {
		var err error
		lang, err = identity.ReadingLanguageTx(ctx, tx, actor)
		return err
	})
	if err != nil {
		slog.WarnContext(ctx, "the reader's language could not be read; the installation's is used", "reason", err)
		return identity.BaseLanguageForPrompt(ctx, s.pool)
	}
	return string(lang)
}

// Ensure makes the reader's scan current, reading the account again only
// when it moved: the stored findings when the fingerprint matches, the same
// findings marked stale when the last read is younger than the floor, and a
// queued read otherwise. A read already in flight is returned as it stands.
func (s *Service) Ensure(ctx context.Context, companyID ids.CompanyID, force bool) (companiesapi.CompanyScan, error) {
	userID, err := s.caller(ctx)
	if err != nil {
		return companiesapi.CompanyScan{}, err
	}
	// The composite read is the gate: an account this reader may not open
	// refuses here, before any row is consulted.
	language := s.readerLanguage(ctx)
	_, fingerprint, err := s.assemble(ctx, companyID, language)
	if err != nil {
		return companiesapi.CompanyScan{}, err
	}
	stored, err := s.load(ctx, userID, companyID)
	if err != nil {
		return companiesapi.CompanyScan{}, err
	}
	switch decide(stored, fingerprint, s.now().UTC(), force) {
	case serveCurrent:
		return s.wire(ctx, companyID, stored, false)
	case serveStale:
		return s.wire(ctx, companyID, stored, true)
	}
	queued, err := s.queue(ctx, userID, companyID, language)
	if errors.Is(err, httperr.ErrNotConfigured) && !force {
		// Opening an account page asks for a scan on its own. With no model
		// connected there is nothing to read, so it answers with what is
		// stored; the queue transaction rolled back, leaving no row.
		return s.wire(ctx, companyID, stored, false)
	}
	if err != nil {
		return companiesapi.CompanyScan{}, err
	}
	return s.wire(ctx, companyID, queued, false)
}

type decision int

const (
	serveCurrent decision = iota
	serveStale
	queueRead
)

// decide is the ensure rule, pure so a test can hold every branch: a live
// read is never started twice, unless nobody is working it any more; a
// matching fingerprint is served; a changed account is read again only past
// the floor, unless forced. stored is nil for a reader who has never asked.
//
// The abandoned arm is the reader's only way out of a read whose worker
// died: the page polls a live row for as long as it stays live, the rail
// calls it stalled past the lease, and neither could start anything until
// this did. Opening the account again is what a contact tries unprompted, so
// it is what re-arms the read.
func decide(stored *row, fingerprint string, now time.Time, force bool) decision {
	if stored == nil {
		return queueRead
	}
	if stored.live() {
		if stored.abandoned(now) {
			return queueRead
		}
		return serveCurrent
	}
	if !stored.settled() {
		return queueRead
	}
	if !force && stored.Fingerprint != nil && *stored.Fingerprint == fingerprint {
		return serveCurrent
	}
	if !force && now.Sub(*stored.GeneratedAt) < RescanFloor {
		return serveStale
	}
	return queueRead
}

// queue writes the row and the job together, or — with no runner on this
// role — settles the floor in the same transaction, so the reader is never
// left polling a read nothing will pick up. A row the write left as it
// stands — a read a worker claimed between the decision and this — is served
// as it now stands, with nothing queued behind it.
func (s *Service) queue(ctx context.Context, userID ids.UserID, companyID ids.CompanyID, language string) (*row, error) {
	said := langcopy.For(language)
	var out *row
	err := database.WithTx(ctx, s.pool, func(tx pgx.Tx) error {
		queued, rearmed, err := queue(ctx, tx, userID, companyID)
		if err != nil || !rearmed {
			return err
		}
		out = &queued
		if s.enqueue == nil {
			return settle(ctx, tx, queued.ID, nil, outcome{
				Status: StatusDegraded, GeneratedBy: commonapi.WrittenByDeterministic,
				DegradeReason: said.Say(scanWords.NoWorker),
			})
		}
		return s.enqueue(ctx, tx, Queued{ScanID: queued.ID, CompanyID: companyID, ViewerID: userID})
	})
	if err != nil {
		return nil, err
	}
	if out == nil || s.enqueue == nil {
		return s.load(ctx, userID, companyID)
	}
	return out, nil
}

// Run is the read itself, on the worker, under the viewer's own principal
// (WorkerContext). It claims the row, assembles the account as that reader,
// asks the model, and settles what grounded. A budget deferral parks the row
// and returns the typed error the job carrier snoozes on; any other failure
// closes the row as failed with a reason the reader can read.
func (s *Service) Run(ctx context.Context, scanID ids.UUID, companyID ids.CompanyID) error {
	claimed, ok, err := s.claim(ctx, scanID)
	if err != nil || !ok {
		return err
	}
	h := claimed.claim()
	lang := s.readerLanguage(ctx)
	said := langcopy.For(lang)
	in, fingerprint, err := s.assemble(ctx, companyID, lang)
	if err != nil {
		if errors.Is(err, apperrors.ErrPermissionDenied) || errors.Is(err, apperrors.ErrNotFound) || errors.Is(err, apperrors.ErrArchived) {
			return s.fail(ctx, h, said.Say(scanWords.Denied))
		}
		return s.fail(ctx, h, said.Say(scanWords.Failed))
	}
	// The account being scanned, so an erasure that reaches this company
	// reaches the payloads of the call that read it — the messages quoted in
	// the request are that account's correspondence.
	findings, by, err := Read(ai.WithSubject(ctx, companyID.Ref(), in.Account.Name),
		s.lane, companyID, in, lang)
	if until, deferred := ai.DeferredUntil(err); deferred {
		if deferErr := s.deferRead(ctx, h, until, deferralReason(err)); deferErr != nil {
			return errors.Join(err, deferErr)
		}
		return err
	}
	out := outcome{
		Status: StatusDone, Fingerprint: fingerprint, GeneratedBy: by, Findings: findings,
		ReadExchanges: len(in.Messages), ReadDeals: len(in.Account.OpenDeals),
	}
	// Every case below is the DEPLOYMENT falling short of the read it was asked
	// for, and each has a repair behind it. An account with no exchange this
	// reader may read is deliberately NOT among them: that read covered
	// everything it was ever going to cover, so nothing was lost — `read` says
	// nought exchanges and `generated_by` says the rules wrote the advice,
	// which is the whole of what happened. Degrading it raised a fault on the
	// agent rail for every freshly added company, amber held on the orb until
	// somebody acknowledged it, over an account behaving exactly as a new
	// account does; an ambient warning that is on for the ordinary case is one
	// nobody reads.
	var lane *LaneError
	switch {
	case errors.As(err, &lane):
		// The reader sees the floor and why; the cause is for whoever runs
		// the lane, and the log is where they look.
		s.log.Warn("account scan: the lane did not answer usably", "scan_id", claimed.ID, "err", lane.Cause)
		out.Status, out.DegradeReason = StatusDegraded, said.Say(scanWords.Invalid)
	case err != nil:
		// The row is claimed: left running it would be served as a read in
		// flight for as long as it sat there. It closes with the reason the
		// reader can act on, and the cause goes back to the carrier.
		return errors.Join(err, s.fail(ctx, h, said.Say(scanWords.Failed)))
	case s.lane == nil:
		out.Status, out.DegradeReason = StatusDegraded, said.Say(scanWords.NoModel)
	}
	return database.WithTx(ctx, s.pool, func(tx pgx.Tx) error {
		return settle(ctx, tx, h.ID, &h.ClaimedAt, out)
	})
}

// RaisesForCaller answers the dismissal endpoint: whether the calling
// reader's stored scan carries this fingerprint. The rules' rows are the
// 360's to recognise; only the model's are asked of here.
func (s *Service) RaisesForCaller(ctx context.Context, tx pgx.Tx, companyID ids.CompanyID, fingerprint string) (bool, error) {
	userID, err := s.caller(ctx)
	if err != nil {
		return false, err
	}
	r, found, err := load(ctx, tx, userID, companyID)
	if err != nil || !found {
		return false, err
	}
	for _, finding := range r.Findings {
		if finding.Fingerprint == fingerprint {
			return true, nil
		}
	}
	return false, nil
}

// assemble reads the input as the caller: the composite read, then the
// message words, and the fingerprint over both.
func (s *Service) assemble(ctx context.Context, companyID ids.CompanyID, language string) (Input, string, error) {
	view, err := s.view.AssembleScoped(systemtext.WithLocale(ctx, textlang.Lang(language)), companyID, company360.AssembleOptions{})
	if err != nil {
		return Input{}, "", err
	}
	in := Input{Account: companybrief.FromView(view).WordedIn(language)}
	err = database.WithTx(ctx, s.pool, func(tx pgx.Tx) error {
		words, err := readWords(ctx, tx, companyID, s.now().UTC())
		if errors.Is(err, apperrors.ErrPermissionDenied) {
			// No activity grant: the account is read from its records alone,
			// and with nothing to quote the model is not asked.
			return nil
		}
		in.Messages = words
		if err != nil {
			return err
		}
		in.Partner, in.NoDealAdvice, err = partnerStanding(ctx, tx, companyID)
		return err
	})
	if err != nil {
		return Input{}, "", err
	}
	fingerprint, err := Fingerprint(in, s.routingVersion(), language)
	if err != nil {
		return Input{}, "", err
	}
	return in, fingerprint, nil
}

// caller is the human the scan belongs to, asking for it themselves or
// through their agent. Automatic work with no passport has the records.
func (s *Service) caller(ctx context.Context) (ids.UserID, error) {
	if err := auth.RequireHumanOrItsAgent(ctx); err != nil {
		return ids.UserID{}, err
	}
	p, ok := principal.Actor(ctx)
	if !ok || p.UserID == (ids.UUID{}) {
		return ids.UserID{}, fmt.Errorf("the account scan is per-user and this call carries no user: %w",
			apperrors.ErrPermissionDenied)
	}
	return ids.From[ids.UserKind](p.UserID), nil
}

// load is the reader's row, or nil for a reader who has never asked, behind
// the account's own visibility gate.
func (s *Service) load(ctx context.Context, userID ids.UserID, companyID ids.CompanyID) (*row, error) {
	var stored *row
	err := database.WithTx(ctx, s.pool, func(tx pgx.Tx) error {
		if err := auth.EnsureVisible(ctx, tx, "company", companyID.UUID); err != nil {
			return err
		}
		r, found, err := load(ctx, tx, userID, companyID)
		if found {
			stored = &r
		}
		return err
	})
	return stored, err
}

func (s *Service) claim(ctx context.Context, scanID ids.UUID) (row, bool, error) {
	var r row
	var ok bool
	err := database.WithTx(ctx, s.pool, func(tx pgx.Tx) error {
		var err error
		r, ok, err = begin(ctx, tx, scanID)
		return err
	})
	return r, ok, err
}

func (s *Service) deferRead(ctx context.Context, h held, next time.Time, reason string) error {
	return database.WithTx(ctx, s.pool, func(tx pgx.Tx) error {
		return deferRead(ctx, tx, h, next, reason)
	})
}

// deferralReason is the degrade_reason a deferred read carries: budget recovery
// selects on the first, so the second must stay out of its reach.
func deferralReason(cause error) string {
	if errors.Is(cause, ai.ErrProviderDown) {
		return "provider_deferred"
	}
	return "budget_deferred"
}

// fail closes a claimed row. It writes under a context that outlives the
// read's own cancellation, bounded so a dead database cannot hold the worker:
// the one failure a cancelled read must still record is that it was
// cancelled, and the row's update and the rail's announcement both ride it.
func (s *Service) fail(ctx context.Context, h held, reason string) error {
	recordCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), failWriteTimeout)
	defer cancel()
	return database.WithTx(recordCtx, s.pool, func(tx pgx.Tx) error {
		return fail(recordCtx, tx, h, reason)
	})
}

// failWriteTimeout bounds the write that closes a failed read. Nobody is
// waiting on it — the reader sees the row's state whenever they next look —
// so it is the worker's slot that the ceiling protects: long enough for a
// healthy database, short enough that a dead one does not keep the slot.
const failWriteTimeout = 5 * time.Second

// partnerStanding reads whether the account runs a live partner programme,
// and whether deal advice is withheld. A reader without the partner grant
// cannot rule a programme out, so deal advice is withheld without naming one.
func partnerStanding(ctx context.Context, tx pgx.Tx, companyID ids.CompanyID) (partner, noDealAdvice bool, err error) {
	live, err := contacts.LivePartnerCompaniesBatch(ctx, tx, []ids.CompanyID{companyID})
	if errors.Is(err, apperrors.ErrPermissionDenied) {
		return false, true, nil
	}
	if err != nil {
		return false, false, err
	}
	return live[companyID], live[companyID], nil
}
