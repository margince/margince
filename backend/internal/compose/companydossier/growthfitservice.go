// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package companydossier

// Serving one reader's growth fit: read the company's facts as the caller, ask
// whether this workspace has confirmed its own offering, and run both through
// DOSS-FORM-2.
//
// The two reads are deliberately different in kind. The company's facts are
// row-scoped and become citable evidence; our own offering arrives as a
// confirmation flag and a digest, never as text, because a fit derived from
// what WE sell is an assessment about them and must still cite THEIR records
// (DOSS-AC-6).

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/margince/margince/backend/internal/compose/briefevidence"
	"github.com/margince/margince/backend/internal/compose/claims"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	companiesapi "github.com/margince/margince/backend/internal/contracts/companies"
	"github.com/margince/margince/backend/internal/modules/ai"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/generatedsummary"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/langcopy"
	"github.com/margince/margince/backend/internal/shared/kernel/promptfence"
	"github.com/margince/margince/backend/internal/shared/kernel/textlang"
)

// growthFitAssemblyVersion identifies the assembly RULES in the fingerprint —
// the required inputs and the abstention floor, which are Go code and so the
// half a digest cannot reach. Bumping it invalidates every cached assessment,
// which is the point: yesterday's bands must not be served beside today's
// (DOSS-AC-14).
const growthFitAssemblyVersion = "growth-fit-assembly-v4"

// growthFitPromptVersion is DERIVED from the prompt as it is SENT — boundary
// rule included — so editing that wording bumps it whether or not anybody
// remembers to.
//
// Its own digest rather than the dossier's: the two surfaces keep separate
// fingerprints, and folding both prompts into one would rewrite every cached
// dossier whenever the growth-fit wording moved, and every cached assessment
// whenever the dossier's did.
//
// Digested at ONE fixed language rather than the installation's, the same way
// dealstatus does it. The language rides the fingerprint as its own component,
// so folding it in here would say the same thing twice — and this is a
// package-level var computed at init, where no installation's setting is
// readable at all. What it has to capture is the WORDING, which English
// captures completely: a reword moves the digest whichever language the prompt
// is later asked for.
var growthFitPromptVersion = ai.PromptDigest(func(fence promptfence.Fence) string {
	return growthFitSystemFor(fence, string(textlang.English))
})

// growthFitStoredVersion is the payload SHAPE this build writes and can read.
// A payload of an older version lacks a part the card draws (sub-scores, input
// codes, the offering, the per-input states), so it is assessed again.
const growthFitStoredVersion = 5

// GrowthFitService assembles and caches one company's growth fit per reader.
type GrowthFitService struct {
	pool  *pgxpool.Pool
	facts Facts
	self  SelfOffering
	lane  Completer
	now   func() time.Time
	// routingVersion names the model binding in the fingerprint. It is read per
	// request, so a rebind invalidates the assessments an unwired model wrote.
	routingVersion func() string
	// emailRows opens the messages the assessment cites. Held rather than read
	// inline because the assessment is CACHED: a summary is assembled out of
	// one reader's own grants, so it is attached on the way out and never to
	// the row that gets saved.
	emailRows briefevidence.Reader
}

// WithEmailSummaries binds the reader that opens a cited message.
func (s *GrowthFitService) WithEmailSummaries(reader briefevidence.Reader) *GrowthFitService {
	s.emailRows = reader
	return s
}

// enrich attaches the canonical email row behind every citation in a finished
// assessment, in one read, after any save.
//
// Five lists cite records — the four prose lanes and the sub-scores, whose
// evidence is on the same footing as any other claim's.
func (s *GrowthFitService) enrich(ctx context.Context, out companiesapi.CompanyGrowthFit) (companiesapi.CompanyGrowthFit, error) {
	var targets []briefevidence.Target
	for _, lane := range []*[]commonapi.CompanyBriefSentence{
		out.PositiveFactors, out.NegativeFactors, out.Objections, out.Whitespace,
	} {
		if lane != nil {
			targets = append(targets, briefevidence.FromSentences(*lane)...)
		}
	}
	if out.SubScores != nil {
		scores := *out.SubScores
		for i := range scores {
			if scores[i].Evidence != nil {
				targets = append(targets, briefevidence.FromEvidence(*scores[i].Evidence)...)
			}
		}
	}
	if err := briefevidence.Attach(ctx, s.emailRows, targets); err != nil {
		return companiesapi.CompanyGrowthFit{}, err
	}
	return out, nil
}

