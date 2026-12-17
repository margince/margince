// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package privacyreads

// Who may see the data-subject-request queue. A request row names the subject
// who exercised an Art. 15/17 right and records what was decided about them,
// so the queue is the admin's — and an unbounded row scope is not a stand-in
// for that authority. Three seeded roles hold scope `all`, so a gate that
// asked about scope handed the whole queue to read_only, the least-privileged
// role in the matrix.

import (
	"errors"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/compose/integration"
	"github.com/margince/margince/backend/internal/compose/integration/testworkspace"
	"github.com/margince/margince/backend/internal/modules/consent"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

func TestSubjectRequestQueueIsTheAdminsAlone(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	store := consent.NewStore(e.DB())

	if _, err := store.CreateDSR(e.Admin(), consent.CreateDSRInput{
		Kind:       "access",
		SubjectRef: "subject@queue.test",
		ReceivedAt: new(time.Date(2026, 9, 20, 0, 0, 0, 0, time.UTC)),
		DueAt:      new(time.Date(2026, 9, 30, 0, 0, 0, 0, time.UTC)),
	}); err != nil {
		t.Fatalf("seeding a request the queue can hide: %v", err)
	}

	// Both hold row scope `all`, so an unbounded scope is not what refuses them.
	// The queue moved off a compound contact+admin gate onto privacy_request,
	// which the seed gives admin alone, and OpsPerms mirrors production by
	// carrying the admin grid minus that governance set. The GRANT is what turns
	// them away — a subject request is raised against the installation, so the
	// party who answers it cannot be the party who operates it.
	for _, unbounded := range []principal.Permissions{integration.OpsPerms, integration.ReadOnlyPerms} {
		ctx := e.As(ids.NewV7(), []ids.UUID{e.Team1}, unbounded)
		if _, _, err := store.ListDSRs(ctx, nil, "", ""); !errors.Is(err, apperrors.ErrPermissionDenied) {
			t.Fatalf("%v lists the subject-request queue: err=%v, want permission denied", unbounded.RoleKeys, err)
		}
	}

	// A bounded rep is refused too, and for the older reason: it never held
	// the scope in the first place.
	repCtx := e.As(e.Rep1, []ids.UUID{e.Team1}, testworkspace.RepPerms)
	if _, _, err := store.ListDSRs(repCtx, nil, "", ""); !errors.Is(err, apperrors.ErrPermissionDenied) {
		t.Fatalf("bounded rep lists the subject-request queue: err=%v, want permission denied", err)
	}

	// The admin still reads the row that was seeded, so the narrowing refused
	// the roles rather than the surface.
	rows, _, err := store.ListDSRs(e.Admin(), nil, "", "")
	if err != nil {
		t.Fatalf("admin list: %v", err)
	}
	if len(rows) == 0 {
		t.Fatal("admin sees an empty subject-request queue after one was filed")
	}
}

// Filing a request is working the queue too. An erasure request is the
// instruction the officer later carries out irreversibly, trusting that whoever
// filed it could — so a rep, who holds contact.update for their own contact edits
// and nothing on the queue, must not be able to plant one.
func TestFilingASubjectRequestTakesTheQueuesOwnGate(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	store := consent.NewStore(e.DB())
	erasure := consent.CreateDSRInput{
		Kind:       "erasure",
		SubjectRef: ids.NewV7().String(),
		ReceivedAt: new(time.Date(2026, 9, 20, 0, 0, 0, 0, time.UTC)),
		DueAt:      new(time.Date(2026, 9, 30, 0, 0, 0, 0, time.UTC)),
	}

	repCtx := e.As(e.Rep1, []ids.UUID{e.Team1}, testworkspace.RepPerms)
	if !testworkspace.RepPerms.Objects["contact"].Update {
		t.Fatal("the fixture rep must hold contact.update, so the refusal below comes from the queue's own gate")
	}
	if _, err := store.CreateDSR(repCtx, erasure); !errors.Is(err, apperrors.ErrPermissionDenied) {
		t.Fatalf("a rep filed an erasure request: err=%v, want permission denied", err)
	}

	// A kind no fulfilment path knows is refused rather than stored.
	unknown := erasure
	unknown.Kind = "obliterate"
	var invalid *consent.ValidationError
	if _, err := store.CreateDSR(e.Admin(), unknown); !errors.As(err, &invalid) || invalid.Field != "kind" {
		t.Fatalf("an unknown request kind answered %v, want a validation error on kind", err)
	}

	// And the admin, who works the queue, still files one — so the refusals above
	// are the gate rather than a surface that refuses everyone.
	created, err := store.CreateDSR(e.Admin(), erasure)
	if err != nil {
		t.Fatalf("the admin filing an erasure request: %v", err)
	}
	if created.Kind != "erasure" {
		t.Errorf("the filed request reads back as kind %q, want erasure", created.Kind)
	}
}
