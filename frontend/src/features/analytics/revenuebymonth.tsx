// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useMutation, useQuery } from "@tanstack/react-query";
import { useState } from "react";
import { api } from "../../api/client";
import type { components } from "../../api/schema";
import { ActionRow } from "../../design-system/actionrow";
import { AppLink } from "../../design-system/applink";
import { Button, Field } from "../../design-system/atoms";
import { DataTable, type DataTableColumn } from "../../design-system/datatable";
import { DateInput, isoOrBlank } from "../../design-system/dateinput";
import { ErrorLine } from "../../design-system/errorline";
import { Heading } from "../../design-system/heading";
import { Panel, PanelBody } from "../../design-system/panel";
import { QueryGate } from "../../design-system/querystates";
import {
  formatMoney,
  formatMoneyOrAbsent,
  formatNumber,
} from "../../format/format";
import { useLocale, useT } from "../../i18n";
import { downloadBytes } from "../../lib/download";
import { unwrap } from "../../lib/problem";
import { navigate, routeHash } from "../../lib/router";
import { hashWithParams } from "../../lib/urlstate";

import { type AnalyticsScope, scopeQuery } from "./analytics.context";

type Report = components["schemas"]["RevenueByMonth"];
type Deal = components["schemas"]["MonthlyRevenueDeal"];
type Row = Readonly<{
  key: string;
  name: string;
  amounts: number[];
  dealId?: string;
  closeUsed?: boolean;
}>;

export function RevenueByMonth({
  scope,
}: Readonly<{ scope?: AnalyticsScope }>) {
  const t = useT();
  return (
    <Panel>
      <PanelBody>
        <Heading as="h2" size="large">
          {t("revenue.title")}
        </Heading>
        <RevenueByMonthRead scope={scope} />
      </PanelBody>
    </Panel>
  );
}
function RevenueByMonthRead({ scope }: Readonly<{ scope?: AnalyticsScope }>) {
  const t = useT();
  const [from, setFrom] = useState("");
  const [to, setTo] = useState("");
  const range = {
    from: from || undefined,
    to: to || undefined,
    ...(scope ? scopeQuery(scope) : {}),
  };
  const query = useQuery({
    queryKey: ["monthly-revenue", range],
    queryFn: async (): Promise<Report> => {
      const report = unwrap(
        await api.GET("/forecast/revenue-by-month", {
          params: { query: range },
        }),
        t,
      );
      if (typeof report === "string")
        throw new Error("Expected the revenue report as JSON.");
      return report;
    },
  });
  const download = useMutation({
    mutationFn: async () => {
      const csv = unwrap(
        await api.GET("/forecast/revenue-by-month", {
          params: { query: { ...range, format: "csv" } },
          parseAs: "text",
        }),
        t,
      );
      downloadBytes(csv, "revenue-by-month.csv", "text/csv;charset=utf-8");
    },
  });
  return (
    <>
      <p className="t-caption">{t("revenue.basis")}</p>
      <ActionRow>
        <Field label={t("revenue.from")}>
          {(control) => (
            <DateInput
              {...control}
              value={isoOrBlank(from || query.data?.months[0] || "")}
              onChange={(event) => setFrom(event.target.value)}
            />
          )}
        </Field>
        <Field label={t("revenue.to")}>
          {(control) => (
            <DateInput
              {...control}
              value={isoOrBlank(to || query.data?.months.at(-1) || "")}
              onChange={(event) => setTo(event.target.value)}
            />
          )}
        </Field>
        <Button
          disabled={!query.data || query.isFetching}
          pending={download.isPending}
          onClick={() => download.mutate()}
        >
          {t("revenue.csv")}
        </Button>
      </ActionRow>
      {download.error && <ErrorLine error={download.error} />}
      <QueryGate query={query} pendingLabel={t("common.loading")}>
        {(report) => <RevenueTable report={report} />}
      </QueryGate>
    </>
  );
}

function RevenueTable({ report }: Readonly<{ report: Report }>) {
  const t = useT();
  const { locale } = useLocale();
  const rows: Row[] = report.rows.map((deal) => ({
    key: deal.deal_id,
    dealId: deal.deal_id,
    name: deal.name,
    amounts: deal.amounts,
    closeUsed: deal.close_date_used,
  }));
  rows.push({ key: "total", name: t("revenue.total"), amounts: report.totals });
  const columns: DataTableColumn<Row>[] = [
    {
      key: "deal",
      header: t("revenue.deal"),
      render: (row) => (
        <>
          {row.name}
          {row.closeUsed && (
            <span className="t-caption"> · {t("revenue.closeUsed")}</span>
          )}
        </>
      ),
    },
    ...report.months.map(
      (month, index): DataTableColumn<Row> => ({
        key: month,
        header: month.slice(0, 7),
        align: "end",
        render: (row) =>
          formatMoney(row.amounts[index] ?? 0, report.base_currency, locale),
      }),
    ),
  ];
  return (
    <>
      <DataTable
        label={t("revenue.title")}
        stickyFirst
        columns={columns}
        rows={rows}
        rowKey={(row) => row.key}
        rowOpens={(row) => row.dealId !== undefined}
        onRowClick={(row) => {
          if (row.dealId) navigate({ screen: "deals", id: row.dealId });
        }}
      />
      {report.cannot_spread.length > 0 && (
        <>
          <Heading size="small">{t("revenue.cannotSpread")}</Heading>
          {(report.cannot_spread_count ?? 0) > report.cannot_spread.length && (
            <p>
              {t("revenue.limited", {
                shown: formatNumber(report.cannot_spread.length, locale),
                total: formatNumber(
                  report.cannot_spread_count ?? report.cannot_spread.length,
                  locale,
                ),
              })}
            </p>
          )}
          <DataTable<Deal>
            label={t("revenue.cannotSpread")}
            rows={report.cannot_spread}
            rowKey={(row) => row.deal_id}
            onRowClick={(row) => navigate({ screen: "deals", id: row.deal_id })}
            columns={[
              {
                key: "deal",
                header: t("revenue.deal"),
                render: (row) => row.name,
              },
              {
                key: "amount",
                header: t("deals.amount"),
                align: "end",
                render: (row) =>
                  formatMoneyOrAbsent(
                    row.amount_minor,
                    report.base_currency,
                    locale,
                  ),
              },
              {
                key: "reason",
                header: t("revenue.reason"),
                render: (row) =>
                  row.reason === "no_lines" && row.writable ? (
                    <AppLink
                      href={hashWithParams(
                        routeHash({ screen: "deals", id: row.deal_id }),
                        new Map([["edit", "products"]]),
                      )}
                      onClick={(event) => event.stopPropagation()}
                    >
                      {t("revenue.reason.no_lines")}
                    </AppLink>
                  ) : row.reason ? (
                    t(`revenue.reason.${row.reason}`)
                  ) : (
                    ""
                  ),
              },
            ]}
          />
        </>
      )}
    </>
  );
}
