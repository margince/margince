// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import {
  type Dispatch,
  type ReactNode,
  type SetStateAction,
  useId,
  useState,
} from "react";
import type { components } from "../../api/schema";
import { AppLink } from "../../design-system/applink";
import { Button, Modal } from "../../design-system/atoms";
import { Callout } from "../../design-system/callout";
import { DataTable, type DataTableColumn } from "../../design-system/datatable";
import { Disclosure } from "../../design-system/disclosure";
import { DrawerBody, DrawerHead } from "../../design-system/drawerbands";
import { Heading } from "../../design-system/heading";
import { OverviewText } from "../../design-system/overviewcard";
import {
  LoadMoreButton,
  QueryStates,
  WriteRefused,
} from "../../design-system/querystates";
import { SheetSection } from "../../design-system/sheetsection";
import { sameCalendarDay } from "../../format/calendarday";
import {
  formatDate,
  formatDayMonthNearYear,
  formatMoneyWhole,
  formatNumber,
  formatTimeOfDay,
} from "../../format/format";
import { useNow } from "../../format/now";
import { type Locale, useLocale, usePlural, useT } from "../../i18n";
import { companyTabRoute } from "../../lib/companytab";
import { financeProvenance } from "../../lib/financeprovenance";
import { problemCodeOf } from "../../lib/problem";
import { routeHash } from "../../lib/router";
import { useViewerZone } from "../../lib/viewerzone";
import { useCustomerPayments } from "./brief.payments.queries";

const wholeMoney = (minor: number, currency: string, locale: Locale) =>
  formatMoneyWhole(minor, currency, locale, { rounded: true });

type Payments = components["schemas"]["CustomerPayments"];
type PaymentInvoice = components["schemas"]["CustomerPaymentInvoice"];

type PaymentsRead = ReturnType<typeof useCustomerPayments>;

/** The Payments section of Home, or null while it has nothing to say. */
export function usePaymentsSection(enabled = true): ReactNode {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const now = useNow(60_000);
  const read = useCustomerPayments(enabled);
  // The drawer's state sits above the null returns: a list that starts over
  // draws nothing for a moment, and the open drawer outlives that moment.
  const drawer = useState(false);
  const { query, allowed, latest: summary } = read;
  // A failed "Load more" keeps the pages already read, so only a failed first
  // read or refetch takes the section and its drawer down.
  const failed = query.isError && !query.isFetchNextPageError;
  if (
    !enabled ||
    !allowed ||
    query.isPending ||
    (query.isError && !summary) ||
    problemCodeOf(query.error) === "permission_denied"
  )
    return null;
  if (!failed && summary && quietOnHome(summary)) return null;
  return (
    <PaymentsSection
      read={read}
      failed={failed}
      synced={syncedLine(summary, t, locale, zone, now)}
      drawer={drawer}
    />
  );
}

/** The Payments section as a component, for a screen that mounts it by itself. */
export function CustomerPaymentsCard({
  enabled = true,
}: Readonly<{ enabled?: boolean }>) {
  return usePaymentsSection(enabled);
}

