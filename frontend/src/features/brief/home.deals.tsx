// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useEffect, useState } from "react";
import { DealAction } from "../../components/homedealaction";
import { AppLink } from "../../design-system/applink";
import { FilterPills } from "../../design-system/filterpills";
import { Heading } from "../../design-system/heading";
import { Panel } from "../../design-system/panel";
import { SurfaceState } from "../../design-system/surfacestate";
import {
  formatDateTime,
  formatMoneyWhole,
  formatNumber,
} from "../../format/format";
import { useNow } from "../../format/now";
import { useLocale, usePlural, useT } from "../../i18n";
import { BOARD_STATE_PARAM } from "../../lib/deals.queries";
import {
  amountOf,
  dealHref,
  dealSentence,
  dealStateWord,
  displayState,
  dueText,
  exchangeNotes,
  heldText,
  isUrgent,
  ownerText,
  type RowWords,
  readersOwn,
  softNotes,
  sourceText,
  stateWord,
  whenText,
} from "../../lib/homedealrow";
import type { HomeDealRow, HomeDeals } from "../../lib/homedeals";
import { useMailsOut } from "../../lib/mailsending";
import { routeHash } from "../../lib/router";
import { hashWithParams, NO_URL_PARAMS } from "../../lib/urlstate";
import { useViewerZone } from "../../lib/viewerzone";
import { openQueue } from "./brief.queue";
import { useSectionView } from "./home.currency";
import { useLinkedDeal } from "./home.focuslink";
import { HomeForecast } from "./home.forecast";
import {
  barSegments,
  DEAL_STATES,
  type DealFilter,
  dealsIn,
  isFullRow,
  stateCounts,
} from "./home.model";
import { HomeNumber } from "./home.number";
import { HomeRow } from "./home.row";
import { HomeWorkNext } from "./home.worknext";
import { DealClocks } from "./homedealclocks";

type SectionRead = Readonly<{
  pending: boolean;
  refreshFailed: boolean;
  answeredAt?: number;
  onRetry: () => void;
}>;

/** The bar: one segment per deal, sized by amount. It is a picture; the filters are the control. */
function DealBar({
  deals,
  filter,
}: Readonly<{ deals: readonly HomeDealRow[]; filter: DealFilter }>) {
  return (
    <div className="home-bar" aria-hidden="true">
      {barSegments(deals).map((segment) => (
        <i
          key={segment.key}
          data-state={segment.state}
          data-dim={
            filter !== "all" && filter !== segment.state ? "" : undefined
          }
          style={{ flex: `${segment.weight} 1 0` }}
        />
      ))}
    </div>
  );
}

function quietFacts(row: HomeDealRow, words: RowWords) {
  const source =
    row.source.email_excerpt || (!row.sentence.text && row.source.at)
      ? sourceText(row, words)
      : undefined;
  return {
    source,
    notes:
      !row.sentence.text && !source
        ? exchangeNotes(row, words).slice(0, 1)
        : undefined,
    due: row.due ? whenText(row.due.at, row.due.has_time, words) : undefined,
  };
}

function dealFlag(
  row: HomeDealRow,
  previous: boolean,
  { t, locale, zone }: RowWords,
) {
  if (previous && row.sentence.made_by === "model") {
    return t("worklist.verdict.earlierOn", {
      date: formatDateTime(row.sentence.made_at, locale, zone),
    });
  }
  return row.unchanged_since_brief ? t("home.row.unchanged") : undefined;
}

function DealRow({
  row,
  previous,
  fresh,
  selected,
  onOpen,
}: Readonly<{
  row: HomeDealRow;
  previous: boolean;
  fresh: boolean;
  selected: boolean;
  onOpen: (id: string) => void;
}>) {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const now = useNow(60_000);
  const words = { t, locale, zone, now };
  const amount = amountOf(row, locale);
  const mails = useMailsOut();
  const common = {
    mark: displayState(row),
    title: row.name,
    forecast: <HomeForecast row={row} compact />,
    owner: ownerText(row, t),
    sentence: dealSentence(row, t),
    amount,
    selected,
  } as const;
  if (!readersOwn(row) && !isFullRow(displayState(row))) {
    return (
      <HomeRow
        {...common}
        quiet={row.sentence.made_by !== "model"}
        {...quietFacts(row, words)}
        onTitle={() => openQueue(`deal:${row.id}`)}
      />
    );
  }
  // A row without a proposed action can still open its tasks in the drawer.
  // A blocked contact keeps the direct link to the deal.
  const inQueue = row.counts_for_today;
  const opensDrawer =
    readersOwn(row) &&
    (inQueue || !row.action || row.action.kind === "create_task");
  const checking = mails.get(row.id) === "checking";
  const task = row.action?.kind === "open_task" ? row.action.task_id : null;
  const show = () => openQueue(task ? `task:${task}` : `deal:${row.id}`);
  const action = (
    <>
      <DealAction
        fallback={readersOwn(row) && !row.action}
        row={row}
        onOpen={() => onOpen(row.id)}
        onOpenTask={(id) => openQueue(`task:${id}`)}
        onPress={inQueue ? show : undefined}
      />
      {row.action?.kind === "call" && row.contact?.call.permitted && (
        <HomeNumber phone={row.contact.phone} />
      )}
      <DealClocks row={row} />
    </>
  );
  return (
    <HomeRow
      {...common}
      titleHref={opensDrawer ? undefined : dealHref(row)}
      onTitle={opensDrawer ? show : undefined}
      context={row.company?.name}
      stateLabel={dealStateWord(row, t)}
      source={sourceText(row, words)}
      notes={[...exchangeNotes(row, words), ...softNotes(row, t)]}
      due={dueText(row, words)}
      urgent={isUrgent(row, now)}
      action={checking ? undefined : action}
      held={
        checking
          ? t("compose.checkingSent")
          : readersOwn(row)
            ? heldText(row, words)
            : undefined
      }
      fresh={fresh}
      flag={dealFlag(row, previous, words)}
    />
  );
}

