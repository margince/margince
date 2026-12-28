// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contacts

// The contact list read: the shared listPage runner bound to the contact
// table — DM-VOCAB-1 sort vocabulary, the shared filter chain, and the
// contact row scan + child attachment.

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/ports/fieldcatalog"
)

// contactEntity is the contact's auth object and table name.
const contactEntity = "contact"

// contactNameColumn is the contact's display column — the quick-find
// target and the DM-VOCAB-1 name sort key.
const contactNameColumn = "full_name"

// ListContactsInput carries the contact list's contract parameters.
type ListContactsInput struct {
	Salutation    *string
	Cursor        *string
	Offset        *int
	Limit         *int
	Query         *string
	WithEmployees bool
	OwnerID       *ids.UserID
	// OwnerTeamID narrows to a team's rows; Unassigned to the unowned queue.
	// Both narrow the caller's row scope and never widen it — see
	// storekit.OwnershipClause, which also refuses two of them at once.
	OwnerTeamID *ids.TeamID
	Unassigned  *bool
	// SharedWithMe narrows to contacts someone else owns and the caller holds a
	// live grant on. It names its own set, so it excludes the owner filters.
	SharedWithMe    *bool
	IncludeArchived bool
	// CapturedByKind filters on the captured_by prefix (ADR-0075/A121 §3a).
	CapturedByKind *string
	// AiWritten filters on whether an AI wrote into the record (§3a).
	AiWritten *bool
	// RelationshipMark is "vendor_marketing" for only the marked contacts and
	// "any" for marked and unmarked alike. Unset leaves marked contacts out,
	// unless Query is set: a text search still finds them.
	RelationshipMark *string
	// Sort is the contract's sort spec, validated against the core
	// vocabulary below plus the workspace's active cf_ columns.
	Sort *string
	// CustomFilters carries the request's cf_* query parameters —
	// equality matches against active custom columns (storekit listquery).
	CustomFilters map[string]string
	// TagIDs narrows to the contacts carrying these tags, combined by TagMode.
	// The tag vocabulary belongs to another module, so this is a link
	// predicate rather than a column; storekit.TagFilterClause renders it, and
	// the company and deal lists call the same function.
	TagIDs  []ids.UUID
	TagMode storekit.TagMode
	// CompanyID narrows to the contacts employed there today. Employment is
	// an edge, not a column on contact, so this is a link predicate too — see
	// contactEmployerClause.
	CompanyID *ids.CompanyID
	// RelatedTo narrows to the contacts around one contact; see
	// contactRelatedClause.
	RelatedTo *ids.ContactID
	// Membership narrows to one list's members (list_id).
	Membership storekit.ListMemberFilter
	// MemberOf is the list a seam caller narrowed to; the provider resolves it
	// into Membership before the read.
	MemberOf *ids.UUID
}

// contactListFields is the contact list's core sortable vocabulary —
// exactly the data-model §13.5 DM-VOCAB-1 set; active cf_ columns join
// it per request.
var contactListFields = map[string]storekit.SortField{
	createdAtColumn:    storekit.Column(storekit.KindTimestamp),
	updatedAtColumn:    storekit.Column(storekit.KindTimestamp),
	contactNameColumn:  storekit.Column(fieldcatalog.TypeText),
	ownerIDColumn:      storekit.OwnerNameSort(contactEntity),
	lastActivityColumn: {Kind: storekit.KindTimestamp, Expr: contactLastActivitySQL, CursorField: "visible_last_activity"},
	// The Company header, by the employer the row prints.
	contactEmployerField: {Kind: fieldcatalog.TypeText, Expr: orderByCurrentEmployer},
	// The Email header, by the one address the row prints.
	contactPrimaryEmailField: {Kind: fieldcatalog.TypeText, Expr: orderByReachableEmail},
	// The Next step header, by the deadline of the task the row prints.
	leadNextTaskField: {Kind: storekit.KindTimestamp, Expr: orderByContactNextTaskDue, With: withReadableTasks},
}

