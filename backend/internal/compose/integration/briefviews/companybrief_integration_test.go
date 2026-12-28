// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package briefviews

// The brief's cache, against a real database.
//
// Three things only a real read can prove:
//
//   - the cache HITS on an unchanged account, and misses the moment the
//     account changes — the whole reason the key is the input rather than the
//     company's row version;
//   - two readers of the same account get their own brief, because a brief
//     written from one reader's row scope is not true for another's;
//   - passportless work is refused, and an account the caller cannot read has no
//     brief rather than a refusal that confirms it exists.

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/compose/company360"
	"github.com/margince/margince/backend/internal/compose/companybrief"
	"github.com/margince/margince/backend/internal/compose/integration"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	companiesapi "github.com/margince/margince/backend/internal/contracts/companies"
	"github.com/margince/margince/backend/internal/modules/ai"
	"github.com/margince/margince/backend/internal/modules/ai/aitest"
	"github.com/margince/margince/backend/internal/modules/approvals"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/ports/model"
)

// briefClock is the brief's pinned instant, so generated_at is a fact the
// test can assert rather than a moving target. It is absolute rather than
// derived from time.Now(): a clock offset from the real one makes the test
// read the wall clock, and a far-future constant becomes a date that starts
// failing on its own.
//
// Nothing here asserts a window measured against it — the §4 strength window
// and the 60-day stall window are both duration comparisons, and the
// harness's own fixtures are written with the database's now(). A test that
// DOES assert either one sets its fixture timestamps explicitly, the way the
// visit-baseline suite does, rather than moving this clock to suit itself.
var briefClock = time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)

// countingLane records how many times the model was asked. The cache's whole
// job is to keep this number down, so counting it IS the assertion.
type countingLane struct {
	calls int
	reply string
	// names is each record id the reply cites, by the name the request shows
	// it beside, so the reply cites the ref the request showed.
	names map[string]string
}

func (l *countingLane) Complete(_ context.Context, req model.Request) (model.Response, error) {
	l.calls++
	return model.Response{Text: aitest.Cite(req, l.reply, l.names)}, nil
}

func briefService(e *integration.Env, lane companybrief.Completer, routingVersion string) *companybrief.Service {
	return briefServiceAt(e, lane, routingVersion, briefClock)
}

// briefServiceAt reads at the given instant. A brief reads no row dated after
// its clock, so a fixture whose rows are dated later needs a clock after them.
func briefServiceAt(e *integration.Env, lane companybrief.Completer, routingVersion string, now time.Time) *companybrief.Service {
	store := contacts.NewStore(e.DB())
	view := company360.NewService(e.Pool, store, e.Deals, e.Projects, approvals.NewService(e.DB()),
		func() time.Time { return now })
	// The same store serves both halves of the brief: the 360 for how the
	// account stands with us, its profile fields for what the company is.
	return companybrief.NewService(e.Pool, view, store, lane, func() string { return routingVersion },
		func() time.Time { return now })
}

var briefReaderPerms = principal.Permissions{
	RoleKeys: []string{"rep"},
	Objects: map[string]principal.ObjectGrant{
		"company":  {Read: true},
		"contact":  {Create: true, Read: true},
		"deal":     {Create: true, Read: true, Update: true},
		"activity": {Read: true},
		"pipeline": {Read: true},
		// The brief counts the contacts at the account, which it learns from
		// the employment edges; every seeded role holds this grant, and a
		// fixture without it would describe a brief no real reader gets.
		"relationship":          {Read: true},
		"installation_settings": {Read: true},
	},
	RowScope: principal.RowScopeAll,
}

