// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package privacy

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"sort"
	"strconv"
	"time"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// Projecting ONE audit_log row into per-field changes: the mask applied to
// both images, the diff itself, and how a stored value is rendered for a
// reader. The reads that find the rows, page them and stop at an erasure
// tombstone live in fieldhistory.go — this file never touches the database.

// entityFieldMask names fields whose history is withheld for an entity
// type, exactly as the live value would be withheld — hiding history and
// value is one motion, never two mechanisms. The transform applies it to both
// sides before diffing, so a masked field cannot leak through an old_value.
type entityFieldMask map[string]struct{}

// withheldHistoryOf is what this caller's role withholds on the entity, and
// therefore what its history withholds too.
//
// It reads the same catalog the live value does. A static table here answered
// for the build rather than for the reader and was empty, so an amount the
// deal read withheld was recoverable from the audit diff of any edit that
// touched it — the mask was one read away from meaning nothing.
func withheldHistoryOf(ctx context.Context, entityType string) (entityFieldMask, error) {
	p, err := storekit.Actor(ctx)
	if err != nil {
		return nil, err
	}
	// The unconditioned set: history spans rows and times, and a mask that
	// lifts where the caller may write today says nothing about the row as it
	// stood when the change was made.
	// MaskedHistoryFields, not MaskedFields: a one-to-one extension audits its
	// images onto the host, so the host's trail serves fields configured under
	// the extension's own object.
	withheld := auth.MaskedHistoryFields(p, entityType, false)
	mask := make(entityFieldMask, len(withheld))
	for _, field := range withheld {
		mask[field] = struct{}{}
	}
	return mask, nil
}

// writerBookkeepingKeys names keys an audit image carries that are not fields
// OF the record: the writing pipeline's own state — which draft it applied
// (`site_read_id`, `draft_version`), where it read (`source`, `source_url`), the
// whole applied payload (`fields`, `human_fields`, `facts`). None is a column
// anyone can see as a live value, and one is a fact array thousands of
// characters long.
//
// Field history answers "what changed on this record", so it withholds them.
// The audit spine (recordHistoryEntry) keeps them: an auditor asking which
// pipeline run wrote a row is asking exactly this.
//
// It reads HISTORY, not today's writers. The writers that put these keys in an
// image now put them in evidence, so nothing being written today needs masking —
// but audit_log is append-only, every row those writers already wrote still
// carries them, and a reader of a record's past still meets them. The set
// shrinks only when there are no such rows left to read, which is not a thing
// this table lets anyone arrange.
var writerBookkeepingKeys = entityFieldMask{
	"source":        {},
	"source_url":    {},
	"source_ref":    {},
	"fields":        {},
	"human_fields":  {},
	"facts":         {},
	"site_read_id":  {},
	"draft_version": {},
	"anchor":        {},
	"captured_by":   {},
}

// linkEvidenceKeys hold list and tag ids and list notes. A reader of the record
// may have no right to read those lists.
var linkEvidenceKeys = entityFieldMask{
	storekit.EvidenceKeyArchiveCascade: {},
	storekit.EvidenceKeyRelinked:       {},
	storekit.EvidenceKeyLeftBehind:     {},
}

// auditDiffRow carries the columns of one audit_log row the diff needs.
type auditDiffRow struct {
	id         ids.UUID
	action     string
	entityType string
	entityID   ids.UUID
	actorType  string
	actorID    string
	passportID *ids.UUID
	evidence   map[string]any
	// undidAuditLogID is read off evidence at scan time, where the row's other
	// jsonb decodes report their failures. It travels separately because the
	// image itself surfaces for agent actors only and the link must surface for
	// every actor — a restore's actor is a human.
	undidAuditLogID *ids.UUID
	// actorName and onBehalfOfName are the two display names every audit read
	// in this package owes its reader: the human who acted, and the human whose
	// authority a machine acted under. Nil where the actor is not a human, or
	// the member is gone — no name is honest where an invented one would not be.
	actorName      *string
	onBehalfOfName *string
	// agentClientName is the tool a delegated change was typed through, read
	// from the row's own passport so a rotated token still names it.
	agentClientName *string
	occurredAt      time.Time
	before          map[string]any
	after           map[string]any
	// sideField is the company field a profile-field or fact row was about.
	sideField *string
}

