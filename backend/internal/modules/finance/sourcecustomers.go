// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package finance

// The source's customer directory, and the links an administrator makes from
// it onto companies. A link is always a human's decision: a sync never infers
// one, because a wrong guess puts money on the wrong account.
//
// A company may hold several accounting customers (a business billed under two
// records), and a customer belongs to one company at a time.

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	openapi_types "github.com/oapi-codegen/runtime/types"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	financeapi "github.com/margince/margince/backend/internal/contracts/finance"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

const entityCustomerLink = "finance_customer_link"

// directoryPosition is the keyset of the directory's order: name, then id.
type directoryPosition struct {
	Name string `json:"n"`
	ID   string `json:"i"`
}

// customerLinkImage is a link's audited state.
type customerLinkImage struct {
	CompanyID          ids.CompanyID `json:"company_id"`
	ExternalCustomerID string        `json:"external_customer_id"`
}

// ListSourceCustomers answers one page of the live connection's directory,
// each entry with the company it is linked to, if the caller can see it.
func (s *Store) ListSourceCustomers(
	ctx context.Context, cursor *string, limit *int,
) ([]financeapi.FinanceSourceCustomer, commonapi.PageInfo, error) {
	if err := auth.Require(ctx, objectIntegrations, principal.ActionRead); err != nil {
		return nil, commonapi.PageInfo{}, err
	}
	position, resumes, err := decodeDirectoryCursor(cursor)
	if err != nil {
		return nil, commonapi.PageInfo{}, err
	}
	var after *directoryPosition
	if resumes {
		after = &position
	}
	size := storekit.ClampLimit(limit)
	out := []financeapi.FinanceSourceCustomer{}
	var page commonapi.PageInfo
	err = s.tx(ctx, func(tx pgx.Tx) error {
		conn, connected, err := readConnection(ctx, tx)
		if err != nil || !connected {
			return err
		}
		rows, err := readDirectoryPage(ctx, tx, conn.id, after, size+1)
		if err != nil {
			return err
		}
		if len(rows) > size {
			rows = rows[:size]
			last := rows[size-1]
			next, err := storekit.EncodeOpaque(directoryPosition{Name: last.DisplayName, ID: last.ExternalId})
			if err != nil {
				return err
			}
			page = commonapi.PageInfo{HasMore: true, NextCursor: &next}
		}
		out = rows
		return nil
	})
	return out, page, err
}

func readDirectoryPage(
	ctx context.Context, tx pgx.Tx, connectionID ids.UUID, after *directoryPosition, limit int,
) ([]financeapi.FinanceSourceCustomer, error) {
	// A caller without the company grant sees the directory without company
	// names. One with it sees only the companies its row scope reaches.
	showCompanies := auth.ReadGranted(ctx, "company")
	var args []any
	arg := func(v any) int { args = append(args, v); return len(args) }
	connPos, limitPos := arg(connectionID), arg(limit)
	visible, err := auth.ScopeClauseFor(ctx, "company", "o", arg)
	if err != nil {
		return nil, err
	}
	if visible != "" {
		visible = "AND " + visible
	}
	keyset := ""
	if after != nil {
		keyset = fmt.Sprintf("AND (c.display_name, c.external_customer_id) > ($%d, $%d)", arg(after.Name), arg(after.ID))
	}
	rows, err := tx.Query(ctx, storekit.SQLf(`
		SELECT c.external_customer_id, c.display_name, o.id, o.display_name
		  FROM finance_external_customer c
		  LEFT JOIN finance_customer_link l
		         ON l.connection_id = c.connection_id
		        AND l.external_customer_id = c.external_customer_id
		        AND l.archived_at IS NULL
		  LEFT JOIN company o ON o.id = l.company_id AND o.archived_at IS NULL %s
		 WHERE c.connection_id = $%d %s
		 ORDER BY c.display_name, c.external_customer_id
		 LIMIT $%d`, visible, connPos, keyset, limitPos), args...)
	if err != nil {
		return nil, fmt.Errorf("read the source's customers: %w", err)
	}
	defer rows.Close()
	var out []financeapi.FinanceSourceCustomer
	for rows.Next() {
		var (
			each        financeapi.FinanceSourceCustomer
			companyID   *ids.UUID
			companyName *string
		)
		if err := rows.Scan(&each.ExternalId, &each.DisplayName, &companyID, &companyName); err != nil {
			return nil, fmt.Errorf("scan a source customer: %w", err)
		}
		if showCompanies && companyID != nil && companyName != nil {
			each.Company = &commonapi.FinanceLinkedCompany{Id: openapi_types.UUID(*companyID), DisplayName: *companyName}
		}
		out = append(out, each)
	}
	return out, rows.Err()
}

