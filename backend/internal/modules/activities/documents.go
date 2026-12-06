// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

// The account's document library, and the metadata a human asserts on a file.
//
// A document reachable from a company may hang off a deal, a contact, an activity
// or the company itself, and each of those has its OWN visibility. So the
// roll-up scopes every candidate through its own primary parent rather than
// filtering afterwards: a contract on a deal the viewer cannot see contributes
// neither a row nor a count. A total that includes invisible rows tells the
// viewer something about them, which is the disclosure the parent gate exists to
// prevent (DOC-AC-2).
//
// A file's company is read from the record it is filed on, never from a copy
// on the file's row. A mail's file is read through the links of its mail as
// they are now (documentMembership).

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
	openapi_types "github.com/oapi-codegen/runtime/types"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/values"
	"github.com/margince/margince/backend/internal/shared/ports/fieldcatalog"
)

// DocumentFilters narrows the account library. Each is a selection; omitted
// means no filter, which is the one input that is not a choice.
type DocumentFilters struct {
	Category *string
	DocState *string
	// ContractID narrows to one agreement's paper. A distinct question from
	// category: `contract` says what KIND of document this is, this says WHICH
	// agreement it belongs to, and an account can hold several.
	ContractID *ids.UUID
	// PinnedOnly is the "what matters here" view. False is not a filter for
	// unpinned — it is the absence of one.
	PinnedOnly bool
	Cursor     *string
	Limit      *int
}

// ListCompanyDocuments returns every document rolling up to one account,
// pinned first and then newest.
//
// The caller must be able to read the ACCOUNT to ask the question at all; each
// row then passes its own parent's gate. Both are needed: the first stops the
// endpoint being an oracle for accounts the caller cannot see, the second stops
// the roll-up widening what a parent already refuses.
func (s *Store) ListCompanyDocuments(
	ctx context.Context, companyID ids.UUID, in DocumentFilters,
) ([]crmcontracts.Attachment, storekit.Page, error) {
	if err := auth.Require(ctx, "company", principal.ActionRead); err != nil {
		return nil, storekit.Page{}, err
	}
	lim := storekit.ClampLimit(in.Limit)
	var (
		out  []crmcontracts.Attachment
		page storekit.Page
	)
	err := s.tx(ctx, func(tx pgx.Tx) error {
		if err := auth.EnsureVisibleExisting(ctx, tx, "company", companyID); err != nil {
			return err
		}
		statement, args, err := companyDocumentsQuery(ctx, companyID, in, lim)
		if err != nil {
			return err
		}
		rows, err := tx.Query(ctx, statement, args...)
		if err != nil {
			return fmt.Errorf("activities: listing the account's documents: %w", err)
		}
		defer rows.Close()
		for rows.Next() {
			att, err := scanAttachment(rows)
			if err != nil {
				return err
			}
			out = append(out, att)
		}
		if err := rows.Err(); err != nil {
			return fmt.Errorf("activities: iterating the account's documents: %w", err)
		}
		if len(out) > lim {
			out = out[:lim]
			p, err := documentPage(ctx, out[len(out)-1])
			if err != nil {
				return err
			}
			page = p
		}
		return withMailOrigins(ctx, tx, out)
	})
	if out == nil {
		out = []crmcontracts.Attachment{}
	}
	return out, page, err
}

// companyDocumentsQuery is the account library's statement for this caller.
// It holds the membership, the page, the filters and each row's parent gate.
func companyDocumentsQuery(ctx context.Context, companyID ids.UUID, in DocumentFilters, lim int) (string, []any, error) {
	var args []any
	arg := func(v any) int { args = append(args, v); return len(args) }
	where := []string{documentMembership(holderCompany, arg(companyID))}
	// Keyset, not offset: the library is ordered pinned-then-newest and a
	// page boundary has to survive a pin being added between two reads.
	if in.Cursor != nil && *in.Cursor != "" {
		sort, err := documentSort(ctx)
		if err != nil {
			return "", nil, err
		}
		clause, err := sort.KeysetClause("company_documents", *in.Cursor, arg)
		if err != nil {
			return "", nil, err
		}
		// KeysetClause names the columns bare; this SELECT aliases the table.
		where = append(where, strings.ReplaceAll(clause, `"pinned"`, "at.pinned"))
	}
	where = append(where, filterClauses(in, arg)...)
	visible, err := visibleParentClause(ctx, arg)
	if err != nil {
		return "", nil, err
	}
	where = append(where, visible)
	return fmt.Sprintf(`
		SELECT %s FROM attachment at
		 WHERE %s
		 ORDER BY at.pinned DESC, at.created_at DESC, at.id DESC
		 LIMIT %d`,
		attachmentColumns, strings.Join(where, " AND "), lim+1), args, nil
}

