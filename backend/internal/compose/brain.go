// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

// The model path, assembled over the ai module's tiered router so every
// model consumer — the Surface-B runner, the retrieval embed lane, the
// cold-start read-back — rides routing policy, the budget guardrail,
// metering and secret-stripping through ONE router. Consumers only ever
// see the narrow Brain seam.

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/margince/margince/backend/internal/modules/agents/runner"
	"github.com/margince/margince/backend/internal/modules/ai"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/modules/search"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/ports/decision"
	"github.com/margince/margince/backend/internal/shared/ports/model"
)

// completer is the 2-return completion seam the direct-call lanes
// (cold-start read-back, site extraction, brief re-rank, offer drafting)
// consume: they call the model once and use only its Response, never the
// runner's per-step Meta. Both routerBrain and the offline *ai.FakeClient
// satisfy it, so the fake path needs no adapter on these lanes. Only the
// Surface-B runner lane (AgentLoop) needs runner.Brain's Meta return.
type completer interface {
	Complete(ctx context.Context, req model.Request) (model.Response, error)
}

// ModelPath is the wired model surface one process role hands around.
// Each lane is the same router under a task label, so the routing setting
// decides the tier per workload. Every lane draws on the seat-derived
// monthly budget. A lane is named for the ai.Task it rides, so the wiring
// reads in the contract's vocabulary.
type ModelPath struct {
	// router is the assembled model runtime behind every lane below. It is
	// held so a composition can bind what only IT knows — the per-Passport
	// cost counter (MCP-SESS-COST) is the first such thing, and it depends on
	// a Redis meter this constructor has no business receiving. Unexported:
	// the lanes are the ModelPath's surface, and a caller reaching past them
	// to route its own call would be a second model path.
	router *ai.Router

	HomeReview      runner.Brain
	AgentLoop       runner.Brain // the Surface-B reason-act loop (records served model identity)
	ColdStart       completer    // the website read-back extraction
	SiteExtract     completer    // the deep read's profile lane (one premium-first call)
	SiteFactExtract completer    // the deep read's page-parallel fact lane (fast tier)
	// SiteTriage decides what a mail domain's site IS before any company
	// is created from it. Its own task, not the profile lane's: it asks one
	// cheap question of one page to stop a crawl early, so it must not bill the
	// profile lane's premium-only ladder for it.
	SiteTriage completer
	// AccountScan reads one account for one reader and says what needs a
	// contact, quoting the exchanges it read (companyscan).
	AccountScan  completer
	RateExtract  completer // the FX refresh rates-page extraction lane
	BriefRanking completer // the Morning-Brief L2 re-order (B-E05.2)
	// Summarize serves both of the company view's grounded-prose sites: the
	// standing account brief and the prepared "Ask Margince" questions. Both
	// degrade to a deterministic floor, so a role without this lane still
	// answers — just not in written prose.
	Summarize completer
	// DealHealth serves the deal card's next_move site: one concrete task
	// proposed from the deal's own timeline. Its floor is the generic "agree
	// the next step" task, so a role without this lane still answers the card.
	DealHealth completer
	// CorpusAsk writes the prose for one bounded document corpus asked in free
	// text. Its floor is the retrieved passages themselves, quoted with their
	// citations and no summary over them — which is a genuinely useful answer
	// rather than a degraded one, because the grounded part of a grounded
	// answer was never the prose.
	CorpusAsk completer
	// GrowthFit judges how well one company fits what we sell. It is the only
	// company-view lane whose absence changes the ANSWER rather than the prose:
	// its floor abstains, because grading is not a restatement of recorded
	// values (DOSS-PARAM-7).
	GrowthFit       completer
	DraftReply      completer                   // activity-anchored email reply drafting
	Rewrite         completer                   // the rewrite verbs over a rep's own words, premium first
	ExtensionTasks  func(ai.Task) extensionLane // one task a unit declared in api/ai-tasks.yaml, for Runtime.Models
	ChatSummary     completer                   // judges and summarises a linked chat channel's talk
	ChatTaskReading completer                   // reads a filed chat screenshot against its record's open tasks
	OfferDraft      completer                   // the offer regenerate-from-signal drafting call
	// CaptureClassify is the §2.8 batched mail-label lane (ADR-0063) —
	// the highest-volume, cheapest task, routed L-S with the C-C solo
	// re-ask riding the same ladder.
	CaptureClassify completer
	MailAssessment  completer
	// OwedVerdict judges whether an unanswered message asks its recipient side
	// for anything: asks_us | informs_us, floor 0.7, below-floor leaves the
	// message UNJUDGED rather than guessing. A separate task from
	// CaptureClassify because it answers a different question about a different
	// population — classify labels captured mail by what it is ABOUT, this reads
	// only what survives the waiting queue and asks what the message wants.
	OwedVerdict completer
	// RequestSettlement asks the SECOND question about a request the owed lane
	// recognised: once we have written back, did our own words settle it —
	// settled | still_owed | unsure, floor 0.7, below-floor recorded as unsure
	// so the request stays owed exactly as it was. A separate task from
	// OwedVerdict because it reads a CONVERSATION rather than a message, and
	// only ever runs on threads the workspace has already answered.
	RequestSettlement completer
	// DealVerdict reads one open deal's evidence at night and proposes a new
	// close date, amount or win probability.
	DealVerdict completer
	// TagSuggest reads captured items against the workspace's suggestible tags
	// and names the ones each item shows interest in. Without it the tag scout
	// matches description phrases.
	TagSuggest completer
	// CaptureCounterpartyVerdict is the ADR-0072/A118 creation gate for the
	// ambiguous first-time sender: real | noise, floor 0.7, below-floor
	// abstains to unsure. A separate task from CaptureClassify on purpose —
	// classify labels a known contact's mail for attention, this decides
	// whether a stranger becomes a record at all.
	CaptureCounterpartyVerdict completer
	// Separate from sender classification: a known mailbox can still hold a private thread.
	CaptureConfidentialityVerdict completer
	// SignalExtract is the SIG-F-3 lane that reads the material events out of
	// a settled conversation. It is a separate task from CaptureClassify
	// because it answers a different question at a different price: classify
	// routes attention over a whole backlog, this reads one conversation
	// closely enough to say what was decided in it.
	SignalExtract completer
	// WeeklyReview turns a week's own counts and deal lines into the sentence
	// a colleague would say about them. It ADDS nothing: every fact it may
	// state is already in the deterministic review beside it, which is exactly
	// what makes the lane safe to lose — a rep with no lane reads the same
	// counts and the same lines, and the screen says the sentence is missing
	// rather than pretending the week was unremarkable.
	WeeklyReview completer
	// WeeklyLearnings says what a week TAUGHT, which is not what the sentence
	// above it says. A narrative describes a week the reader can already see,
	// so losing the lane costs a remark; a learning is a claim about cause the
	// reader cannot check, so losing this one costs advice they would have
	// acted on. That is why the two are separate lanes and why this one refuses
	// where the other shrugs: every learning cites rows from the week, and a
	// reply citing anything else is refused whole.
	WeeklyLearnings completer
	// TranscriptPropose is the S-E04.3 lane that reads a meeting transcript
	// for the next steps it states. Separate from SignalExtract because the
	// citable unit differs: that site cites the message an event was stated
	// in, this one cites the transcript LINES, which is what makes a proposal
	// checkable against the text on screen.
	TranscriptPropose completer
	// StageEvidenceExtract is the lane that reads a deal's stage exit criteria
	// against what was actually said. Separate from TranscriptPropose because
	// the question differs: that site asks what somebody promised to DO, this
	// one asks whether a named criterion is settled — and its reply names a
	// criterion and never a stage, so what follows from a settled criterion
	// stays the policy function's call rather than a reader's.
	StageEvidenceExtract completer
	// DocumentExtract is the RD-WIRE-N-1 lane that reads one attached document
	// for the deal facts it states. It is the only lane whose input may be
	// BYTES rather than prose, which is why it is typed as a documentCompleter:
	// it has to be able to ask what its binding can carry before it sends any.
	DocumentExtract documentCompleter
	// Enrich is the §2.9 evidence-or-omit signature field extraction lane.
	Enrich completer
	// ProposeRoles reads a deal's buying roles out of what its contacts wrote.
	// The one lane in this struct with NO floor behind it: every other absent
	// lane degrades to a deterministic answer, and a buying role has none —
	// the only thing left to read it from would be the job title, which is the
	// inference the contract forbids. So its endpoint declares 501 instead.
	ProposeRoles completer
	// NlSearch reads a list described in plain words into filter clauses. No
	// floor: a sentence has no deterministic reading, so its endpoint answers
	// 409 without a lane rather than guessing one.
	NlSearch completer
	// ReaderRendering shows one activity in its reader's language. No floor:
	// without it the endpoint answers 409 rather than the original unchanged.
	ReaderRendering completer
	// ReportInterpret writes the Sales review's assessment over measured
	// figures. Its floor is the page's own deterministic summary, so a role
	// without this lane still answers the panel.
	ReportInterpret completer
	// ReportSetup reads a description into an initiative or a custom report
	// proposal. It has no floor: without it the drawers hide the ask.
	ReportSetup completer
	// VoiceBuild is the durable Voice DNA build lane: the builder pass and
	// its evaluation drafts ride the same task label and budget.
	VoiceBuild completer
	Embedder   search.Embedder // the retrieval embed lane — the router itself, not a task lane
	// InvalidateCache drops one workspace's cached completions. The data reset
	// calls it: a cached answer keyed by a workspace that was just wiped would
	// otherwise be served against the reseeded install for the rest of the
	// TTL. Nil in a role that built no router.
	InvalidateCache func(ids.WorkspaceID)
}