// contactPrimaryEmailField is what the Email header sorts by, named for the wire
// field the column draws rather than a column of `contact`: an address lives on
// contact_email, and which of them a row shows is a choice.
const contactPrimaryEmailField = "primary_email"

// orderByReachableEmail orders by the address the Email column prints.
//
// The same expression the row is rendered from (ReachableEmailOrder), so the
// address a reader sees and the address the page is arranged by are one string.
// A contact with no live address shows none and orders by none, which the list
// already puts last.
func orderByReachableEmail(context.Context, func(any) int) (string, error) {
	return `(SELECT pe.email FROM contact_email pe
	          WHERE pe.contact_id = contact.id AND pe.archived_at IS NULL` +
		ReachableEmailOrder + ` LIMIT 1)`, nil
}

// contactEmployerField is what the Company header sorts by. Named for the wire
// field the column draws rather than a column of `contact`, because the employer
// is an EDGE: the row carries a company resolved through it, and the sort walks
// the same edge.
const contactEmployerField = "employer"

// orderByCurrentEmployer orders by the company the Company column prints, and
// by NOTHING when this caller may see no employer at all.
//
// The three gates that can hide an employer are the read's own
// (currentEmployerFrom), so a contact whose company is outside this caller's
// scope sorts into the tail rather than ordering the page by a name the row
// beside it leaves blank.
func orderByCurrentEmployer(ctx context.Context, arg func(any) int) (string, error) {
	from, visible, err := currentEmployerFrom(ctx, "rel.contact_id = contact.id", arg)
	if err != nil {
		return "", err
	}
	if !visible {
		// A caller who may see no employer is ordered by no employer: every row
		// sits in the tail and the page falls back to its tie-breaker.
		return noEmployer, nil
	}
	return "(SELECT company.display_name" + from + ")", nil
}

// noEmployer is the employer column of a reader who may see none.
const noEmployer = "NULL::text"

// contactTagClause narrows the page to the contacts carrying the named tags.
//
// The predicate is storekit's, shared with the company and deal lists: three
// copies of a NOT EXISTS is three chances for `none` to mean something subtly
// different on one surface.
func contactTagClause(ctx context.Context, tagIDs []ids.UUID, mode storekit.TagMode, arg func(any) int) string {
	return storekit.TagFilterClause(ctx, contactEntity, "contact.id", tagIDs, mode, arg)
}

// contactEmployerClause shares current roster membership with the count and tab.
// The subquery keeps one contact row even when several employment edges match.
func contactEmployerClause(ctx context.Context, companyID *ids.CompanyID, arg func(any) int) (string, error) {
	if companyID == nil {
		return "", nil
	}
	roster, err := CompanyRosterSQL(ctx, storekit.SQLf("$%d", arg(*companyID)), arg)
	if err != nil {
		return "", err
	}
	return "contact.id IN (" + roster + ")", nil
}

// contactCommonFilters is the shared filter chain a contact list narrows by,
// the twin of companyCommonFilters.
func contactCommonFilters(in ListContactsInput) listFilters {
	return listFilters{
		IncludeArchived: in.IncludeArchived,
		CapturedByKind:  in.CapturedByKind,
		AiWritten:       in.AiWritten,
		entity:          contactEntity,
		OwnerID:         in.OwnerID,
		OwnerTeamID:     in.OwnerTeamID,
		Unassigned:      in.Unassigned,
		Query:           in.Query,
		CustomFilters:   in.CustomFilters,
		nameColumn:      contactNameColumn,
		identifier:      storekit.ContactEmails,
		Membership:      in.Membership,
	}
}

