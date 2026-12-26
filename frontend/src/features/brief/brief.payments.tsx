// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { type ReactNode, useId, useState } from "react";
import type { components } from "../../api/schema";
import { AppLink } from "../../design-system/applink";
import { Button, Modal } from "../../design-system/atoms";
import { DataTable, type DataTableColumn } from "../../design-system/datatable";
import { Disclosure } from "../../design-system/disclosure";
import { DrawerBody, DrawerHead } from "../../design-system/drawerbands";
import { Heading } from "../../design-system/heading";
import { ChevronDown, ChevronUp } from "../../design-system/icons";
import {
  LoadMoreButton,
  QueryStates,
  WriteRefused,
} from "../../design-system/querystates";
import {
  formatDate,
  formatDateTimeAbbrev,
  formatMoney,
  formatNumber,
} from "../../format/format";
import { useLocale, usePlural, useT } from "../../i18n";
import { companyTabRoute } from "../../lib/companytab";
import { financeProvenance } from "../../lib/financeprovenance";
import { problemCodeOf } from "../../lib/problem";
import { routeHash } from "../../lib/router";
import { useViewerZone } from "../../lib/viewerzone";
import { useCustomerPayments } from "./brief.payments.queries";
import "./daily.css";

type Payments = components["schemas"]["CustomerPayments"];
type PaymentInvoice = components["schemas"]["CustomerPaymentInvoice"];
type AgedGroup = components["schemas"]["CustomerPaymentAgedGroup"];
type PaymentsRead = ReturnType<typeof useCustomerPayments>;

// The states whose figures a finished sync stands behind. A first sync's
// figures are partial, and a state this client does not know proves nothing.
const PROVEN_STATES: ReadonlySet<string> = new Set([
  "connected",
  "stale",
  "error",
]);
const SHOWN_STATES: ReadonlySet<string> = new Set([
  ...PROVEN_STATES,
  "syncing",
]);

function proven(summary: Payments): boolean {
  return PROVEN_STATES.has(summary.state) && Boolean(summary.last_synced_at);
}

// `invoice_count` covers the long overdue group too; both are read so a
// zero is claimed only when neither counter has an invoice.
function nothingOverdue(summary: Payments): boolean {
  return (
    summary.invoice_count === 0 &&
    (summary.long_overdue?.invoice_count ?? 0) === 0
  );
}

export function CustomerPaymentsCard({
  enabled = true,
}: Readonly<{ enabled?: boolean }>) {
  const payments = useCustomerPayments(enabled);
  const { query, allowed, latest: summary } = payments;
  if (
    !enabled ||
    !allowed ||
    !summary ||
    problemCodeOf(query.error) === "permission_denied"
  )
    return null;
  if (summary.state === "no_connection") return null;
  // A failed "Load more" keeps the pages already read, so only a failed first
  // read or refetch takes the card and its drawer down.
  const failed = query.isError && !query.isFetchNextPageError;
  if (!failed && quietOnHome(summary)) return null;
  return <PaymentsCard payments={payments} summary={summary} failed={failed} />;
}

/**
 * Overdue customer invoices, on one line of the paper: the amounts, how many
 * and whose. The customers behind them open under it, the invoices in a drawer.
 */
