// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package compose

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/platform/config"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/ports/decision"
	"github.com/margince/margince/backend/internal/shared/ports/model"
)

func TestMailControlsRespectTheReadersOwnChoice(t *testing.T) {
	t.Parallel()
	e, reader, id, _ := queuedReview(t)
	reader = config.WithBound(reader, config.Bound(revisionContext(t)))
	s := MailControls{DB: e.DB()}
	preview, err := s.Preview(reader, MailChange{Step: PrivateAssessment, Enabled: false})
	if err != nil || preview.After.Assessment.Allowed || preview.After.Suggestions.Allowed {
		t.Fatalf("preview: %+v %v", preview, err)
	}
	if _, err := s.Confirm(reader, preview); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Confirm(reader, preview); !errors.Is(err, apperrors.ErrConflict) {
		t.Fatalf("stale confirmation: %v", err)
	}
	client := instructionScript("no", "yes", "none", "none")
	if saved := passOver(reader, t, e, id, client); saved.Decision.Fresh || client.calls != 0 {
		t.Fatalf("assessment after opt-out: %d calls", client.calls)
	}
	off, err := s.Preview(reader, MailChange{Step: PrivateSuggestions, Enabled: false})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Confirm(reader, off); err != nil {
		t.Fatal(err)
	}
	on, err := s.Preview(reader, MailChange{Step: PrivateAssessment, Enabled: true})
	if err != nil || !on.After.Assessment.Allowed || on.After.Suggestions.Allowed {
		t.Fatalf("resume: %+v %v", on, err)
	}
	if _, err := s.Confirm(reader, on); err != nil {
		t.Fatal(err)
	}
	e.GrantRole(t, e.AdminUser, "admin")
	confirmed := &ownerFixture{id: id}
	saved := passOver(reader, t, e, id, confirmed)
	if !saved.Decision.Fresh || confirmed.calls == 0 || saved.Decision.Suggestions.Requests != 0 {
		t.Fatalf("resumed assessment: %+v, calls %d", saved.Decision, confirmed.calls)
	}
	var end time.Time
	if err := e.Pool.QueryRow(reader, "SELECT statement_timestamp()").Scan(&end); err != nil {
		t.Fatal(err)
	}
	ops, err := s.Operations(e.Admin(), nil, end.Add(-time.Hour), end)
	if err != nil || len(ops.Declared) != 2 || len(ops.Observed) == 0 {
		t.Fatalf("declared and observed mail: %+v %v", ops, err)
	}
	var decisions int64
	for _, outcome := range ops.Observed {
		decisions += outcome.Decisions
	}
	if decisions != 1 {
		t.Fatalf("private work %+v", ops.Observed)
	}
	if other, err := s.Preview(config.WithBound(e.Admin(), config.Bound(revisionContext(t))), MailChange{Step: PrivateAssessment, Enabled: false}); err != nil || !other.Before.Assessment.Allowed || !other.Before.Suggestions.Allowed {
		t.Fatalf("other reader: %+v %v", other, err)
	}
}

type pauseDuringAssessment struct {
	*ownerFixture
	pause func()
}

func (client pauseDuringAssessment) DecideMail(ctx context.Context, site string, q decision.Request, subjects *model.Subjects) (decision.Response, error) {
	answer, err := client.ownerFixture.DecideMail(ctx, site, q, subjects)
	if client.calls == 1 {
		client.pause()
	}
	return answer, err
}

func TestMailControlsFenceInFlightResults(t *testing.T) {
	t.Parallel()
	e, reader, id, _ := queuedReview(t)
	reader = config.WithBound(reader, config.Bound(revisionContext(t)))
	controls := MailControls{DB: e.DB()}
	client := pauseDuringAssessment{ownerFixture: &ownerFixture{id: id}, pause: func() {
		preview, err := controls.Preview(reader, MailChange{Step: PrivateAssessment, Enabled: false})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := controls.Confirm(reader, preview); err != nil {
			t.Fatal(err)
		}
	}}
	saved := passOver(reader, t, e, id, client)
	if client.calls != 1 || saved.Decision.Fresh {
		t.Fatalf("late assessment: %d calls, %+v", client.calls, saved.Decision)
	}
	resume, err := controls.Preview(reader, MailChange{Step: PrivateAssessment, Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := controls.Confirm(reader, resume); err != nil {
		t.Fatal(err)
	}
	again := &ownerFixture{id: id}
	if retry := passOver(reader, t, e, id, again); !retry.Decision.Fresh || again.calls == 0 {
		t.Fatalf("assessment failed to resume: %+v calls %d", retry.Decision, again.calls)
	}
}

func TestMailControlsHideExistingSuggestionsWithoutReassessing(t *testing.T) {
	t.Parallel()
	e, reader, id, _ := savedAssignment(t)
	reader = config.WithBound(reader, config.Bound(revisionContext(t)))
	saved := reviewSnapshot(reader, t, e, id)
	if saved.Decision.Suggestions.Requests != 1 {
		t.Fatalf("missing initial request: %+v", saved.Decision)
	}
	controls := MailControls{DB: e.DB()}
	for _, step := range []MailStep{PrivateAssessment, PrivateSuggestions} {
		for _, enabled := range []bool{false, true} {
			preview, err := controls.Preview(reader, MailChange{Step: step, Enabled: enabled})
			if err != nil {
				t.Fatal(err)
			}
			if _, err := controls.Confirm(reader, preview); err != nil {
				t.Fatal(err)
			}
			got := reviewSnapshot(reader, t, e, id)
			if (got.Decision.Suggestions.Requests == 1) != enabled || got.Version != saved.Version {
				t.Fatalf("after %+v: %+v", preview.Change, got.Decision)
			}
		}
	}
}
