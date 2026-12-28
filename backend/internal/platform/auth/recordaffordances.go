// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package auth

import (
	"context"
	"fmt"
	"maps"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// StampRecordAffordances stamps the edit and archive flags of contacts,
// companies and deals, the records with an owner archive rule. Both flags read
// one row authority answer and one fresh archive state. Its return keeps
// archived update authority for field masks; it authorizes no mutation.
func StampRecordAffordances[T any](ctx context.Context, tx pgx.Tx, rule ArchiveRule,
	rows []T, id func(T) ids.UUID, setWritable, setArchivable func(*T, bool), refusal ...func(*T, *string),
) (map[ids.UUID]bool, error) {
	switch rule.table {
	case tableDeal, tableContact, tableCompany:
	default:
		return nil, fmt.Errorf("auth: no owner archive affordances for %q", rule.table)
	}
	return stampAffordances(ctx, tx, rule.table, &archiveStamp[T]{rule: rule, set: setArchivable}, true, rows, id, setWritable, refusal...)
}

// StampWritable stamps only the edit flag, through StampRecordAffordances' code.
// Leads and projects have no owner archive rule and no archive flag on the wire.
func StampWritable[T any](ctx context.Context, tx pgx.Tx, table string,
	rows []T, id func(T) ids.UUID, set func(*T, bool), refusal ...func(*T, *string),
) (map[ids.UUID]bool, error) {
	return stampAffordances[T](ctx, tx, table, nil, true, rows, id, set, refusal...)
}

// StampStandingWritable is StampWritable without the right an open task brings.
// A write that is not work on the record's content, such as its deal room, reads it.
func StampStandingWritable[T any](ctx context.Context, tx pgx.Tx, table string,
	rows []T, id func(T) ids.UUID, set func(*T, bool), refusal ...func(*T, *string),
) (map[ids.UUID]bool, error) {
	return stampAffordances[T](ctx, tx, table, nil, false, rows, id, set, refusal...)
}

// archiveStamp is the archive half of a stamp: the record's rule and where
// its flag goes. Nil for a record that carries no archive flag.
type archiveStamp[T any] struct {
	rule ArchiveRule
	set  func(*T, bool)
}

// stampAffordances is the one walk both stamps take. Row authority and the
// archive state are read once for the page and shared by both flags. The
// returned map is the raw update authority: an archived row stays in it, so an
// owner's masked figures stay readable after an archive.
func stampAffordances[T any](ctx context.Context, tx pgx.Tx, table string, archive *archiveStamp[T], withTasks bool,
	rows []T, id func(T) ids.UUID, setWritable func(*T, bool), refusal ...func(*T, *string),
) (map[ids.UUID]bool, error) {
	if !shareableTables[table] {
		return nil, fmt.Errorf("auth: %q is not a shareable table", table)
	}
	p, err := rbacActor(ctx)
	if err != nil {
		return nil, err
	}
	canUpdate := hasUpdateGrant(p, table)
	canArchive, canDelete := false, false
	if archive != nil {
		canArchive, canDelete = archiveAdmission(ctx, p, archive.rule)
	}
	named := pageRowIDs(rows, id)
	authority, archived := map[ids.UUID]bool{}, map[ids.UUID]bool{}
	standing := map[ids.UUID]bool{}
	if canUpdate || canArchive {
		if standing, authority, err = rowWriteSubsets(ctx, tx, p, table, named, withTasks); err != nil {
			return nil, err
		}
		// Read fresh: a previously selected ArchivedAt may predate a concurrent archive.
		if archived, err = archivedAmong(ctx, tx, table, authority); err != nil {
			return nil, err
		}
	}
	update := map[ids.UUID]bool{}
	if canUpdate {
		update = authority
	}
	// The seat ceiling limits actions only; masks read the role's row authority.
	seat := seatAdmitsWrites(p)
	for i, rowID := range named {
		may := liveEdit(seat, update, archived, rowID)
		setWritable(&rows[i], may)
		for _, set := range refusal {
			set(&rows[i], writeRefusal(p, table, update, archived, rowID))
		}
	}
	if archive == nil {
		return update, nil
	}
	archivable := map[ids.UUID]bool{}
	if canArchive {
		live := maps.Clone(standing)
		excludeArchived(live, archived)
		if archivable, err = archivableFromLive(ctx, tx, archive.rule, live, canDelete); err != nil {
			return nil, err
		}
	}
	for i, rowID := range named {
		archive.set(&rows[i], archivable[rowID])
	}
	return update, nil
}

func pageRowIDs[T any](rows []T, id func(T) ids.UUID) []ids.UUID {
	named := make([]ids.UUID, len(rows))
	for i := range rows {
		named[i] = id(rows[i])
	}
	return named
}

// liveEdit is the edit flag every record carries: a writing seat, row
// authority, and a row nobody has archived.
func liveEdit(seat bool, authority, archived map[ids.UUID]bool, row ids.UUID) bool {
	return seat && authority[row] && !archived[row]
}

func writeRefusal(p principal.Principal, table string, update, archived map[ids.UUID]bool, id ids.UUID) *string {
	seat := seatAdmitsWrites(p)
	reason := "no_grant"
	switch {
	case liveEdit(seat, update, archived, id):
		return nil
	case !seat:
		reason = "seat_read_only"
	case !hasUpdateGrant(p, table):
		reason = "role"
	case archived[id]:
		reason = "archived"
	}
	return &reason
}