// documentSort is the library's FIXED ordering — pinned first, then newest —
// expressed through the house sort machinery rather than hand-rolled, because
// the hand-rolled version got the cursor wrong: it ordered on three columns and
// continued the page on two, so a page boundary landing inside the pinned group
// excluded every newer unpinned document from every later page, permanently.
//
// It is not a client choice. The reader never picks this order, so the spec is
// fixed here and ParseListSort is only the constructor — which is why the error
// is returned rather than swallowed: the alternative to a parseable sort is an
// unordered library, not a default one.
func documentSort(ctx context.Context) (*storekit.ListSort, error) {
	spec := "-pinned"
	sort, err := storekit.ParseListSort(ctx, &spec, map[string]storekit.SortField{"pinned": storekit.Column(fieldcatalog.TypeBoolean)}, nil)
	if err != nil {
		return nil, fmt.Errorf("activities: the document library's fixed sort no longer parses: %w", err)
	}
	return sort, nil
}

// filterClauses renders the caller's selections. Each is a SELECTION: an omitted
// filter is the absence of one, never a filter for the opposite value.
func filterClauses(in DocumentFilters, arg func(any) int) []string {
	var where []string
	if in.Category != nil {
		where = append(where, fmt.Sprintf("at.category = $%d", arg(*in.Category)))
	}
	if in.ContractID != nil {
		where = append(where, fmt.Sprintf("at.contract_id = $%d", arg(*in.ContractID)))
	}
	if in.DocState != nil {
		where = append(where, fmt.Sprintf("at.doc_state = $%d", arg(*in.DocState)))
	}
	if in.PinnedOnly {
		where = append(where, "at.pinned")
	}
	return where
}

// visibleParentClause renders "this file's own primary parent is one the caller
// may read", per entity type.
//
// Written as a disjunction over the parent kinds rather than a join, because
// each kind has a different gate: an activity scopes through the link walk, the
// owner-scoped records through their own row-scope clause. A single join could
// only express one of them, and whichever it chose would be wrong for the rest.
func visibleParentClause(ctx context.Context, arg func(any) int) (string, error) {
	arms := make([]string, 0, len(documentParentKinds))
	for _, kind := range documentParentKinds {
		// No grant on this parent type is not an error: it removes that arm, so
		// the caller sees the account's other documents and never learns a file
		// of that kind exists. Denial here would refuse the whole library over
		// one kind the reader was never entitled to.
		if err := auth.Require(ctx, kind, principal.ActionRead); err != nil {
			if errors.Is(err, apperrors.ErrPermissionDenied) {
				continue
			}
			return "", err
		}
		clause, err := auth.ScopeClauseFor(ctx, kind, "p", arg)
		if err != nil {
			return "", err
		}
		if clause == "" {
			clause = scopeUnbounded
		}
		arms = append(arms, fmt.Sprintf(
			"(at.entity_type = '%s' AND EXISTS (SELECT 1 FROM %s p WHERE p.id = at.entity_id AND %s))",
			kind, kind, clause))
	}
	// The activity arm is spelled apart because an activity's visibility IS the
	// link walk, not a row-scope clause over its own columns. Leaving it out
	// dropped activity-borne files from the library entirely — an emailed
	// contract on this very account, invisible, with the endpoint documenting
	// the opposite.
	activityArm, err := activityParentClause(ctx, arg)
	if err != nil {
		return "", err
	}
	if activityArm != "" {
		arms = append(arms, activityArm)
	}
	if len(arms) == 0 {
		// The caller may read the account and none of the kinds a document can
		// hang off. An empty library is the honest answer, and FALSE is how it
		// is spelled without the query pretending there is nothing there.
		return "FALSE", nil
	}
	return "(" + strings.Join(arms, " OR ") + ")", nil
}

// scopeUnbounded is the predicate an unbounded caller's empty row-scope clause
// renders as, so a disjunction arm stays a valid boolean expression.
const scopeUnbounded = "TRUE"

// scopeNothing is a scope clause that admits no row.
const scopeNothing = "FALSE"

// documentParentKinds are the record kinds whose visibility is a row-scope
// clause over their own columns. `activity` is not one of them — its scope is
// the link walk — so it gets its own arm in activityParentClause rather than
// being forced into this shape, which would widen it.
var documentParentKinds = []string{linkEntityCompany, linkEntityDeal, linkEntityContact, linkEntityProject}