// LinkCustomer links one source customer onto a company the caller can see.
// Relinking moves the customer; its mirrored invoices follow on the next sync.
func (s *Store) LinkCustomer(
	ctx context.Context, externalID string, companyID ids.CompanyID,
) (financeapi.FinanceSourceCustomer, error) {
	if err := auth.RequireHumanOrItsAgent(ctx); err != nil {
		return financeapi.FinanceSourceCustomer{}, err
	}
	if err := auth.Require(ctx, objectIntegrations, principal.ActionUpdate); err != nil {
		return financeapi.FinanceSourceCustomer{}, err
	}
	if err := auth.Require(ctx, "company", principal.ActionRead); err != nil {
		return financeapi.FinanceSourceCustomer{}, err
	}
	var out financeapi.FinanceSourceCustomer
	err := s.tx(ctx, func(tx pgx.Tx) error {
		var err error
		out, err = s.linkInTx(ctx, tx, externalID, companyID)
		return err
	})
	return out, err
}

// linkInTx links one customer inside the caller's transaction, after the
// caller's grant checks.
func (s *Store) linkInTx(
	ctx context.Context, tx pgx.Tx, externalID string, companyID ids.CompanyID,
) (financeapi.FinanceSourceCustomer, error) {
	// Write authority on the company, not visibility: a link puts money on
	// its account, which a read-only share must not be able to do.
	if err := auth.EnsureWritableLive(ctx, tx, "company", companyID.UUID); err != nil {
		return financeapi.FinanceSourceCustomer{}, err
	}
	conn, name, err := s.lockDirectoryEntry(ctx, tx, externalID)
	if err != nil {
		return financeapi.FinanceSourceCustomer{}, err
	}
	if err := writeLink(ctx, tx, conn, externalID, companyID); err != nil {
		return financeapi.FinanceSourceCustomer{}, err
	}
	if err := auth.Require(ctx, "company", principal.ActionRead); err != nil {
		return financeapi.FinanceSourceCustomer{}, err
	}
	var companyName string
	if err := tx.QueryRow(ctx, `SELECT display_name FROM company WHERE id = $1`, companyID).Scan(&companyName); err != nil {
		return financeapi.FinanceSourceCustomer{}, fmt.Errorf("read the linked company: %w", err)
	}
	return financeapi.FinanceSourceCustomer{
		ExternalId: externalID, DisplayName: name,
		Company: &commonapi.FinanceLinkedCompany{Id: openapi_types.UUID(companyID.UUID), DisplayName: companyName},
	}, nil
}

// UnlinkCustomer archives a customer's live link. The sync stops reading its
// ledger; what it already mirrored stays on the archived link.
func (s *Store) UnlinkCustomer(ctx context.Context, externalID string) error {
	if err := auth.RequireHumanOrItsAgent(ctx); err != nil {
		return err
	}
	if err := auth.Require(ctx, objectIntegrations, principal.ActionUpdate); err != nil {
		return err
	}
	return s.tx(ctx, func(tx pgx.Tx) error {
		conn, _, err := s.lockDirectoryEntry(ctx, tx, externalID)
		if err != nil {
			return err
		}
		link, linked, err := readLiveLink(ctx, tx, conn, externalID)
		if err != nil || !linked {
			return err
		}
		return archiveLiveLink(ctx, tx, link)
	})
}