// NewGrowthFitService binds the assessment to its reads; compose constructs it
// once per process role. A nil lane is the no-model deployment, which serves
// the deterministic floor and says so.
func NewGrowthFitService(pool *pgxpool.Pool, facts Facts, self SelfOffering,
	lane Completer, routingVersion func() string, now func() time.Time,
) *GrowthFitService {
	if now == nil {
		now = time.Now
	}
	if routingVersion == nil {
		routingVersion = func() string { return "" }
	}
	return &GrowthFitService{
		pool: pool, facts: facts, self: self, lane: lane,
		now: now, routingVersion: routingVersion,
	}
}

// storedGrowthFit is the cached envelope.
//
// An abstention carries no claims, and the wire fields for them stay ABSENT
// rather than empty: an empty "what argues for this company" list beside
// "not enough evidence" would read as a finding that nothing does, which is the
// opposite of what an abstention means.
type storedGrowthFit struct {
	Fingerprint  string                         `json:"fingerprint"`
	Version      int                            `json:"version"`
	GeneratedAt  time.Time                      `json:"generated_at"`
	GeneratedBy  string                         `json:"generated_by"`
	Band         string                         `json:"band"`
	CappedReason string                         `json:"capped_reason"`
	NextStep     companiesapi.GrowthFitNextStep `json:"next_step"`
	Completeness companiesapi.DataCompleteness  `json:"completeness"`
	Claims       GrowthFitClaims                `json:"claims"`
	// StaleAt is when the completeness figure above stops being true on the
	// clock alone. Zero means nothing it counted can age out.
	StaleAt time.Time `json:"stale_at"`
	// Offering names what the band was measured against.
	Offering storedOffering `json:"offering"`
}

type storedOffering struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	IsDefault bool   `json:"is_default"`
}

// read builds what the growth fit is assessed from and what that fingerprints
// as. The save runs it again, so both must derive the fingerprint the same way.
func (s *GrowthFitService) read(
	ctx context.Context, companyID ids.CompanyID, lang string,
) (Input, Offering, string, error) {
	in, err := BuildInput(ctx, s.facts, companyID)
	if err != nil {
		return Input{}, Offering{}, "", err
	}
	offering, err := s.self(ctx, in.AssessAgainst)
	if err != nil {
		return Input{}, Offering{}, "", err
	}
	fingerprint, err := growthFitFingerprint(in, s.routingVersion(), offering, lang)
	return in, offering, fingerprint, err
}