// diffAuditRowFields projects one audit row into per-field entries:
// changed or added keys emit old->new, removed keys emit old->nil, and
// keys equal on both sides emit nothing — an empty history is honest,
// never fabricated. Keys emit alphabetically so a row's entries are
// deterministic. passport/evidence surface only for agent actors.
func diffAuditRowFields(row auditDiffRow, mask entityFieldMask, fieldFilter *string) []FieldHistoryEntry {
	// A meta verb's payload is evidence, not a field image (see
	// fieldHistoryProjectedActions). The SQL scan already excludes such
	// rows; this guard keeps the invariant with the diff itself, so no
	// caller can ever project an erase tombstone's tallies or a merge's
	// relink counts as field changes.
	removedFact := row.sideField != nil && row.action == actionDelete
	if !fieldHistoryProjectedActions[row.action] && !removedFact {
		return nil
	}
	if row.sideField != nil {
		row.before, row.after = sidecarImages(*row.sideField, row.action, row.before, row.after)
	}
	before := applyFieldMask(applyFieldMask(row.before, mask), writerBookkeepingKeys)
	after := applyFieldMask(applyFieldMask(row.after, mask), writerBookkeepingKeys)
	// An agent's evidence surfaces with the entry, so it meets the same mask.
	row.evidence = applyFieldMask(applyFieldMask(row.evidence, mask), linkEvidenceKeys)

	keyset := make(map[string]struct{}, len(before)+len(after))
	for k := range before {
		keyset[k] = struct{}{}
	}
	for k := range after {
		keyset[k] = struct{}{}
	}
	keys := make([]string, 0, len(keyset))
	for k := range keyset {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	var entries []FieldHistoryEntry
	for _, key := range keys {
		if fieldFilter != nil && key != *fieldFilter {
			continue
		}
		beforeVal, inBefore := before[key]
		afterVal, inAfter := after[key]
		// A create names every column it wrote, including the ones it wrote as
		// null. Both sides then render as absent, and the row reads "created →
		// cleared" about a field nobody ever filled — a lead captured without
		// an email produced one of those per empty column.
		if beforeVal == nil && afterVal == nil {
			continue
		}
		switch {
		case inAfter && (!inBefore || !reflect.DeepEqual(beforeVal, afterVal)):
			entries = append(entries, makeFieldHistoryEntry(row, key, stringifyFieldValue(beforeVal), stringifyFieldValue(afterVal)))
		case inBefore && !inAfter:
			entries = append(entries, makeFieldHistoryEntry(row, key, stringifyFieldValue(beforeVal), nil))
		}
	}
	return entries
}

func makeFieldHistoryEntry(row auditDiffRow, field string, oldValue, newValue *string) FieldHistoryEntry {
	var passportID *ids.UUID
	var evidence map[string]any
	if row.actorType == "agent" {
		passportID = row.passportID
		evidence = row.evidence
	}
	return FieldHistoryEntry{
		ID:              row.id,
		EntityType:      row.entityType,
		EntityID:        row.entityID,
		Field:           field,
		OldValue:        oldValue,
		NewValue:        newValue,
		ChangedAt:       row.occurredAt,
		ActorType:       row.actorType,
		ActorID:         row.actorID,
		ActorName:       row.actorName,
		OnBehalfOfName:  row.onBehalfOfName,
		AgentClient:     row.agentClientName,
		PassportID:      passportID,
		Evidence:        evidence,
		UndidAuditLogID: row.undidAuditLogID,
	}
}

// stringifyFieldValue renders a diff side for display. A nil (JSON null
// or absent) value stays a nil pointer — the client renders the
// empty/created origin label, never a literal "nil".
//
// A scalar renders as itself. Anything structured — a jsonb object or array
// the audit row carried — renders as JSON, because Go's default formatting
// prints its own map syntax (`map[logo:https://…]`), and a reader looking at
// what changed on their account should never be shown the server's internal
// spelling of it.
//
//craft:ignore naked-any the argument IS an arbitrary decoded JSON value — one key of an audit row's jsonb image — and no narrower Go type describes it
func stringifyFieldValue(v any) *string {
	if v == nil {
		return nil
	}
	switch typed := v.(type) {
	case string:
		return &typed
	case float64:
		// Every jsonb number arrives here as a float64, and Go's default
		// verb formats one with %g — so an annual revenue of 50000000 reached
		// the screen as `5e+07`. FormatFloat with -1 precision writes the
		// shortest decimal that round-trips, and never an exponent.
		s := strconv.FormatFloat(typed, 'f', -1, 64)
		return &s
	case bool,
		int, int8, int16, int32, int64,
		uint, uint8, uint16, uint32, uint64,
		json.Number:
		s := fmt.Sprintf("%v", typed)
		return &s
	}
	encoded, err := json.Marshal(v)
	if err != nil {
		// Every value here came out of json.Unmarshal on the audit row, so it
		// re-encodes by construction; this branch exists for the shape of the
		// API, not for a case the data can reach. It answers with the same nil
		// an absent value gets — the client already renders that as an honest
		// "not recorded" marker in the reader's own language. A sentence
		// written here instead would be English on a German screen.
		return nil
	}
	s := string(encoded)
	return &s
}

func applyFieldMask(data map[string]any, mask entityFieldMask) map[string]any {
	if data == nil || len(mask) == 0 {
		return data
	}
	out := make(map[string]any, len(data))
	for k, v := range data {
		if _, hidden := mask[k]; !hidden {
			out[k] = v
		}
	}
	return out
}
