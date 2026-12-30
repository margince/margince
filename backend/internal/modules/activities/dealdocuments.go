// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

// A deal's Files area: the files uploaded on the deal itself and the files of
// every message linked to it. A captured email's attachment hangs off the
// ACTIVITY, so without the link walk here an emailed contract is unreachable
// from the deal it is about — which is the gap this read closes.
//
// The link is READ, never stamped. `attachment.deal_id` exists in the schema
// and nothing writes it: a message can be relinked, and a column copied at
// capture would go stale the moment it was. Reading through `activity_link`
// is always the current answer.
//
// Taking a captured file off a deal is a HIDE, never an archive. The file
// belongs to its message: it stays on the activity and in the company
// library, and only this deal stops listing it.

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	openapi_types "github.com/oapi-codegen/runtime/types"

	attachmentsapi "github.com/margince/margince/backend/internal/contracts/attachments"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// DealDocumentFilters narrows a deal's Files area. Omitted means no filter.
type DealDocumentFilters struct {
	Category      *string
	IncludeHidden bool
	// OfferName, when set, narrows to files of emails our side sent that read
	// as an offer. They are marked Proposal/Offer, or still marked Email
	// attachment with a name the condition matches.
	OfferName OfferNameCondition
	Cursor    *string
	Limit     *int
}

// OfferNameCondition renders the SQL that says a file name reads as an offer.
// The matcher lives in compose, which hands it in because a module may not
// import it.
type OfferNameCondition func(filename, contentType string, arg func(any) int) string

// fieldDealID names the deal in a hide's audit image.
const fieldDealID = "deal_id"

// hiddenFromDeal holds when the file at.id is hidden from the deal bound at pos.
func hiddenFromDeal(pos int) string {
	return hiddenDealFile(fmt.Sprintf("$%d", pos))
}

func hiddenDealFile(deal string) string {
	return "EXISTS (SELECT 1 FROM deal_document_hide h WHERE h.deal_id = " + deal + " AND h.attachment_id = at.id)"
}

// ListDealDocuments returns the deal's Files area, newest first. The caller
// must read the deal; each row then passes its own parent's gate, so a
// captured file follows the message's audience and a colleague outside it sees
// a shorter list than the mailbox owner.
func (s *Store) ListDealDocuments(
	ctx context.Context, dealID ids.UUID, in DealDocumentFilters,
) ([]attachmentsapi.DealDocument, storekit.Page, error) {
	if err := auth.Require(ctx, linkEntityDeal, principal.ActionRead); err != nil {
		return nil, storekit.Page{}, err
	}
	lim := storekit.ClampLimit(in.Limit)
	var (
		out  []attachmentsapi.DealDocument
		page storekit.Page
	)
	err := s.tx(ctx, func(tx pgx.Tx) error {
		if err := auth.EnsureVisibleExisting(ctx, tx, linkEntityDeal, dealID); err != nil {
			return err
		}
		var args []any
		arg := func(v any) int { args = append(args, v); return len(args) }
		deal := arg(dealID)
		var membership string
		var err error
		if in.IncludeHidden {
			membership, err = visibleDocumentsClause(ctx, holderDeal, dealID, arg)
		} else {
			membership, err = listedDocumentsClause(ctx, holderDeal, dealID, arg)
		}
		if err != nil {
			return err
		}
		where := []string{membership}
		if in.Category != nil {
			where = append(where, fmt.Sprintf("at.category = $%d", arg(*in.Category)))
		}
		if in.OfferName != nil {
			where = append(where, offerListingClause(in.OfferName, arg))
		}
		if in.Cursor != nil && *in.Cursor != "" {
			c, err := storekit.DecodeCursor("deal_documents", *in.Cursor)
			if err != nil {
				return err
			}
			where = append(where, fmt.Sprintf("(at.created_at, at.id) < ($%d, $%d)", arg(c.CreatedAt), arg(c.ID)))
		}
		rows, err := tx.Query(ctx, fmt.Sprintf(`
			SELECT %s,
			       %s AS hidden,
			       a.id, a.kind, a.subject, a.occurred_at, a.occurred_precision, a.counterparty_email
			  FROM attachment at
			  LEFT JOIN activity a ON at.entity_type = '%s' AND a.id = at.entity_id AND a.archived_at IS NULL
			 WHERE %s
			 ORDER BY at.created_at DESC, at.id DESC
			 LIMIT %d`,
			attachmentColumns, hiddenFromDeal(deal), linkEntityActivity, strings.Join(where, " AND "), lim+1), args...)
		if err != nil {
			return fmt.Errorf("activities: listing the deal's documents: %w", err)
		}
		defer rows.Close()
		for rows.Next() {
			doc, err := scanDealDocument(rows)
			if err != nil {
				return err
			}
			out = append(out, doc)
		}
		if err := rows.Err(); err != nil {
			return fmt.Errorf("activities: iterating the deal's documents: %w", err)
		}
		if len(out) > lim {
			out = out[:lim]
			last := out[len(out)-1].Attachment
			next, err := storekit.EncodeCursor("deal_documents", last.CreatedAt, ids.UUID(last.Id))
			if err != nil {
				return err
			}
			page = storekit.Page{HasMore: true, NextCursor: next}
		}
		return withDealMailOrigins(ctx, tx, out)
	})
	if out == nil {
		out = []attachmentsapi.DealDocument{}
	}
	return out, page, err
}