// SetCompanyContextEnabled applies the operator's ordered task-rollout stage
// to every lane sharing this path. Task policy remains exhaustive even while
// injection is disabled.
func (m *ModelPath) SetCompanyContextEnabled(enabled bool) {
	if m == nil {
		return
	}
	if brain, ok := m.AgentLoop.(agentBrain); ok && brain.companyContext != nil {
		brain.companyContext.enabled = enabled
	}
}

// WithAgentTokenSpend binds the per-Passport share of the workspace AI budget
// (MCP-SESS-COST) that every served model call is charged against, and answers
// the same path for chaining. A ModelPath without one meters the workspace and
// nothing else, which is correct for every role that serves no inbound agent.
// RoutingVersion identifies the binding the lanes currently ride, read live
// from the router so a role that rebinds at runtime reports the new one.
// Empty for a path with no router — the offline fake, or no model at all.
func (m ModelPath) RoutingVersion() string {
	if m.router == nil {
		return ""
	}
	return m.router.RoutingVersion()
}

// Bound reports whether the lanes serve a binding; a path with no router does.
func (m ModelPath) Bound() bool { return m.router == nil || m.router.Bound() }

func (m ModelPath) WithAgentTokenSpend(spend ai.AgentTokenSpender) ModelPath {
	if m.router != nil {
		m.router.WithAgentTokenSpend(spend)
	}
	return m
}