function PaymentsCard({
  payments: { query, pages },
  summary,
  failed,
}: Readonly<{ payments: PaymentsRead; summary: Payments; failed: boolean }>) {
  const t = useT();
  const titleId = useId();
  const listId = useId();
  const drawerId = useId();
  const triggerId = useId();
  const [open, setOpen] = useState(false);
  const [details, setDetails] = useState(false);
  const listed = !failed && summary.invoice_count > 0;
  const shown = !failed && proven(summary);
  return (
    <section
      className="daily-section daily-pay"
      // Only a current sync proves money overdue now; an older answer keeps
      // plain ink under its own notice.
      data-overdue={
        (listed && summary.state === "connected" && proven(summary)) ||
        undefined
      }
      aria-labelledby={titleId}
    >
      <div className="daily-pay-line">
        <Heading
          size="large"
          as="h2"
          id={titleId}
          className="daily-section-title"
        >
          {t("payments.title")}
        </Heading>
        {shown &&
          (nothingOverdue(summary) ? (
            <p className="daily-pay-counts">{t("payments.none")}</p>
          ) : (
            <PaymentTotals summary={summary} />
          ))}
        {shown && hasDetails(summary) && (
          <button
            type="button"
            className="link-button daily-arrow-link daily-pay-more"
            aria-expanded={details}
            aria-controls={details ? listId : undefined}
            onClick={() => setDetails(!details)}
          >
            {t(details ? "daily.deals.hideDetails" : "daily.deals.details")}
            {details ? (
              <ChevronUp aria-hidden="true" />
            ) : (
              <ChevronDown aria-hidden="true" />
            )}
          </button>
        )}
      </div>
      <QueryStates
        query={{
          isPending: query.isPending,
          isError: failed,
          error: query.error,
          refetch: query.refetch,
        }}
        pendingLabel={t("finance.loading")}
      >
        {details && shown && (
          <PaymentDetails id={listId} summary={summary}>
            {listed && (
              <Button
                id={triggerId}
                variant="link"
                onClick={() => setOpen(true)}
              >
                {t("payments.viewInvoices")}
              </Button>
            )}
          </PaymentDetails>
        )}
        <PaymentState
          summary={summary}
          onRefresh={() => void query.refetch()}
        />
      </QueryStates>
      {open && listed && (
        <Modal
          intent="drawer-reading"
          labelledBy={drawerId}
          open={open}
          returnFocusTo={() => document.getElementById(triggerId)}
          onClose={() => setOpen(false)}
        >
          <DrawerHead>
            <Heading size="medium" id={drawerId}>
              {t("payments.viewInvoices")}
            </Heading>
          </DrawerHead>
          <DrawerBody>
            <InvoiceGroups
              rows={pages.flatMap((page) => page.data)}
              aged={summary.long_overdue}
            />
            <WriteRefused
              titleKey="payments.moreFailed"
              error={query.isFetchNextPageError ? query.error : null}
            />
            {/* A press during a restart from the first page would cancel it
                and append the next page to the one kept on screen. */}
            <LoadMoreButton
              query={{
                hasNextPage: query.hasNextPage,
                isFetchingNextPage: query.isFetching,
                fetchNextPage: query.fetchNextPage,
              }}
            />
          </DrawerBody>
        </Modal>
      )}
    </section>
  );
}

function hasDetails(summary: Payments): boolean {
  return (
    summary.invoice_count > 0 ||
    summary.customers.length > 0 ||
    (summary.long_overdue?.invoice_count ?? 0) > 0
  );
}

// The server marks each invoice's age group; the client never draws its own
// line, so an invoice sits in one group. Pages run oldest first, so
// the recent list can be empty until "Load more" reaches it.
function InvoiceGroups({
  rows,
  aged,
}: Readonly<{ rows: PaymentInvoice[]; aged: AgedGroup | undefined }>) {
  const recent = rows.filter((invoice) => invoice.long_overdue !== true);
  return (
    <>
      {recent.length > 0 && <PaymentInvoices rows={recent} />}
      {aged && aged.invoice_count > 0 && (
        <Disclosure
          summary={
            <LongOverdueSummary group={aged} countKey="payments.longOverdue" />
          }
        >
          <PaymentInvoices
            rows={rows.filter((invoice) => invoice.long_overdue === true)}
          />
        </Disclosure>
      )}
    </>
  );
}

// Home says nothing of a ledger it cannot link, of a state it cannot read, nor
// of one a current sync proves settled. A stale or failing zero keeps the card.
function quietOnHome(summary: Payments): boolean {
  if (!SHOWN_STATES.has(summary.state) || summary.linked_companies === 0)
    return true;
  return summary.state === "connected" && nothingOverdue(summary);
}

/** Who owes what and for how long, the long overdue part, and the invoices. */
function PaymentDetails({
  id,
  summary,
  children,
}: Readonly<{ id: string; summary: Payments; children: ReactNode }>) {
  const t = useT();
  const plural = usePlural();
  const { locale } = useLocale();
  const aged = summary.long_overdue;
  return (
    <div className="daily-pay-details" id={id}>
      {summary.customers.length > 0 && (
        <ul className="daily-pay-customers">
          {summary.customers.map((customer) => (
            <li key={`${customer.company_id}:${customer.currency}`}>
              <AppLink
                href={routeHash(
                  companyTabRoute(customer.company_id, "finance"),
                )}
              >
                {customer.company_name}
              </AppLink>
              <span>
                {plural("payments.oldest", customer.oldest_days, {
                  days: formatNumber(customer.oldest_days, locale),
                })}
              </span>
              <span className="t-num">
                {formatMoney(customer.amount_minor, customer.currency, locale)}
              </span>
            </li>
          ))}
        </ul>
      )}
      {aged && aged.invoice_count > 0 && (
        <p className="daily-foot">
          <LongOverdueSummary
            group={aged}
            countKey="payments.longOverdueOfThese"
          />
          {". "}
          {summary.provider_name
            ? t("payments.checkWriteOff", { provider: summary.provider_name })
            : t("payments.checkWriteOffUnknown")}
        </p>
      )}
      {children}
    </div>
  );
}

