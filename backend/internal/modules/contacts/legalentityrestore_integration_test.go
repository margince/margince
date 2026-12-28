// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package contacts

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	companiesapi "github.com/margince/margince/backend/internal/contracts/companies"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

func archivedEntity(t *testing.T, e *promoteConsentEnv) LegalEntity {
	t.Helper()
	vienna := describeEntity(t, e)
	archived, err := e.store.ArchiveLegalEntity(actingAs(e, "admin", entityAdmin), vienna.ID, nil)
	if err != nil {
		t.Fatalf("archive: %v", err)
	}
	return archived
}

func TestARestoredEntityIsLiveAgainWithItsAuditAndEvent(t *testing.T) {
	t.Parallel()
	e := setupPromoteConsent(t)
	admin := actingAs(e, "admin", entityAdmin)
	archived := archivedEntity(t, e)
	restored, err := e.store.RestoreLegalEntity(admin, archived.ID, &archived.Version)
	if err != nil {
		t.Fatalf("restore: %v", err)
	}
	if restored.ArchivedAt != nil {
		t.Errorf("the restored entity still reads archived at %v", restored.ArchivedAt)
	}
	live, err := e.store.ListLegalEntities(admin, false)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(live) != 2 || live[1].ID != archived.ID {
		t.Errorf("the live list holds %d entities, want the default and the restored one", len(live))
	}
	assertAuditAndEvent(t, e, archived.ID.UUID, "restore", "legal_entity.restored", 1)
	var traced string
	if err := e.owner.QueryRow(t.Context(), `SELECT a.action FROM event_outbox o
		  JOIN audit_log a ON a.id = (o.envelope->'trace'->>'audit_log_id')::uuid
		 WHERE o.envelope->>'type' = 'legal_entity.restored' AND o.envelope->'entity'->>'id' = $1`,
		archived.ID.String()).Scan(&traced); err != nil || traced != actionRestore {
		t.Errorf("the restored event traces audit action %q (%v), want %q", traced, err, actionRestore)
	}

	// A retry after a lost answer sends the first call's version, finds the entity
	// live and writes nothing.
	sent := archived.Version
	again, err := e.store.RestoreLegalEntity(admin, archived.ID, &sent)
	if err != nil || again.Version != restored.Version {
		t.Errorf("restoring a live entity answered version %d and %v, want %d unchanged", again.Version, err, restored.Version)
	}
	assertAuditAndEvent(t, e, archived.ID.UUID, "restore", "legal_entity.restored", 1)
}

func TestARestoreAsksTheArchiveGrantAndTheCurrentVersion(t *testing.T) {
	t.Parallel()
	e := setupPromoteConsent(t)
	archived := archivedEntity(t, e)
	editor := actingAs(e, "manager", map[string]principal.ObjectGrant{legalEntityObject: {Read: true, Update: true}})
	if _, err := e.store.RestoreLegalEntity(editor, archived.ID, nil); !errors.Is(err, apperrors.ErrPermissionDenied) {
		t.Errorf("a restore without legal_entity:delete answered %v, want permission denied", err)
	}
	stale := archived.Version - 1
	if _, err := e.store.RestoreLegalEntity(actingAs(e, "admin", entityAdmin), archived.ID, &stale); !errors.Is(err, apperrors.ErrVersionSkew) {
		t.Errorf("a restore at a stale version answered %v, want version skew", err)
	}

	h := Handlers{store: e.store}
	post := httptest.NewRecorder()
	rep := actingAs(e, "rep", entityRep)
	h.RestoreLegalEntity(post, httptest.NewRequestWithContext(rep, http.MethodPost, "/v1/legal-entities/"+archived.ID.String()+"/restore", nil),
		commonapi.Id(archived.ID.UUID), companiesapi.RestoreLegalEntityParams{})
	if post.Code != http.StatusForbidden {
		t.Errorf("a rep restoring an entity got %d, want 403", post.Code)
	}
	assertAuditAndEvent(t, e, archived.ID.UUID, "restore", "legal_entity.restored", 0)
}

func TestARestoreIsRefusedWhileItsNameIsTaken(t *testing.T) {
	t.Parallel()
	e := setupPromoteConsent(t)
	admin := actingAs(e, "admin", entityAdmin)
	archived := archivedEntity(t, e)
	other, err := e.store.CreateLegalEntity(admin, LegalEntityInput{
		DisplayName: new("WIEN"), LegalName: new("Wien Neu GmbH"), Country: new("at"),
	})
	if err != nil {
		t.Fatalf("a live entity takes the archived one's name: %v", err)
	}
	assertRestoreNameTaken(t, e, archived)

	if _, err := e.store.UpdateLegalEntity(admin, other.ID, LegalEntityInput{DisplayName: new("Linz")}, nil); err != nil {
		t.Fatalf("rename the live entity: %v", err)
	}
	if _, err := e.store.WithInstallationRenamer(ignoreInstallationName).SaveCompany(admin,
		SaveCompanyInput{DisplayName: "wien"}); err != nil {
		t.Fatalf("the company takes the archived entity's name: %v", err)
	}
	assertRestoreNameTaken(t, e, archived)
}

// assertRestoreNameTaken checks both the store's refusal and the 409 a client
// sees, and that the entity stays archived.
func assertRestoreNameTaken(t *testing.T, e *promoteConsentEnv, archived LegalEntity) {
	t.Helper()
	admin := actingAs(e, "admin", entityAdmin)
	_, err := e.store.RestoreLegalEntity(admin, archived.ID, nil)
	if refusal, ok := errors.AsType[*LegalEntityRefusal](err); !ok || refusal.code != "legal_entity_restore_name_taken" {
		t.Errorf("a restore onto a taken name answered %v, want legal_entity_restore_name_taken", err)
	}
	post := httptest.NewRecorder()
	Handlers{store: e.store}.RestoreLegalEntity(post,
		httptest.NewRequestWithContext(admin, http.MethodPost, "/v1/legal-entities/"+archived.ID.String()+"/restore", nil),
		commonapi.Id(archived.ID.UUID), companiesapi.RestoreLegalEntityParams{})
	if post.Code != http.StatusConflict {
		t.Errorf("a restore onto a taken name got %d %s, want 409", post.Code, post.Body)
	}
	still, err := e.store.GetLegalEntity(admin, archived.ID)
	if err != nil || still.ArchivedAt == nil {
		t.Errorf("a refused restore left archived_at %v (%v), want it archived", still.ArchivedAt, err)
	}
}
