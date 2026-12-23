// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

// The report engine's own shape: what it holds and how a surface builds one.
// The vocabulary it executes (specs, selects, aggregates) lives in report.go,
// and the drill-through in derivation.go — this file is only the seam set,
// which differs per surface and is the thing a caller has to get right.

import (
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/margince/margince/backend/internal/compose/attention"
	identityapi "github.com/margince/margince/backend/internal/contracts/identity"
	"github.com/margince/margince/backend/internal/platform/corefeatures"
)

type reportEngine struct {
	pool *pgxpool.Pool
	// names labels the drill-through's source rows for a human reader
	// (derivationlabels.go). Absent on the agent surface, which answers in
	// ids, and absent means unlabelled rather than an error.
	names attention.Names
}

func newReportEngine(pool *pgxpool.Pool) *reportEngine {
	return &reportEngine{pool: pool}
}

// WithNames wires the display-name seam the drill-through reads through, so
// "explain this number" answers with the records a reader recognises. The
// seam carries the READER's grants, so this adds a presentation lane and no
// authority: a name the caller may not read stays absent.
func (e *reportEngine) WithNames(names attention.Names) *reportEngine {
	e.names = names
	return e
}

func reportAvailable(availability corefeatures.Availability, spec reportSpec) bool {
	if !availability.Enabled(identityapi.CoreFeatureAnalytics) || !availability.RecordEnabled(string(spec.entity)) {
		return false
	}
	for _, dependencies := range []map[string]string{spec.referenceScopes, spec.filterScopes} {
		for _, recordTypes := range dependencies {
			if !recordTypesEnabled(availability, recordTypes) {
				return false
			}
		}
	}
	// A filter that reads another record type is withdrawn from the vocabulary
	// when that type is off (vocabularyGranted). Only a dimension or a measure
	// takes the whole report with it.
	for name, recordTypes := range spec.grants {
		_, dimension := spec.dimensions[name]
		_, measure := spec.measures[name]
		if (dimension || measure) && !recordTypesEnabled(availability, recordTypes) {
			return false
		}
	}
	return true
}

// recordTypesEnabled says whether every record type in a space-separated list is on.
func recordTypesEnabled(availability corefeatures.Availability, recordTypes string) bool {
	for recordType := range strings.FieldsSeq(recordTypes) {
		if !availability.RecordEnabled(recordType) {
			return false
		}
	}
	return true
}