// ListContacts is the row-scoped contact list read: quick-find, owner, tag and
// custom-field filters, keyset pagination under the validated sort.
func (s *Store) ListContacts(ctx context.Context, in ListContactsInput) ([]commonapi.Contact, storekit.Page, error) {
	shared := contactCommonFilters(in)
	var prepare func(context.Context, pgx.Tx) (context.Context, error)
	if auth.ReadGranted(ctx, activityEntity) {
		prepare = withLeadTaskIdentities
	}
	return listPage(ctx, s, in.Sort, in.Limit, listPageSpec[commonapi.Contact]{
		entity:  contactEntity,
		cursor:  in.Cursor,
		offset:  in.Offset,
		columns: contactListColumns,
		fields:  contactListFields,
		prepare: prepare,
		filters: func(ctx context.Context, active []fieldcatalog.Column, arg func(any) int) ([]string, error) {
			filters := shared
			if in.WithEmployees {
				filters.matchEmployer = func(q string) (string, error) { return employerMatch(ctx, q, arg) }
			}
			where, err := filters.clauses(active, arg)
			if err != nil {
				return nil, err
			}
			shared, err := sharedWithMeClause(ctx, in, arg)
			if err != nil {
				return nil, err
			}
			if shared != "" {
				where = append(where, shared)
			}
			if clause := salutationListClause(contactEntity, in.Salutation, arg); clause != "" {
				where = append(where, clause)
			}
			if clause := relationshipMarkClause(in, arg); clause != "" {
				where = append(where, clause)
			}
			if clause := contactTagClause(ctx, in.TagIDs, in.TagMode, arg); clause != "" {
				where = append(where, clause)
			}
			employer, err := contactEmployerClause(ctx, in.CompanyID, arg)
			if err != nil {
				return nil, err
			}
			if employer != "" {
				where = append(where, employer)
			}
			related, err := contactRelatedClause(ctx, in.RelatedTo, arg)
			if err != nil {
				return nil, err
			}
			if related != "" {
				where = append(where, related)
			}
			return where, nil
		},
		scan: scanContactPage,
		attach: func(ctx context.Context, tx pgx.Tx, contacts []commonapi.Contact) error {
			if err := attachContactChildren(ctx, tx, contacts); err != nil {
				return err
			}
			if err := attachContactNextTasks(ctx, tx, contacts); err != nil {
				return err
			}
			if err := attachContactCreatedFrom(ctx, tx, contacts); err != nil {
				return err
			}
			return attachContactCreators(ctx, tx, contacts)
		},
		cursorKey: func(last commonapi.Contact) (time.Time, ids.UUID) {
			return last.CreatedAt, ids.UUID(last.Id)
		},
	})
}

// sharedWithMeClause renders shared_with_me, refused beside an owner filter
// the way storekit.OwnershipClause refuses two of those at once.
func sharedWithMeClause(ctx context.Context, in ListContactsInput, arg func(any) int) (string, error) {
	if in.SharedWithMe == nil || !*in.SharedWithMe {
		return "", nil
	}
	if in.OwnerID != nil || in.OwnerTeamID != nil || (in.Unassigned != nil && *in.Unassigned) {
		return "", &storekit.PredicateError{
			Field: "shared_with_me", Code: storekit.CodeConflictingFilters,
			Message: "shared_with_me names contacts someone else owns; send it without owner_id, owner_team_id or unassigned",
		}
	}
	return auth.SharedWithCallerClause(ctx, contactEntity, contactEntity, arg)
}

// scanContactPage drains one list query's rows: each contact plus, under a
// non-default sort, the row's cursor key (the trailing __cursor_key
// column CursorKeySuffix appended).
func scanContactPage(rows pgx.Rows, active []fieldcatalog.Column, sorted *storekit.ListSort) ([]commonapi.Contact, []*string, error) {
	var contacts []commonapi.Contact
	var cursorKeys []*string
	for rows.Next() {
		var key *string
		extra := []any{}
		if sorted != nil {
			extra = append(extra, &key)
		}
		p, err := scanContact(rows, active, extra...)
		if err != nil {
			return nil, nil, err
		}
		contacts = append(contacts, p)
		cursorKeys = append(cursorKeys, key)
	}
	if err := rows.Err(); err != nil {
		return nil, nil, err
	}
	return contacts, cursorKeys, nil
}