// Get serves the growth fit, re-assessing when the cache no longer describes
// the company's current facts or our own confirmation state.
func (s *GrowthFitService) Get(ctx context.Context, companyID ids.CompanyID, force bool) (companiesapi.CompanyGrowthFit, error) {
	var zero companiesapi.CompanyGrowthFit
	if err := auth.RequireHumanOrItsAgent(ctx); err != nil {
		return zero, err
	}
	userID, err := actingUser(ctx)
	if err != nil {
		return zero, err
	}
	// The gates that matter run HERE, in the caller's own reads: a company this
	// caller cannot read refuses before any cache is consulted, and the
	// completeness figure counts only records they could already fetch.
	if s.self == nil {
		// An unwired self-offering check is a deployment defect on a surface
		// whose whole premise is measuring them against us. It refuses — and
		// carries no sentinel, so it surfaces as a server fault — because
		// assuming confirmed would silently lift the DOSS-AC-13 cap and hand
		// every company a stronger band than the evidence supports.
		return zero, errors.New("the growth fit has no way to read this workspace's own offering")
	}
	lang := readerLanguage(ctx, s.pool)
	in, offering, fingerprint, err := s.read(ctx, companyID, lang)
	if err != nil {
		return zero, err
	}

	utc := func() time.Time { return s.now().UTC() }
	cached, found, err := s.cached(ctx, userID, companyID, fingerprint)
	if err != nil {
		return zero, err
	}
	if found && !force && cached.usable(fingerprint, utc()) {
		return s.enrich(ctx, cached.wire(companyID, companiesapi.AssemblyServedFromCache))
	}

	lane, withheld := ai.ReadLane(ctx, s.lane)
	assessed, by, laneFailed := WriteGrowthFit(ctx, lane, in, offering.Confirmed, utc, lang)
	if laneFailed && cached.mayStandIn(found, fingerprint, utc()) {
		// A lane that failed must not be able to DESTROY an assessment. The
		// degraded answer is an abstention, and writing it over a real band
		// would let one unreachable model call — or one reader looping the
		// refresh until the token budget is gone — flatten every cached
		// assessment in the workspace to "not enough evidence".
		//
		// The contract says as much for this endpoint: a refresh the budget
		// refuses returns the cached assembly with its age rather than an
		// error. Its `generated_at` is that age.
		return s.enrich(ctx, cached.wire(companyID, companiesapi.AssemblyServedFromCache))
	}
	written := storedGrowthFit{
		Fingerprint:  fingerprint,
		Version:      growthFitStoredVersion,
		GeneratedAt:  utc(),
		GeneratedBy:  string(by),
		Band:         string(assessed.Band),
		CappedReason: assessed.CappedReason,
		NextStep:     assessed.NextStep,
		Completeness: assessed.Completeness,
		Claims:       assessed.Claims,
		StaleAt:      assessed.StaleAt,
		Offering:     storedOffering{ID: offering.ID, Name: offering.Name, IsDefault: offering.IsDefault},
	}
	// A degraded answer is NOT cached. With no usable entry to fall back on the
	// abstention is the honest response to this request, but storing it under
	// the current fingerprint would make every later read a cache hit — so the
	// reader is told "try again in a few minutes" by a row that guarantees the
	// retry never happens. For a company held on human-entered values there is
	// no expiry either, so that would be permanent.
	if laneFailed || withheld {
		return s.enrich(ctx, written.wire(companyID, companiesapi.AssemblyServedFromGenerated))
	}
	standing := func(ctx context.Context) (string, error) {
		_, _, current, err := s.read(ctx, companyID, lang)
		return current, err
	}
	if err := s.save(ctx, userID, companyID, written, standing); err != nil {
		return zero, err
	}
	return s.enrich(ctx, written.wire(companyID, companiesapi.AssemblyServedFromGenerated))
}

// usable reports whether this build may still serve a cached entry.
//
// The fingerprint catches every change that arrives as a WRITE — a fact moves,
// the prompt changes, the lane is re-pointed. Ageing out is the one change that
// arrives with no write at all, so a fingerprint-only check would serve a band
// resting on evidence that has since gone stale, indefinitely.
func (g storedGrowthFit) usable(fingerprint string, now time.Time) bool {
	if g.Version != growthFitStoredVersion || g.Fingerprint != fingerprint {
		return false
	}
	return g.StaleAt.IsZero() || now.Before(g.StaleAt)
}

// mayStandIn reports whether a cached entry may be served in PLACE of an
// assessment the lane failed to produce.
//
// It is the same test the ordinary read applies, and that is the whole point:
// "a lane failed" is a reason to keep a good answer, never a reason to serve
// one that is out of date, written from facts that have since changed, or
// stored in a shape this build cannot read. Without the check, one reader
// exhausting the workspace's token budget would freeze every cached band in
// place — including bands written from values since corrected or erased.
func (g storedGrowthFit) mayStandIn(found bool, fingerprint string, now time.Time) bool {
	return found && g.usable(fingerprint, now)
}

// growthFitFingerprint covers everything that could change the assessment: the
// company's facts, the assembly rules, the model routing version and the
// offering. It covers the cap reason's words too, which a stored assessment
// carries. Confirming the offering moves the cap, editing it moves the fit, and
// its entity id re-keys a switch to identical text.
func growthFitFingerprint(in Input, routingVersion string, offering Offering, lang string) (string, error) {
	encoded, err := json.Marshal(in)
	if err != nil {
		return "", fmt.Errorf("fingerprint the growth-fit input: %w", err)
	}
	sum := sha256.Sum256(fmt.Appendf(nil, "%s\x00%s\x00%s\x00%t\x00%s\x00%s\x00%s\x00%s\x00%s",
		growthFitAssemblyVersion, growthFitPromptVersion, routingVersion,
		offering.Confirmed, offering.Fingerprint, in.AssessAgainst, lang,
		langcopy.For(lang).Say(unconfirmedOfferingCap), encoded))
	return hex.EncodeToString(sum[:]), nil
}