func TestCompanyBriefCachesUntilTheAccountChanges(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	pipeline, stage, won := integration.DealFixture(t, e)
	company := ids.From[ids.CompanyKind](e.SeedCompany(t, "Acme", &e.Rep1))
	deal := e.SeedDeal(t, "Fleet retrofit", pipeline, stage, &e.Rep1)
	e.WsExec(t, `UPDATE deal SET company_id = $2 WHERE id = $1`, deal, company.UUID)

	reader := e.As(e.Rep1, nil, briefReaderPerms)
	lane := &countingLane{reply: `{"sections":[{"kind":"snapshot","sentences":[{"text":"One open deal.","nature":"fact","evidence":[{"entity_type":"company","entity_id":"` + company.String() + `"}]}]}]}`, names: map[string]string{company.String(): "Acme"}}
	svc := briefService(e, lane, "routing-1")

	first, err := svc.Get(reader, company, false)
	if err != nil {
		t.Fatalf("first brief: %v", err)
	}
	if lane.calls != 1 {
		t.Fatalf("model calls = %d after the first brief, want 1", lane.calls)
	}
	if first.GeneratedBy != "model" {
		t.Errorf("generated_by = %q, want model", first.GeneratedBy)
	}
	if !first.GeneratedAt.Equal(briefClock) {
		t.Errorf("generated_at = %v, want the pinned instant", first.GeneratedAt)
	}

	// Same account, unchanged: the cache answers and the model is not asked.
	if _, err := svc.Get(reader, company, false); err != nil {
		t.Fatalf("second brief: %v", err)
	}
	if lane.calls != 1 {
		t.Errorf("model calls = %d on an unchanged account, want the cache to answer", lane.calls)
	}

	// The deal closes, which touches no company row. That is exactly
	// why the key is the assembled input: a cache keyed on the company's row
	// version would keep serving a brief about a pipeline this account no
	// longer has. (A stage move WITHIN open is the same argument on a
	// smaller change; the unit test in companybrief covers that one, since it
	// needs no second open stage to exist.)
	if _, err := e.Deals.AdvanceDeal(e.Admin(), ids.From[ids.DealKind](deal),
		deals.AdvanceDealInput{ToStageID: won, WonWithoutContractReason: integration.WonByImport()}); err != nil {
		t.Fatalf("advancing the deal: %v", err)
	}
	if _, err := svc.Get(reader, company, false); err != nil {
		t.Fatalf("third brief: %v", err)
	}
	if lane.calls != 2 {
		t.Errorf("model calls = %d after the account changed, want a fresh brief", lane.calls)
	}
}

// The explicit refresh ignores a cache that still matches — the reader asked.
func TestCompanyBriefRefreshIgnoresAMatchingCache(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	company := ids.From[ids.CompanyKind](e.SeedCompany(t, "Acme", &e.Rep1))
	reader := e.As(e.Rep1, nil, briefReaderPerms)
	lane := &countingLane{reply: `{"sections":[{"kind":"snapshot","sentences":[{"text":"Nothing open.","nature":"fact","evidence":[{"entity_type":"company","entity_id":"` + company.String() + `"}]}]}]}`, names: map[string]string{company.String(): "Acme"}}
	svc := briefService(e, lane, "routing-1")

	if _, err := svc.Get(reader, company, false); err != nil {
		t.Fatalf("first brief: %v", err)
	}
	if _, err := svc.Get(reader, company, true); err != nil {
		t.Fatalf("forced brief: %v", err)
	}
	if lane.calls != 2 {
		t.Errorf("model calls = %d, want the forced refresh to bypass the cache", lane.calls)
	}
}

