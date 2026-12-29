// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package contacts

import (
	"context"
	"errors"
	"testing"

	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

type edgeVerbs struct{ update, archive bool }

// listedVerbs reads one edge's two answers off a company's list.
func (e *edgeAnchorEnv) listedVerbs(ctx context.Context, t *testing.T, company ids.CompanyID, edge ids.UUID) edgeVerbs {
	t.Helper()
	rows, _, err := e.store.ListRelationships(ctx, ListRelationshipsInput{CompanyID: &company, IncludeArchived: true})
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range rows {
		if row.ID != edge {
			continue
		}
		if row.CanUpdate == nil || row.CanArchive == nil {
			t.Fatalf("edge %s listed without both verb answers", edge)
		}
		return edgeVerbs{update: *row.CanUpdate, archive: *row.CanArchive}
	}
	t.Fatalf("edge %s is not on the company's list", edge)
	return edgeVerbs{}
}

// seedEdgeByOwner writes an edge as whichever rep owns its anchor.
func (e *edgeAnchorEnv) seedEdgeByOwner(t *testing.T, mine bool, in CreateRelationshipInput) relationshipRow {
	t.Helper()
	if !mine {
		return e.seedEdge(t, in)
	}
	row, err := e.store.CreateRelationship(e.as(e.me), in)
	if err != nil {
		t.Fatalf("seeding the caller's own %s edge: %v", in.Kind, err)
	}
	return row
}

// An employment hangs on its contact and a partnership on its company, so one
// company's list carries different answers for one reader. Each answer is held
// to the write it speaks for.
func TestACompanysListAnswersEachEdgesVerbsFromItsAnchor(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name    string
		contact func(*edgeAnchorEnv) ids.ContactID
		company func(*edgeAnchorEnv) ids.CompanyID
		// Whether the reader may write the employment, then the partnership.
		employment, partnership bool
	}{
		{
			"the contact and not the company",
			func(e *edgeAnchorEnv) ids.ContactID { return e.myContact },
			func(e *edgeAnchorEnv) ids.CompanyID { return e.theirCompany },
			true, false,
		},
		{
			"the company and not the contact",
			func(e *edgeAnchorEnv) ids.ContactID { return e.theirContact },
			func(e *edgeAnchorEnv) ids.CompanyID { return e.myCompany },
			false, true,
		},
		{
			"neither",
			func(e *edgeAnchorEnv) ids.ContactID { return e.theirContact },
			func(e *edgeAnchorEnv) ids.CompanyID { return e.theirCompany },
			false, false,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			e := setupEdgeAnchor(t)
			me, contact, company := e.as(e.me), tc.contact(e), tc.company(e)
			employment := e.seedEdgeByOwner(t, tc.employment, CreateRelationshipInput{
				Kind: employmentKind, ContactID: &contact, CompanyID: &company, Source: "manual",
			})
			partnership := e.seedEdgeByOwner(t, tc.partnership, CreateRelationshipInput{
				Kind: "partner_of", CompanyID: &company, CounterpartyCompanyID: &e.theirPartner, Source: "manual",
			})
			for _, edge := range []struct {
				row  relationshipRow
				want bool
			}{{employment, tc.employment}, {partnership, tc.partnership}} {
				if got := e.listedVerbs(me, t, company, edge.row.ID); got != (edgeVerbs{edge.want, edge.want}) {
					t.Errorf("%s verbs = %+v, want both %t", edge.row.Kind, got, edge.want)
				}
				_, err := e.store.UpdateRelationship(me, edge.row.ID, UpdateRelationshipInput{Role: new("advisor")})
				if admitted := err == nil; admitted != edge.want || (err != nil && !errors.Is(err, apperrors.ErrPermissionDenied)) {
					t.Errorf("patching the %s = %v, want admitted %t", edge.row.Kind, err, edge.want)
				}
			}
		})
	}
}

// The default member holds no relationship delete grant: Edit stands, Remove
// does not. A seat without the update grant gets neither.
func TestTheUpdateAnswerDoesNotFollowTheDeleteGrant(t *testing.T) {
	t.Parallel()
	e := setupEdgeAnchor(t)
	edge := e.seedEdgeAsMe(e.as(e.me), t)

	if got := e.listedVerbs(e.asMember(e.me), t, *edge.CompanyID, edge.ID); got != (edgeVerbs{update: true}) {
		t.Errorf("a member's verbs on their own contact's job = %+v, want update alone", got)
	}
	reader := principal.WithActor(context.Background(), principal.Principal{
		Type: principal.PrincipalHuman, ID: "human:" + e.me.String(), UserID: e.me,
		Permissions: principal.Permissions{
			RoleKeys: []string{"custom"},
			Objects: map[string]principal.ObjectGrant{
				"relationship": {Read: true},
				"contact":      {Read: true, Update: true},
				"company":      {Read: true},
			},
			RowScope: principal.RowScopeOwn,
		},
	})
	if got := e.listedVerbs(reader, t, *edge.CompanyID, edge.ID); got != (edgeVerbs{}) {
		t.Errorf("verbs without a relationship write grant = %+v, want none", got)
	}
}

// An archived edge takes no patch, even on a contact the caller owns.
func TestAnArchivedEdgeIsListedAsNotUpdatable(t *testing.T) {
	t.Parallel()
	e := setupEdgeAnchor(t)
	me := e.as(e.me)
	edge := e.seedEdgeAsMe(me, t)
	if _, err := e.store.ArchiveRelationship(me, edge.ID, nil); err != nil {
		t.Fatal(err)
	}
	if got := e.listedVerbs(me, t, *edge.CompanyID, edge.ID); got.update {
		t.Error("an archived edge is listed with can_update, and its patch is refused")
	}
	_, err := e.store.UpdateRelationship(me, edge.ID, UpdateRelationshipInput{Role: new("advisor")})
	if !errors.Is(err, apperrors.ErrArchived) {
		t.Errorf("patching an archived edge = %v, want ErrArchived", err)
	}
}
