// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package capture

import (
	"context"
	"log/slog"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose"
	capturemod "github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/platform/config"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/ports/model"
)

// promptRecorder answers every thread as ordinary and keeps what it was shown.
type promptRecorder struct {
	medicalDocumentBrain
	prompts []string
}

func (b *promptRecorder) Complete(ctx context.Context, req model.Request) (model.Response, error) {
	b.prompts = append(b.prompts, req.Messages[0].Content)
	return b.medicalDocumentBrain.Complete(ctx, req)
}

// An answer about the visible mail opens that mail alone. The hidden mail stays
// held and unread, and it is asked about once it returns.
func TestAVisibleReplyOpensWhileTheHiddenMailWaitsForItsOwnAnswer(t *testing.T) {
	t.Parallel()
	for name, separate := range map[string]string{"one check a mail": "true", "one check a thread": "false"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			hiddenMailWaitsForItsOwnAnswer(t, separate)
		})
	}
}

func hiddenMailWaitsForItsOwnAnswer(t *testing.T, separate string) {
	t.Helper()
	env := newCaptureEnv(t)
	e := env.e
	allowSharedPosture(t, e)
	setPosture(t, env, e.Rep1, capturemod.PostureClassified)
	const sender, root, reply = "buyer@vendor.example", "hidden-root@vendor.example", "visible-reply@vendor.example"
	env.sync(t, email(sender, "Buyer", captureOwner, root, ""))
	env.sync(t, email(sender, "Buyer", captureOwner, reply, root))
	first, second := activityIDOf(t, e, root), activityIDOf(t, e, reply)
	exec := func(sql string, args pgx.StrictNamedArgs) {
		t.Helper()
		if err := database.WithTx(e.Admin(), e.Pool, func(tx pgx.Tx) error {
			_, err := tx.Exec(t.Context(), sql, args)
			return err
		}); err != nil {
			t.Fatal(err)
		}
	}
	exec(`UPDATE activity SET subject = 'Hidden subject', body = 'Hidden text' WHERE id = @id`, pgx.StrictNamedArgs{"id": first})
	exec(`UPDATE activity SET hidden_at = now(), hidden_by = @seat WHERE id = @id`, pgx.StrictNamedArgs{"id": first, "seat": e.Rep1})

	reg, err := config.NewRegistry([]config.Any{capturemod.RequireMailRevision})
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Load(reg, config.Sources{Environ: []string{capturemod.RequireMailRevision.Env() + "=" + separate}})
	if err != nil {
		t.Fatal(err)
	}
	ctx := config.WithBound(t.Context(), cfg)
	brain := &promptRecorder{medicalDocumentBrain: medicalDocumentBrain{kind: "ordinary"}}
	engine := compose.NewConfidentialityVerdictEngine(e.Pool, brain, slog.Default())
	pass := func(step string, wantCalls int, wantFirst, wantSecond string) {
		t.Helper()
		if err := engine.RunWorkspace(ctx, 0); err != nil {
			t.Fatal(err)
		}
		if _, err := engine.FinishSettledThreads(ctx); err != nil {
			t.Fatal(err)
		}
		gotFirst, _ := audienceOf(t, e, first)
		gotSecond, _ := audienceOf(t, e, second)
		if brain.calls != wantCalls || gotFirst != wantFirst || gotSecond != wantSecond {
			t.Fatalf("%s: %d model calls, hidden mail %q, reply %q; want %d, %q, %q",
				step, brain.calls, gotFirst, gotSecond, wantCalls, wantFirst, wantSecond)
		}
		exec(`UPDATE capture_thread_verdict SET next_attempt_at = now() - interval '1 minute' WHERE status = 'pending' AND thread_key = @thread`,
			pgx.StrictNamedArgs{"thread": root})
	}

	pass("the first mail is hidden", 1, "participants", "workspace")
	if strings.Contains(brain.prompts[0], "Hidden") {
		t.Fatalf("the model was shown hidden mail: %s", brain.prompts[0])
	}
	pass("a second pass", 1, "participants", "workspace")
	if got := threadVerdictStatus(t, e, e.Rep1, root); got != capturemod.VerdictPending {
		t.Fatalf("the thread's question is %q, want it pending for the hidden mail", got)
	}

	exec(`UPDATE activity SET hidden_at = NULL, hidden_by = NULL WHERE id = @id`, pgx.StrictNamedArgs{"id": first})
	pass("the first mail returned", 2, "workspace", "workspace")
}