// Two readers who see the same facts about an account share one brief, so the
// second costs no model call. TestCompanyBriefDescribesOnlyWhatItsReaderCanSee
// holds the other side: a reader who sees less gets a brief of their own.
func TestCompanyBriefIsSharedByReadersOfTheSameFacts(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	company := ids.From[ids.CompanyKind](e.SeedCompany(t, "Acme", &e.Rep1))
	lane := &countingLane{reply: `{"sections":[{"kind":"snapshot","sentences":[{"text":"An account.","nature":"fact","evidence":[{"entity_type":"company","entity_id":"` + company.String() + `"}]}]}]}`, names: map[string]string{company.String(): "Acme"}}
	svc := briefService(e, lane, "routing-1")

	if _, err := svc.Get(e.As(e.Rep1, nil, briefReaderPerms), company, false); err != nil {
		t.Fatalf("first reader: %v", err)
	}
	if _, err := svc.Get(e.As(e.Rep2, nil, briefReaderPerms), company, false); err != nil {
		t.Fatalf("second reader: %v", err)
	}
	if lane.calls != 1 {
		t.Errorf("model calls = %d for two readers of the same facts, want them to share one brief", lane.calls)
	}
	if rows := e.WsCount(t, `SELECT count(*) FROM generated_summary
		  WHERE kind = 'company_brief' AND company_id = $1`, company.UUID); rows != 1 {
		t.Errorf("stored company brief rows = %d, want the one both readers share", rows)
	}
}

// The per-viewer claim itself: a reader who cannot see a contact must get a
// brief that does not count it.
//
// The sibling test above proves the cache is keyed per reader. That is a
// different claim — two readers could each get their own row and both rows
// still describe everything. This one checks the content, through the
// deterministic floor so the assertion is about the assembled INPUT rather
// than about what a model chose to write. A deal is readable by every seat
// holding the deal grant, so the specimen is a capture-private contact: the
// one record a contact row scope still hides from everybody but its owner.
func TestCompanyBriefDescribesOnlyWhatItsReaderCanSee(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	company := ids.From[ids.CompanyKind](e.SeedCompany(t, "Acme", nil))
	// Captured privately by Rep3: only Rep3 reads this contact, whatever
	// row scope anyone else holds.
	hidden := e.SeedContact(t, "Private contact", &e.Rep3)
	contactID := ids.From[ids.ContactKind](hidden)
	if _, err := e.Contacts.CreateRelationship(e.Admin(), contacts.CreateRelationshipInput{
		Kind: "employment", ContactID: &contactID, CompanyID: &company,
		IsCurrentPrimary: new(true), Source: "manual",
	}); err != nil {
		t.Fatalf("seeding the employment edge: %v", err)
	}
	// Made private after the edge exists: the seeding admin is not the
	// captor and could not link to a private contact.
	e.MakeCapturePrivate(t, "contact", hidden, e.Rep3)

	svc := briefService(e, nil, "")

	// The floor reports the relationship strength "across N known contact(s)"
	// only when the reader can see at least one contact, so the contact count
	// line is what tells the two briefs apart.
	ownerBrief, err := svc.Get(e.As(e.Rep3, []ids.UUID{e.Team2}, briefReaderPerms), company, false)
	if err != nil {
		t.Fatalf("brief for the contact's owner: %v", err)
	}
	if !strings.Contains(briefText(briefSentences(ownerBrief)), "known contact") {
		t.Errorf("the owner's brief never counts the contact they can see: %q",
			briefText(briefSentences(ownerBrief)))
	}

	restricted, err := svc.Get(e.As(e.Rep1, nil, briefReaderPerms), company, false)
	if err != nil {
		t.Fatalf("brief for a reader outside the capture: %v", err)
	}
	// A count that moved because a colleague captured a private contact is
	// the disclosure, whatever the sentence around it says.
	if strings.Contains(briefText(briefSentences(restricted)), "known contact") {
		t.Errorf("the brief counts a contact this reader cannot open: %q",
			briefText(briefSentences(restricted)))
	}
	// The two readers' briefs must actually differ. Without this, both
	// assertions above would also hold for a writer that said nothing at all.
	if briefText(briefSentences(restricted)) == briefText(briefSentences(ownerBrief)) {
		t.Errorf("both readers got the same brief: %q", briefText(briefSentences(restricted)))
	}
}

