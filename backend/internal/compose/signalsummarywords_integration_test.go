// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package compose

// A sentence the server words itself is stored once, in the installation's
// language, and read by everyone who can see the account. Each reader gets it
// in the language they chose.

import (
	"context"
	"maps"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/multitracer"

	"github.com/margince/margince/backend/internal/compose/company360"
	"github.com/margince/margince/backend/internal/compose/integration"
	signalsapi "github.com/margince/margince/backend/internal/contracts/signals"
	"github.com/margince/margince/backend/internal/modules/approvals"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/modules/projects"
	"github.com/margince/margince/backend/internal/modules/signals"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/platform/techprofile"
	"github.com/margince/margince/backend/internal/platform/testdb"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/textlang"
)

func TestATechnicalChangeReadsInEachReadersLanguage(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	company := e.SeedCompany(t, "Stack Co", nil)
	startsUsingNginx(t, e, company)

	if stored := e.WsScalar(t, `SELECT summary FROM signal WHERE entity_id = $1 AND kind = $2`,
		company, kindTechnicalChange); stored != "Now uses nginx" {
		t.Fatalf("an English installation stored %q, want the English sentence", stored)
	}
	for lang, want := range map[textlang.Lang]string{
		textlang.English:    "Now uses nginx",
		textlang.German:     "Setzt jetzt nginx ein",
		textlang.Vietnamese: "Hiện đang dùng nginx",
	} {
		if got := readSummary(readerIn(t, e, signalSeat(), lang), t, e, company, kindTechnicalChange); got != want {
			t.Errorf("a %s reader reads %q, want %q", lang, got, want)
		}
	}
}

func TestTheAccountStripStatesTheWorstSignalInTheReadersLanguage(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	company := e.SeedCompany(t, "Strip Co", nil)
	startsUsingNginx(t, e, company)

	if got := stripSummary(readerIn(t, e, signalSeat(), textlang.Vietnamese), t, e, company); got != "Hiện đang dùng nginx" {
		t.Errorf("the strip states %q to a Vietnamese reader, want the Vietnamese sentence", got)
	}
}

// A reader who chose no language gets the stored sentence, in the
// installation's language, even on a seat that cannot read that setting.
func TestAReaderWhoChoseNoLanguageReadsTheInstallationsLanguage(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	integration.SetBaseLanguage(e.Admin(), t, e.Pool, "de")
	company := e.SeedCompany(t, "Stapel GmbH", nil)
	startsUsingNginx(t, e, company)

	narrow := readerIn(t, e, principal.Permissions{
		Objects: map[string]principal.ObjectGrant{
			"company": {Read: true}, "signal": {Read: true},
		},
		RowScope: principal.RowScopeAll,
	}, "")
	if got := readSummary(narrow, t, e, company, kindTechnicalChange); got != "Setzt jetzt nginx ein" {
		t.Errorf("the list reads %q, want the stored German sentence", got)
	}
	if got := stripSummary(readerIn(t, e, signalSeat(), ""), t, e, company); got != "Setzt jetzt nginx ein" {
		t.Errorf("the strip states %q, want the stored German sentence", got)
	}
}