// activityParentClause is the arm for a file hanging off an activity. It uses
// the link-walk scope every other activity read uses (ADR-0054 §8: scope policy
// has exactly one spelling), so a file on a meeting the caller cannot open
// contributes neither a row nor a count. An empty string means the caller holds
// no activity grant at all, which drops the arm exactly as a missing grant on
// any other parent kind does.
func activityParentClause(ctx context.Context, arg func(any) int) (string, error) {
	if err := auth.Require(ctx, linkEntityActivity, principal.ActionRead); err != nil {
		if errors.Is(err, apperrors.ErrPermissionDenied) {
			return "", nil
		}
		return "", err
	}
	clause, err := auth.ActivityContentClause(ctx, "p", arg)
	if err != nil {
		return "", err
	}
	if clause == "" {
		clause = scopeUnbounded
	}
	return fmt.Sprintf(
		"(at.entity_type = '%s' AND EXISTS (SELECT 1 FROM activity p WHERE p.id = at.entity_id AND %s))",
		linkEntityActivity, clause), nil
}

// DocumentMetadata is the sparse patch a human makes over what a file MEANS.
// The bytes, the filename, the checksum and the scan state are absent on
// purpose: they are what arrived, and letting a human edit them would make the
// record a description of itself rather than of the file.
type DocumentMetadata struct {
	Category   *string
	Title      *string
	ClearTitle bool
	DocState   *string
	Pinned     *bool
	Supersedes *ids.UUID
	// ClearSupersedes distinguishes "leave the pointer alone" from "this
	// document replaces nothing after all". A nil pointer cannot say which.
	ClearSupersedes bool
	IfVersion       *int64
}

// UpdateAttachmentMetadata sets what a document is, what state it is in, and
// what it replaces.
//
// Authority inherits from the parent, like every other attachment operation: the
// caller must hold Update on the parent's object type and be able to see the
// parent row. A file whose parent is out of scope answers not-found rather than
// denied, because learning that a document exists is the disclosure.
func (s *Store) UpdateAttachmentMetadata(
	ctx context.Context, id ids.UUID, in DocumentMetadata,
) (crmcontracts.Attachment, error) {
	var out crmcontracts.Attachment
	err := s.tx(ctx, func(tx pgx.Tx) error {
		entityType, err := resolveAttachmentParent(ctx, tx, id, principal.ActionUpdate)
		if err != nil {
			return err
		}
		before, err := readAttachment(ctx, tx, id)
		if err != nil {
			return err
		}
		// The target is a RECORD the caller is about to point at from a record
		// they can see. Accepting an id they cannot read would both confirm the
		// document exists and build a relationship across a visibility boundary,
		// so it is gated exactly like any other read.
		if in.Supersedes != nil {
			if _, err := resolveAttachmentParent(ctx, tx, *in.Supersedes, principal.ActionRead); err != nil {
				return err
			}
		}
		if err := refuseSupersedesCycle(ctx, tx, id, in); err != nil {
			return err
		}
		if err := refuseAssertedProvenance(before, in); err != nil {
			return err
		}

		p := documentMetadataPatch(before, in)
		if p.Empty() {
			out = before
			return nil
		}
		// No version guard: attachment carries no version column, so there is
		// nothing to compare a precondition against (the wire operation does not
		// advertise If-Match for the same reason). The row lock is what
		// serializes the write, and it is taken by name — a nil version here
		// would read as a precondition this caller could have supplied, when the
		// table has none to supply.
		lock, err := storekit.LockRow(ctx, tx, "attachment", id, storekit.LiveOnly)
		if err != nil {
			return err
		}
		if err := p.ApplyLocked(ctx, tx, lock); err != nil {
			return err
		}
		if err := announceAttachmentUpdate(ctx, tx, id, entityType, before, p); err != nil {
			return err
		}
		out, err = readAttachment(ctx, tx, id)
		return err
	})
	return out, err
}

// announceAttachmentUpdate writes the audit and outbox rows of a change to what
// a file means, for the metadata patch and the contract filing alike.
//
// The event says which file changed, not what it now says. The audit row
// carries the before and after. A title is text somebody typed, as a filename
// is, so the event leaves it out of the delta.
func announceAttachmentUpdate(
	ctx context.Context, tx pgx.Tx, id ids.UUID, entityType string, before crmcontracts.Attachment, p *storekit.Patch,
) error {
	auditID, err := storekit.Audit(ctx, tx, "update", "attachment", id, p.Before(), p.After())
	if err != nil {
		return fmt.Errorf("activities: auditing document metadata on a %s attachment: %w", entityType, err)
	}
	return storekit.EmitEvent(ctx, tx, auditID, id, crmcontracts.PublicEventAttachmentUpdated{
		ParentType:  entityType,
		ParentId:    openapi_types.UUID(before.EntityId),
		ContentType: before.ContentType,
		ByteSize:    before.ByteSize,
	})
}