// Amounts in different currencies stand side by side and are never added; the
// counts after them are context for every one at once.
function PaymentTotals({ summary }: Readonly<{ summary: Payments }>) {
  const t = useT();
  const plural = usePlural();
  const { locale } = useLocale();
  return (
    <>
      <p className="daily-pay-sums">
        {summary.totals.map((total) => (
          <span key={total.currency}>
            <span className="sr-only">
              {t("payments.overdueIn", { currency: total.currency })}{" "}
            </span>
            <span className="t-num">
              {formatMoney(total.amount_minor, total.currency, locale)}
            </span>
          </span>
        ))}
      </p>
      <p className="daily-pay-counts">
        <span className="daily-pay-overdue" aria-hidden="true">
          {t("worklist.because.overdue")}
        </span>
        <span>
          {plural("payments.invoices", summary.invoice_count, {
            count: formatNumber(summary.invoice_count, locale),
          })}
        </span>
        <span>
          {plural("payments.customers", summary.company_count, {
            count: formatNumber(summary.company_count, locale),
          })}
        </span>
      </p>
    </>
  );
}

/** How current the figures are, with the way to read them again. */
function PaymentState({
  summary,
  onRefresh,
}: Readonly<{ summary: Payments; onRefresh: () => void }>) {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const notice =
    summary.state === "syncing"
      ? t("finance.syncing")
      : summary.state === "stale"
        ? t("payments.stale")
        : summary.state === "error"
          ? t(
              summary.last_synced_at
                ? "payments.syncFailed"
                : "payments.syncUnavailable",
            )
          : undefined;
  return (
    <p className="daily-foot">
      {notice && (
        <span
          role="status"
          data-urgent={summary.state !== "syncing" || undefined}
        >
          {notice}
        </span>
      )}
      {summary.last_synced_at && (
        <span>
          {financeProvenance(
            t,
            summary.provider_name,
            formatDateTimeAbbrev(summary.last_synced_at, locale, zone),
          )}
        </span>
      )}
      <button
        type="button"
        className="link-button daily-arrow-link"
        onClick={onRefresh}
      >
        {t("payments.refresh")}
      </button>
    </p>
  );
}

function PaymentInvoices({ rows }: Readonly<{ rows: PaymentInvoice[] }>) {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const columns: DataTableColumn<PaymentInvoice>[] = [
    {
      key: "customer",
      header: t("payments.customer"),
      grow: true,
      render: (invoice) => (
        <AppLink
          href={routeHash(companyTabRoute(invoice.company_id, "finance"))}
        >
          {invoice.company_name}
        </AppLink>
      ),
    },
    {
      key: "number",
      header: t("finance.col.invoice"),
      render: (invoice) => invoice.number ?? t("finance.unnumbered"),
    },
    {
      key: "due",
      header: t("finance.col.due"),
      render: (invoice) => formatDate(invoice.due_at, locale, zone),
    },
    {
      key: "open",
      header: t("payments.openAmount"),
      align: "end",
      render: (invoice) =>
        formatMoney(invoice.open_minor, invoice.currency, locale),
    },
  ];
  return (
    <DataTable
      fold
      label={t("payments.viewInvoices")}
      columns={columns}
      rows={rows}
      rowKey={(invoice) => invoice.invoice_id}
    />
  );
}

// The line shows a share of the total. The drawer lists these invoices beside recent ones.
function LongOverdueSummary({
  group,
  countKey,
}: Readonly<{
  group: AgedGroup;
  countKey: "payments.longOverdue" | "payments.longOverdueOfThese";
}>) {
  const plural = usePlural();
  const { locale } = useLocale();
  return (
    <>
      {plural(countKey, group.invoice_count, {
        count: formatNumber(group.invoice_count, locale),
      })}
      {group.totals.map((total) => (
        <span className="t-num" key={total.currency}>
          {" "}
          · {formatMoney(total.amount_minor, total.currency, locale)}
        </span>
      ))}
    </>
  );
}
