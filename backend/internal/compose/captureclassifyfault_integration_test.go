// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package compose

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/compose/integration"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/ports/model"
)

// faultOnSubjectBrain fails every call whose prompt holds poison with a
// provider fault that is neither a decline nor a deferral. Every other call is
// answered as scriptedClassifyBrain answers it.
type faultOnSubjectBrain struct {
	scriptedClassifyBrain
	poison string
	asked  int // calls whose prompt held poison
}

func (b *faultOnSubjectBrain) Complete(ctx context.Context, req model.Request) (model.Response, error) {
	if strings.Contains(req.Messages[0].Content, b.poison) {
		b.asked++
		return model.Response{}, errors.New("provider: 500 internal error")
	}
	return b.scriptedClassifyBrain.Complete(ctx, req)
}

// The fault on one message splits its batch, and the others are labelled in
// the same run. The failing message waits the retry backoff before it is asked
// again.
func TestAMessageWhoseCallKeepsFailingWaitsAndTheRestAreLabelled(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	poison := seedUnlabeledEmail(t, e, "poison subject")
	others := []ids.UUID{seedUnlabeledEmail(t, e, "first ordinary mail"), seedUnlabeledEmail(t, e, "second ordinary mail")}
	brain := &faultOnSubjectBrain{poison: "poison subject"}
	classifier := NewCaptureClassifier(e.Pool, brain, slog.New(slog.DiscardHandler))

	if err := classifier.RunWorkspace(asClassifyPass(e), 0); err != nil {
		t.Fatalf("a fault on one message failed the whole pass: %v", err)
	}
	for _, id := range others {
		if labelOf(t, e, id) == nil {
			t.Errorf("message %s was not labelled in the run that met the fault", id)
		}
	}
	if labelOf(t, e, poison) != nil {
		t.Fatal("the failing message was labelled")
	}
	waiting := e.WsCount(t, `SELECT count(*) FROM activity
		WHERE id = $1 AND capture_label_retry_at > now() + make_interval(secs => $2)`,
		poison, (verdictRetryBackoff - 5*time.Second).Seconds())
	if waiting != 1 {
		t.Fatalf("the failing message waits %d times, want one wait of the %s backoff", waiting, verdictRetryBackoff)
	}

	asked := brain.asked
	if err := classifier.RunWorkspace(asClassifyPass(e), 0); err != nil {
		t.Fatalf("the second run: %v", err)
	}
	if brain.asked != asked {
		t.Errorf("the failing message was asked again before its backoff ran out: %d calls, want %d", brain.asked, asked)
	}

	e.WsExec(t, `UPDATE activity SET capture_label_retry_at = now() - interval '1 second' WHERE id = $1`, poison)
	if err := classifier.RunWorkspace(asClassifyPass(e), 0); err != nil {
		t.Fatalf("the run after the backoff: %v", err)
	}
	if brain.asked == asked {
		t.Error("the failing message was not asked again once its backoff ran out")
	}
}

// A wait answers for the text the model could not read. An edit to the
// subject offers the message again at once.
func TestAnEditedMessageIsAskedAgainBeforeItsBackoffEnds(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	poison := seedUnlabeledEmail(t, e, "poison subject")
	brain := &faultOnSubjectBrain{poison: "poison subject"}
	classifier := NewCaptureClassifier(e.Pool, brain, slog.New(slog.DiscardHandler))
	if err := classifier.RunWorkspace(asClassifyPass(e), 0); err != nil {
		t.Fatalf("the first run: %v", err)
	}
	if _, err := e.Activities.UpdateActivity(e.Admin(), ids.From[ids.ActivityKind](poison),
		activities.UpdateActivityInput{Subject: new("Please approve the contract today")}); err != nil {
		t.Fatalf("editing the subject: %v", err)
	}
	if err := classifier.RunWorkspace(asClassifyPass(e), 0); err != nil {
		t.Fatalf("the run after the edit: %v", err)
	}
	if labelOf(t, e, poison) == nil {
		t.Error("the edited message still waited out the backoff of the text it no longer has")
	}
}