// cites reports whether any sentence names one record as its evidence.
// briefSentences flattens a sectioned brief. Every assertion below is about
// what the WHOLE brief says or cites, and which heading a claim landed under
// is a different question from whether the reader was allowed to see it.
func briefSentences(brief companiesapi.CompanyBrief) []commonapi.CompanyBriefSentence {
	var out []commonapi.CompanyBriefSentence
	for _, section := range brief.Sections {
		out = append(out, section.Sentences...)
	}
	return out
}

func cites(sentences []commonapi.CompanyBriefSentence, id ids.UUID) bool {
	for _, sentence := range sentences {
		for _, cited := range sentence.Evidence {
			if ids.UUID(cited.EntityId) == id {
				return true
			}
		}
	}
	return false
}

// briefText joins a brief's sentences, for the "these two differ" check and
// for failure messages — never as the assertion itself.
func briefText(sentences []commonapi.CompanyBriefSentence) string {
	var out strings.Builder
	for _, sentence := range sentences {
		out.WriteString(sentence.Text)
		out.WriteString(" ")
	}
	return out.String()
}

// Re-pointing the model lane rewrites cached briefs rather than leaving text
// attributed to a model that no longer writes it.
func TestCompanyBriefRewritesWhenTheLaneIsRepointed(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	company := ids.From[ids.CompanyKind](e.SeedCompany(t, "Acme", &e.Rep1))
	reader := e.As(e.Rep1, nil, briefReaderPerms)
	reply := `{"sections":[{"kind":"snapshot","sentences":[{"text":"An account.","nature":"fact","evidence":[{"entity_type":"company","entity_id":"` + company.String() + `"}]}]}]}`

	before := &countingLane{reply: reply, names: map[string]string{company.String(): "Acme"}}
	if _, err := briefService(e, before, "routing-1").Get(reader, company, false); err != nil {
		t.Fatalf("brief on the first routing: %v", err)
	}
	after := &countingLane{reply: reply, names: map[string]string{company.String(): "Acme"}}
	if _, err := briefService(e, after, "routing-2").Get(reader, company, false); err != nil {
		t.Fatalf("brief on the second routing: %v", err)
	}
	if after.calls != 1 {
		t.Errorf("model calls = %d after re-pointing the lane, want the brief rewritten", after.calls)
	}
}

// No lane at all is a deployment running no model, not a failure: the reader
// gets the deterministic floor, and generated_by says so.
func TestCompanyBriefServesTheFloorWithoutALane(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	pipeline, stage, _ := integration.DealFixture(t, e)
	company := ids.From[ids.CompanyKind](e.SeedCompany(t, "Acme", &e.Rep1))
	deal := e.SeedDeal(t, "Fleet retrofit", pipeline, stage, &e.Rep1)
	e.WsExec(t, `UPDATE deal SET company_id = $2 WHERE id = $1`, deal, company.UUID)

	brief, err := briefService(e, nil, "").Get(e.As(e.Rep1, nil, briefReaderPerms), company, false)
	if err != nil {
		t.Fatalf("brief without a lane: %v", err)
	}
	if brief.GeneratedBy != "deterministic" {
		t.Errorf("generated_by = %q, want deterministic", brief.GeneratedBy)
	}
	if len(briefSentences(brief)) == 0 {
		t.Fatal("no sentences: the floor must always produce a brief")
	}
	// The floor cites too, so the card links the same records either way.
	// Asserted on the citation rather than the wording: the floor reports a
	// pipeline COUNT and leaves naming the deal to the card, which has the
	// id it needs from here.
	if len(briefSentences(brief)[0].Evidence) == 0 {
		t.Error("a deterministic sentence carries no evidence")
	}
	if !cites(briefSentences(brief), deal) {
		t.Errorf("the floor never cites the open deal: %q", briefText(briefSentences(brief)))
	}
}

