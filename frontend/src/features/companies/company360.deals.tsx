import type { ReactNode } from "react";
import type { components } from "../../api/schema";
import { DealStatusBadge } from "../../components/dealstatusbadge";
import { openValueWords } from "../../components/openvaluewords";
import { AppLink } from "../../design-system/applink";
import { Badge } from "../../design-system/atoms";
import { DataTable, type DataTableColumn } from "../../design-system/datatable";
import { Panel, PanelBody } from "../../design-system/panel";
import { StatCard } from "../../design-system/statcard";
import { StatStrip } from "../../design-system/statstrip";
import { SurfaceState, sectionState } from "../../design-system/surfacestate";
import {
  formatDayMonth,
  formatMoneyWhole,
  formatNumber,
  MONEY_ABSENT,
} from "../../format/format";
import { formatMoneyOrWord } from "../../format/moneyword";
import { type Locale, useLocale, useT } from "../../i18n";
import { dealsFilteredBy } from "../../lib/dealsaddress";
import { openValue } from "../../lib/openvalue";
import { navigate } from "../../lib/router";
import { useViewerZone } from "../../lib/viewerzone";
import type { Company360 } from "./company360";
import "../../components/record360/recordpage.css";

type Deal360 = components["schemas"]["Company360Deal"];
type Money = components["schemas"]["Money"];

/** DealsCard lists the open deals, then the won ones, plus the lifetime figures. */
export function DealsCard({
  view,
  actions,
  extra,
  loading = false,
}: Readonly<{
  view?: Company360;
  // The verbs that change this section, rendered under it. Absent on an
  // archived record, which takes no new deals.
  actions?: ReactNode;
  // Whatever else belongs beside this account's deals. The Deals tab hands in
  // the last offer here rather than as a second card. Both start from "this
  // account's open deals", so they read as one section.
  extra?: ReactNode;
  // The composite read's own pending flag (see sectionState). The Deals tab
  // gates its skeleton on `!view && !failed`, so `view` is defined here.
  // It is passed anyway, so the card is correct without a caller's guard.
  loading?: boolean;
}>) {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const deals = view?.deals;
  const won = deals?.won ?? [];
  const state = sectionState(
    view,
    "deals",
    Boolean(deals),
    (deals?.data.length ?? 0) + won.length,
    loading,
  );
  const present = state === "ready" || state === "empty";
  // An older server sends no won list, so its empty card may speak only for
  // the open deals it did send.
  const empty = t(deals?.won ? "co.deals.empty" : "co.deals.emptyOpen");
  return (
    <Panel
      title={t("co.deals.title")}
      titleAction={present ? actions : undefined}
    >
      {deals && present && (
        <PanelBody>
          <DealFigures
            deals={deals}
            lostHref={
              deals.list_openable === false
                ? undefined
                : dealsFilteredBy("company_id", view.company.id, {
                    status: "lost",
                  })
            }
          />
        </PanelBody>
      )}
      {state === "ready" && (
        <DataTable
          bleed
          fold
          label={t("co.deals.title")}
          columns={dealColumns(t, locale, zone)}
          rows={[...(deals?.data ?? []), ...won]}
          rowKey={(deal) => deal.deal_id}
        />
      )}
      {state === "ready" &&
        deals &&
        view &&
        deals.won_page?.has_more &&
        deals.list_openable !== false && (
          <PanelBody>
            <AppLink
              href={dealsFilteredBy("company_id", view.company.id, {
                status: "won",
              })}
            >
              {t("co.deals.moreWon")}
            </AppLink>
          </PanelBody>
        )}
      {state === "empty" && (
        <PanelBody>
          <p className="surfacestate-empty">{empty}</p>
        </PanelBody>
      )}
      {present && extra}
      {!present && (
        <PanelBody>
          <SurfaceState
            state={state}
            emptyLabel={empty}
            loadingLabel={t("co.deals.title")}
          >
            {null}
          </SurfaceState>
        </PanelBody>
      )}
    </Panel>
  );
}

// The account's deals in four figures: what is open, what it is worth, what
// was won to date and how many were lost. The lost figure opens those deals. A
// sum is stated only in one currency rather than adding unlike money.
function DealFigures({
  deals,
  lostHref,
}: Readonly<{
  deals: NonNullable<Company360["deals"]>;
  lostHref?: string;
}>) {
  const t = useT();
  const { locale } = useLocale();
  const won = deals.won_lifetime;
  // A capped page is not the account's whole pipeline: its count is a floor
  // and its sum is not said.
  const complete = !deals.page.has_more;
  const value = openValue(
    deals.data.map((deal) => deal.amount ?? {}),
    complete,
  );
  return (
    <StatStrip density="plate" label={t("contact.deals.figures")}>
      <StatCard
        label={t("contact.deals.openCount")}
        value={`${formatNumber(deals.data.length, locale)}${complete ? "" : "+"}`}
      />
      <StatCard
        label={t("contact.deals.openValue")}
        value={openValueWords(value, t, locale)}
      />
      <StatCard
        label={t("co.deals.wonLifetime")}
        value={wholeOrDash(won, locale)}
      />
      <StatCard
        label={t("co.deals.lost")}
        value={formatNumber(deals.lost_count, locale)}
        href={lostHref}
      />
    </StatStrip>
  );
}

// The deals tab writes money as the deal page does: whole units, cents only
// when the amount has them.
function wholeOrDash(money: Money | null | undefined, locale: Locale) {
  return formatMoneyOrWord(
    money?.amount_minor,
    money?.currency,
    locale,
    MONEY_ABSENT,
    formatMoneyWhole,
  );
}

// A won deal shows the day it closed; an open one, the day it is expected to.
function closeCell(deal: Deal360, locale: Locale, zone: string): string {
  const day = deal.status === "won" ? deal.closed_at : deal.expected_close_date;
  return day ? formatDayMonth(day, locale, zone) : "";
}

// The design's five columns, each from a field the 360 row carries. A deal
// with no amount or no close date leaves its cell empty rather than inventing
// a zero or a date.
function dealColumns(
  t: ReturnType<typeof useT>,
  locale: Locale,
  zone: string,
): DataTableColumn<Deal360>[] {
  return [
    {
      key: "name",
      header: t("co.deals.col.deal"),
      grow: true,
      render: (deal) => (
        <button
          type="button"
          className="co-rowlink"
          onClick={() => navigate({ screen: "deals", id: deal.deal_id })}
        >
          {deal.name}
        </button>
      ),
    },
    {
      key: "stage",
      header: t("co.deals.col.stage"),
      render: (deal) => deal.stage_name ?? t("co.deals.noStage"),
    },
    {
      key: "value",
      header: t("co.deals.col.value"),
      align: "end",
      render: (deal) =>
        deal.amount?.amount_minor == null
          ? ""
          : wholeOrDash(deal.amount, locale),
    },
    {
      key: "close",
      header: t("co.deals.col.close"),
      render: (deal) => closeCell(deal, locale, zone),
    },
    {
      key: "status",
      header: t("co.deals.col.status"),
      fold: "end",
      render: (deal) => (
        <span className="co-row-meta">
          <DealStatusBadge status={deal.status} />
          {deal.stalled && (
            <Badge tone="warning">{t("deal.stalledBadge")}</Badge>
          )}
        </span>
      ),
    },
  ];
}