// UnservableBindingError marks the half of NewModelPath's failures that a
// DIFFERENT binding could fix: the routing config names a provider this process
// cannot call, usually because its credential is absent.
//
// It exists so a caller offering a fallback can tell the two halves apart. The
// other half is a database fault from the embed marker, which no fallback
// repairs — falling back on it launches a process whose marker is unestablished
// and reports a storage outage as a missing key, sending the operator to look
// at the wrong thing. Both boot loops (cmd/api, cmd/worker) fall back on this
// type alone.
type UnservableBindingError struct{ Cause error }

func (e *UnservableBindingError) Error() string { return e.Cause.Error() }
func (e *UnservableBindingError) Unwrap() error { return e.Cause }

// NewModelPath builds the production model path from a validated
// routing config. capturePayloads and log ride straight into the
// router's ai_call tracing (ai.NewRouter) — the deployment's
// AI.CapturePayloads posture and the process logger, never a stand-in.
func NewModelPath(ctx context.Context, cfg ai.RoutingConfig, pool *pgxpool.Pool, capturePayloads bool, log *slog.Logger) (ModelPath, error) {
	meter, calls := ai.NewMeter(InstallationDB(pool)).WithLogger(log), ai.NewCallMeter(InstallationDB(pool)).WithLogger(log)
	// No binding yet still gets a Router; the watcher binds it when one is saved.
	var router *ai.Router
	if cfg.Unconfigured() {
		router = ai.NewUnboundRouter(meter, NewSeatBudget(pool), calls, capturePayloads, log)
	} else {
		var err error
		if router, err = ai.NewRouter(cfg, meter, NewSeatBudget(pool), calls, capturePayloads, log); err != nil { //nolint:contextcheck // the provider tracker's drain goroutine owns its own deadline
			return ModelPath{}, &UnservableBindingError{Cause: err}
		}
	}
	router.WithSubjectRestrictions(subjectRestrictions{pool: pool})
	if err := seedEmbedBinding(ctx, search.NewStore(InstallationDB(pool)), router, log); err != nil {
		return ModelPath{}, err
	}
	provider := newCompanyContextProvider(contacts.NewStore(InstallationDB(pool)))
	provider.instructions = ai.NewInstructionStore(InstallationDB(pool))
	return modelPathForRouter(router, provider, calls), nil
}