// The intro draft goes to a contact outside the company, so its language
// follows the stored summary, never the rep's display language.
func TestAnIntroDraftKeepsTheStoredSummaryForAReaderInAnotherLanguage(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	company := e.SeedCompany(t, "Route Co", nil)
	integration.EmployedAt(t, e, company, "Rae Route")
	startsUsingNginx(t, e, company)
	reader := readerIn(t, e, signalSeat(), textlang.Vietnamese)
	store := signals.NewStore(e.DB(), signalStrength{contacts: e.Contacts}).WithSummaryWords(signalSummaryWords)
	kind := kindTechnicalChange
	listed, _, err := store.ListSignals(reader, signals.ListSignalsInput{CompanyID: &company, Kind: &kind})
	if err != nil || len(listed) != 1 {
		t.Fatalf("listing the account's signal: %v, %d rows", err, len(listed))
	}

	path, err := store.IntroPath(reader, ids.From[ids.SignalKind](ids.UUID(listed[0].Id)), time.Date(2026, 9, 2, 9, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("the intro path: %v", err)
	}
	if !strings.Contains(path.NextMove.DraftBody, "Now uses nginx") {
		t.Errorf("the draft does not carry the stored English summary: %q", path.NextMove.DraftBody)
	}
	if !strings.HasPrefix(path.NextMove.DraftSubject, "Getting in touch about") {
		t.Errorf("the draft subject %q is not the English one", path.NextMove.DraftSubject)
	}
}

func TestAGhostedThreadReadsInTheReadersLanguage(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	wrote := time.Date(2026, 9, 1, 9, 0, 0, 0, time.UTC)
	company := e.SeedCompany(t, "Silent Co", nil)
	e.WsExec(t, `UPDATE company SET status = 'opportunity' WHERE id = $1`, company)
	contact := integration.EmployedAt(t, e, company, "Sam Silent")
	logMail(t, e, contact, "inbound", wrote.AddDate(0, 0, -5))
	logMail(t, e, contact, "outbound", wrote)
	scan := principal.SystemActing(e.Admin(), signalScanActor)
	if err := database.WithTx(scan, e.Pool, func(tx pgx.Tx) error {
		_, err := WriteGhostedSignals(scan, tx, wrote.AddDate(0, 0, 15))
		return err
	}); err != nil {
		t.Fatal(err)
	}

	for lang, want := range map[textlang.Lang]string{
		textlang.German:     "Dein Team hat sich vor mindestens 14 Tagen zuletzt gemeldet. Seitdem hat niemand geantwortet.",
		textlang.Vietnamese: "Nhóm của bạn liên hệ lần gần nhất cách đây ít nhất 14 ngày và chưa ai trả lời.",
	} {
		if got := readSummary(readerIn(t, e, signalSeat(), lang), t, e, company, kindGhostedThread); got != want {
			t.Errorf("a %s reader reads %q, want %q", lang, got, want)
		}
	}
}

func TestAQuietProjectReadsInTheReadersLanguage(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	company := e.SeedCompany(t, "Quiet Co", nil)
	owner := ids.From[ids.UserKind](e.Rep1)
	created, err := e.Projects.CreateProject(e.Admin(), projects.CreateProjectInput{
		Name: "ERP rollout", CompanyID: ids.From[ids.CompanyKind](company), OwnerID: &owner, Source: "manual",
	})
	if err != nil {
		t.Fatalf("creating the project: %v", err)
	}
	project := ids.From[ids.ProjectKind](ids.UUID(created.Id))
	if _, err := e.Projects.AdvanceProjectPhase(e.Admin(), project, projects.AdvanceProjectPhaseInput{ToPhase: "pursuing"}); err != nil {
		t.Fatalf("advancing the project: %v", err)
	}
	quietSince := time.Date(2026, 9, 1, 9, 0, 0, 0, time.UTC)
	e.WsExec(t, `UPDATE project SET created_at = $2 WHERE id = $1`, project, quietSince)
	scan := principal.SystemActing(e.Admin(), signalScanActor)
	if err := database.WithTx(scan, e.Pool, func(tx pgx.Tx) error {
		_, err := WriteProjectQuietSignals(scan, tx, quietSince.AddDate(0, 0, 45))
		return err
	}); err != nil {
		t.Fatal(err)
	}

	got := readSummary(readerIn(t, e, signalSeat(), textlang.Vietnamese), t, e, company, kindProjectGoneQuiet)
	if want := "ERP rollout không có cập nhật nào trong ít nhất 30 ngày."; got != want {
		t.Errorf("a Vietnamese reader reads %q, want %q", got, want)
	}
}

// A row that kept no parts reads as it was written, whatever its kind.
func TestASignalWithoutPartsReadsAsItWasStored(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	company := e.SeedCompany(t, "Filed Co", nil)
	subject := "company"
	if _, err := signals.NewStore(e.DB(), nil).CreateSignal(readerIn(t, e, signalSeat(), textlang.English), signals.CreateSignalInput{
		Kind: kindTechnicalChange, EntityType: &subject, EntityID: &company,
		Summary: "Now uses nginx", Source: "manual",
	}); err != nil {
		t.Fatalf("filing the signal: %v", err)
	}

	if got := readSummary(readerIn(t, e, signalSeat(), textlang.Vietnamese), t, e, company, kindTechnicalChange); got != "Now uses nginx" {
		t.Errorf("a Vietnamese reader reads %q, want the stored sentence", got)
	}
}

func TestAStoredTechnicalChangeIsServedInParts(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	company := e.SeedCompany(t, "Parts Co", nil)
	mailRunsOn(t, e, company, techprofile.MailSelfHosted, "Own mail server")
	mailRunsOn(t, e, company, "microsoft365", "Microsoft 365")

	store := signals.NewStore(e.DB(), nil).WithSummaryWords(signalSummaryWords)
	for lang, previous := range map[textlang.Lang]string{"": "Own mail server", textlang.German: "Eigener Mailserver"} {
		listed, _, err := store.ListSignals(readerIn(t, e, signalSeat(), lang), signals.ListSignalsInput{CompanyID: &company})
		if err != nil || len(listed) != 2 {
			t.Fatalf("listing the company's signals: %v, %d rows", err, len(listed))
		}
		moved := listed[0].TechnicalChange
		if moved == nil || moved.PreviousValue == nil {
			t.Fatalf("the move is served as %+v", moved)
		}
		if moved.Direction != signalsapi.SignalTechnicalChangeDirectionMoved || moved.Field != signalsapi.SignalTechnicalChangeFieldMailProvider ||
			moved.Value != "Microsoft 365" || *moved.PreviousValue != previous {
			t.Errorf("a %q reader gets %+v from %q, want Microsoft 365 from %q", lang, *moved, *moved.PreviousValue, previous)
		}
		if first := listed[1].TechnicalChange; first == nil || first.PreviousValue != nil {
			t.Errorf("the first reading is served as %+v, want no previous value", first)
		}
	}
}

func TestANewerTechnicalReadingResolvesTheOppositeOne(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	company := e.SeedCompany(t, "Flap Co", nil)

	runsTechnologies(t, e, company, "nginx", "shopware")
	runsTechnologies(t, e, company, "shopware")
	wantOpenChanges(t, e, company, "No longer uses nginx", "Now uses shopware")
	runsTechnologies(t, e, company, "nginx", "shopware")
	wantOpenChanges(t, e, company, "Now uses nginx", "Now uses shopware")

	mailRunsOn(t, e, company, "google", "Google Workspace")
	mailRunsOn(t, e, company, "microsoft365", "Microsoft 365")
	mailRunsOn(t, e, company, "google", "Google Workspace")
	wantOpenChanges(t, e, company, "Mail now runs on Google Workspace (was Microsoft 365)", "Now uses nginx", "Now uses shopware")

	resolved := e.WsScalar(t, `
		SELECT count(*)::text FROM signal s
		  JOIN signal_resolution r ON r.signal_id = s.id AND r.outcome = 'resolved' AND r.resolved_by IS NULL
		       AND r.source = $2 AND r.captured_by = 'system:technical-lookup'
		  JOIN audit_log a ON a.entity_id = s.id AND a.action = 'update' AND a.actor_type = 'system'
		 WHERE s.resolved_company_id = $1 AND s.status = 'resolved'`, company, signals.ResolutionSourceNewerReading)
	if resolved != "3" {
		t.Errorf("%s resolved signals carry an outcome and an audit row by the system, want 3", resolved)
	}
}

func TestOnlyTheStateACompanyIsInStaysOpen(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	company := e.SeedCompany(t, "Three Mails Co", nil)
	other := e.SeedCompany(t, "Same Mail Co", nil)
	mailRunsOn(t, e, other, "google", "Google Workspace")

	mailRunsOn(t, e, company, "google", "Google Workspace")
	mailRunsOn(t, e, company, "microsoft365", "Microsoft 365")
	wantOpenChanges(t, e, company, "Mail now runs on Microsoft 365 (was Google Workspace)")
	mailRunsOn(t, e, company, "zoho", "Zoho Mail")
	wantOpenChanges(t, e, company, "Mail now runs on Zoho Mail (was Microsoft 365)")
	recordTechnicalRead(t, e, 1, company, contacts.LaneDNS)
	wantOpenChanges(t, e, company, "Mail no longer runs on Zoho Mail")
	mailRunsOn(t, e, company, "zoho", "Zoho Mail")
	wantOpenChanges(t, e, company, "Mail runs on Zoho Mail")

	wantOpenChanges(t, e, other, "Mail runs on Google Workspace")
}

func TestANewerTechnicalReadingReachesASignalAMergeMovedHere(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	company := e.SeedCompany(t, "Survivor Co", nil)
	runsTechnologies(t, e, company, "nginx")
	e.WsExec(t, `UPDATE signal SET fingerprint = 'of-the-merged-company' WHERE resolved_company_id = $1`, company)
	runsTechnologies(t, e, company)
	wantOpenChanges(t, e, company, "No longer uses nginx")
}

func TestANewerTechnicalReadingReachesASignalStoredWithoutItsParts(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	company := e.SeedCompany(t, "Early Co", nil)
	runsTechnologies(t, e, company, "nginx")
	e.WsExec(t, `UPDATE signal SET summary_params = NULL WHERE resolved_company_id = $1`, company)
	runsTechnologies(t, e, company)
	wantOpenChanges(t, e, company, "No longer uses nginx")
}

func TestATechnicalSignalAColleagueSettledKeepsTheirAnswer(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	company := e.SeedCompany(t, "Settled Co", nil)
	runsTechnologies(t, e, company, "nginx")
	id, store, colleague := dismissChange(t, e, company, "Now uses nginx")
	runsTechnologies(t, e, company)

	kept, err := store.GetSignal(colleague, id, storekit.LiveOnly)
	if err != nil {
		t.Fatalf("reading the dismissed signal: %v", err)
	}
	if kept.Status != signalsapi.SignalStatusDismissed || kept.Resolution == nil || kept.Resolution.Note == nil || *kept.Resolution.Note != "Known" {
		t.Errorf("the dismissed signal reads %s with %+v, want the colleague's own answer", kept.Status, kept.Resolution)
	}
}

func TestAChangeReadAgainAfterItsOppositeIsOpenAsOfThatReading(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	company := e.SeedCompany(t, "Back Again Co", nil)
	runsTechnologiesOn(t, e, 1, company, "nginx")
	runsTechnologiesOn(t, e, 2, company)
	runsTechnologiesOn(t, e, 3, company, "nginx")
	runsTechnologiesOn(t, e, 4, company)
	wantOpenChanges(t, e, company, "No longer uses nginx")

	opened := e.WsScalar(t, `
		SELECT concat_ws(' ', to_char(s.detected_at AT TIME ZONE 'UTC', 'YYYY-MM-DD'), count(a.id)) FROM signal s
		  JOIN audit_log a ON a.entity_id = s.id AND a.actor_type = 'system' AND a.action = 'update'
		       AND a.before->>'status' = 'resolved' AND a.after->>'status' = 'open'
		       AND (a.before->>'detected_at')::timestamptz < (a.after->>'detected_at')::timestamptz
		       AND a.before - ARRAY['status', 'detected_at'] = '{}' AND a.after - ARRAY['status', 'detected_at'] = '{}'
		 WHERE s.resolved_company_id = $1 AND s.status = 'open'
		 GROUP BY s.detected_at`, company)
	if opened != "2026-09-04 1" {
		t.Errorf("the change is open as of, and audited as opened, %q; want the fourth reading, once", opened)
	}
}

func TestAChangeAColleagueDismissedStaysDismissedWhenReadAgain(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	company := e.SeedCompany(t, "Known Co", nil)
	runsTechnologiesOn(t, e, 1, company, "nginx")
	runsTechnologiesOn(t, e, 2, company)
	id, store, colleague := dismissChange(t, e, company, "No longer uses nginx")
	runsTechnologiesOn(t, e, 3, company, "nginx")
	runsTechnologiesOn(t, e, 4, company)

	wantOpenChanges(t, e, company)
	kept, err := store.GetSignal(colleague, id, storekit.LiveOnly)
	if err != nil {
		t.Fatalf("reading the dismissed signal: %v", err)
	}
	if kept.Status != signalsapi.SignalStatusDismissed || kept.DetectedAt.Day() != 2 {
		t.Errorf("the signal is %s as of %v, want it dismissed as of the second reading", kept.Status, kept.DetectedAt)
	}
}

func TestAnAnswerWrittenAfterANewerReadingIsTheOneThatStands(t *testing.T) {
	t.Parallel()
	for _, answer := range []string{"dismissed", "resolved"} {
		t.Run(answer, func(t *testing.T) {
			t.Parallel()
			e := integration.Setup(t)
			company := e.SeedCompany(t, "Waited Co", nil)
			runsTechnologiesOn(t, e, 1, company, "nginx")
			id, colleague := signalToTriage(t, e, company, "Now uses nginx")

			overtaken := &beforeSignalLock{run: func() { runsTechnologiesOn(t, e, 2, company) }}
			config := e.Pool.Config()
			config.ConnConfig.Tracer = multitracer.New(config.ConnConfig.Tracer, overtaken)
			pool, err := testdb.OwnPoolFromConfig(t.Context(), config)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(pool.Close)
			slow := signals.NewStore(database.BindTo(pool, ids.From[ids.WorkspaceKind](e.WS)), nil)
			if _, err := slow.UpdateSignal(colleague, id, signals.UpdateSignalInput{Status: &answer, Note: new("Known")}); err != nil {
				t.Fatalf("answering the signal: %v", err)
			}
			if settled := e.WsScalar(t, `SELECT string_agg(source, ' ' ORDER BY id) FROM signal_resolution WHERE signal_id = $1`, id); settled != "newer_reading manual" {
				t.Fatalf("the signal was settled by %q, want the reading and then the colleague", settled)
			}

			runsTechnologiesOn(t, e, 3, company, "nginx")
			wantOpenChanges(t, e, company)
			kept, err := signals.NewStore(e.DB(), nil).GetSignal(colleague, id, storekit.LiveOnly)
			if err != nil {
				t.Fatalf("reading the answered signal: %v", err)
			}
			given := kept.Resolution
			if string(kept.Status) != answer || given == nil || string(given.Outcome) != answer ||
				given.Note == nil || *given.Note != "Known" || given.ResolvedBy == nil || ids.UUID(*given.ResolvedBy) != e.AdminUser {
				t.Errorf("the signal reads %s with %+v, want the colleague's %s answer, name and note", kept.Status, given, answer)
			}
		})
	}
}

// beforeSignalLock runs once inside a triage, after its transaction began and
// before it asks for the signal's row lock.
type beforeSignalLock struct {
	once sync.Once
	run  func()
}

func (b *beforeSignalLock) TraceQueryStart(ctx context.Context, _ *pgx.Conn, q pgx.TraceQueryStartData) context.Context {
	if strings.Contains(q.SQL, "FROM signal ") && strings.Contains(q.SQL, "FOR UPDATE") {
		b.once.Do(b.run)
	}
	return ctx
}

func (*beforeSignalLock) TraceQueryEnd(context.Context, *pgx.Conn, pgx.TraceQueryEndData) {}

func TestAMergedSignalReadAgainIsOpenedRatherThanFiledTwice(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	company := e.SeedCompany(t, "Merged Back Co", nil)
	runsTechnologiesOn(t, e, 1, company, "nginx")
	e.WsExec(t, `UPDATE signal SET fingerprint = 'of-the-merged-company' WHERE resolved_company_id = $1`, company)
	runsTechnologiesOn(t, e, 2, company)
	runsTechnologiesOn(t, e, 3, company, "nginx")

	wantOpenChanges(t, e, company, "Now uses nginx")
	if filed := e.WsScalar(t, `SELECT count(*)::text FROM signal WHERE resolved_company_id = $1`, company); filed != "2" {
		t.Errorf("the company holds %s signals, want the arrival and the removal once each", filed)
	}
}

func TestAnIdenticalReadingOfAnOpenChangeWritesNothing(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	company := e.SeedCompany(t, "Same Again Co", nil)
	change := contacts.TechnicalChange{
		CompanyID: ids.From[ids.CompanyKind](company), Kind: contacts.TechnicalAppeared,
		Field: contacts.FactTechnology, ValueKey: "nginx", Value: "nginx", Evidence: "Server: nginx",
	}
	stored := make([]string, 0, 2)
	for day := 1; day <= 2; day++ {
		change.Evidence += "!"
		if err := database.WithTx(e.Admin(), e.Pool, func(tx pgx.Tx) error {
			return technicalChangeRecorder()(e.Admin(), tx, change, readingDay(day))
		}); err != nil {
			t.Fatalf("recording reading %d: %v", day, err)
		}
		stored = append(stored, e.WsScalar(t, `
			SELECT jsonb_agg(to_jsonb(s) || jsonb_build_object('audits', (SELECT count(*) FROM audit_log a WHERE a.entity_id = s.id)))::text
			  FROM signal s WHERE s.resolved_company_id = $1`, company))
	}
	if stored[0] != stored[1] {
		t.Errorf("the second reading changed the signal or its audit rows:\n%s\n%s", stored[0], stored[1])
	}
}

// dismissChange answers as a colleague who may, and returns their reader.
func dismissChange(t *testing.T, e *integration.Env, company ids.UUID, summary string) (ids.SignalID, *signals.Store, context.Context) {
	t.Helper()
	id, colleague := signalToTriage(t, e, company, summary)
	store := signals.NewStore(e.DB(), nil)
	if _, err := store.UpdateSignal(colleague, id, signals.UpdateSignalInput{Status: new("dismissed"), Note: new("Known")}); err != nil {
		t.Fatalf("dismissing the signal: %v", err)
	}
	return id, store, colleague
}

func signalToTriage(t *testing.T, e *integration.Env, company ids.UUID, summary string) (ids.SignalID, context.Context) {
	t.Helper()
	perms := signalSeat()
	perms.Objects["signal"] = principal.ObjectGrant{Read: true, Update: true}
	colleague := readerIn(t, e, perms, textlang.English)
	listed, _, err := signals.NewStore(e.DB(), nil).ListSignals(colleague, signals.ListSignalsInput{CompanyID: &company})
	if err != nil {
		t.Fatalf("listing the company's signals: %v", err)
	}
	for _, signal := range listed {
		if signal.Summary == summary {
			return ids.From[ids.SignalKind](ids.UUID(signal.Id)), colleague
		}
	}
	t.Fatalf("no signal says %q: %+v", summary, listed)
	return ids.SignalID{}, nil
}

// wantOpenChanges compares the company's open technical changes, in the
// alphabetical order of their sentences.
func wantOpenChanges(t *testing.T, e *integration.Env, company ids.UUID, want ...string) {
	t.Helper()
	got := e.WsScalar(t, `
		SELECT coalesce(string_agg(summary, ' | ' ORDER BY summary COLLATE "C"), '') FROM signal
		 WHERE resolved_company_id = $1 AND kind = $2 AND status = 'open'`, company, kindTechnicalChange)
	if joined := strings.Join(want, " | "); got != joined {
		t.Errorf("open changes are %q, want %q", got, joined)
	}
}

// runsTechnologies records what the homepage lane read, whole: a technology
// left out is one the company no longer shows.
func runsTechnologies(t *testing.T, e *integration.Env, company ids.UUID, names ...string) {
	t.Helper()
	runsTechnologiesOn(t, e, 1, company, names...)
}

func readingDay(day int) time.Time { return time.Date(2026, 9, day, 9, 0, 0, 0, time.UTC) }

func runsTechnologiesOn(t *testing.T, e *integration.Env, day int, company ids.UUID, names ...string) {
	t.Helper()
	read := make([]contacts.TechnicalObservation, 0, len(names))
	for _, name := range names {
		read = append(read, contacts.TechnicalObservation{
			Field: contacts.FactTechnology, ValueKey: name, Value: name,
			Evidence: "Server: " + name, SourceURL: "https://stack.example",
		})
	}
	recordTechnicalRead(t, e, day, company, contacts.LaneHomepage, read...)
}

func mailRunsOn(t *testing.T, e *integration.Env, company ids.UUID, key, name string) {
	t.Helper()
	recordTechnicalRead(t, e, 1, company, contacts.LaneDNS, contacts.TechnicalObservation{
		Field: contacts.FactMailProvider, ValueKey: key, Value: name, Evidence: "MX " + key, SourceURL: "dns:stack.example",
	})
}

// startsUsingNginx records, through the homepage lane and the production
// recorder, that the company now runs nginx.
func startsUsingNginx(t *testing.T, e *integration.Env, company ids.UUID) {
	t.Helper()
	runsTechnologies(t, e, company, "nginx")
}

// recordTechnicalRead applies one lane's read with the production recorder.
func recordTechnicalRead(t *testing.T, e *integration.Env, day int, company ids.UUID, lane contacts.TechnicalLane, read ...contacts.TechnicalObservation) {
	t.Helper()
	if err := e.Contacts.ApplyTechnicalEnrichment(e.Admin(), contacts.TechnicalEnrichment{
		CompanyID: ids.From[ids.CompanyKind](company), Completed: []contacts.TechnicalLane{lane}, Observations: read,
		ObservedAt: readingDay(day),
	}, technicalChangeRecorder()); err != nil {
		t.Fatalf("recording the technical change: %v", err)
	}
}

// signalSeat is the admin seat, which may also read and file signals.
func signalSeat() principal.Permissions {
	perms := integration.AdminPerms
	perms.Objects = maps.Clone(perms.Objects)
	perms.Objects["signal"] = principal.ObjectGrant{Create: true, Read: true}
	return perms
}

// readerIn is a seat reading in a chosen display language, or in none when
// lang is empty.
func readerIn(t *testing.T, e *integration.Env, perms principal.Permissions, lang textlang.Lang) context.Context {
	t.Helper()
	ctx := e.As(e.AdminUser, nil, perms)
	actor, ok := principal.Actor(ctx)
	if !ok {
		t.Fatal("the seat carries no principal to give a language")
	}
	actor.Locale = string(lang)
	return principal.WithActor(ctx, actor)
}

// readSummary reads the account's one signal of this kind through the list and
// the single read, which must agree.
func readSummary(reader context.Context, t *testing.T, e *integration.Env, company ids.UUID, kind string) string {
	t.Helper()
	store := signals.NewStore(e.DB(), nil).WithSummaryWords(signalSummaryWords)
	listed, _, err := store.ListSignals(reader, signals.ListSignalsInput{CompanyID: &company, Kind: &kind})
	if err != nil {
		t.Fatalf("listing the account's signals: %v", err)
	}
	if len(listed) != 1 {
		t.Fatalf("the account lists %d %s signals, want 1", len(listed), kind)
	}
	one, err := store.GetSignal(reader, ids.From[ids.SignalKind](ids.UUID(listed[0].Id)), storekit.LiveOnly)
	if err != nil {
		t.Fatalf("reading the signal: %v", err)
	}
	if one.Summary != listed[0].Summary {
		t.Errorf("the single read says %q and the list %q", one.Summary, listed[0].Summary)
	}
	return listed[0].Summary
}

func stripSummary(reader context.Context, t *testing.T, e *integration.Env, company ids.UUID) string {
	t.Helper()
	now := time.Date(2026, 9, 2, 9, 0, 0, 0, time.UTC)
	service := company360.NewService(e.Pool, e.Contacts, e.Deals, e.Projects,
		approvals.NewService(InstallationDB(e.Pool)), func() time.Time { return now }).
		WithSignalWords(signalSummaryWords)
	page, err := service.Assemble(reader, ids.From[ids.CompanyKind](company))
	if err != nil {
		t.Fatalf("assembling the account page: %v", err)
	}
	if page.StateStrip == nil || page.StateStrip.Signal == nil {
		t.Fatal("the strip states no signal, want the technical change")
	}
	return page.StateStrip.Signal.Summary
}