// offerListingClause admits files of emails our side wrote. They are marked as
// an offer, or still carry the capture's mark and are named like one. A mark set
// by hand wins over the name. WriterSideSQL is the stored form of WroteItOurSide;
// writerside_integration_test.go holds the two to one answer.
func offerListingClause(offerName OfferNameCondition, arg func(any) int) string {
	marked := arg(string(commonapi.AttachmentCategoryOffer))
	captured := arg(string(commonapi.AttachmentCategoryEmailAttachment))
	named := offerName("at.filename", "at.content_type", arg)
	return "(a.kind = 'email' AND " + WriterSideSQL("a", "true") + " = 'outbound' AND (at.category = $" +
		strconv.Itoa(marked) + " OR (at.category = $" + strconv.Itoa(captured) + " AND " + named + ")))"
}

// scanDealDocument reads the attachment columns plus the hide flag and the
// origin activity in one Scan. The origin join is on live activities only —
// a held row is archived by CHECK — and the file itself already passed the
// activity content clause through visibleParentClause, so a restricted
// message contributes neither a file nor an origin line.
func scanDealDocument(rows pgx.Rows) (attachmentsapi.DealDocument, error) {
	var (
		cols         attachmentScan
		hidden       bool
		activityID   *ids.UUID
		kind         *string
		subject      *string
		occurredAt   *time.Time
		precision    *string
		counterparty *string
	)
	dest := append(cols.targets(), &hidden, &activityID, &kind, &subject, &occurredAt, &precision, &counterparty)
	if err := rows.Scan(dest...); err != nil {
		return attachmentsapi.DealDocument{}, fmt.Errorf("activities: scanning a deal document: %w", err)
	}
	doc := attachmentsapi.DealDocument{Attachment: cols.attachment(), Hidden: hidden}
	if activityID != nil && kind != nil && occurredAt != nil && precision != nil {
		doc.Origin = &attachmentsapi.DealDocumentOrigin{
			ActivityId:        openapi_types.UUID(*activityID),
			Kind:              *kind,
			OccurredAt:        *occurredAt,
			OccurredPrecision: commonapi.OccurredPrecision(*precision),
			Subject:           subject,
		}
		if counterparty != nil {
			email := openapi_types.Email(*counterparty)
			doc.Origin.CounterpartyEmail = &email
		}
	}
	return doc, nil
}

