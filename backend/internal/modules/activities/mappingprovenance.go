// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	activitiesapi "github.com/margince/margince/backend/internal/contracts/activities"
	"github.com/margince/margince/backend/internal/shared/kernel/provenance"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

// The engine and importer each admit only their own reserved identities.
// Keeping these sets apart prevents either writer from impersonating the other.
type provenanceAdmission struct{ engineTask, importer bool }

// admits answers whether this writer may spell one reserved source system.
func (a provenanceAdmission) admits(sourceSystem string) bool {
	if a.engineTask && provenance.EngineTaskSource(sourceSystem) {
		return true
	}
	return a.importer && provenance.ImporterNamespace(sourceSystem)
}

const sourceSystemField = "source_system"

// refuseReservedProvenance guards the two provenance fields on a create wire,
// and holds source to the channel list. The store keys its replay on
// (source_system, source_id). A caller spelling the importer's prefix could
// plant a row under an incumbent id, and a later import would take it as there.
// The engine may spell only its task identities, the importer only its namespace.
func refuseReservedProvenance(req activitiesapi.CreateActivityRequest, adm provenanceAdmission) error {
	if req.SourceSystem != nil {
		if !adm.admits(*req.SourceSystem) {
			if err := provenance.Refuse(sourceSystemField, *req.SourceSystem); err != nil {
				return err
			}
		}
		// Outside the admission: capture keys on these, and no writer on this
		// wire may claim one, the importer included.
		if *req.SourceSystem == connector.EmailSourceSystem {
			return &ReservedMailIdentityError{}
		}
		if connector.IsCaptureSourceSystem(*req.SourceSystem) {
			return &ReservedCaptureIdentityError{System: *req.SourceSystem}
		}
	}
	// `source` is nobody's to forge, and the admission says nothing about it.
	if err := provenance.RefuseSource(req.Source); err != nil {
		return err
	}
	// After the namespace refusal, which names the reserved field more precisely.
	return provenance.AdmitRecordSource(req.Source)
}

// ReservedCaptureIdentityError refuses a client write under a key capture files
// calendar events and chat messages by. A row planted there would be handed back
// in place of the real message.
type ReservedCaptureIdentityError struct{ System string }

func (e *ReservedCaptureIdentityError) Error() string {
	return "source_system " + e.System + " is reserved for captured records; omit it, or use a value that names your own system"
}

// FieldFault states the refusal as caller-fixable.
func (e *ReservedCaptureIdentityError) FieldFault() (field, code, message string) {
	return sourceSystemField, "reserved_source_system", e.Error()
}