func (g storedGrowthFit) wire(companyID ids.CompanyID, from companiesapi.AssemblyServedFrom) companiesapi.CompanyGrowthFit {
	out := companiesapi.CompanyGrowthFit{
		CompanyId:        openapi_types.UUID(companyID.UUID),
		Band:             companiesapi.GrowthFitBand(g.Band),
		DataCompleteness: g.Completeness,
		GeneratedAt:      g.GeneratedAt,
		GeneratedBy:      commonapi.WrittenBy(g.GeneratedBy),
		ServedFrom:       &from,
	}
	// Both stay ABSENT rather than empty when nothing capped the band and
	// nothing is outstanding: an empty string would render as a reason and a
	// next step that say nothing, which reads as a finding rather than as none.
	if g.Offering.ID != "" {
		if id, err := ids.Parse(g.Offering.ID); err == nil {
			out.AssessedAgainst = &companiesapi.GrowthFitOffering{
				EntityId: openapi_types.UUID(id), DisplayName: g.Offering.Name, IsDefault: g.Offering.IsDefault,
			}
		}
	}
	if g.CappedReason != "" {
		out.BandCappedReason = &g.CappedReason
	}
	if g.NextStep != "" {
		out.NextStep = &g.NextStep
	}
	// Each list stays absent when it is empty, for the reason the envelope's
	// own comment gives: a rendered-but-empty "what argues against them" reads
	// as a finding of nothing rather than as nothing found.
	// The band taken apart (DOSS-AC-17). Absent rather than empty for the same
	// reason as the lists below — and `Assess` has already withheld them below
	// the abstention floor, so an empty slice here means the model offered none
	// that survived grounding, not that the account scored zero (DOSS-AC-18).
	if subs := wireSubScores(g.Claims.SubScores); len(subs) > 0 {
		out.SubScores = &subs
	}
	if factors := wireSentences(g.Claims.PositiveFactors); len(factors) > 0 {
		out.PositiveFactors = &factors
	}
	if factors := wireSentences(g.Claims.NegativeFactors); len(factors) > 0 {
		out.NegativeFactors = &factors
	}
	if space := wireSentences(g.Claims.Whitespace); len(space) > 0 {
		out.Whitespace = &space
	}
	if objections := wireSentences(g.Claims.Objections); len(objections) > 0 {
		out.Objections = &objections
	}
	if g.Claims.RecommendedAngle != nil {
		if angle := wireSentences([]claims.Sentence{*g.Claims.RecommendedAngle}); len(angle) == 1 {
			out.RecommendedAngle = &angle[0]
		}
	}
	return out
}

func (s *GrowthFitService) cached(
	ctx context.Context, userID ids.UserID, companyID ids.CompanyID, fingerprint string,
) (storedGrowthFit, bool, error) {
	row, found, err := generatedsummary.Read(ctx, s.pool, userID, generatedsummary.CompanyGrowthFit(companyID), fingerprint)
	if err != nil || !found {
		return storedGrowthFit{}, false, err
	}
	var out storedGrowthFit
	if err := json.Unmarshal(row.Payload, &out); err != nil {
		// A payload this build cannot read is a cache MISS, not a failure: the
		// assessment is derived content and re-running it costs one pass over
		// facts we already hold.
		//nolint:nilerr // an unreadable cache entry is a miss by design; the caller re-assesses
		return storedGrowthFit{}, false, nil
	}
	return out, true, nil
}

func (s *GrowthFitService) save(
	ctx context.Context, userID ids.UserID, companyID ids.CompanyID, fit storedGrowthFit,
	standing generatedsummary.Standing,
) error {
	payload, err := json.Marshal(fit)
	if err != nil {
		return fmt.Errorf("encode the growth-fit payload: %w", err)
	}
	return generatedsummary.Save(ctx, s.pool, userID, generatedsummary.CompanyGrowthFit(companyID),
		generatedsummary.Entry{
			Fingerprint: fit.Fingerprint,
			GeneratedAt: fit.GeneratedAt,
			GeneratedBy: fit.GeneratedBy,
			Payload:     payload,
		}, standing)
}