// lockDirectoryEntry resolves the live connection and one entry of its
// directory, serializing writers of that entry's link. ErrNotFound when either
// is missing.
func (s *Store) lockDirectoryEntry(ctx context.Context, tx pgx.Tx, externalID string) (ids.UUID, string, error) {
	conn, connected, err := readConnection(ctx, tx)
	if err != nil {
		return ids.UUID{}, "", err
	}
	if !connected {
		return ids.UUID{}, "", fmt.Errorf("%w: no accounting source is connected", apperrors.ErrNotFound)
	}
	if err := storekit.LockWriteIdentity(ctx, tx, entityCustomerLink, conn.id.String()+"/"+externalID); err != nil {
		return ids.UUID{}, "", err
	}
	var name string
	err = tx.QueryRow(ctx, `
		SELECT display_name FROM finance_external_customer
		 WHERE connection_id = $1 AND external_customer_id = $2`,
		conn.id, externalID).Scan(&name)
	if errors.Is(err, pgx.ErrNoRows) {
		return ids.UUID{}, "", fmt.Errorf("%w: the source lists no customer %q", apperrors.ErrNotFound, externalID)
	}
	if err != nil {
		return ids.UUID{}, "", fmt.Errorf("read the source customer: %w", err)
	}
	return conn.id, name, nil
}

// liveLink is a customer's live link as read, with the version its write
// guards on.
type liveLink struct {
	id      ids.UUID
	version int64
	image   customerLinkImage
}

func readLiveLink(
	ctx context.Context, tx pgx.Tx, connectionID ids.UUID, externalID string,
) (liveLink, bool, error) {
	link := liveLink{image: customerLinkImage{ExternalCustomerID: externalID}}
	err := tx.QueryRow(ctx, `
		SELECT id, version, company_id FROM finance_customer_link
		 WHERE connection_id = $1 AND external_customer_id = $2 AND archived_at IS NULL`,
		connectionID, externalID).Scan(&link.id, &link.version, &link.image.CompanyID)
	if errors.Is(err, pgx.ErrNoRows) {
		return liveLink{}, false, nil
	}
	if err != nil {
		return liveLink{}, false, fmt.Errorf("read the customer link: %w", err)
	}
	// Moving or removing a link takes money off its company, so it needs the
	// same write authority on that company as making the link did.
	if err := auth.EnsureWritable(ctx, tx, "company", link.image.CompanyID.UUID); err != nil {
		return liveLink{}, false, err
	}
	return link, true, nil
}

// archiveLiveLink retires a link and keeps its row. The rows mirrored through
// it go on naming it, so neither an unlink nor a move deletes payment history.
// The write guards on the version read, and a miss is a concurrent change.
func archiveLiveLink(ctx context.Context, tx pgx.Tx, link liveLink) error {
	tag, err := tx.Exec(ctx, `
		UPDATE finance_customer_link SET archived_at = now()
		 WHERE id = $1 AND version = $2 AND archived_at IS NULL`, link.id, link.version)
	if err != nil {
		return fmt.Errorf("archive the customer link: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("%w: the customer link changed meanwhile; reload and try again", apperrors.ErrConflict)
	}
	_, err = storekit.Audit(ctx, tx, "archive", entityCustomerLink, link.id, link.image, nil)
	return err
}

// writeLink points the customer at a company, creating a live link when there
// is none. Linking to the company it already names writes nothing.
//
// Moving a customer archives its link and makes a new one, because a link never
// changes its company. Every mirrored row names its link and carries that
// link's company (finance_invoice_customer_link_fk). The rows stay on the
// archived link until the next sync moves them onto the new one.
func writeLink(ctx context.Context, tx pgx.Tx, connectionID ids.UUID, externalID string, companyID ids.CompanyID) error {
	link, linked, err := readLiveLink(ctx, tx, connectionID, externalID)
	if err != nil {
		return err
	}
	after := customerLinkImage{CompanyID: companyID, ExternalCustomerID: externalID}
	if linked {
		if link.image.CompanyID == companyID {
			return nil
		}
		if err := archiveLiveLink(ctx, tx, link); err != nil {
			return err
		}
	}
	by, err := storekit.CapturedBy(ctx)
	if err != nil {
		return err
	}
	linkID := ids.NewV7()
	if _, err := tx.Exec(ctx, `
		INSERT INTO finance_customer_link
		       (id, connection_id, company_id, external_customer_id, captured_by)
		VALUES ($1, $2, $3, $4, $5)`,
		linkID, connectionID, companyID, externalID, by); err != nil {
		return fmt.Errorf("record the customer link: %w", err)
	}
	_, err = storekit.Audit(ctx, tx, "create", entityCustomerLink, linkID, nil, after)
	return err
}
