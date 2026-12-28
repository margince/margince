// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"context"
	"encoding/json"

	bulkapi "github.com/margince/margince/backend/internal/contracts/bulk"
	identityapi "github.com/margince/margince/backend/internal/contracts/identity"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// capStayedRecords bounds the list after the read filter, so the count of
// further records never includes one the caller may not read.
func capStayedRecords(named []identityapi.UserHandoverStayed) ([]identityapi.UserHandoverStayed, int) {
	if len(named) <= maxStayedRecords {
		return named, 0
	}
	return named[:maxStayedRecords], len(named) - maxStayedRecords
}

// handoverReplayRestore names the stored records again under the caller's grants now.
// A replay never shows a record they can no longer read, or one that is gone.
func handoverReplayRestore(names attentionNames) replayRestore {
	return func(ctx context.Context, route, body string) (string, error) {
		if route != handoverRoute {
			return body, nil
		}
		var stored identityapi.UserHandoverResult
		if err := json.Unmarshal([]byte(body), &stored); err != nil {
			return "", apperrors.ErrNotFound
		}
		named, err := nameStayedRecords(ctx, names, stored.LeftRecords)
		if err != nil {
			return "", err
		}
		stored.LeftRecords = named
		encoded, err := json.Marshal(stored)
		return string(encoded), err
	}
}

// maxStayedRecords bounds the records one handover names; the rest are counted.
const maxStayedRecords = 50

// nameStayedRecords fills each record's name and drops one the caller's grants
// cannot name. Row scope was applied where the records were read.
func nameStayedRecords(ctx context.Context, names attentionNames, stayed []identityapi.UserHandoverStayed) ([]identityapi.UserHandoverStayed, error) {
	byType := map[identityapi.UserHandoverStayedRecordType][]ids.UUID{}
	for _, entry := range stayed {
		byType[entry.RecordType] = append(byType[entry.RecordType], ids.UUID(entry.RecordId))
	}
	labels := map[identityapi.UserHandoverStayedRecordType]map[ids.UUID]string{}
	for kind, want := range byType {
		found, err := names.Labels(ctx, string(kind), want)
		if err != nil {
			return nil, err
		}
		labels[kind] = found
	}
	named := make([]identityapi.UserHandoverStayed, 0, len(stayed))
	for _, entry := range stayed {
		if name := labels[entry.RecordType][ids.UUID(entry.RecordId)]; name != "" {
			entry.Name = name
			named = append(named, entry)
		}
	}
	return named, nil
}

// stayedReasonOf turns a refused owner change into the reason the dialog shows.
func stayedReasonOf(skip bulkapi.BulkSkip) (identityapi.UserHandoverStayedReason, *string) {
	switch skip.Reason {
	case bulkapi.BulkSkipReasonNotWritable:
		return identityapi.UserHandoverStayedReasonCallerCannotEdit, nil
	case bulkapi.BulkSkipReasonRefused:
		return identityapi.UserHandoverStayedReasonOther, skip.Message
	default:
		return identityapi.UserHandoverStayedReasonOther, nil
	}
}
