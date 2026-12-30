// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package main

// `worker homecompare` runs the current Home review and the second model for one
// reader on a local database of made-up records, in a few scheduler passes. It then
// writes the report and the cases into the plan's private directory.

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"strings"
	"time"

	"github.com/margince/margince/backend/internal/compose"
	"github.com/margince/margince/backend/internal/compose/sellerday"
	"github.com/margince/margince/backend/internal/modules/ai"
	"github.com/margince/margince/backend/internal/platform/config"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// No database marks itself as made up, so whoever runs the command says so.
var errNotMadeUp = errors.New("pass --made-up-records to confirm the database holds made-up records: the case file keeps record text, and the current review can change records")

// exportBudget bounds the access checks of the case file after an interrupt.
const exportBudget = time.Minute

// passLimit bounds the passes run while the reader's review waits behind other due jobs.
const passLimit = 5

// maxWindow is the longest plan window the comparison accepts.
const maxWindow = 72 * time.Hour

type homeCompareFlags struct {
	dsn, routing, tier, dir  string
	reader, reviewer, role   string
	at                       time.Time
	window                   time.Duration
	budgetMicros, callMicros int64
	limit, minimum           int
	madeUpRecords            bool
}

func parseHomeCompareFlags(args []string, now time.Time) (homeCompareFlags, error) {
	f := homeCompareFlags{at: now}
	fs := flag.NewFlagSet("worker homecompare", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.StringVar(&f.dsn, "dsn", "", "app connection string of the local database")
	fs.StringVar(&f.routing, "routing", "", "file whose seeds.ai_routing binds both models, such as a file in config/presets")
	fs.StringVar(&f.tier, "tier", string(ai.TierFrontier), "tier of the second model; it must be in the home_review ladder")
	fs.StringVar(&f.dir, "dir", ".tmp/homecompare", "private directory for the plan, report and cases; made with mode 0700")
	fs.StringVar(&f.reader, "reader", "", "sign-in email of the reader")
	fs.StringVar(&f.reviewer, "reviewer", "", "sign-in email of the reviewer, who is not the reader")
	fs.StringVar(&f.role, "role", "rep", "role of the reader: rep, or manager for a team lead")
	fs.Func("at", "start of the passes in RFC 3339, not later than now; inside the reader's working hours (default now)", func(value string) error {
		at, err := time.Parse(time.RFC3339, value)
		f.at = at
		return err
	})
	fs.DurationVar(&f.window, "window", time.Hour, "length of the plan window, at most 72h")
	fs.Int64Var(&f.budgetMicros, "budget-micros", 200_000, "most the reader's plan may spend, in millionths of a US dollar")
	fs.Int64Var(&f.callMicros, "max-call-micros", 50_000, "most one call may cost, in millionths of a US dollar")
	fs.IntVar(&f.limit, "limit", 1, "most cases the plan takes")
	fs.IntVar(&f.minimum, "minimum", 1, "cases the plan needs before it can pass")
	fs.BoolVar(&f.madeUpRecords, "made-up-records", false, "confirm the database holds made-up records only")
	if err := fs.Parse(args); err != nil {
		return f, err
	}
	switch {
	case fs.NArg() > 0:
		return f, fmt.Errorf("unexpected argument %q", fs.Arg(0))
	case !f.madeUpRecords:
		return f, errNotMadeUp
	case f.dsn == "" || f.routing == "" || f.reader == "" || f.reviewer == "":
		return f, errors.New("--dsn, --routing, --reader and --reviewer are required")
	}
	return f, f.validate(now)
}

// validate checks what the plan would refuse, so each mistake gets its own message.
func (f homeCompareFlags) validate(now time.Time) error {
	switch {
	case f.at.After(now):
		// The runner claims only jobs whose due time has passed by the database clock.
		return fmt.Errorf("--at %s is later than now: the pass claims only reviews already due", f.at.Format(time.RFC3339))
	case f.role != "rep" && f.role != "manager":
		return fmt.Errorf("--role is %q: use rep or manager", f.role)
	case f.window <= 0 || f.window > maxWindow:
		return fmt.Errorf("--window is %s: use more than 0 and at most %s", f.window, maxWindow)
	case f.minimum < 1 || f.limit < f.minimum:
		return fmt.Errorf("--minimum is %d and --limit %d: use at least 1 for both, with --minimum no more than --limit", f.minimum, f.limit)
	case f.callMicros <= 0 || f.budgetMicros < f.callMicros:
		return fmt.Errorf("--max-call-micros is %d and --budget-micros %d: use more than 0, with the budget at least one call", f.callMicros, f.budgetMicros)
	case strings.EqualFold(strings.TrimSpace(f.reader), strings.TrimSpace(f.reviewer)):
		return errors.New("--reviewer names the reader: the reviewer must be another member")
	}
	return nil
}

func runHomeCompare(ctx context.Context, args []string, stdout io.Writer) error {
	f, err := parseHomeCompareFlags(args, time.Now())
	if err != nil {
		return fmt.Errorf("homecompare: %w", err)
	}
	routing, err := compose.RoutingFromDeployConfig(f.routing)
	if err != nil {
		return err
	}
	// The routing file names providers and never keys; each key comes from the environment.
	routing = routing.WithKeys(config.FromOS)
	if err := os.MkdirAll(f.dir, 0o700); err != nil {
		return err
	}
	pool, err := database.NewPool(ctx, f.dsn)
	if err != nil {
		return err
	}
	defer pool.Close()
	if err := compose.AssertRuntimeRole(ctx, pool); err != nil {
		return err
	}
	plan, err := homeComparePlan(f, func(email string) (ids.UUID, error) { return compose.HomeComparisonMember(ctx, pool, email) })
	if err != nil {
		return err
	}
	// The pass runs at --at, and the clock moves on from there in real time.
	offset := time.Until(f.at)
	now := func() time.Time { return time.Now().Add(offset) }
	log := slog.New(slog.NewTextHandler(stdout, &slog.HandlerOptions{Level: slog.LevelWarn}))
	trial, service, err := compose.NewHomeComparisonRun(ctx, pool, compose.HomeComparisonModels{Routing: routing, Tier: ai.Tier(f.tier)}, plan, now, log)
	if err != nil {
		return err
	}
	defer trial.Stop()
	stop := context.AfterFunc(ctx, trial.Stop)
	defer stop()
	passErr := homeComparePasses(ctx, service, trial, now, plan.End)
	// An interrupted pass still writes what it measured.
	written, cancel := context.WithTimeout(context.WithoutCancel(ctx), exportBudget)
	defer cancel()
	reviewer := principal.WithActor(written, principal.Principal{Type: principal.PrincipalHuman, UserID: plan.Reviewer})
	return errors.Join(passErr, writeHomeComparison(reviewer, stdout, trial))
}

// homeComparePasses runs scheduler passes until the plan sees a live review. One
// pass claims a few due jobs for the whole installation, oldest first.
func homeComparePasses(ctx context.Context, service *compose.RunnerService, trial *sellerday.Comparison, now func() time.Time, end time.Time) error {
	for range passLimit {
		err := service.Tick(principal.WithCorrelationID(ctx, ids.NewV7()), now())
		trial.Wait()
		if err != nil || ctx.Err() != nil {
			return errors.Join(err, ctx.Err())
		}
		if trial.Observed() > 0 || !now().Before(end) {
			return nil
		}
	}
	return nil
}

func homeComparePlan(f homeCompareFlags, member func(string) (ids.UUID, error)) (sellerday.ComparisonPlan, error) {
	reader, err := member(f.reader)
	if err != nil {
		return sellerday.ComparisonPlan{}, err
	}
	reviewer, err := member(f.reviewer)
	if err != nil {
		return sellerday.ComparisonPlan{}, err
	}
	return sellerday.ComparisonPlan{
		Directory: f.dir, Role: f.role, ID: ids.NewV7(), Reader: reader, Reviewer: reviewer,
		Start: f.at, End: f.at.Add(f.window), BudgetMicros: f.budgetMicros, MaxCallMicros: f.callMicros,
		Limit: f.limit, Minimum: f.minimum,
	}, nil
}

func writeHomeComparison(reviewer context.Context, stdout io.Writer, trial *sellerday.Comparison) error {
	report, cases, err := trial.Export(reviewer)
	if err != nil {
		return err
	}
	// A failed save of the totals still leaves totals worth printing.
	summary, saveErr := trial.Report(reviewer)
	fresh := summary.FreshStart
	_, printErr := fmt.Fprintf(stdout, "cases %d (fresh start %d), left out %d, failed %d\n"+
		"current Home: %d calls, %d micros, %s; second model: %d calls, %d micros, %s\n"+
		"fresh starts: current Home %d calls, %d micros, %s; second model %d calls, %d micros, %s\n"+
		"report: %s\ncases (record text, both answers by name): %s\n",
		summary.Eligible-summary.Excluded, fresh.Eligible-fresh.Excluded, summary.Excluded, summary.Failed,
		summary.LiveCost.Usage.Calls, summary.LiveCost.Usage.Micros, summary.LiveCost.Duration,
		summary.CandidateCost.Usage.Calls, summary.CandidateCost.Usage.Micros, summary.CandidateCost.Duration,
		fresh.LiveCost.Usage.Calls, fresh.LiveCost.Usage.Micros, fresh.LiveCost.Duration,
		fresh.CandidateCost.Usage.Calls, fresh.CandidateCost.Usage.Micros, fresh.CandidateCost.Duration,
		report, cases)
	if summary.Eligible == 0 {
		_, hintErr := fmt.Fprintf(stdout, "no case: the reader needs Home review on, working hours that hold --at, and a review due by then that calls the model. "+
			"Each pass claims only a few due jobs for the whole installation, oldest first, so %d passes may not reach the reader's\n", passLimit)
		printErr = errors.Join(printErr, hintErr)
	}
	return errors.Join(saveErr, printErr)
}
