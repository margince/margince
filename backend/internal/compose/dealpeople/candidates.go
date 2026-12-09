// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package dealpeople

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

// filedLimit is how many of a deal's newest activities are read. A deal's
// people show up early in its history, and a long one is read again on its
// next activity.
const filedLimit = 100

// deal is what the reading needs of one deal.
type deal struct {
	id          ids.UUID
	companyID   *ids.UUID
	ownerID     *ids.UUID
	description string
	open        bool
}

// found is who a deal names: contacts for their side, colleagues for ours.
type found struct {
	contacts   []ids.UUID
	colleagues []ids.UUID
}

func readDeal(ctx context.Context, tx pgx.Tx, id ids.UUID) (deal, error) {
	d := deal{id: id}
	err := tx.QueryRow(ctx, `
		SELECT company_id, owner_id, coalesce(description, ''), status = 'open' AND archived_at IS NULL
		  FROM deal WHERE id = $1`, id).Scan(&d.companyID, &d.ownerID, &d.description, &d.open)
	if err != nil {
		return deal{}, fmt.Errorf("dealpeople: reading deal %s: %w", id, err)
	}
	return d, nil
}

// filedOn is the clause that selects the activities a deal's people are read
// from: filed on the deal, not judged unrelated to it, and readable by the
// whole workspace. A private note or mail names nobody here.
func filedOn(alias string) string {
	return alias + `.archived_at IS NULL AND ` + alias + `.restricted_at IS NULL
		AND EXISTS (SELECT 1 FROM activity_link l WHERE l.activity_id = ` + alias + `.id
		            AND l.entity_type = 'deal' AND l.deal_id = $1
		            AND l.deal_relevance IS DISTINCT FROM 'unrelated')` + auth.AudienceWorkspaceOnly(alias)
}

// readFound reads who the deal names, before anyone already on it is left out.
func readFound(ctx context.Context, tx pgx.Tx, d deal) (found, error) {
	texts, err := filedTexts(ctx, tx, d)
	if err != nil {
		return found{}, err
	}
	var out found
	if d.companyID != nil {
		staff, err := companyStaff(ctx, tx, *d.companyID)
		if err != nil {
			return found{}, err
		}
		took, err := participants(ctx, tx, d.id, *d.companyID)
		if err != nil {
			return found{}, err
		}
		out.contacts = union(took, named(staff, texts))
	}
	seats, err := colleagues(ctx, tx)
	if err != nil {
		return found{}, err
	}
	sat, err := colleagueParticipants(ctx, tx, d.id)
	if err != nil {
		return found{}, err
	}
	out.colleagues = union(sat, named(seats, texts))
	return out, nil
}

// filedTexts is the deal's description and the subject and body of its newest
// filed activities.
func filedTexts(ctx context.Context, tx pgx.Tx, d deal) ([]string, error) {
	rows, err := tx.Query(ctx, `
		SELECT coalesce(a.subject, '') || E'\n' || coalesce(a.body, '')
		  FROM activity a WHERE `+filedOn("a")+`
		 ORDER BY a.occurred_at DESC LIMIT $2`, d.id, filedLimit)
	if err != nil {
		return nil, fmt.Errorf("dealpeople: reading the deal's activities: %w", err)
	}
	texts, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, fmt.Errorf("dealpeople: reading the deal's activities: %w", err)
	}
	return append(texts, d.description), nil
}

// companyStaff is everyone currently employed at the company. Only they can be
// named onto the deal's side: a name elsewhere in a mail may be anyone's.
func companyStaff(ctx context.Context, tx pgx.Tx, company ids.UUID) ([]person, error) {
	return people(ctx, tx, `
		SELECT c.id, c.full_name FROM contact c
		  JOIN relationship r ON r.contact_id = c.id AND r.kind = 'employment'
		       AND r.company_id = $1 AND r.ended_at IS NULL AND r.archived_at IS NULL
		       AND coalesce(r.employment_status, 'current') = 'current'
		 WHERE `+liveContact("c"), company)
}

// colleagues is every working seat that is a person rather than an agent.
func colleagues(ctx context.Context, tx pgx.Tx) ([]person, error) {
	return people(ctx, tx, `
		SELECT u.id, u.display_name FROM app_user u
		 WHERE u.status = 'active' AND u.removed_at IS NULL AND u.archived_at IS NULL AND NOT u.is_agent`)
}

// participants is the company's contacts who took part in an activity filed
// on the deal. A blind copy is not taking part.
func participants(ctx context.Context, tx pgx.Tx, dealID, company ids.UUID) ([]ids.UUID, error) {
	return idList(ctx, tx, `
		SELECT DISTINCT p.contact_id FROM activity_participant p
		  JOIN activity a ON a.id = p.activity_id
		  JOIN contact c ON c.id = p.contact_id
		  JOIN relationship r ON r.contact_id = c.id AND r.kind = 'employment'
		       AND r.company_id = $2 AND r.ended_at IS NULL AND r.archived_at IS NULL
		       AND coalesce(r.employment_status, 'current') = 'current'
		 WHERE p.role <> $3 AND `+liveContact("c")+` AND `+filedOn("a"),
		dealID, company, connector.ParticipantRoleBCC)
}

// colleagueParticipants is the working seats who took part in an activity
// filed on the deal.
func colleagueParticipants(ctx context.Context, tx pgx.Tx, dealID ids.UUID) ([]ids.UUID, error) {
	return idList(ctx, tx, `
		SELECT DISTINCT p.user_id FROM activity_participant p
		  JOIN activity a ON a.id = p.activity_id
		  JOIN app_user u ON u.id = p.user_id
		 WHERE p.role <> $2 AND u.status = 'active' AND u.removed_at IS NULL
		   AND u.archived_at IS NULL AND NOT u.is_agent
		   AND `+auth.ParticipantStandsSQL("p", "a")+` AND `+filedOn("a"),
		dealID, connector.ParticipantRoleBCC)
}

// liveContact leaves out a contact that is archived, merged away or held in
// quarantine.
func liveContact(alias string) string {
	return alias + `.archived_at IS NULL AND ` + alias + `.merged_into_id IS NULL
		AND (` + alias + `.quarantined_at IS NULL OR ` + alias + `.quarantine_cleared_at IS NOT NULL)`
}

func people(ctx context.Context, tx pgx.Tx, sql string, args ...any) ([]person, error) {
	rows, err := tx.Query(ctx, sql, args...)
	if err != nil {
		return nil, fmt.Errorf("dealpeople: reading names: %w", err)
	}
	out, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (person, error) {
		var p person
		return p, row.Scan(&p.id, &p.name)
	})
	if err != nil {
		return nil, fmt.Errorf("dealpeople: reading names: %w", err)
	}
	return out, nil
}

func idList(ctx context.Context, tx pgx.Tx, sql string, args ...any) ([]ids.UUID, error) {
	rows, err := tx.Query(ctx, sql, args...)
	if err != nil {
		return nil, fmt.Errorf("dealpeople: reading participants: %w", err)
	}
	out, err := pgx.CollectRows(rows, pgx.RowTo[ids.UUID])
	if err != nil {
		return nil, fmt.Errorf("dealpeople: reading participants: %w", err)
	}
	return out, nil
}

// union keeps each id once, in first-seen order.
func union(lists ...[]ids.UUID) []ids.UUID {
	seen := map[ids.UUID]bool{}
	var out []ids.UUID
	for _, list := range lists {
		for _, id := range list {
			if !seen[id] {
				seen[id] = true
				out = append(out, id)
			}
		}
	}
	return out
}