function PaymentsSection({
  read: { query, latest: summary, pages },
  failed,
  synced,
  drawer: [open, setOpen],
}: Readonly<{
  read: PaymentsRead;
  failed: boolean;
  synced: string | undefined;
  drawer: [boolean, Dispatch<SetStateAction<boolean>>];
}>) {
  const t = useT();
  const titleId = useId();
  const triggerId = useId();
  const hasInvoices = (summary?.invoice_count ?? 0) > 0;
  return (
    <SheetSection
      title={t("payments.title")}
      action={
        hasInvoices &&
        !failed && (
          <button
            id={triggerId}
            type="button"
            className="quiet-link"
            onClick={() => setOpen(true)}
          >
            {t("payments.viewInvoices")}
          </button>
        )
      }
    >
      <QueryStates
        query={{
          isPending: query.isPending,
          isError: failed,
          error: query.error,
          refetch: query.refetch,
        }}
        pendingLabel={t("finance.loading")}
      >
        {summary && (
          <PaymentOverview
            summary={summary}
            onRefresh={() => void query.refetch()}
          />
        )}
      </QueryStates>
      {synced && !failed && (
        <p className="brief-payments-synced t-caption">{synced}</p>
      )}
      {open && !failed && (
        <Modal
          intent="drawer-reading"
          labelledBy={titleId}
          open={open}
          returnFocusTo={() => document.getElementById(triggerId)}
          onClose={() => setOpen(false)}
        >
          <DrawerHead>
            <Heading size="medium" id={titleId}>
              {t("payments.drawerTitle")}
            </Heading>
          </DrawerHead>
          <DrawerBody>
            <PaymentInvoices
              rows={pages
                .flatMap((page) => page.data)
                .filter((invoice) => invoice.long_overdue !== true)}
              totals={summary ? currentTotals(summary) : []}
            />
            {(summary?.long_overdue?.invoice_count ?? 0) > 0 && (
              <Disclosure summary={<LongOverdueSummary summary={summary} />}>
                <PaymentInvoices
                  rows={pages
                    .flatMap((page) => page.data)
                    .filter((invoice) => invoice.long_overdue === true)}
                />
              </Disclosure>
            )}
            <WriteRefused
              titleKey="payments.moreFailed"
              error={query.isFetchNextPageError ? query.error : null}
            />
            <LoadMoreButton query={query} />
          </DrawerBody>
        </Modal>
      )}
    </SheetSection>
  );
}

function syncedLine(
  summary: Payments | undefined,
  t: ReturnType<typeof useT>,
  locale: ReturnType<typeof useLocale>["locale"],
  zone: string,
  now: number,
): string | undefined {
  const at = summary?.last_synced_at;
  if (!summary || !at) return undefined;
  const clock = formatTimeOfDay(at, locale, zone);
  const when = sameCalendarDay(new Date(at), new Date(now), zone)
    ? clock
    : `${formatDayMonthNearYear(at, locale, zone, new Date(now))}, ${clock}`;
  return financeProvenance(t, summary.provider_name, when);
}

// The overdue totals of the invoices the table lists: all of them, less the
// ones the long-overdue group holds under its own disclosure.
function currentTotals(summary: Payments): Payments["totals"] {
  const aged = new Map(
    summary.long_overdue?.totals.map((total) => [
      total.currency,
      total.amount_minor,
    ]),
  );
  return summary.totals
    .map((total) => ({
      currency: total.currency,
      amount_minor: total.amount_minor - (aged.get(total.currency) ?? 0),
    }))
    .filter((total) => total.amount_minor > 0);
}

// Home says nothing of a ledger it cannot link, nor of one settled with
// nothing overdue. A running or failing sync keeps the card: its zero may be false.
function quietOnHome(summary: Payments): boolean {
  if (summary.state === "no_connection" || summary.linked_companies === 0)
    return true;
  return (
    summary.state === "connected" &&
    summary.invoice_count === 0 &&
    (summary.long_overdue?.invoice_count ?? 0) === 0
  );
}