// seedEmbedBinding plants search's embed_store_binding marker (Task 9's
// Store.SeedBinding) at the router's configured embed identity — both
// process roles (api, worker) construct a ModelPath, so this runs on
// every boot, and SeedBinding's ON CONFLICT DO NOTHING makes that
// idempotent rather than a race.
//
// An unbound embed lane (EmbedIdentity() == "") is a legitimate
// AI-unconfigured deployment shape (--ai-fake or any routing config that
// never bound an embeddings model) — there is no live identity to plant,
// so this is a no-op, never an error.
//
// A genuine store failure (SeedBinding or PopulatedIdentity) is a real DB
// fault surfacing right after the pool connected — it aborts boot through
// NewModelPath rather than launching a process whose embed marker is
// unestablished or unverified.
//
// A store already populated under a DIFFERENT identity is NOT a fault: it
// means an operator changed the embed binding since the marker was last
// seeded. The store still serves reads correctly under its existing
// populated identity (the N+1 read path tolerates a stale binding);
// reindexing onto the new one is a deliberate ops action, not something
// boot should force. So that case logs LOUDLY at error level — an admin
// must see it — and construction still succeeds.
func seedEmbedBinding(ctx context.Context, store *search.Store, router *ai.Router, log *slog.Logger) error {
	if log == nil {
		log = slog.Default()
	}
	identity, _ := router.EmbedIdentity()
	if identity == "" {
		return nil
	}
	if err := store.SeedBinding(ctx, identity); err != nil {
		return fmt.Errorf("seeding embed binding marker: %w", err)
	}
	populated, _, _, err := store.PopulatedIdentity(ctx)
	if err != nil {
		return fmt.Errorf("reading embed binding marker: %w", err)
	}
	if populated != identity {
		log.Error("embed binding changed", "configured", identity, "populated", populated)
	}
	return nil
}

// NewLocalModelPath builds a ModelPath over the DB-less local router
// (ai.NewLocalRouter) instead of NewModelPath's Postgres-backed one —
// the same lane set, wired the same way, for a caller with no pool (the
// compose integration suites' offline fixtures, which need the named
// ModelPath lanes rather than a bare *ai.Router). The aicert lane's
// candidate/judge routers go through NewLocalRouterForCert instead —
// they drive an arbitrary corpus task, including the judge-only
// cert_judge, so they need the router itself, not one of ModelPath's
// fixed named completers. opts ride straight through to NewLocalRouter,
// so a caller wires a call recorder, disables the result cache, or pins
// a static budget exactly as it would calling the router constructor
// directly.
func NewLocalModelPath(cfg ai.RoutingConfig, opts ...ai.LocalOption) (ModelPath, error) {
	// First, so a caller's own check replaces it: every lane still has to
	// declare its subjects, as it does in production.
	opts = append([]ai.LocalOption{ai.WithRestrictionCheck(ai.NoRestrictionData{})}, opts...)
	router, err := ai.NewLocalRouter(cfg, opts...)
	if err != nil {
		return ModelPath{}, err
	}
	return modelPathForRouter(router, newCompanyContextProvider(nil), nil), nil
}