// withDealMailOrigins names the mail on each deal file's own row, as the
// contact and company lists do.
func withDealMailOrigins(ctx context.Context, tx pgx.Tx, docs []attachmentsapi.DealDocument) error {
	files := make([]commonapi.Attachment, len(docs))
	for i, doc := range docs {
		files[i] = doc.Attachment
	}
	if err := withMailOrigins(ctx, tx, files); err != nil {
		return err
	}
	for i := range docs {
		docs[i].Attachment = files[i]
	}
	return nil
}

// HideDealDocument takes a file off this deal's Files area. The caller needs
// update on the deal, and the file must be in the area for THIS caller; a miss
// of either reads as not-found, so the call is no oracle for files the caller
// cannot see. Idempotent.
func (s *Store) HideDealDocument(ctx context.Context, dealID, attachmentID ids.UUID) error {
	return s.setDealDocumentHidden(ctx, dealID, attachmentID, true)
}

// UnhideDealDocument lists the file on the deal again. Same gate as hiding.
func (s *Store) UnhideDealDocument(ctx context.Context, dealID, attachmentID ids.UUID) error {
	return s.setDealDocumentHidden(ctx, dealID, attachmentID, false)
}

func (s *Store) setDealDocumentHidden(ctx context.Context, dealID, attachmentID ids.UUID, hidden bool) error {
	if err := auth.Require(ctx, linkEntityDeal, principal.ActionUpdate); err != nil {
		return err
	}
	return s.tx(ctx, func(tx pgx.Tx) error {
		// Hiding DELISTS a file and unhiding puts it back on the deal, so the
		// two halves of this gate take different probes: an archived deal must
		// never freeze a delisting, and must never admit a re-listing.
		var err error
		if hidden {
			err = auth.EnsureRetractable(ctx, tx, linkEntityDeal, dealID)
		} else {
			err = auth.EnsureWritableLive(ctx, tx, linkEntityDeal, dealID)
		}
		if err != nil {
			return err
		}
		if err := ensureInDealDocuments(ctx, tx, dealID, attachmentID); err != nil {
			return err
		}
		if hidden {
			_, err = tx.Exec(ctx, `INSERT INTO deal_document_hide (deal_id, attachment_id)
			                       VALUES ($1, $2) ON CONFLICT (deal_id, attachment_id) DO NOTHING`,
				dealID, attachmentID)
		} else {
			_, err = tx.Exec(ctx, `DELETE FROM deal_document_hide WHERE deal_id = $1 AND attachment_id = $2`,
				dealID, attachmentID)
		}
		if err != nil {
			return fmt.Errorf("activities: changing whether a deal lists a document: %w", err)
		}
		// The audit verb set is closed; a hide is an UPDATE to how the file is
		// listed, and the image says on which deal and which way.
		if _, err := storekit.Audit(ctx, tx, "update", "attachment", attachmentID,
			map[string]any{fieldDealID: dealID.String(), "hidden_from_deal": !hidden},
			map[string]any{fieldDealID: dealID.String(), "hidden_from_deal": hidden}); err != nil {
			return err
		}
		return nil
	})
}

// ensureInDealDocuments answers whether the file is in the deal's Files area
// for this caller, through the same membership and visibility the list uses —
// hidden or not, since unhiding has to reach a hidden row.
func ensureInDealDocuments(ctx context.Context, tx pgx.Tx, dealID, attachmentID ids.UUID) error {
	var args []any
	arg := func(v any) int { args = append(args, v); return len(args) }
	membership, err := visibleDocumentsClause(ctx, holderDeal, dealID, arg)
	if err != nil {
		return err
	}
	var found bool
	query := fmt.Sprintf(
		`SELECT EXISTS (SELECT 1 FROM attachment at WHERE at.id = $%d AND %s)`,
		arg(attachmentID), membership)
	err = tx.QueryRow(ctx, query, args...).Scan(&found)
	if err != nil {
		return fmt.Errorf("activities: checking a deal document: %w", err)
	}
	if !found {
		return apperrors.ErrNotFound
	}
	return nil
}