function headerMeta(
  header: HomeDeals["header"],
  plural: ReturnType<typeof usePlural>,
  locale: ReturnType<typeof useLocale>["locale"],
): string {
  const total = formatMoneyWhole(
    header.amount_total_minor,
    header.currency,
    locale,
  );
  const meta = header.masked_amounts_left_out
    ? plural("home.deals.metaMasked", header.open_deals, {
        count: formatNumber(header.open_deals, locale),
        total,
      })
    : plural("home.deals.meta", header.open_deals, {
        count: formatNumber(header.open_deals, locale),
        total,
      });
  const unpriced = header.unpriced_deals;
  return unpriced > 0
    ? `${meta} · ${plural("home.deals.unpriced", unpriced, {
        count: formatNumber(unpriced, locale),
      })}`
    : meta;
}

/**
 * Deals: the bar, the state filters, full rows for what needs the seller and one
 * line each for what waits. The bar, the filters and the list are read from the
 * same rows, so they always agree on how many deals each state holds.
 */
export function DealsSection({
  data,
  read,
}: Readonly<{
  data: HomeDeals | undefined;
  read: SectionRead;
}>) {
  const t = useT();
  const plural = usePlural();
  const { locale } = useLocale();
  const [filter, setFilter] = useState<DealFilter>("all");
  const [opened, setOpened] = useState<ReadonlySet<string>>(new Set());
  const selected = useLinkedDeal();
  useEffect(() => {
    if (selected) {
      document
        .querySelector('.home-row-title[aria-current="true"]')
        ?.scrollIntoView?.({ block: "center" });
    }
  }, [selected]);
  const deals = data?.deals ?? [];
  const view = useSectionView(data?.sections.deals, deals.length, read);
  const counts = stateCounts(deals);
  const shown = dealsIn(deals, filter);
  const open = (id: string) => setOpened((seen) => new Set([...seen, id]));
  const groups = [
    { label: t("home.deals.mine"), rows: shown.filter(readersOwn) },
    {
      label: t("home.deals.accounts"),
      rows: shown.filter((row) => !readersOwn(row)),
    },
  ];
  const pending = deals.filter((row) => row.assessment_pending).length;
  return (
    <Panel
      title={t("home.deals.title")}
      titleAction={
        <>
          {data && (
            <span className="t-caption home-section-meta">
              {headerMeta(data.header, plural, locale)}
            </span>
          )}
          <AppLink
            className="link-button"
            href={hashWithParams(
              routeHash({ screen: "deals" }),
              filter === "all"
                ? NO_URL_PARAMS
                : new Map([[BOARD_STATE_PARAM, filter]]),
            )}
          >
            {t("home.deals.openPipeline")}
          </AppLink>
        </>
      }
    >
      {deals.length > 0 && (
        <div className="home-port">
          <DealBar deals={deals} filter={filter} />
          <FilterPills
            label={t("home.deals.filter")}
            value={filter}
            onChange={setFilter}
            pills={[
              {
                value: "all",
                label: t("home.deals.all"),
                count: deals.length,
              },
              ...DEAL_STATES.map((state) => ({
                value: state,
                label: stateWord(state, t),
                count: counts[state],
                mark: state,
              })),
            ]}
          />
        </div>
      )}
      <SurfaceState
        state={view.state}
        emptyLabel={view.emptyLabel}
        loadingLabel={t("home.deals.title")}
        detail={view.detail}
      >
        {pending > 0 && (
          <p className="home-foot">
            {plural("home.deals.pending", pending, {
              count: formatNumber(pending, locale),
            })}
          </p>
        )}
        {!data?.review?.first &&
          !deals.some((row) => row.counts_for_today && readersOwn(row)) && (
            <HomeWorkNext items={data?.work_next} />
          )}
        {groups.map(
          ({ label, rows }, index) =>
            (rows.length > 0 ||
              (index === 0 && filter === "all" && deals.length > 0)) && (
              <section key={label} aria-label={label}>
                <Heading as="h3" size="small" className="home-ownership-title">
                  {label}{" "}
                  <span className="t-num">
                    {formatNumber(rows.length, locale)}
                  </span>
                </Heading>
                {rows.length === 0 && (
                  <p className="home-foot">{t("home.deals.noOwned")}</p>
                )}
                {rows.map((row) => (
                  <DealRow
                    key={row.id}
                    row={row}
                    previous={
                      data?.review?.coverage === "pending" &&
                      row.sentence.made_at === data.review.as_of
                    }
                    fresh={row.new_since_brief && !opened.has(row.id)}
                    selected={row.id === selected}
                    onOpen={open}
                  />
                ))}
              </section>
            ),
        )}
        {shown.length === 0 && deals.length > 0 && (
          <p className="home-foot">{t("home.deals.noneInState")}</p>
        )}
      </SurfaceState>
    </Panel>
  );
}
