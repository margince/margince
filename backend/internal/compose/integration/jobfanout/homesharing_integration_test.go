// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package jobfanout

import (
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose"
	"github.com/margince/margince/backend/internal/compose/integration"
	"github.com/margince/margince/backend/internal/compose/integration/apptest"
	"github.com/margince/margince/backend/internal/compose/sellerday"
	briefapi "github.com/margince/margince/backend/internal/contracts/brief"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/ai"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

const reviewAnswer = `{"final":{"first":"f1","decisions":[{"id":"f1","action":"check","why":"Confirm the date.","review":""}]}}`

func reviewFixture(t *testing.T) (*runnerEnv, time.Time, string) {
	t.Helper()
	re := setupRunner(t)
	re.svc = re.newService(re.scriptedPath, compose.WithHomeReviewer(re.scriptedPath.HomeReview))
	setReviewHours(t, re)
	if status := re.Call(t, http.MethodPut, homeGrantPath, integration.AnyMap{"granted": true}, nil, nil); status != http.StatusOK {
		t.Fatalf("grant: %d", status)
	}
	deal := apptest.CreateOpenDeal(t, re.AppEnv, apptest.DiscoverSeededPipeline(t, re.AppEnv))
	re.brain.Script(reviewAnswer, reviewAnswer, reviewAnswer, reviewAnswer)
	return re, time.Date(2026, 1, 9, 18, 33, 0, 0, time.UTC), deal
}

type adviceState int

const (
	hiddenAdvice adviceState = iota
	lastAdvice
	currentAdvice
)

func checkAdvice(t *testing.T, re *runnerEnv, now time.Time, want adviceState, calls int) {
	ctx := re.asRep(re.sessionUser(t))
	visible, current := want != hiddenAdvice, want == currentAdvice
	t.Helper()
	if err := database.WithTx(ctx, re.pool, func(tx pgx.Tx) error {
		r, err := sellerday.HomeReviewTx(ctx, tx, now)
		if err != nil {
			return err
		}
		result, found, err := r.Result()
		if found != visible || r.Current() != current || (visible && len(result.Decisions) != 1) || len(re.brain.Calls()) != calls {
			t.Errorf("at %s visible=%t current=%t decisions=%d calls=%d, want visible=%t current=%t calls=%d", now, found, r.Current(), len(result.Decisions), len(re.brain.Calls()), visible, current, calls)
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
}

func reviewWriter(t *testing.T, re *runnerEnv) func(string, ...any) {
	t.Helper()
	return func(sql string, args ...any) {
		t.Helper()
		if tag, err := re.Owner.Exec(re.wsCtx, sql, args...); err != nil || tag.RowsAffected() != 1 {
			t.Fatalf("write %s: %v, %v", sql, tag, err)
		}
	}
}

func TestHomeReviewSurvivesAnotherReadersClassification(t *testing.T) {
	t.Parallel()
	re, now, deal := reviewFixture(t)
	other := re.colleague(t, "elsewhere@example.test")
	contact := re.created(t, "/v1/contacts", integration.AnyMap{"linkedin_url": apptest.ContactProfile(), "full_name": "Other contact", "owner_id": other.String(), "source": "manual"})
	company := re.created(t, "/v1/companies", integration.AnyMap{"display_name": "Other company", "owner_id": other.String(), "source": "manual"})
	mail := createPrivateMail(t, re, false)
	linked := createPrivateMail(t, re, false)
	write := reviewWriter(t, re)
	write(`UPDATE contact SET visibility='owner' WHERE id=$1`, contact)
	write(`UPDATE company SET visibility='owner' WHERE id=$1`, company)
	write(`UPDATE activity SET audience='workspace',created_at=$2,occurred_at=$2 WHERE id=$1`, linked, now.Add(-time.Hour))
	write(`INSERT INTO activity_link(activity_id,entity_type,deal_id) VALUES ($1,'deal',$2)`, linked, deal)
	if err := re.svc.Tick(re.wsCtx, now); err != nil {
		t.Fatal(err)
	}
	checkAdvice(t, re, now, currentAdvice, 1)
	write(`INSERT INTO capture_import(activity_id,user_id,posture_at_import,verdict_status) VALUES($1,$2,'classified','cleared')`, mail, other)
	recompute := func(want string) {
		t.Helper()
		if err := database.WithTx(re.wsCtx, re.pool, func(tx pgx.Tx) error {
			return activities.RecomputeAudienceTx(re.wsCtx, tx, ids.From[ids.ActivityKind](mail))
		}); err != nil {
			t.Fatal(err)
		}
		var audience string
		if err := re.Owner.QueryRow(re.wsCtx, `SELECT audience FROM activity WHERE id=$1`, mail).Scan(&audience); err != nil || audience != want {
			t.Fatalf("audience=%s want %s: %v", audience, want, err)
		}
	}
	recompute("workspace")
	write(`UPDATE contact SET visibility='workspace' WHERE id=$1`, contact)
	write(`UPDATE company SET visibility='workspace' WHERE id=$1`, company)
	checkAdvice(t, re, now, currentAdvice, 1)
	write(`UPDATE capture_import SET verdict_status='held' WHERE activity_id=$1`, mail)
	recompute("participants")
	checkAdvice(t, re, now, lastAdvice, 1)
	if err := re.svc.Tick(re.wsCtx, now.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	checkAdvice(t, re, now.Add(time.Minute), lastAdvice, 1)
	write(`UPDATE activity SET audience='participants' WHERE id=$1`, linked)
	checkAdvice(t, re, now.Add(time.Minute), hiddenAdvice, 1)
	if err := re.svc.Tick(re.wsCtx, now.Add(2*time.Minute)); err != nil {
		t.Fatal(err)
	}
	checkAdvice(t, re, now.Add(2*time.Minute), hiddenAdvice, 1)
}

func TestHomeReviewRecoversHiddenAdviceAfterBothRetries(t *testing.T) {
	t.Parallel()
	re, now, deal := reviewFixture(t)
	other := re.newService(re.scriptedPath, compose.WithHomeReviewer(re.scriptedPath.HomeReview))
	tickReviewWorkers(t, re, other, now)
	re.brain.Script(reviewAnswer)
	for i, name := range []string{"One", "Two", "Three", "Four"} {
		if _, err := re.Owner.Exec(re.wsCtx, `UPDATE deal SET name=$2 WHERE id=$1`, deal, name); err != nil {
			t.Fatal(err)
		}
		checkAdvice(t, re, now, lastAdvice, i+1)
		if _, err := re.Owner.Exec(re.wsCtx, `SELECT bump_home_access_version()`); err != nil {
			t.Fatal(err)
		}
		checkAdvice(t, re, now, hiddenAdvice, i+1)
		tickReviewWorkers(t, re, other, now.Add(9*time.Minute))
		checkAdvice(t, re, now, hiddenAdvice, i+1)
		now = now.Add(time.Hour)
		tickReviewWorkers(t, re, other, now)
		checkAdvice(t, re, now, currentAdvice, i+2)
	}
	// A superseded run settles its job without publishing. It must not
	// unlock another automatic hour when the previous answer is hidden.
	if _, err := re.Owner.Exec(re.wsCtx, `UPDATE agent_run SET status='degraded' WHERE agent_spec='home_review';
        UPDATE deal SET name='Revised'; SELECT bump_home_access_version()`); err != nil {
		t.Fatal(err)
	}
	tickReviewWorkers(t, re, other, now.Add(time.Hour))
	checkAdvice(t, re, now.Add(time.Hour), hiddenAdvice, 5)
	if got := re.Call(t, http.MethodPost, "/v1/home/review/refresh", nil, nil, nil); got != http.StatusAccepted {
		t.Fatalf("manual refresh: %d", got)
	}
}

func TestHomeReviewChecksNarrowerScopes(t *testing.T) {
	t.Parallel()
	re, now, _ := reviewFixture(t)
	mail := createPrivateMail(t, re, false)
	other := re.colleague(t, "sales@example.test")
	contact := re.created(t, "/v1/contacts", integration.AnyMap{"linkedin_url": apptest.ContactProfile(), "full_name": "Contact", "owner_id": other.String(), "source": "manual"})
	company := re.created(t, "/v1/companies", integration.AnyMap{"display_name": "Company", "owner_id": other.String(), "source": "manual"})
	tick := func() {
		t.Helper()
		if err := re.svc.Tick(re.wsCtx, now); err != nil {
			t.Fatal(err)
		}
	}
	tick()
	checkAdvice(t, re, now, currentAdvice, 1)
	for _, change := range []struct {
		query string
		key   string
	}{
		{`UPDATE contact SET visibility='owner' WHERE id=$1`, contact},
		{`UPDATE company SET visibility='owner' WHERE id=$1`, company},
		{`UPDATE activity SET audience='workspace',captured_by='connector:other' WHERE id=$1`, mail.String()},
		{`UPDATE activity SET audience='selected' WHERE id=$1`, mail.String()},
		{`UPDATE activity SET internal_mail_authorization='{"connection_id":"a","owner_user_id":"b","provider":"gmail","generation":1,"enrolled_at":"2026-01-01","enrolled_by":"c","policy_since":"2026-01-01"}' WHERE id=$1`, mail.String()},
	} {
		if tag, err := re.Owner.Exec(re.wsCtx, change.query, change.key); err != nil || tag.RowsAffected() != 1 {
			t.Fatalf("narrow scope: %v %v", tag, err)
		}
		checkAdvice(t, re, now, hiddenAdvice, 1)
		tick()
		checkAdvice(t, re, now, currentAdvice, 1)
	}
	if _, err := re.Owner.Exec(re.wsCtx, `UPDATE activity SET internal_mail_authorization=jsonb_set(internal_mail_authorization,'{generation}','2'::jsonb) WHERE id=$1`, mail); err != nil {
		t.Fatal(err)
	}
	checkAdvice(t, re, now, currentAdvice, 1)
}

func TestHomeReviewRechecksUnknownMailSourcesWithoutDiscardingAdvice(t *testing.T) {
	t.Parallel()
	re, now, _ := reviewFixture(t)
	mail := createPrivateMail(t, re, false)
	if _, err := re.Owner.Exec(re.wsCtx, `UPDATE activity SET audience='workspace' WHERE id=$1`, mail); err != nil {
		t.Fatal(err)
	}
	if err := re.svc.Tick(re.wsCtx, now); err != nil {
		t.Fatal(err)
	}
	if _, err := re.Owner.Exec(re.wsCtx, `UPDATE home_review SET result=result-'activity_sources'`); err != nil {
		t.Fatal(err)
	}
	if _, err := re.Owner.Exec(re.wsCtx, `UPDATE activity SET audience='participants' WHERE id=$1`, mail); err != nil {
		t.Fatal(err)
	}
	checkAdvice(t, re, now, hiddenAdvice, 1)
	if err := re.svc.Tick(re.wsCtx, now.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	checkAdvice(t, re, now.Add(time.Minute), currentAdvice, 1)
}

func TestHomeReviewChecksNarrowerMailAtCommitAfterPublication(t *testing.T) {
	t.Parallel()
	for _, change := range []struct{ name, query string }{
		{"audience", `UPDATE activity SET audience='participants' WHERE id=@id`},
		{"archive", `UPDATE activity SET archived_at=now() WHERE id=@id`},
		{"unlink", `DELETE FROM activity_link WHERE activity_id=@id`},
	} {
		t.Run(change.name, func(t *testing.T) {
			t.Parallel()
			checkConcurrentPublication(t, change.query)
		})
	}
}

func checkConcurrentPublication(t *testing.T, query string) {
	t.Helper()
	re, now, deal := reviewFixture(t)
	mail, unrelated := createPrivateMail(t, re, false), createPrivateMail(t, re, false)
	if _, err := re.Owner.Exec(re.wsCtx, `UPDATE activity SET audience='workspace',created_at=$2,occurred_at=$2 WHERE id IN ($1,$3)`, mail, now.Add(-time.Hour), unrelated); err != nil {
		t.Fatal(err)
	}
	if _, err := re.Owner.Exec(re.wsCtx, `INSERT INTO activity_link(activity_id,entity_type,deal_id) VALUES ($1,'deal',$2)`, mail, deal); err != nil {
		t.Fatal(err)
	}
	version := func() int64 {
		t.Helper()
		var generation int64
		var pending int
		if err := re.Owner.QueryRow(re.wsCtx, `SELECT coalesce(sum(version),0), (SELECT count(*) FROM home_review_pending_mail) FROM home_day_version_everyone`).Scan(&generation, &pending); err != nil || pending != 0 {
			t.Fatalf("pending mail=%d: %v", pending, err)
		}
		return generation
	}
	before := version()
	// The publisher sees the original audience while the classifier has
	// written its verdict but has yet to commit.
	if err := database.WithTx(re.wsCtx, re.pool, func(writer pgx.Tx) error {
		for _, id := range []ids.UUID{unrelated, mail} {
			if _, err := writer.Exec(re.wsCtx, query, pgx.NamedArgs{"id": id}); err != nil {
				return err
			}
		}
		if err := re.svc.Tick(re.wsCtx, now); err != nil {
			return err
		}
		checkAdvice(t, re, now, currentAdvice, 1)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if delta := version() - before; delta != 1 {
		t.Fatalf("two statements advanced the shared cursor %d times, want once", delta)
	}
	checkAdvice(t, re, now, hiddenAdvice, 1)
}

func TestHomeReviewIgnoresRestrictionsRolledBackToASavepoint(t *testing.T) {
	t.Parallel()
	re, now, _ := reviewFixture(t)
	mail := createPrivateMail(t, re, false)
	if _, err := re.Owner.Exec(re.wsCtx, `UPDATE activity SET audience='workspace' WHERE id=$1`, mail); err != nil {
		t.Fatal(err)
	}
	if err := re.svc.Tick(re.wsCtx, now); err != nil {
		t.Fatal(err)
	}
	if err := database.WithTx(re.wsCtx, re.pool, func(writer pgx.Tx) error {
		inner, err := writer.Begin(re.wsCtx)
		if err != nil {
			return err
		}
		if _, err := inner.Exec(re.wsCtx, `UPDATE activity SET audience='participants' WHERE id=$1`, mail); err != nil {
			return err
		}
		return inner.Rollback(re.wsCtx)
	}); err != nil {
		t.Fatal(err)
	}
	checkAdvice(t, re, now, currentAdvice, 1)
}

func TestHomeReviewKeepsOnShiftRecoveryWithinHourlySlots(t *testing.T) {
	t.Parallel()
	re, _, deal := reviewFixture(t)
	now := time.Date(2026, 1, 5, 4, 0, 0, 0, time.UTC)
	tick := func(at time.Time) {
		t.Helper()
		if err := re.svc.Tick(re.wsCtx, at); err != nil {
			t.Fatal(err)
		}
	}
	tick(now)
	checkAdvice(t, re, now, currentAdvice, 1)
	if _, err := re.Owner.Exec(re.wsCtx, `UPDATE deal SET name='Changed' WHERE id=$1`, deal); err != nil {
		t.Fatal(err)
	}
	if _, err := re.Owner.Exec(re.wsCtx, `SELECT bump_home_access_version()`); err != nil {
		t.Fatal(err)
	}
	for _, delay := range []time.Duration{10 * time.Minute, 59 * time.Minute} {
		tick(now.Add(delay))
		checkAdvice(t, re, now.Add(delay), hiddenAdvice, 1)
	}
	tick(now.Add(time.Hour))
	checkAdvice(t, re, now.Add(time.Hour), currentAdvice, 2)
	var extras int
	if err := re.Owner.QueryRow(re.wsCtx, `SELECT count(*) FROM runner_job WHERE agent_spec='home_review' AND trigger_ref LIKE '%/recover/%'`).Scan(&extras); err != nil || extras != 0 {
		t.Fatalf("extra slots %d: %v", extras, err)
	}
}

func TestHomeReviewChecksProfileReadsAndLegacyAdviceAfterNarrowing(t *testing.T) {
	t.Parallel()
	for _, field := range []string{"legacy", "contact", "company"} {
		t.Run(field, func(t *testing.T) {
			t.Parallel()
			re, now, _ := reviewFixture(t)
			mail := createPrivateMail(t, re, false)
			if _, err := re.Owner.Exec(re.wsCtx, `UPDATE activity SET audience='workspace' WHERE id=$1`, mail); err != nil {
				t.Fatal(err)
			}
			if err := re.svc.Tick(re.wsCtx, now); err != nil {
				t.Fatal(err)
			}
			if _, err := re.Owner.Exec(re.wsCtx, `UPDATE home_review SET result=CASE WHEN $1::text='legacy' THEN result-'Access' ELSE result||jsonb_build_object('UsedTools',true,'reads',jsonb_build_array(jsonb_build_object('Kind',$1::text))) END`, field); err != nil {
				t.Fatal(err)
			}
			checkAdvice(t, re, now, currentAdvice, 1)
			if _, err := re.Owner.Exec(re.wsCtx, `UPDATE activity SET audience='participants' WHERE id=$1`, mail); err != nil {
				t.Fatal(err)
			}
			checkAdvice(t, re, now, hiddenAdvice, 1)
		})
	}
}

func TestHomeReviewRechecksHiddenAdviceAfterTheScheduledTime(t *testing.T) {
	t.Parallel()
	re, now, _ := reviewFixture(t)
	if err := re.svc.Tick(re.wsCtx, now); err != nil {
		t.Fatal(err)
	}
	checkAdvice(t, re, now, currentAdvice, 1)
	// The scheduling cutoff can precede the deadline in the model response.
	if _, err := re.Owner.Exec(re.wsCtx, `UPDATE home_review SET next_at=$1`, now.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	if _, err := re.Owner.Exec(re.wsCtx, `SELECT bump_home_access_version()`); err != nil {
		t.Fatal(err)
	}
	later := now.Add(15 * time.Minute)
	checkAdvice(t, re, later, hiddenAdvice, 1)
	if err := re.svc.Tick(re.wsCtx, later); err != nil {
		t.Fatal(err)
	}
	checkAdvice(t, re, later, lastAdvice, 1)
	var jobs int
	if err := re.Owner.QueryRow(re.wsCtx, `SELECT count(*) FROM runner_job WHERE agent_spec='home_review'`).Scan(&jobs); err != nil || jobs != 1 {
		t.Fatalf("jobs %d, want the original alone: %v", jobs, err)
	}
}

func TestDatedHomeReviewReturnsWithoutWaitingForAnotherModelCall(t *testing.T) {
	t.Parallel()
	for _, kind := range []string{"past deadline", "partial", "new day"} {
		t.Run(kind, func(t *testing.T) {
			t.Parallel()
			re, now, _ := reviewFixture(t)
			if err := re.svc.Tick(re.wsCtx, now); err != nil {
				t.Fatal(err)
			}
			later := now.Add(5 * time.Minute)
			if kind == "new day" {
				later = now.AddDate(0, 0, 1)
				re.svc = re.newService(re.scriptedPath)
			}
			deadline := now.Add(time.Minute)
			if kind == "partial" {
				deadline = now.Add(time.Hour)
			}
			// Simulate an earlier deadline or a portfolio that did not all fit.
			if _, err := re.Owner.Exec(re.wsCtx, `UPDATE home_review SET result = result ||
				jsonb_build_object('Next',@deadline::timestamptz,'Partial',@partial::boolean),next_at=@deadline`,
				pgx.NamedArgs{"deadline": deadline, "partial": kind == "partial"}); err != nil {
				t.Fatal(err)
			}
			if _, err := re.Owner.Exec(re.wsCtx, `SELECT bump_home_access_version()`); err != nil {
				t.Fatal(err)
			}
			reader, err := compose.IdentityService(re.pool).AuthenticateAgentByID(re.wsCtx, re.passportID)
			if err != nil {
				t.Fatal(err)
			}
			ctx := principal.WithActor(re.wsCtx, reader.Principal())
			version := func() string {
				t.Helper()
				tag, err := sellerday.HomeVersion(ctx, re.pool, later)
				if err != nil {
					t.Fatal(err)
				}
				return tag
			}
			hidden := version()
			checkAdvice(t, re, later, hiddenAdvice, 1)
			if err := re.svc.Tick(re.wsCtx, later); err != nil {
				t.Fatal(err)
			}
			checkAdvice(t, re, later, lastAdvice, 1)
			if version() == hidden {
				t.Fatal("a conditional request would keep the blank page")
			}
			var prepared time.Time
			if err := re.Owner.QueryRow(re.wsCtx, `SELECT reviewed_at FROM home_review`).Scan(&prepared); err != nil || !prepared.Equal(now) {
				t.Fatalf("expected original time %v, got %v: %v", now, prepared, err)
			}
		})
	}
}

func TestHomeReviewOnlyRechecksAdviceThatUsesANarrowedNote(t *testing.T) {
	t.Parallel()
	re, now, deal := reviewFixture(t)
	write := reviewWriter(t, re)
	used, unrelated := ids.NewV7(), ids.NewV7()
	for _, id := range []ids.UUID{used, unrelated} {
		write(`INSERT INTO activity (id,kind,subject,body,source,captured_by,audience,created_at,occurred_at)
 VALUES ($1,'note','Offer','The buyer asked for delivery details.','manual','system:demo','workspace',$2,$2)`, id, now.Add(-time.Hour))
	}
	write(`INSERT INTO activity_link(activity_id,entity_type,deal_id) VALUES ($1,'deal',$2)`, used, deal)
	if err := re.svc.Tick(re.wsCtx, now); err != nil {
		t.Fatal(err)
	}
	checkAdvice(t, re, now, currentAdvice, 1)
	const narrow = `UPDATE activity SET audience='participants' WHERE id=$1`
	write(narrow, unrelated)
	checkAdvice(t, re, now, lastAdvice, 1)
	if err := re.svc.Tick(re.wsCtx, now.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	checkAdvice(t, re, now.Add(time.Minute), lastAdvice, 1)
	write(narrow, used)
	checkAdvice(t, re, now.Add(time.Minute), hiddenAdvice, 1)
}

func TestHomePublicationAuditsRankWithoutCustomerWords(t *testing.T) {
	t.Parallel()
	re, now, deal := reviewFixture(t)
	if err := re.svc.Tick(re.wsCtx, now); err != nil {
		t.Fatal(err)
	}
	checkAdvice(t, re, now, currentAdvice, 1)
	var valid bool
	err := re.Owner.QueryRow(re.wsCtx, `SELECT evidence->'priorities'->0->>'state'='check'
 AND evidence->'priorities'->0->>'first'='true'
 AND evidence->'priorities'->0->>'position'='1'
 AND strpos(evidence::text,$1)=0 AND strpos(evidence::text,'Confirm the date')=0
 FROM audit_log WHERE entity_type='home_review' ORDER BY occurred_at DESC LIMIT 1`, deal).Scan(&valid)
	if err != nil || !valid {
		t.Fatalf("missing or overbroad priority audit: %v", err)
	}
}

func TestHomeReviewChecksSelectedMailAndNotesWhenMembershipEnds(t *testing.T) {
	t.Parallel()
	re, now, deal := reviewFixture(t)
	reader := re.sessionUser(t)
	other := re.colleague(t, "other@example.test")
	write := reviewWriter(t, re)
	used := selectedActivity(t, re, now, "note")
	unrelated := selectedActivity(t, re, now, "email")
	write(`INSERT INTO activity_link(activity_id,entity_type,deal_id) VALUES (@id,'deal',@deal)`, pgx.NamedArgs{"id": used, "deal": deal})
	scheduler := sellerday.Scheduler{DB: compose.InstallationDB(re.pool)}
	if _, err := scheduler.ReviewCounts(re.asRep(reader), now); !errors.Is(err, apperrors.ErrPermissionDenied) {
		t.Fatalf("seller counting reviews got %v, want permission denied", err)
	}
	check := func(want sellerday.ReviewCounts) {
		t.Helper()
		got, err := scheduler.ReviewCounts(principal.SystemActing(re.wsCtx, "system:metrics"), now)
		if err != nil || got != want {
			t.Fatalf("review counts %+v, want %+v: %v", got, want, err)
		}
	}
	check(sellerday.ReviewCounts{Missing: 1})
	if err := re.svc.Tick(re.wsCtx, now); err != nil {
		t.Fatal(err)
	}
	checkAdvice(t, re, now, currentAdvice, 1)
	check(sellerday.ReviewCounts{Current: 1})
	write(`UPDATE activity_audience_member SET subject_id=@other WHERE activity_id=@id`, pgx.NamedArgs{"other": other, "id": unrelated})
	checkAdvice(t, re, now, lastAdvice, 1)
	check(sellerday.ReviewCounts{Previous: 1})
	write(`DELETE FROM activity_audience_member WHERE activity_id=@id`, pgx.NamedArgs{"id": used})
	checkAdvice(t, re, now, hiddenAdvice, 1)
	check(sellerday.ReviewCounts{Hidden: 1})
}

func selectedActivity(t *testing.T, re *runnerEnv, now time.Time, kind string) ids.UUID {
	t.Helper()
	write := reviewWriter(t, re)
	reader := re.sessionUser(t)
	id := ids.NewV7()
	write(`INSERT INTO activity (id,kind,subject,body,source,captured_by,audience,created_at,occurred_at)
 VALUES (@id,@kind,'Offer','The buyer asked for delivery details.','manual','system:demo','selected',@at,@at)`, pgx.NamedArgs{"id": id, "kind": kind, "at": now.Add(-time.Hour)})
	write(`INSERT INTO activity_audience_member(activity_id,subject_type,subject_id,created_by)
 VALUES (@id,'user',@reader,'system:demo')`, pgx.NamedArgs{"id": id, "reader": reader})

	return id
}

func TestHomeReviewHidesAdviceWhenMembershipSourcesCannotBeChecked(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ kind, remove string }{
		{"call", `DELETE FROM activity_audience_member WHERE activity_id=@id`},
		{"note", `DELETE FROM activity WHERE id=@id`},
	} {
		t.Run(tc.kind, func(t *testing.T) {
			t.Parallel()
			re, now, _ := reviewFixture(t)
			id := selectedActivity(t, re, now, tc.kind)
			if err := re.svc.Tick(re.wsCtx, now); err != nil {
				t.Fatal(err)
			}
			checkAdvice(t, re, now, currentAdvice, 1)
			reviewWriter(t, re)(tc.remove, pgx.NamedArgs{"id": id})
			checkAdvice(t, re, now, hiddenAdvice, 1)
		})
	}
}

func reviewedMail(t *testing.T) (*runnerEnv, time.Time, ids.UUID, ids.UUID, string) {
	t.Helper()
	re, now, deal := reviewFixture(t)
	unrelated, used := createPrivateMail(t, re, false), createPrivateMail(t, re, false)
	write := reviewWriter(t, re)
	write(`UPDATE activity SET audience='workspace',created_at=@at,occurred_at=@at WHERE id=@id`, pgx.NamedArgs{"at": now.Add(-time.Hour), "id": used})
	write(`INSERT INTO activity_link(activity_id,entity_type,deal_id) VALUES (@id,'deal',@deal)`, pgx.NamedArgs{"id": used, "deal": deal})
	if err := re.svc.Tick(re.wsCtx, now); err != nil {
		t.Fatal(err)
	}
	checkAdvice(t, re, now, currentAdvice, 1)
	return re, now, unrelated, used, deal
}

func TestHomeReviewKeepsAdviceWhenUnrelatedMailIsArchived(t *testing.T) {
	t.Parallel()
	re, now, unrelated, used, deal := reviewedMail(t)
	archive := func(messages ...ids.UUID) {
		t.Helper()
		if err := database.WithTx(re.wsCtx, re.pool, func(tx pgx.Tx) error {
			hidden, err := activities.NewStore(re.DB()).HideCapturedNoiseTx(re.wsCtx, tx, messages)
			if hidden != len(messages) {
				t.Errorf("archived %d messages, want %d", hidden, len(messages))
			}
			return err
		}); err != nil {
			t.Fatal(err)
		}
	}
	// A portfolio change prevents the worker from replaying the original input.
	reviewWriter(t, re)(`UPDATE deal SET name=name || ' revised' WHERE id=@deal`, pgx.NamedArgs{"deal": deal})
	archive(unrelated)
	checkAdvice(t, re, now, lastAdvice, 1)
	if err := re.svc.Tick(re.wsCtx, now.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	checkAdvice(t, re, now.Add(time.Minute), lastAdvice, 1)
	var home briefapi.HomeDeals
	if status := re.Call(t, http.MethodGet, "/v1/home/deals", nil, nil, &home); status != http.StatusOK || home.Review == nil || home.Review.AsOf == nil || !home.Review.AsOf.Equal(now) || len(home.Review.Decisions) != 1 {
		t.Fatalf("Home lost the original review: status=%d review=%+v", status, home.Review)
	}
	archive(createPrivateMail(t, re, false), used)
	checkAdvice(t, re, now, hiddenAdvice, 1)
	if err := re.svc.Tick(re.wsCtx, now.Add(2*time.Minute)); err != nil {
		t.Fatal(err)
	}
	checkAdvice(t, re, now.Add(2*time.Minute), hiddenAdvice, 1)
}

func TestHomeReviewChecksTheMessageWhoseReachChanged(t *testing.T) {
	t.Parallel()
	for _, change := range []struct {
		name, query string
		afterTick   adviceState
	}{
		{"hidden", `UPDATE activity SET hidden_at=now() WHERE id=@id`, hiddenAdvice},
		{"unlinked", `DELETE FROM activity_link WHERE activity_id=@id`, hiddenAdvice},
		{"participant removed", `DELETE FROM activity_participant WHERE activity_id=@id`, currentAdvice},
		{"participant changed", `UPDATE activity_participant SET user_id=NULL WHERE activity_id=@id`, currentAdvice},
	} {
		t.Run(change.name, func(t *testing.T) {
			t.Parallel()
			re, now, unrelated, used, deal := reviewedMail(t)
			write := reviewWriter(t, re)
			write(`INSERT INTO activity_link(activity_id,entity_type,deal_id) VALUES (@id,'deal',@deal)`, pgx.NamedArgs{"id": unrelated, "deal": deal})
			checkAdvice(t, re, now, lastAdvice, 1)
			for _, id := range []ids.UUID{unrelated, used} {
				write(`INSERT INTO activity_participant(activity_id,user_id,role,address) VALUES(@id,@reader,'to','rep@example.test')`, pgx.NamedArgs{"id": id, "reader": re.sessionUser(t)})
			}
			write(change.query, pgx.NamedArgs{"id": unrelated})
			checkAdvice(t, re, now, lastAdvice, 1)
			write(change.query, pgx.NamedArgs{"id": used})
			checkAdvice(t, re, now, hiddenAdvice, 1)
			if err := re.svc.Tick(re.wsCtx, now.Add(time.Minute)); err != nil {
				t.Fatal(err)
			}
			checkAdvice(t, re, now.Add(time.Minute), change.afterTick, 1)
		})
	}
}

func TestHomeReviewChecksTheMessageUnderRetention(t *testing.T) {
	t.Parallel()
	re, now, unrelated, used, _ := reviewedMail(t)
	integration.HoldActivity(re.wsCtx, t, re.pool, unrelated)
	checkAdvice(t, re, now, lastAdvice, 1)
	integration.HoldActivity(re.wsCtx, t, re.pool, used)
	checkAdvice(t, re, now, hiddenAdvice, 1)
	if err := re.svc.Tick(re.wsCtx, now.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	checkAdvice(t, re, now.Add(time.Minute), hiddenAdvice, 1)
}

func TestHomeReviewProtectsBothEndsOfMovedLinks(t *testing.T) {
	t.Parallel()
	re, now, unrelated, used, _ := reviewedMail(t)
	another := createPrivateMail(t, re, false)
	write := reviewWriter(t, re)
	write(`INSERT INTO activity_link(activity_id,entity_type,deal_id) SELECT @id,'deal',deal_id FROM activity_link WHERE activity_id=@used`, pgx.NamedArgs{"id": unrelated, "used": used})
	const move = `UPDATE activity_link SET activity_id=@destination WHERE activity_id=@source`
	write(move, pgx.NamedArgs{"source": unrelated, "destination": another})
	checkAdvice(t, re, now, lastAdvice, 1)
	write(move, pgx.NamedArgs{"source": used, "destination": unrelated})
	checkAdvice(t, re, now, hiddenAdvice, 1)
}

func TestHomeReviewArchiveCannotMaskAChangeOfAuthority(t *testing.T) {
	t.Parallel()
	re, now, unrelated, _, _ := reviewedMail(t)
	reviewWriter(t, re)(`UPDATE activity SET archived_at=now(),captured_by='connector:other' WHERE id=@id`, pgx.NamedArgs{"id": unrelated})
	checkAdvice(t, re, now, hiddenAdvice, 1)
}

func TestHomeReviewChecksArchiveWithUnknownSources(t *testing.T) {
	t.Parallel()
	re, now, unrelated, _, _ := reviewedMail(t)
	write := reviewWriter(t, re)
	write(`UPDATE home_review SET result=result-'activity_sources'`)
	write(`UPDATE activity SET archived_at=now() WHERE id=@id`, pgx.NamedArgs{"id": unrelated})
	checkAdvice(t, re, now, hiddenAdvice, 1)
}

func TestHomeKeepsIndependentPrioritiesDuringAnAccessCheck(t *testing.T) {
	t.Parallel()
	re, now, _ := reviewFixture(t)
	secondReviewDeal(t, re, apptest.DiscoverSeededPipeline(t, re.AppEnv))
	re.brain.ScriptSteps(ai.FakeStep{Text: `{"final":{"first":"f1","decisions":[{"id":"f1","action":"act","why":"Call about the first deal.","review":""},{"id":"f2","action":"act","why":"Check the first buyer's terms before calling.","review":""}]}}`})
	if err := re.svc.Tick(re.wsCtx, now); err != nil {
		t.Fatal(err)
	}
	home := func() *briefapi.HomeReview {
		t.Helper()
		var day briefapi.HomeDeals
		if status := re.Call(t, http.MethodGet, "/v1/home/deals", nil, nil, &day); status != http.StatusOK || day.Review == nil {
			t.Fatalf("Home HTTP %d, review %+v", status, day.Review)
		}
		return day.Review
	}
	before := home()
	if before.First == nil || before.AsOf == nil || len(before.Decisions) != 2 {
		t.Fatalf("initial advice %+v", before)
	}
	if _, err := re.Owner.Exec(re.wsCtx, "SELECT bump_home_access_version()"); err != nil {
		t.Fatal(err)
	}
	waiting := home()
	if waiting.First == nil || *waiting.First != *before.First || len(waiting.Decisions) != 2 || waiting.AsOf == nil || !waiting.AsOf.Equal(*before.AsOf) || waiting.Coverage != briefapi.HomeReviewCoveragePending {
		t.Fatalf("lost dated priorities %+v", waiting)
	}
	reviewWriter(t, re)("UPDATE deal SET owner_id=NULL WHERE id=@deal", pgx.NamedArgs{"deal": strings.TrimPrefix(*before.First, "deal:")})
	after := home()
	if after.First == nil || *after.First == *before.First || len(after.Decisions) != 1 || after.AsOf == nil || !after.AsOf.Equal(*before.AsOf) {
		t.Fatalf("independent priority lost %+v", after)
	}
	d := after.Decisions[0]
	if d.Obligation != *after.First || d.Action != briefapi.HomeDecisionActionCheck || d.Why == "" || strings.Contains(d.Why, "first") || len(re.brain.Calls()) != 1 {
		t.Fatalf("unsafe advice %+v, calls %d", d, len(re.brain.Calls()))
	}
	reviewWriter(t, re)("UPDATE deal SET owner_id=NULL WHERE id=@deal", pgx.NamedArgs{"deal": strings.TrimPrefix(*after.First, "deal:")})
	if gone := home(); gone.AsOf != nil || gone.First != nil || len(gone.Decisions) != 0 {
		t.Fatalf("showed inaccessible work %+v", gone)
	}
}

func TestHomeRecoversTheOriginalWordsBesideNewWork(t *testing.T) {
	t.Parallel()
	re, _, _ := reviewFixture(t)
	now := recentKolkataMidnight(t, 0)
	if err := re.svc.Tick(re.wsCtx, now); err != nil {
		t.Fatal(err)
	}
	checkAdvice(t, re, now, currentAdvice, 1)
	secondReviewDeal(t, re, apptest.DiscoverSeededPipeline(t, re.AppEnv))
	if _, err := re.Owner.Exec(re.wsCtx, "SELECT bump_home_access_version()"); err != nil {
		t.Fatal(err)
	}
	later := now.Add(time.Minute)
	if err := re.svc.Tick(re.wsCtx, later); err != nil {
		t.Fatal(err)
	}
	checkAdvice(t, re, later, lastAdvice, 1)
	var day briefapi.HomeDeals
	if status := re.Call(t, http.MethodGet, "/v1/home/deals", nil, nil, &day); status != http.StatusOK || day.Review == nil || day.Review.AsOf == nil || !day.Review.AsOf.Equal(now) || len(day.Review.Decisions) != 1 || day.Review.Decisions[0].Why != "Confirm the date." {
		t.Fatalf("dated advice HTTP %d, review %+v", status, day.Review)
	}
}

func TestAnArchivedMessageCanStillSupportADatedDealPriority(t *testing.T) {
	t.Parallel()
	re, now, _, used, deal := reviewedMail(t)
	write := reviewWriter(t, re)
	write("UPDATE activity SET archived_at=now() WHERE id=@id", pgx.NamedArgs{"id": used})
	var day briefapi.HomeDeals
	if status := re.Call(t, http.MethodGet, "/v1/home/deals", nil, nil, &day); status != http.StatusOK || day.Review == nil || day.Review.AsOf == nil || !day.Review.AsOf.Equal(now) || day.Review.First == nil || *day.Review.First != "deal:"+deal {
		t.Fatalf("missing dated deal priority HTTP %d, review %+v", status, day.Review)
	}
	write("UPDATE activity SET hidden_at=now() WHERE id=@id", pgx.NamedArgs{"id": used})
	var hidden briefapi.HomeDeals
	if status := re.Call(t, http.MethodGet, "/v1/home/deals", nil, nil, &hidden); status != http.StatusOK || hidden.Review == nil || hidden.Review.First != nil || len(hidden.Review.Decisions) != 0 || len(re.brain.Calls()) != 1 {
		t.Fatalf("inaccessible source still supports advice HTTP %d, review %+v", status, hidden.Review)
	}
}

func TestHomeOrderSurvivesLossOfSharedProseAndEndsWithGrant(t *testing.T) {
	t.Parallel()
	re, _, deal := reviewFixture(t)
	now := recentKolkataMidnight(t, 0)
	if err := re.svc.Tick(re.wsCtx, now); err != nil {
		t.Fatal(err)
	}
	read := func() *briefapi.HomePlan { return readHomePlan(t, re) }
	before := read()
	if len(before.Items) != 1 || !strings.HasSuffix(before.Items[0].Why, "Confirm the date.") {
		t.Fatalf("initial plan %+v", before)
	}
	if _, err := re.Owner.Exec(re.wsCtx, "UPDATE report_projection_fence SET generation=generation+1"); err != nil {
		t.Fatal(err)
	}
	after := read()
	if after.Mode != briefapi.HomePlanModeDated || after.AsOf == nil || !after.AsOf.Equal(now) || len(after.Items) != 1 || after.Items[0].Obligation != "deal:"+deal || strings.Contains(after.Items[0].Why, "Confirm the date.") {
		t.Fatalf("dated plan %+v", after)
	}
	if status := re.Call(t, http.MethodPut, homeGrantPath, integration.AnyMap{"granted": false}, nil, nil); status != http.StatusOK {
		t.Fatalf("withdrawal: %d", status)
	}
	if last := read(); last.Mode != briefapi.HomePlanModeWorking || last.AsOf != nil || len(last.Items) != 0 {
		t.Fatalf("withdrawn plan %+v", last)
	}
	var left int
	if err := re.Owner.QueryRow(re.wsCtx, "SELECT count(*) FROM home_priority_order").Scan(&left); err != nil || left != 0 || len(re.brain.Calls()) != 1 {
		t.Fatalf("retained %d, calls %d: %v", left, len(re.brain.Calls()), err)
	}
}

func TestHomeOrderUpgradesOnRotationAndForgetsDirectRevocation(t *testing.T) {
	t.Parallel()
	re, now, deal := reviewFixture(t)
	if err := re.svc.Tick(re.wsCtx, now); err != nil {
		t.Fatal(err)
	}
	// A publication from before the upgrade has a continuity proof but no order.
	write := reviewWriter(t, re)
	write("DELETE FROM home_priority_order")
	if status := re.Call(t, http.MethodPut, homeGrantPath, integration.AnyMap{"granted": true}, nil, nil); status != http.StatusOK {
		t.Fatalf("rotate: %d", status)
	}
	var home briefapi.HomeDeals
	if status := re.Call(t, http.MethodGet, "/v1/home/deals", nil, nil, &home); status != http.StatusOK || home.Plan == nil || len(home.Plan.Items) != 1 || home.Plan.Items[0].Obligation != "deal:"+deal || home.Plan.Mode != briefapi.HomePlanModeDated {
		t.Fatalf("after rotation %d %+v", status, home.Plan)
	}
	write("UPDATE passport SET revoked_at=now() WHERE id=(SELECT passport_id FROM agent_standing_grant WHERE agent_spec='home_review')")
	var saved bool
	if err := re.Owner.QueryRow(re.wsCtx, "SELECT EXISTS(SELECT FROM home_priority_order)").Scan(&saved); err != nil || saved {
		t.Fatalf("survived direct revocation: %v %v", saved, err)
	}
}

func TestHomeOrderRequiresProofBeforeReplacingChoices(t *testing.T) {
	t.Parallel()
	re, now, _ := reviewFixture(t)
	if err := re.svc.Tick(re.wsCtx, now); err != nil {
		t.Fatal(err)
	}
	write := reviewWriter(t, re)
	write("UPDATE home_review SET reviewed_at=reviewed_at+interval '1 minute', cursor_hash=cursor_hash, result=result-'continuity'")
	var count int
	if err := re.Owner.QueryRow(re.wsCtx, "SELECT jsonb_array_length(choices) FROM home_priority_order").Scan(&count); err != nil || count != 1 {
		t.Fatalf("lost choice after missing proof: %d %v", count, err)
	}
	write("UPDATE home_review SET cursor_hash=cursor_hash, result=result || '{\"Decisions\":[],\"Partial\":false}'::jsonb")
	if err := re.Owner.QueryRow(re.wsCtx, "SELECT jsonb_array_length(choices) FROM home_priority_order").Scan(&count); err != nil || count != 0 {
		t.Fatalf("quiet review retained choices: %d %v", count, err)
	}
}

func TestHomeOrderOutlastsTheDelegateButNotItsRevocation(t *testing.T) {
	t.Parallel()
	re, now, deal := reviewFixture(t)
	if err := re.svc.Tick(re.wsCtx, now); err != nil {
		t.Fatal(err)
	}
	write := reviewWriter(t, re)
	write("UPDATE passport SET created_at=now()-interval '29 days', expires_at=now()-interval '1 day' WHERE id=(SELECT passport_id FROM home_review)")
	read := func() *briefapi.HomePlan { return readHomePlan(t, re) }
	if p := read(); p.Mode != briefapi.HomePlanModeDated || len(p.Items) != 1 || p.Items[0].Obligation != "deal:"+deal || strings.Contains(p.Items[0].Why, "Confirm the date.") {
		t.Fatalf("expired delegate %+v", p)
	}
	write("UPDATE passport SET revoked_at=now() WHERE id=(SELECT passport_id FROM agent_standing_grant WHERE agent_spec='home_review')")
	if p := read(); p.Mode != briefapi.HomePlanModeWorking || p.AsOf != nil || len(p.Items) != 0 {
		t.Fatalf("revoked delegate %+v", p)
	}
}

func readHomePlan(t *testing.T, re *runnerEnv) *briefapi.HomePlan {
	t.Helper()
	var home briefapi.HomeDeals
	if status := re.Call(t, http.MethodGet, "/v1/home/deals", nil, nil, &home); status != http.StatusOK || home.Plan == nil {
		t.Fatalf("Home HTTP %d plan %+v", status, home.Plan)
	}
	return home.Plan
}

func TestHomeKeepsExplanationsAcrossExternalDomainChanges(t *testing.T) {
	t.Parallel()
	re, _, deal := reviewFixture(t)
	now := recentKolkataMidnight(t, 0)
	secondReviewDeal(t, re, apptest.DiscoverSeededPipeline(t, re.AppEnv))
	domains := func(name string) []integration.AnyMap {
		return []integration.AnyMap{{"domain": name, "is_primary": true}}
	}
	company := re.created(t, "/v1/companies", integration.AnyMap{"display_name": "Other", "source": "manual", "domains": domains("other.example")})
	write := reviewWriter(t, re)
	write(`INSERT INTO company(id, display_name, is_anchor, source, captured_by) VALUES (@id, 'Our Company',true,'manual','human:test')`, pgx.NamedArgs{"id": ids.NewV7()})
	write(`INSERT INTO company_domain (company_id, domain, domain_folded, is_primary, source, captured_by)
 SELECT id,'ours.example','ours.example',false,'manual','human:test' FROM company WHERE is_anchor`)
	re.brain.ScriptSteps(ai.FakeStep{Text: `{"final":{"first":"f1","decisions":[{"id":"f1","action":"act","why":"Confirm the date.","review":""},{"id":"f2","action":"act","why":"Ask for quantities.","review":""}]}}`})
	if err := re.svc.Tick(re.wsCtx, now); err != nil {
		t.Fatal(err)
	}
	check := func() {
		t.Helper()
		plan := readHomePlan(t, re)
		if plan.AsOf == nil || !plan.AsOf.Equal(now) || len(plan.Items) != 2 || len(re.brain.Calls()) != 1 {
			t.Fatalf("lost original review: %+v", plan)
		}
		for i, why := range []string{"Confirm the date.", "Ask for quantities."} {
			d := plan.Items[i]
			if d.Action != briefapi.HomeDecisionActionAct || d.PriorityOnly != nil || !strings.HasSuffix(d.Why, why) {
				t.Fatalf("lost explanation %d: %+v", i, d)
			}
		}
	}
	check()
	if code := re.Call(t, http.MethodPatch, "/v1/companies/"+company, integration.AnyMap{"domains": domains("new.example")}, map[string]string{"If-Match": "1"}, nil); code != http.StatusOK {
		t.Fatalf("edit domain: %d", code)
	}
	check()
	write("UPDATE deal SET name='Renamed' WHERE id=@deal", pgx.NamedArgs{"deal": deal})
	if code := re.Call(t, http.MethodPatch, "/v1/companies/"+company, integration.AnyMap{"domains": domains("third.example")}, map[string]string{"If-Match": "2"}, nil); code != http.StatusOK {
		t.Fatalf("replace domain: %d", code)
	}
	check()
	write("DELETE FROM company_domain WHERE company_id=@company AND domain='new.example'", pgx.NamedArgs{"company": company})
	check()
	tag, err := re.Owner.Exec(re.wsCtx, `UPDATE company_domain SET archived_at=CASE WHEN domain='third.example' THEN now() ELSE archived_at END
 WHERE domain IN ('ours.example', 'third.example')`)
	if err != nil || tag.RowsAffected() != 2 {
		t.Fatalf("mixed domain update: %v, %v", tag, err)
	}
	check()
	write("UPDATE company_domain SET archived_at=now() WHERE domain='ours.example'")
	pending := readHomePlan(t, re)
	if len(pending.Items) != 2 {
		t.Fatalf("lost priorities: %+v", pending)
	}
	for _, d := range pending.Items {
		if d.PriorityOnly == nil || !*d.PriorityOnly || d.Action != briefapi.HomeDecisionActionCheck || strings.Contains(d.Why, "Confirm the date") || strings.Contains(d.Why, "Ask for quantities") {
			t.Fatalf("trusted domain removal kept shared advice: %+v", d)
		}
	}
}

func TestHomeReusesAQuietDealUntilTheSignedOrderChanges(t *testing.T) {
	t.Parallel()
	re, now, deal := reviewFixture(t)
	owner := re.colleague(t, "seller@example.test")
	if status := re.Call(t, http.MethodPatch, "/v1/deals/"+deal, integration.AnyMap{"owner_id": owner.String()}, nil, nil); status != http.StatusOK {
		t.Fatalf("delegate deal: %d", status)
	}
	write := reviewWriter(t, re)
	note := re.created(t, "/v1/activities", integration.AnyMap{"kind": "note", "source": "manual", "subject": "Budget frozen", "body": "The buyer paused spending.", "links": []integration.AnyMap{{"entity_type": "deal", "entity_id": deal}}})
	write(`UPDATE activity SET created_at=@day,occurred_at=@day,captured_by=@author WHERE id=@note`, pgx.StrictNamedArgs{"day": now.AddDate(0, 0, -60), "author": "user:" + owner.String(), "note": note})
	const reply = `{"final":{"first":"","decisions":[{"id":"f1","action":"routine","why":"Budget frozen.","evidence":"r3","review":""}]}}`
	re.brain = ai.NewFakeClient().Script(reply, reply)
	path, err := compose.NewLocalModelPath(ai.FakeRoutingConfig(), ai.WithFakeClient(re.brain), ai.WithoutResultCache())
	if err != nil {
		t.Fatal(err)
	}
	re.svc = re.newService(path, compose.WithHomeReviewer(path.HomeReview))
	tick := func(want int) {
		t.Helper()
		if err := re.svc.Tick(re.wsCtx, now); err != nil {
			t.Fatal(err)
		}
		checkAdvice(t, re, now, currentAdvice, want)
		now = now.AddDate(0, 0, 1)
	}
	attachSignedOrder := func() {
		id := ids.NewV7()
		write(`INSERT INTO attachment(id,entity_type,entity_id,filename,storage_key,signed_on,source,captured_by)
 VALUES (@id,'deal',@deal,'Order.pdf',@key,'2025-12-30','manual',@author)`, pgx.StrictNamedArgs{"id": id, "deal": deal, "key": id.String(), "author": "user:" + owner.String()})
	}
	attachSignedOrder()
	tick(1)
	tick(1)
	write(`UPDATE attachment SET archived_at=@now WHERE entity_id=@deal AND entity_type='deal'`, pgx.StrictNamedArgs{"now": now, "deal": deal})
	attachSignedOrder()
	tick(2)
}
