// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package privacy

import (
	"context"
	"encoding/json"
	"net/http"

	openapi_types "github.com/oapi-codegen/runtime/types"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	complianceapi "github.com/margince/margince/backend/internal/contracts/compliance"
	"github.com/margince/margince/backend/internal/platform/blobstore"
	"github.com/margince/margince/backend/internal/platform/config"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/extprivacy"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// Handlers is privacy's transport surface: the audit-log governance
// read, the field-history projection, and the retention-authoring
// surface (the erasure/SAR engines and the nightly evaluator run behind
// the DSR queue and the worker, not their own routes).
type Handlers struct {
	// locks reports the settings a boot source sets on each settings response;
	// nil leaves the field out.
	locks func(ctx context.Context, surface []config.Any) *[]commonapi.SettingLock
	// db binds the installation's workspace itself (ADR-0091 §9 step 3).
	db       *database.DB
	policies *PolicyStore
	posture  *PostureStore
	// eraser carries the controller's two decisions about a held record
	// (restrictionoverride.go). It is the module's own erase engine, not an
	// injected seam: release IS an erasure, and a second spelling of one is
	// how the two paths would come to destroy different things.
	eraser *Eraser
	// restorer puts one audited change back. It is nil until compose wires the
	// seam, and the route refuses rather than half-serving without it.
	restorer ChangeRestorer
	// undoability says whether each history entry could be put back. Nil until
	// compose wires it, and a page then reads as unevaluated rather than as
	// undoable.
	undoability UndoabilityReader
	// holds places and lifts a litigation hold. Nil until compose wires the
	// seam, and the routes refuse rather than half-serving without it.
	holds LegalHoldWriter
	// labels names the record each audit row is about. Nil until compose wires
	// the seam, and every entity_label then reads null.
	labels RecordLabeler
}

// NewHandlers wires the transport over the installation-bound pool and the
// configuration the retain-only posture is read and saved through.
//
// The configuration is a constructor argument rather than an option, because
// every route here needs it. The posture routes read and write it, and the
// policy list reports each row's live suppression against it.
func NewHandlers(db *database.DB, cfg *config.Config) Handlers {
	return Handlers{db: db, policies: NewPolicyStore(db), posture: NewPostureStore(cfg), eraser: NewEraser(db)}
}

// WithBlobstore gives the retention surface an eraser that reaches attachment
// BYTES, not only their rows: a controller's release erases the record, and a
// release that left the attachments in the object store would certify a
// destruction it did not perform. Compose sets it wherever a store is
// configured; without one the release refuses rather than half-erasing.
func (h Handlers) WithBlobstore(blob blobstore.Store) Handlers {
	h.eraser = h.eraser.WithBlobstore(blob)
	return h
}

// WithRawCapturePurger gives the controller's release the seam it needs to
// destroy the provider original behind the record it erases.
//
// Separate from WithBlobstore because it is not optional the way an object
// store is: a release without it destroys the parsed text and leaves the
// verbatim original, and the erasure reports success. The release refuses
// instead, which is why compose wires this on the same path it wires the
// blobstore rather than only where an object store exists.
func (h Handlers) WithRawCapturePurger(purge RawCapturePurger) Handlers {
	h.eraser = h.eraser.WithRawCapturePurger(purge)
	return h
}

// WithExtensions gives the controller's release the extension tables to clear.
func (h Handlers) WithExtensions(r extprivacy.Registry) Handlers {
	h.eraser = h.eraser.WithExtensions(r)
	return h
}

// WithEdgeInvalidator corrects the relationship graph in the transaction that
// erases an activity, as the nightly retention does.
func (h Handlers) WithEdgeInvalidator(fn EdgeInvalidator) Handlers {
	h.eraser = h.eraser.WithEdgeInvalidator(fn)
	return h
}

// WithEdgeWithdrawal narrows that correction to the erased activity's own pairs.
func (h Handlers) WithEdgeWithdrawal(fn EdgeInvalidator) Handlers {
	h.eraser = h.eraser.WithEdgeWithdrawal(fn)
	return h
}

// WithCountry gives the controller's pin the selected jurisdiction, so it pins
// to the floor that jurisdiction puts in force.
func (h Handlers) WithCountry(country CountryReader) Handlers {
	h.eraser = h.eraser.WithCountry(country)
	return h
}

// ListAuditLog implements (GET /audit-log).
func (h Handlers) ListAuditLog(w http.ResponseWriter, r *http.Request, params complianceapi.ListAuditLogParams) {
	f := AuditFilter{
		Actor:      params.Actor,
		EntityType: params.EntityType,
		Action:     params.Action,
		From:       params.From,
		To:         params.To,
		Cursor:     params.Cursor,
		Limit:      params.Limit,
	}
	if params.EntityId != nil {
		entityID := ids.UUID(*params.EntityId)
		f.EntityID = &entityID
	}
	if params.BatchId != nil {
		batchID := ids.UUID(*params.BatchId)
		f.BatchID = &batchID
	}

	page, err := ListAuditLog(r.Context(), h.db, f)
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	labelAuditPage(r.Context(), h.labels, page.Entries)

	data := make([]complianceapi.AuditLogEntry, 0, len(page.Entries))
	for _, e := range page.Entries {
		entry, err := auditEntryToWire(e)
		if err != nil {
			httperr.Write(w, r, err)
			return
		}
		data = append(data, entry)
	}
	resp := struct {
		Data []complianceapi.AuditLogEntry `json:"data"`
		Page commonapi.PageInfo            `json:"page"`
	}{Data: data, Page: commonapi.PageInfo{HasMore: page.HasMore}}
	if page.NextCursor != "" {
		resp.Page.NextCursor = &page.NextCursor
	}
	httperr.WriteJSON(w, http.StatusOK, resp)
}

func auditEntryToWire(e AuditEntry) (complianceapi.AuditLogEntry, error) {
	out := complianceapi.AuditLogEntry{
		Id:                openapi_types.UUID(e.ID),
		ActorType:         complianceapi.AuditLogEntryActorType(e.ActorType),
		ActorId:           e.ActorID,
		ActorName:         e.ActorName,
		OnBehalfOfName:    e.OnBehalfOfName,
		AgentClient:       e.AgentClient,
		Action:            complianceapi.AuditAction(e.Action),
		EntityType:        e.EntityType,
		EntityLabel:       e.EntityLabel,
		AuthorizationRule: e.AuthorizationRule,
		OccurredAt:        e.OccurredAt,
	}
	if e.PassportID != nil {
		id := openapi_types.UUID(e.PassportID.UUID)
		out.PassportId = &id
	}
	if e.OnBehalfOf != nil {
		id := openapi_types.UUID(e.OnBehalfOf.UUID)
		out.OnBehalfOf = &id
	}
	if e.BatchID != nil {
		id := openapi_types.UUID(*e.BatchID)
		out.BatchId = &id
	}
	// entity_id is NOT NULL since 0075 (audit_log is record-mutations-only);
	// the contract field is non-optional to match. The domain read model
	// still carries a pointer for historical rows, so guard defensively.
	if e.EntityID != nil {
		out.EntityId = openapi_types.UUID(*e.EntityID)
	}
	var err error
	if out.Before, err = decodeJSONObject(e.Before); err != nil {
		return complianceapi.AuditLogEntry{}, err
	}
	if out.After, err = decodeJSONObject(e.After); err != nil {
		return complianceapi.AuditLogEntry{}, err
	}
	if out.Evidence, err = decodeJSONObject(e.Evidence); err != nil {
		return complianceapi.AuditLogEntry{}, err
	}
	return out, nil
}

// decodeJSONObject renders a stored jsonb image for the wire; a NULL
// column stays absent.
func decodeJSONObject(raw []byte) (*map[string]any, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, err
	}
	return &m, nil
}