// An account the caller cannot read has no brief, and the refusal is the same
// existence-hiding answer the record read gives.
func TestCompanyBriefHidesAnAccountOutOfRowScope(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	account := e.SeedCompany(t, "Private Account", &e.Rep3)
	// Capture privacy is what takes an account out of a row scope now.
	e.MakeCapturePrivate(t, "company", account, e.Rep3)
	theirs := ids.From[ids.CompanyKind](account)
	scoped := briefReaderPerms
	scoped.RowScope = principal.RowScopeTeam

	_, err := briefService(e, nil, "").Get(e.As(e.Rep1, []ids.UUID{e.Team1}, scoped), theirs, false)
	if !errors.Is(err, apperrors.ErrNotFound) {
		t.Errorf("brief for an out-of-scope account → %v, want ErrNotFound", err)
	}
	if rows := e.WsCount(t, `SELECT count(*) FROM generated_summary WHERE kind = 'company_brief'`); rows != 0 {
		t.Errorf("stored company brief rows = %d after a refused read, want 0", rows)
	}
}

// Passportless work acts for nobody, so it has no reader to write a brief for.
func TestCompanyBriefRefusesAnAgent(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	company := ids.From[ids.CompanyKind](e.SeedCompany(t, "Acme", &e.Rep1))

	ctx := context.Background()
	ctx = principal.WithCorrelationID(ctx, ids.NewV7())
	agent := principal.WithActor(ctx, principal.Principal{
		Type: principal.PrincipalAgent, ID: "agent:test", SeatType: principal.SeatFull,
		// A user id rides along, so refusing on "no user" would prove nothing.
		UserID: e.Rep1, OnBehalfOf: e.Rep1, Permissions: briefReaderPerms,
	})

	if _, err := briefService(e, nil, "").Get(agent, company, false); !errors.Is(err, apperrors.ErrPermissionDenied) {
		t.Errorf("agent brief → %v, want ErrPermissionDenied", err)
	}
}

// The transport is thin, but thin is a claim: the GET serves the cache and
// the POST forces a rewrite, and a refusal from the service has to reach the
// wire as a refusal rather than an empty 200.
func TestCompanyBriefTransportServesAndForces(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	company := ids.From[ids.CompanyKind](e.SeedCompany(t, "Acme", &e.Rep1))
	reader := e.As(e.Rep1, nil, briefReaderPerms)
	lane := &countingLane{reply: `{"sections":[{"kind":"snapshot","sentences":[{"text":"An account.","nature":"fact","evidence":[{"entity_type":"company","entity_id":"` + company.String() + `"}]}]}]}`, names: map[string]string{company.String(): "Acme"}}
	handlers := companybrief.NewHandlers(briefService(e, lane, "routing-1"))
	path := "/v1/companies/" + company.String() + "/brief"

	rec := httptest.NewRecorder()
	get := httptest.NewRequest(http.MethodGet, path, nil)
	handlers.GetCompanyBrief(rec, get.WithContext(reader), commonapi.Id(company.UUID), companiesapi.GetCompanyBriefParams{})
	if rec.Code != http.StatusOK {
		t.Fatalf("GET status = %d, want 200; body %s", rec.Code, rec.Body.String())
	}
	var body companiesapi.CompanyBrief
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decoding the brief: %v", err)
	}
	if len(briefSentences(body)) == 0 {
		t.Error("the served brief carries no sentences")
	}

	// A second GET is the cache; the POST is the reader asking anyway.
	rec = httptest.NewRecorder()
	handlers.GetCompanyBrief(rec, get.WithContext(reader), commonapi.Id(company.UUID), companiesapi.GetCompanyBriefParams{})
	// The status matters as much as the call count: a cache read that failed
	// would also leave the model unasked, and "0 extra calls" would read as a
	// hit.
	if rec.Code != http.StatusOK {
		t.Fatalf("cached GET status = %d, want 200; body %s", rec.Code, rec.Body.String())
	}
	var cachedBody companiesapi.CompanyBrief
	if err := json.Unmarshal(rec.Body.Bytes(), &cachedBody); err != nil {
		t.Fatalf("decoding the cached brief: %v", err)
	}
	if len(briefSentences(cachedBody)) != len(briefSentences(body)) {
		t.Errorf("the cached brief has %d sentences, the first had %d",
			len(briefSentences(cachedBody)), len(briefSentences(body)))
	}
	if lane.calls != 1 {
		t.Errorf("model calls = %d after a second GET, want the cache to answer", lane.calls)
	}
	rec = httptest.NewRecorder()
	post := httptest.NewRequest(http.MethodPost, path, nil)
	handlers.RegenerateCompanyBrief(rec, post.WithContext(reader), commonapi.Id(company.UUID), companiesapi.RegenerateCompanyBriefParams{})
	if rec.Code != http.StatusOK {
		t.Fatalf("POST status = %d, want 200; body %s", rec.Code, rec.Body.String())
	}
	if lane.calls != 2 {
		t.Errorf("model calls = %d after the forced refresh, want a rewrite", lane.calls)
	}
}

