// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useId, useState } from "react";
import type { components } from "../../api/schema";
import { AppLink } from "../../design-system/applink";
import { Button, Modal } from "../../design-system/atoms";
import { Callout } from "../../design-system/callout";
import { DataTable, type DataTableColumn } from "../../design-system/datatable";
import { Disclosure } from "../../design-system/disclosure";
import { DrawerBody, DrawerHead } from "../../design-system/drawerbands";
import { FactList } from "../../design-system/factlist";
import { Heading } from "../../design-system/heading";
import {
  OverviewCard,
  OverviewList,
  OverviewRow,
  OverviewText,
} from "../../design-system/overviewcard";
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
import { type Translator, useLocale, usePlural, useT } from "../../i18n";
import { companyTabRoute } from "../../lib/companytab";
import { financeProvenance } from "../../lib/financeprovenance";
import { problemCodeOf } from "../../lib/problem";
import { routeHash } from "../../lib/router";
import { useViewerZone } from "../../lib/viewerzone";
import { useCustomerPayments } from "./brief.payments.queries";
import "./brief.payments.css";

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

export function proven(summary: Payments): boolean {
  return PROVEN_STATES.has(summary.state) && Boolean(summary.last_synced_at);
}

// `invoice_count` covers the long overdue group too; both are read so a
// zero is claimed only when neither counter has an invoice.
export function nothingOverdue(summary: Payments): boolean {
  return (
    summary.invoice_count === 0 &&
    (summary.long_overdue?.invoice_count ?? 0) === 0
  );
}

export function CustomerPaymentsCard({
  enabled = true,
}: Readonly<{ enabled?: boolean }>) {
  const payments = useCustomerPayments(enabled);
  const shown = enabled ? shownPayments(payments) : undefined;
  return shown ? <PaymentsCard payments={payments} {...shown} /> : null;
}

/** The payments Home shows, and whether the last read failed; undefined while it says nothing of them. */
export function shownPayments({
  query,
  allowed,
  latest: summary,
}: PaymentsRead): { summary: Payments; failed: boolean } | undefined {
  if (
    !allowed ||
    !summary ||
    summary.state === "no_connection" ||
    problemCodeOf(query.error) === "permission_denied"
  )
    return undefined;
  // A failed "Load more" keeps the pages already read, so only a failed first
  // read or refetch takes the card and its drawer down.
  const failed = query.isError && !query.isFetchNextPageError;
  if (!failed && quietOnHome(summary)) return undefined;
  return { summary, failed };
}

function PaymentsCard({
  payments: { query, pages },
  summary,
  failed,
}: Readonly<{ payments: PaymentsRead; summary: Payments; failed: boolean }>) {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const titleId = useId();
  const triggerId = useId();
  const [open, setOpen] = useState(false);
  const listed = !failed && summary.invoice_count > 0;
  // Only a current sync proves money overdue now; an older answer keeps the
  // plain card under its own notice.
  const warning = listed && summary.state === "connected" && proven(summary);
  return (
    <OverviewCard
      className={warning ? "brief-payments-warning" : undefined}
      tone={warning ? "warning" : undefined}
      title={t("payments.title")}
      action={
        listed ? (
          <Button id={triggerId} variant="link" onClick={() => setOpen(true)}>
            {t("payments.viewInvoices")}
          </Button>
        ) : undefined
      }
      foot={failed ? undefined : syncedLine(summary, t, locale, zone)}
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
        <PaymentOverview
          summary={summary}
          onRefresh={() => void query.refetch()}
        />
      </QueryStates>
      {open && listed && (
        <Modal
          intent="drawer-reading"
          labelledBy={titleId}
          open={open}
          returnFocusTo={() => document.getElementById(triggerId)}
          onClose={() => setOpen(false)}
        >
          <DrawerHead>
            <Heading size="medium" id={titleId}>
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
    </OverviewCard>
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

export function syncedLine(
  summary: Payments,
  t: ReturnType<typeof useT>,
  locale: ReturnType<typeof useLocale>["locale"],
  zone: string,
): string | undefined {
  if (!summary.last_synced_at) return undefined;
  return financeProvenance(
    t,
    summary.provider_name,
    formatDateTimeAbbrev(summary.last_synced_at, locale, zone),
  );
}

// Home says nothing of a ledger it cannot link, of a state it cannot read, nor
// of one a current sync proves settled. A stale or failing zero keeps the card.
function quietOnHome(summary: Payments): boolean {
  if (!SHOWN_STATES.has(summary.state) || summary.linked_companies === 0)
    return true;
  return summary.state === "connected" && nothingOverdue(summary);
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
  if (!proven(summary))
    return <PaymentState summary={summary} onRefresh={onRefresh} />;
  return (
    <>
      <PaymentState summary={summary} onRefresh={onRefresh} />
      {nothingOverdue(summary) ? (
        <OverviewText>{t("payments.none")}</OverviewText>
      ) : (
        <PaymentTotals summary={summary} />
      )}
      {summary.customers.length > 0 && (
        <Disclosure
          summary={plural("payments.customers", summary.company_count, {
            count: formatNumber(summary.company_count, locale),
          })}
        >
          <OverviewList>
            {summary.customers.map((customer) => (
              <OverviewRow
                key={`${customer.company_id}:${customer.currency}`}
                title={
                  <AppLink
                    href={routeHash(
                      companyTabRoute(customer.company_id, "finance"),
                    )}
                  >
                    {customer.company_name}
                  </AppLink>
                }
                sub={plural("payments.oldest", customer.oldest_days, {
                  days: formatNumber(customer.oldest_days, locale),
                })}
                right={formatMoney(
                  customer.amount_minor,
                  customer.currency,
                  locale,
                )}
                figure
              />
            ))}
          </OverviewList>
        </Disclosure>
      )}
      {summary.long_overdue && summary.long_overdue.invoice_count > 0 && (
        <Disclosure
          summary={
            <LongOverdueSummary
              group={summary.long_overdue}
              countKey="payments.longOverdueOfThese"
            />
          }
        >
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

// One labelled row per currency: amounts in different currencies are never
// added, and the counts beneath are context for every row at once.
function PaymentTotals({ summary }: Readonly<{ summary: Payments }>) {
  const t = useT();
  const plural = usePlural();
  const { locale } = useLocale();
  return (
    <div className="brief-payments-sums">
      <p className="t-caption">
        {plural("payments.invoices", summary.invoice_count, {
          count: formatNumber(summary.invoice_count, locale),
        })}
        {" · "}
        {plural("payments.customers", summary.company_count, {
          count: formatNumber(summary.company_count, locale),
        })}
      </p>
      <FactList
        numeric
        className="brief-payments-currencies"
        facts={summary.totals.map((total) => ({
          key: total.currency,
          term: t("payments.overdueIn", { currency: total.currency }),
          value: formatMoney(total.amount_minor, total.currency, locale),
        }))}
      />
    </div>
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
      {paymentsCaveat(summary, t)}
    </Callout>
  );
}

/** Why the figures may be wrong or missing; undefined for a current sync. */
export function paymentsCaveat(
  summary: Payments,
  t: Translator,
): string | undefined {
  if (summary.state === "syncing") return t("finance.syncing");
  if (summary.state === "stale") return t("payments.stale");
  if (summary.state !== "error") return undefined;
  return t(
    summary.last_synced_at ? "payments.syncFailed" : "payments.syncUnavailable",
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

// The card shows a share of the total. The drawer lists these invoices beside recent ones.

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
