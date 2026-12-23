// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package finance

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	financeapi "github.com/margince/margince/backend/internal/contracts/finance"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

type paymentPosition struct {
	Connection ids.UUID  `json:"c"`
	Due        time.Time `json:"d"`
	Invoice    ids.UUID  `json:"i"`
	Currency   string    `json:"u"`
	Amount     int64     `json:"a"`
}

// CustomerPayments scopes every figure so hidden financial activity cannot affect counts.
func (s *Store) CustomerPayments(ctx context.Context, cursor *string, limit *int) (financeapi.CustomerPayments, error) {
	for _, object := range []string{"finance", "company"} {
		if err := auth.Require(ctx, object, principal.ActionRead); err != nil {
			return financeapi.CustomerPayments{}, err
		}
	}
	if limit != nil && *limit < 1 {
		return financeapi.CustomerPayments{}, httperr.Validation("limit", "out_of_range", "page size must be at least one")
	}
	after, err := paymentCursor(cursor)
	if err != nil {
		return financeapi.CustomerPayments{}, err
	}
	out := financeapi.CustomerPayments{
		State:  commonapi.FinanceSummaryStateNoConnection,
		Totals: []financeapi.CustomerPaymentTotal{}, Customers: []financeapi.CustomerPaymentCustomer{},
		Data: []financeapi.CustomerPaymentInvoice{},
	}
	err = s.tx(ctx, func(tx pgx.Tx) error {
		conn, connected, err := readConnection(ctx, tx)
		if err != nil || !connected {
			return err
		}
		if after.Connection != (ids.UUID{}) && after.Connection != conn.id {
			return httperr.Validation("cursor", "cursor_param_mismatch", "the accounting source changed; restart the list")
		}
		out.State, out.Provider, out.LastSyncedAt = connectionState(conn, s.now()), &conn.provider, conn.lastSuccessAt
		out.ProviderName = s.sourceOption(conn.provider).readerName()
		return s.readCustomerPayments(ctx, tx, conn.id, after, storekit.ClampLimit(limit), &out)
	})
	if err != nil {
		return financeapi.CustomerPayments{}, err
	}
	return out, nil
}

func paymentCursor(cursor *string) (paymentPosition, error) {
	if cursor == nil || *cursor == "" {
		return paymentPosition{}, nil
	}
	after, err := storekit.DecodeOpaque[paymentPosition](*cursor)
	if err != nil || after.Connection == (ids.UUID{}) || after.Invoice == (ids.UUID{}) || after.Due.IsZero() {
		return paymentPosition{}, &storekit.MalformedCursorError{}
	}
	if after.Currency == "" && after.Amount == 0 {
		return paymentPosition{}, httperr.Validation("cursor", "cursor_param_mismatch", "the invoice order changed; restart the list")
	}
	if after.Currency == "" || after.Amount <= 0 {
		return paymentPosition{}, &storekit.MalformedCursorError{}
	}
	return after, nil
}

func (s *Store) readCustomerPayments(ctx context.Context, tx pgx.Tx, connectionID ids.UUID,
	after paymentPosition, limit int, out *financeapi.CustomerPayments,
) error {
	// The age read goes first: a settings-cache miss queries this transaction,
	// and pgx refuses a second query while the invoice rows are still open.
	fold := newPaymentFold()
	if s.paymentAge != nil {
		age, err := s.paymentAge(ctx, tx)
		if err != nil {
			return err
		}
		fold.age = age
	}
	rows, err := customerPaymentRows(ctx, tx, connectionID)
	if err != nil {
		return err
	}
	defer rows.Close()
	now := s.now()
	for rows.Next() {
		row, err := scanPaymentRow(rows)
		if err != nil {
			return err
		}
		if !fold.admit(row, out) {
			continue
		}
		invoice, overdue := row.overdue(now)
		if !overdue {
			continue
		}
		invoice.LongOverdue = new(fold.age > 0 && invoice.DaysOverdue > fold.age)
		if err := fold.add(invoice); err != nil {
			return err
		}
		if followsPayment(invoice, after) && len(out.Data) <= limit {
			out.Data = append(out.Data, invoice)
		}
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("read customer payments: %w", err)
	}
	fold.fill(out, connectionID)
	out.AccessScope += fmt.Sprintf("%s:%d", now.Format("2006-01-02"), fold.age)
	if out.State == commonapi.FinanceSummaryStateSyncing {
		out.InvoiceCount, out.CompanyCount = 0, 0
		out.LongOverdue = &financeapi.CustomerPaymentAgedGroup{Totals: []financeapi.CustomerPaymentTotal{}, Customers: []financeapi.CustomerPaymentCustomer{}}
		out.Totals, out.Customers = []financeapi.CustomerPaymentTotal{}, []financeapi.CustomerPaymentCustomer{}
		out.Data = []financeapi.CustomerPaymentInvoice{}
		return nil
	}
	if len(out.Data) > limit {
		out.Data = out.Data[:limit]
		last := out.Data[limit-1]
		token, err := storekit.EncodeOpaque(paymentPosition{Connection: connectionID, Due: last.DueAt.Time, Invoice: ids.UUID(last.InvoiceId), Currency: last.Currency, Amount: last.OpenMinor})
		if err != nil {
			return err
		}
		out.Page = commonapi.PageInfo{HasMore: true, NextCursor: &token}
	}
	return nil
}

func followsPayment(invoice financeapi.CustomerPaymentInvoice, after paymentPosition) bool {
	if after.Invoice == (ids.UUID{}) {
		return true
	}
	if !invoice.DueAt.Equal(after.Due) {
		return invoice.DueAt.Before(after.Due)
	}
	if invoice.Currency != after.Currency {
		return invoice.Currency > after.Currency
	}
	if invoice.OpenMinor != after.Amount {
		return invoice.OpenMinor < after.Amount
	}
	return invoice.InvoiceId.String() > after.Invoice.String()
}