func modelPathForRouter(router *ai.Router, companyContext *companyContextProvider, calls *ai.CallMeter) ModelPath {
	brain := func(task ai.Task) routerBrain {
		return routerBrain{router: router, task: task, companyContext: companyContext}
	}
	return ModelPath{
		router:                        router,
		AgentLoop:                     agentBrain{router: router, companyContext: companyContext, task: ai.TaskAgentLoop},
		HomeReview:                    agentBrain{router: router, companyContext: companyContext, task: ai.TaskHomeReview, calls: calls},
		ColdStart:                     brain(ai.TaskColdStart),
		SiteExtract:                   brain(ai.TaskSiteExtract),
		SiteFactExtract:               brain(ai.TaskSiteFactExtract),
		SiteTriage:                    brain(ai.TaskSiteTriage),
		RateExtract:                   brain(ai.TaskRateExtract),
		BriefRanking:                  brain(ai.TaskBriefRanking),
		Summarize:                     brain(ai.TaskSummarize),
		DealHealth:                    brain(ai.TaskDealHealth),
		AccountScan:                   brain(ai.TaskAccountScan),
		ProposeRoles:                  brain(ai.TaskProposeRoles),
		NlSearch:                      brain(ai.TaskNlSearch),
		ReaderRendering:               brain(ai.TaskReaderRendering),
		ReportInterpret:               brain(ai.TaskReportInterpret),
		ReportSetup:                   brain(ai.TaskReportSetup),
		CorpusAsk:                     brain(ai.TaskCorpusAsk),
		GrowthFit:                     brain(ai.TaskGrowthFit),
		DraftReply:                    brain(ai.TaskDraftReply),
		Rewrite:                       brain(ai.TaskRewrite),
		ExtensionTasks:                func(task ai.Task) extensionLane { return brain(task) },
		ChatSummary:                   brain(ai.TaskChatSummary),
		ChatTaskReading:               brain(ai.TaskChatTaskReading),
		OfferDraft:                    brain(ai.TaskOfferDraft),
		MailAssessment:                brain(ai.TaskMailAssessment),
		CaptureClassify:               brain(ai.TaskCaptureClassify),
		OwedVerdict:                   brain(ai.TaskOwedVerdict),
		RequestSettlement:             brain(ai.TaskRequestSettlement),
		DealVerdict:                   brain(ai.TaskDealVerdict),
		TagSuggest:                    brain(ai.TaskTagSuggest),
		CaptureCounterpartyVerdict:    brain(ai.TaskCaptureCounterpartyVerdict),
		CaptureConfidentialityVerdict: brain(ai.TaskCaptureConfidentialityVerdict),
		SignalExtract:                 brain(ai.TaskSignalExtract),
		WeeklyReview:                  brain(ai.TaskWeeklyReview),
		WeeklyLearnings:               brain(ai.TaskWeeklyLearnings),
		TranscriptPropose:             brain(ai.TaskTranscriptPropose),
		StageEvidenceExtract:          brain(ai.TaskStageEvidenceExtract),
		DocumentExtract:               brain(ai.TaskDocumentExtract),
		Enrich:                        brain(ai.TaskEnrich),
		VoiceBuild:                    brain(ai.TaskVoiceBuild),
		Embedder:                      router,
		InvalidateCache:               router.Invalidate,
	}
}

// NewLocalRouterForCert builds the DB-less local router the aicert
// certification lane (compose/aicert) drives directly. ModelPath's own
// lanes (ColdStart, SiteExtract, ...) are fixed, named workloads; the
// cert lane must complete an arbitrary corpus task — any ai.Task,
// including the judge-only cert_judge — on two independently
// configured routers (the candidate, optionally MODEL=-overridden on
// just its own task's ladder; the judge, always the unmodified config),
// so it needs the router itself, not one of ModelPath's named
// completers. This thin passthrough exists so the raw ai.NewLocalRouter
// construction stays inside this file — the one seam
// arch_test.go's TestNoModelClientOutsideTheGate enforces — rather than
// aicert becoming a second, ungated construction site.
func NewLocalRouterForCert(cfg ai.RoutingConfig, opts ...ai.LocalOption) (*ai.Router, error) {
	return ai.NewLocalRouter(cfg, append([]ai.LocalOption{ai.WithoutInteractiveLimits()}, opts...)...)
}