// refuseSupersedesCycle stops a document from replacing something that already
// replaces it, directly or through a chain.
//
// The one-step case is a row CHECK; a chain is not expressible as one, and a
// cycle here is not cosmetic — every reader that walks "what replaced this"
// would loop forever on it.
func refuseSupersedesCycle(ctx context.Context, tx pgx.Tx, id ids.UUID, in DocumentMetadata) error {
	if in.Supersedes == nil {
		return nil
	}
	var closes bool
	if err := tx.QueryRow(ctx, `
		WITH RECURSIVE chain AS (
			SELECT id, supersedes_id FROM attachment WHERE id = $1
			UNION ALL
			SELECT a.id, a.supersedes_id
			  FROM attachment a JOIN chain c ON a.id = c.supersedes_id
		)
		SELECT EXISTS (SELECT 1 FROM chain WHERE id = $2)`,
		*in.Supersedes, id).Scan(&closes); err != nil {
		return fmt.Errorf("activities: checking the supersedes chain: %w", err)
	}
	if closes {
		return &values.ParseError{
			Field: "supersedes_id", Code: "supersedes_cycle",
			Message: "that document already replaces this one, directly or through a chain",
		}
	}
	return nil
}

// provenanceCategories are the category values that record HOW A FILE ARRIVED
// rather than what the document is. Capture derives them from the record's own
// transport; the rest of the vocabulary is a human's reading of the content.
var provenanceCategories = map[string]struct{}{
	"email_attachment":   {},
	"message_attachment": {},
}

// codeCategoryNotAssertable refuses a category that only the system may set.
const codeCategoryNotAssertable = "category_not_assertable"

// refuseAssertedProvenance stops a human from claiming a file arrived somewhere
// it did not.
//
// The two `*_attachment` values are the document library's answer to "where did
// this come from", and a hand upload came from the contact uploading it. Letting
// the patch set one would mint a false provenance claim that every later reader
// takes for a derived fact — and unlike a wrong title, nothing downstream can
// tell it apart from the real thing.
//
// GATED ON THE ROW, NOT THE VOCABULARY. The enum still admits both values
// because a CAPTURED file may legitimately be re-pointed between them — a
// mislabeled row is exactly what a correction is for. What is refused is a
// caller asserting arrival on a file that never arrived. `source` names the
// writer of the row, and `upload` and `link` mean a human handed it over.
func refuseAssertedProvenance(before crmcontracts.Attachment, in DocumentMetadata) error {
	if in.Category == nil {
		return nil
	}
	if before.Category != nil && *before.Category == categoryLink {
		return &values.ParseError{
			Field: fieldCategory, Code: codeCategoryNotAssertable,
			Message: "a document link stays a link; archive it if it should not be listed",
		}
	}
	if *in.Category == categoryLink {
		return &values.ParseError{
			Field: fieldCategory, Code: codeCategoryNotAssertable,
			Message: "only a link a mail carried is filed as sent; choose contract, offer, legal or other",
		}
	}
	if before.Source != attachmentSource && before.Source != linkSource {
		return nil
	}
	if _, provenance := provenanceCategories[*in.Category]; !provenance {
		return nil
	}
	return &values.ParseError{
		Field: fieldCategory, Code: codeCategoryNotAssertable,
		Message: "that category records how a file arrived and is derived from the message " +
			"that carried it; an uploaded file has no arrival to claim — file it by what it is",
	}
}

// documentMetadataPatch renders the request as the columns it actually moves. A
// field the caller never mentioned is not in the patch at all, and a cleared one
// rides as an explicit nil — the two are different edits and the store must not
// collapse them.
func documentMetadataPatch(before crmcontracts.Attachment, in DocumentMetadata) *storekit.Patch {
	p := storekit.NewPatch()
	if in.Category != nil {
		p.Set(fieldCategory, before.Category, *in.Category)
	}
	if in.Title != nil || in.ClearTitle {
		p.Set(fieldTitle, before.Title, in.Title)
	}
	if in.DocState != nil {
		p.Set("doc_state", before.DocState, *in.DocState)
	}
	if in.Pinned != nil {
		p.Set("pinned", before.Pinned, *in.Pinned)
	}
	if in.Supersedes != nil || in.ClearSupersedes {
		p.Set("supersedes_id", before.SupersedesId, in.Supersedes)
	}
	return p
}

// documentPage mints the token that continues after this row. The key carries
// the PINNED half as well as the house (created_at, id) tuple, because the
// library orders on all three — a token that dropped it would strand every
// newer unpinned document behind the pinned group.
func documentPage(ctx context.Context, last crmcontracts.Attachment) (storekit.Page, error) {
	sort, err := documentSort(ctx)
	if err != nil {
		return storekit.Page{}, err
	}
	pinned := strconv.FormatBool(last.Pinned != nil && *last.Pinned)
	next, err := sort.EncodePageCursor("company_documents", &pinned, last.CreatedAt, ids.UUID(last.Id))
	if err != nil {
		return storekit.Page{}, err
	}
	return storekit.Page{HasMore: true, NextCursor: next}, nil
}
