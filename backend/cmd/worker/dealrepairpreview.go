// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package main

// `worker deal-repair-preview` lists what may need repair by hand on deals:
// repeated win-chance reductions and close dates. It reads and writes nothing.

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/margince/margince/backend/internal/compose"
	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

const repairPreviewName = "deal-repair-preview"

func runDealRepairPreview(ctx context.Context, pool *pgxpool.Pool, args []string, stdout io.Writer) error {
	fs := flag.NewFlagSet(repairPreviewName, flag.ContinueOnError)
	fs.SetOutput(stdout)
	workspace := fs.String("workspace", "", "workspace id to report on (required)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *workspace == "" {
		return errors.New(repairPreviewName + ": --workspace is required")
	}
	wsID, err := ids.Parse(*workspace)
	if err != nil {
		return fmt.Errorf("%s: --workspace is not an id: %w", repairPreviewName, err)
	}
	if err := requireInstallationWorkspace(ctx, pool, repairPreviewName, wsID); err != nil {
		return err
	}
	ctx = principal.SystemActing(ctx, "system:deal_repair_preview")

	store := deals.NewStore(database.ForInstallation(pool), compose.DealsInstallation())
	reductions, err := store.PreviewRepeatedReductions(ctx)
	if err != nil {
		return err
	}
	dates, err := compose.NewCloseDateCorrector(pool, slog.New(slog.DiscardHandler)).PreviewCloseDates(ctx)
	if err != nil {
		return err
	}
	return writeRepairPreview(stdout, reductions, dates)
}

// writeRepairPreview renders both tables. Every row is a question for a person:
// neither list says that a value is wrong.
func writeRepairPreview(stdout io.Writer, reductions []deals.RepeatedReduction, dates []deals.CloseDatePreviewRow) error {
	w := tabwriter.NewWriter(stdout, 0, 0, 2, ' ', 0)
	_, _ = fmt.Fprintf(w, "Win chance lowered more than once by the same message: %d group(s)\n", len(reductions))
	for _, group := range reductions {
		writeReductionGroup(w, group)
	}
	_, _ = fmt.Fprintf(w, "\nClose dates to look at: %d deal(s)\n", len(dates))
	if len(dates) > 0 {
		_, _ = fmt.Fprintln(w, "DEAL\tNAME\tCLOSE DATE\tSET BY\tSWEEP WOULD\tNEW DATE")
	}
	for _, row := range dates {
		proposed := "-"
		if row.ProposedClose != nil {
			proposed = row.ProposedClose.Format(time.DateOnly)
		}
		_, _ = fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\t%s\n", row.DealID, row.DealName,
			row.ExpectedClose.Format(time.DateOnly), row.Provenance, row.Action, proposed)
	}
	_, _ = fmt.Fprintln(w, "\nNothing was changed. Review each row before you restore a value.")
	if err := w.Flush(); err != nil {
		return fmt.Errorf("%s: writing the report: %w", repairPreviewName, err)
	}
	return nil
}

func writeReductionGroup(w io.Writer, group deals.RepeatedReduction) {
	messages := make([]string, len(group.MessageIDs))
	for i, id := range group.MessageIDs {
		messages[i] = id.String()
	}
	later := "none"
	if group.LatestLaterAt != nil {
		later = fmt.Sprintf("%d, latest %s", group.LaterEvidence, group.LatestLaterAt.Format(time.DateOnly))
	}
	_, _ = fmt.Fprintf(w, "\nDeal %s  %s (%s)\nMessages: %s\nLater buyer messages: %s\n",
		group.DealID, group.DealName, group.Status, strings.Join(messages, " "), later)
	_, _ = fmt.Fprintln(w, "CORRECTION\tAPPLIED\tBEFORE\tAFTER\tSTATE")
	for _, r := range group.Reductions {
		before := fmt.Sprintf("%d%%", r.Before)
		if r.BeforeAssumed {
			before += " (stage today)"
		}
		_, _ = fmt.Fprintf(w, "%s\t%s\t%s\t%d%%\t%s\n",
			r.CorrectionID, r.AppliedAt.Format(time.DateOnly), before, r.After, reductionState(r))
	}
}

func reductionState(r deals.ProbabilityReduction) string {
	switch {
	case r.Reversed:
		return "undone"
	case r.Untouched:
		return "Undo available"
	default:
		return "changed since"
	}
}