// Router exposes the model path's underlying router — the same one every model
// lane rides — so the ADR-0068 cost pre-flight can price observed history at the
// exact tier bindings that will serve it (via the router's BoundLadder /
// CurrentModelForTier resolvers). Nil when no router backs this path (a nil-AgentLoop
// ModelPath), so a caller wires no priced estimate rather than pricing against an
// absent ladder.
func (m ModelPath) Router() *ai.Router {
	if r, ok := m.AgentLoop.(agentBrain); ok {
		return r.router
	}
	return nil
}

// routerBrain adapts the tiered router into the 2-return completer seam
// the direct-call lanes use, under a fixed task label.
type routerBrain struct {
	router         *ai.Router
	task           ai.Task
	companyContext *companyContextProvider
}

func (b routerBrain) PromptWindow() int { return b.router.PromptWindow(b.task) }

// AttachmentMIMEs answers what a caller may hand this lane as a document part:
// what every bound rung of the task's ladder declares it carries. A lane whose
// task is never handed one simply never asks.
func (b routerBrain) AttachmentMIMEs() []string { return b.router.AttachmentMIMEs(b.task) }

// AttachmentMIMEsFor is AttachmentMIMEs for a call made under ctx, whose tier
// pin narrows the rungs that may serve it.
func (b routerBrain) AttachmentMIMEsFor(ctx context.Context) []string {
	return b.router.AttachmentMIMEsFor(ctx, b.task)
}

// extensionLane is the lane a unit's declared task reaches: a completer that
// says what it carries for the call in hand.
type extensionLane interface {
	completer
	AttachmentMIMEsFor(ctx context.Context) []string
}

func (b routerBrain) Complete(ctx context.Context, req model.Request) (model.Response, error) {
	prepared, err := prepareOrAnnounce(ctx, b.router, b.companyContext, b.task, req)
	if err != nil {
		return model.Response{}, err
	}
	resp, _, err := b.router.Complete(ctx, b.task, prepared)
	return resp, err
}

// prepareOrAnnounce is the seams' shared preparation step: a
// preparation failure is a failure of work the user asked for, so it reaches
// the rail before the error reaches the caller — and a seam that prepares
// through this helper cannot forget the announce.
func prepareOrAnnounce(ctx context.Context, router *ai.Router, cc *companyContextProvider, task ai.Task, req model.Request) (model.Request, error) {
	prepared, err := cc.Prepare(ctx, task, req)
	if err == nil {
		prepared, err = cc.withOwnInstructions(ctx, task, prepared)
	}
	if err != nil {
		router.AnnounceRequestFailure(ctx, task, err)
		return model.Request{}, err
	}
	return prepared, nil
}

// CompleteValidated exposes the §5.2 structured-output pipeline
// (validate → retry with feedback → escalate a tier) on the lane's own
// task label.
func (b routerBrain) CompleteValidated(ctx context.Context, req model.Request, validate ai.Validator) (model.Response, error) {
	prepared, err := prepareOrAnnounce(ctx, b.router, b.companyContext, b.task, req)
	if err != nil {
		return model.Response{}, err
	}
	resp, _, err := b.router.CompleteStructured(ctx, b.task, prepared, validate)
	return resp, err
}

// CompleteDecided serves a decision site on the lane's own task: the decision
// model first and the ladder after, as one logical call. The ladder's request is
// prepared exactly as Complete prepares it, so a decision that falls back sends
// the same prompt a lane without the decision form would have sent.
func (b routerBrain) CompleteDecided(ctx context.Context, site string, dreq decision.Request,
	req model.Request, validate ai.Validator, gate ai.DecisionGate,
) (ai.DecideOutcome, error) {
	prepared, err := prepareOrAnnounce(ctx, b.router, b.companyContext, b.task, req)
	if err != nil {
		return ai.DecideOutcome{}, err
	}
	out, _, err := b.router.Decide(ctx, b.task, site, dreq, prepared, validate, gate)
	return out, err
}

func (b routerBrain) DecideMail(ctx context.Context, site string, q decision.Request, subjects *model.Subjects) (decision.Response, error) {
	return b.router.DecideMail(ctx, b.task, site, q, subjects)
}