// A refusal must reach the wire AS a refusal: an out-of-scope account is a
// 404, not a 200 carrying an empty brief.
func TestCompanyBriefTransportRefusesOutOfScope(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	account := e.SeedCompany(t, "Private Account", &e.Rep3)
	e.MakeCapturePrivate(t, "company", account, e.Rep3)
	theirs := ids.From[ids.CompanyKind](account)
	scoped := briefReaderPerms
	scoped.RowScope = principal.RowScopeTeam
	handlers := companybrief.NewHandlers(briefService(e, nil, ""))

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/v1/companies/"+theirs.String()+"/brief", nil)
	handlers.GetCompanyBrief(rec,
		req.WithContext(e.As(e.Rep1, []ids.UUID{e.Team1}, scoped)), commonapi.Id(theirs.UUID),
		companiesapi.GetCompanyBriefParams{})

	if rec.Code != http.StatusNotFound {
		t.Errorf("status = %d for an out-of-scope account, want 404", rec.Code)
	}
}

// subjectLane records the record the router would be told the call is about.
// The rail line "what I know about Acme" is only possible when the service
// names the account on the context the lane is called under; a lane that saw
// no subject is exactly the "this company" line this exists to retire.
type subjectLane struct {
	reply   string
	subject ai.Subject
	named   bool
}

func (l *subjectLane) Complete(ctx context.Context, _ model.Request) (model.Response, error) {
	l.subject, l.named = ai.SubjectOf(ctx)
	return model.Response{Text: l.reply}, nil
}

// The brief and the prepared question both name the account to the rail, by
// the name the product shows for it — read from the same assembled input the
// text is written from, never from the model's reply.
func TestCompanyBriefNamesTheAccountToTheRail(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	company := ids.From[ids.CompanyKind](e.SeedCompany(t, "Acme", &e.Rep1))
	reader := e.As(e.Rep1, nil, briefReaderPerms)
	lane := &subjectLane{reply: `{"sections":[]}`}
	svc := briefService(e, lane, "routing-1")

	if _, err := svc.Get(reader, company, false); err != nil {
		t.Fatalf("brief: %v", err)
	}
	want := ai.Subject{Ref: company.Ref(), Label: "Acme"}
	if !lane.named || lane.subject != want {
		t.Errorf("the brief was written under subject %+v (named=%v), want %+v", lane.subject, lane.named, want)
	}

	lane.subject, lane.named = ai.Subject{}, false
	if _, err := svc.Ask(reader, company, companiesapi.CompanyQuestionWhatsOpen); err != nil {
		t.Fatalf("ask: %v", err)
	}
	if !lane.named || lane.subject != want {
		t.Errorf("the question was answered under subject %+v (named=%v), want %+v", lane.subject, lane.named, want)
	}
}
