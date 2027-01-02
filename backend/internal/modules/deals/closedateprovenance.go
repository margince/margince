// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package deals

// Who stands behind a deal's close date, derived from the audit trail and the
// provisional flag. Nothing stores it: a second record could disagree.

import "time"

// DateProvenance says who a deal's current close date comes from.
type DateProvenance string

// Only a machine estimate is ever repaired without asking. The zero value is
// unknown, which goes to review.
const (
	CloseDateProvenanceUnknown DateProvenance = ""
	CloseDateBuyerConfirmed    DateProvenance = "buyer_confirmed"
	CloseDateHumanEntered      DateProvenance = "human_entered"
	CloseDateMachineEstimated  DateProvenance = "machine_estimated"
)

// The kinds of writer dateWriterSQL names.
const (
	dateWriterSweep  = "sweep"
	dateWriterBuyer  = "buyer"
	dateWriterPerson = "person"
	dateWriterUndo   = "undo"
	dateWriterOther  = "other"
)

// dateWriter is the newest audit row that wrote a deal's close date or its
// provisional flag. Kind is empty where none did.
type dateWriter struct {
	kind     *string
	at       *time.Time
	date     *string
	evidence []byte
}

// dateWriterSQL answers dateWriter for the deal under alias d. An Undo is the
// person's choice of the restored value, so a repair taken back stays so.
const dateWriterSQL = `
	LEFT JOIN LATERAL (
		SELECT CASE
		         WHEN a.evidence ? '` + reversesCorrectionEvidenceKey + `' THEN '` + dateWriterUndo + `'
		         WHEN a.evidence->>'` + CorrectionKindEvidenceKey + `' = '` + VerdictCloseDateCorrection + `' THEN '` + dateWriterBuyer + `'
		         WHEN a.evidence ? '` + CloseDateCorrectionKind + `' THEN '` + dateWriterSweep + `'
		         WHEN a.actor_type = 'human' THEN '` + dateWriterPerson + `'
		         ELSE '` + dateWriterOther + `' END AS kind,
		       a.occurred_at AS at, a.after->>'` + closeDateField + `' AS date, a.evidence
		  FROM audit_log a
		 WHERE a.entity_type = 'deal' AND a.entity_id = d.id
		   AND a.after ?| array['` + closeDateField + `', 'close_date_provisional']
		 ORDER BY a.occurred_at DESC, a.id DESC
		 LIMIT 1) written ON true`

// closeDateProvenance is the one reading of who a close date comes from. A
// person's edit clears the mark; an older sweep cleared it on its own guesses.
func closeDateProvenance(provisional bool, expected *time.Time, w dateWriter) DateProvenance {
	kind := ""
	if w.kind != nil {
		kind = *w.kind
	}
	switch kind {
	case dateWriterBuyer:
		return CloseDateBuyerConfirmed
	case dateWriterUndo:
		return CloseDateHumanEntered
	case dateWriterSweep:
		moved := w.date != nil && (expected == nil || *w.date != expected.Format(time.DateOnly))
		if provisional && !moved {
			return CloseDateMachineEstimated
		}
		return CloseDateProvenanceUnknown
	}
	if provisional {
		return CloseDateProvenanceUnknown
	}
	return CloseDateHumanEntered
}