function PaymentOverview({
  summary,
  onRefresh,
}: Readonly<{
  summary: Payments;
  onRefresh: () => void;
}>) {
  const t = useT();
  const plural = usePlural();
  const { locale } = useLocale();
  // The rows name only the companies owing most. A total over more of them
  // says how many it sums, so it is not read as the sum of the rows.
  const listed = new Set(summary.customers.map((row) => row.company_id)).size;
  const totalLabel =
    summary.company_count > listed
      ? plural("payments.totalCompanies", summary.company_count, {
          count: formatNumber(summary.company_count, locale),
        })
      : t("payments.total");
  return (
    <>
      <PaymentState summary={summary} onRefresh={onRefresh} />
      {summary.state !== "syncing" &&
        summary.last_synced_at &&
        summary.invoice_count === 0 && (
          <OverviewText>{t("payments.none")}</OverviewText>
        )}
      {summary.customers.length > 0 && (
        <ul className="brief-payments-rows">
          {summary.customers.map((customer) => (
            <li
              className="brief-payments-row"
              key={`${customer.company_id}:${customer.currency}`}
            >
              <AppLink
                className="entity-link"
                href={routeHash(
                  companyTabRoute(customer.company_id, "finance"),
                )}
              >
                {customer.company_name}
              </AppLink>
              <span className="brief-payments-days">
                {plural("payments.daysOver", customer.oldest_days, {
                  days: formatNumber(customer.oldest_days, locale),
                })}
                <span className="sr-only"> {t("payments.daysOverSr")}</span>
              </span>
              <span className="brief-payments-figure">
                {wholeMoney(customer.amount_minor, customer.currency, locale)}
              </span>
            </li>
          ))}
        </ul>
      )}
      {summary.invoice_count > 0 &&
        summary.totals.map((total) => (
          <p className="brief-payments-sum" key={total.currency}>
            <span>{totalLabel}</span>
            <span className="t-num">
              {wholeMoney(total.amount_minor, total.currency, locale)}
            </span>
          </p>
        ))}
      {(summary.long_overdue?.invoice_count ?? 0) > 0 && (
        <Disclosure summary={<LongOverdueSummary summary={summary} />}>
          {summary.long_overdue?.totals.map((total) => (
            <p key={total.currency} className="t-num">
              {wholeMoney(total.amount_minor, total.currency, locale)}
            </p>
          ))}
          <p>
            {summary.provider_name
              ? t("payments.checkWriteOff", {
                  provider: summary.provider_name,
                })
              : t("payments.checkWriteOffUnknown")}
          </p>
        </Disclosure>
      )}
    </>
  );
}

function PaymentState({
  summary,
  onRefresh,
}: Readonly<{ summary: Payments; onRefresh: () => void }>) {
  const t = useT();
  if (summary.state === "syncing")
    return (
      <div>
        <p>{t("finance.syncing")}</p>
        <Button variant="link" onClick={onRefresh}>
          {t("payments.refresh")}
        </Button>
      </div>
    );
  if (summary.state !== "stale" && summary.state !== "error") return null;
  return (
    <Callout
      kind="standing"
      title={t("payments.refresh")}
      tone="warning"
      actions={
        <Button variant="link" onClick={onRefresh}>
          {t("common.retry")}
        </Button>
      }
    >
      {t(
        summary.state === "stale"
          ? "payments.stale"
          : summary.last_synced_at
            ? "payments.syncFailed"
            : "payments.syncUnavailable",
      )}
    </Callout>
  );
}

function PaymentInvoices({
  rows,
  totals = [],
}: Readonly<{ rows: PaymentInvoice[]; totals?: Payments["totals"] }>) {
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
          className="entity-link"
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
      key: "late",
      header: t("payments.daysLate"),
      align: "end",
      render: (invoice) => formatNumber(invoice.days_overdue, locale),
    },
    {
      key: "open",
      header: t("payments.openAmount"),
      align: "end",
      render: (invoice) =>
        wholeMoney(invoice.open_minor, invoice.currency, locale),
    },
  ];
  return (
    <>
      <DataTable
        fold
        label={t("payments.drawerTitle")}
        columns={columns}
        rows={rows}
        rowKey={(invoice) => invoice.invoice_id}
      />
      {totals.map((total) => (
        <p className="brief-payments-sum" key={total.currency}>
          <span>{t("payments.total")}</span>
          <span className="t-num">
            {wholeMoney(total.amount_minor, total.currency, locale)}
          </span>
        </p>
      ))}
    </>
  );
}

function LongOverdueSummary({ summary }: Readonly<{ summary?: Payments }>) {
  const plural = usePlural();
  const { locale } = useLocale();
  return (
    <>
      {plural(
        "payments.longOverdue",
        summary?.long_overdue?.invoice_count ?? 0,
        {
          count: formatNumber(
            summary?.long_overdue?.invoice_count ?? 0,
            locale,
          ),
        },
      )}
      {summary?.long_overdue?.totals.map((total) => (
        <span className="t-num" key={total.currency}>
          {" "}
          · {wholeMoney(total.amount_minor, total.currency, locale)}
        </span>
      ))}
    </>
  );
}
