// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package deals

import (
	"context"
	"testing"

	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// withActivityRead is the deal writer who may also read activities.
func (e *configEnv) withActivityRead() context.Context {
	ctx := e.asDealWriter()
	actor, _ := principal.Actor(ctx)
	actor.Permissions.Objects["activity"] = principal.ObjectGrant{Read: true}
	return principal.WithActor(ctx, actor)
}

func TestEvidenceQuotesOnlyASourceTheReaderMayOpen(t *testing.T) {
	t.Parallel()
	e := setupConfigEnv(t)
	dealID, criterionID := evidenceFixture(t, e, CriterionRoleIdentified)
	sourceID := seedTranscribedMeeting(t, e, dealID, "")
	quote := "we will sign on friday"
	in := claim(dealID, criterionID, AuthorSeller)
	in.SourceID, in.Snippet = sourceID, &quote
	// An empty body reads as text that is gone, so give the row one.
	if _, err := e.owner.Exec(t.Context(), `UPDATE activity SET body = $2 WHERE id = $1`, sourceID, quote); err != nil {
		t.Fatalf("giving the source a body: %v", err)
	}
	if _, err := e.store.RecordStageEvidence(e.withActivityRead(), in); err != nil {
		t.Fatalf("recording: %v", err)
	}

	open, err := e.store.ListStageEvidence(e.withActivityRead(), dealID)
	if err != nil {
		t.Fatalf("listing: %v", err)
	}
	if len(open) != 1 || open[0].SourceMissing || open[0].Snippet == nil || *open[0].Snippet != quote {
		t.Fatalf("an openable source answered %+v, want its quotation", open)
	}

	if _, err := e.owner.Exec(t.Context(), `UPDATE activity SET audience = 'participants' WHERE id = $1`, sourceID); err != nil {
		t.Fatalf("limiting the source: %v", err)
	}
	hidden, err := e.store.ListStageEvidence(e.withActivityRead(), dealID)
	if err != nil {
		t.Fatalf("listing: %v", err)
	}
	if len(hidden) != 1 || !hidden[0].SourceMissing || hidden[0].Snippet != nil {
		t.Fatalf("a source outside the reader's audience answered %+v, want the claim without its words", hidden)
	}
}
