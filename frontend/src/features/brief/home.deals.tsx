// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { type ReactNode, useEffect, useState } from "react";
import { DealAction } from "../../components/homedealaction";
import { AppLink } from "../../design-system/applink";
import { FilterPills } from "../../design-system/filterpills";
import { Panel } from "../../design-system/panel";
import { SurfaceState } from "../../design-system/surfacestate";
import { formatMoneyCompact, formatNumber } from "../../format/format";
import { listFormat } from "../../format/formatters";
import { useNow } from "../../format/now";
import { useLocale, usePlural, useT } from "../../i18n";
import { BOARD_STATE_PARAM } from "../../lib/deals.queries";
import {
  amountOf,
  colleagueNotes,
  dealFoldKey,
  dealHref,
  dueText,
  heldText,
  isUrgent,
  lateText,
  type RowWords,
  softNotes,
  sourceParts,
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
import { dealsAtGlance, type Folded, foldAlike, glanceOf } from "./home.glance";
import {
  barSegments,
  DEAL_STATES,
  type DealFilter,
  dealsIn,
  isFullRow,
  stateCounts,
} from "./home.model";
import { HomeNumber } from "./home.number";
import { HomeFoldLine, HomeRow } from "./home.row";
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

function DealSource({
  row,
  words,
  onOpenActivity,
}: Readonly<{
  row: HomeDealRow;
  words: RowWords;
  onOpenActivity: (id: string) => void;
}>) {
  const parts = sourceParts(row, words);
  if (!parts) return sourceText(row, words) ?? null;
  const { activity, href, party } = parts;
  return (
    <>
      {href && <AppLink href={href}>{party}</AppLink>}
      {!href && activity && (
        <button
          type="button"
          className="link-button"
          onClick={() => onOpenActivity(activity)}
        >
          {party}
        </button>
      )}
      {!href && !activity && party}
      {parts.rest && ` · ${parts.rest}`}
    </>
  );
}

/** Margince's own next look stays in the drawer: the row shows the seller's due. */
function rowDue(row: HomeDealRow, words: RowWords): string | undefined {
  const { due } = row;
  if (!due || due.owner === "margince") return undefined;
  const late = due.window_passed
    ? undefined
    : lateText(due.at, due.has_time, words);
  // The late phrase holds together as whenText holds date and time.
  return [dueText(row, words), late?.replace(/ /g, "\u00a0")]
    .filter(Boolean)
    .join(" · ");
}

function DealRow({
  row,
  fresh,
  selected,
  onOpen,
  onOpenActivity,
}: Readonly<{
  row: HomeDealRow;
  fresh?: string;
  selected: boolean;
  onOpen: (id: string) => void;
  onOpenActivity: (id: string) => void;
}>) {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const now = useNow(60_000);
  const words = { t, locale, zone, now };
  const amount = amountOf(row, locale);
  const mails = useMailsOut();
  const common = {
    mark: row.state,
    title: row.name,
    sentence: row.sentence.text,
    amount,
    selected,
  } as const;
  if (!isFullRow(row.state)) {
    return (
      <HomeRow
        {...common}
        quiet
        stateLabel={stateWord(row.state, t)}
        onTitle={() => openQueue(`deal:${row.id}`)}
        due={
          row.due ? whenText(row.due.at, row.due.has_time, words) : undefined
        }
      />
    );
  }
  // A row the drawer's queue holds opens the drawer on itself, by its title and
  // by its main action. One the queue leaves out (no permitted channel) keeps
  // its own action and its link.
  const inQueue = row.counts_for_today;
  const checking = mails.get(row.id) === "checking";
  const task = row.action?.kind === "open_task" ? row.action.task_id : null;
  const show = () => openQueue(task ? `task:${task}` : `deal:${row.id}`);
  const action = (
    <>
      <DealAction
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
      titleHref={inQueue ? undefined : dealHref(row)}
      onTitle={inQueue ? show : undefined}
      context={row.company?.name}
      stateLabel={stateWord(row.state, t)}
      source={
        <DealSource row={row} words={words} onOpenActivity={onOpenActivity} />
      }
      notes={[...colleagueNotes(row, words), ...softNotes(row, t)]}
      due={rowDue(row, words)}
      urgent={isUrgent(row, now)}
      action={checking ? undefined : action}
      held={checking ? t("compose.checkingSent") : heldText(row, words)}
      fresh={fresh}
      flag={row.unchanged_since_brief ? t("home.row.unchanged") : undefined}
    />
  );
}

function useFoldNames(): (names: readonly string[]) => string {
  const plural = usePlural();
  const { locale } = useLocale();
  return (names) => {
    const rest = names.length - 3;
    const listed =
      rest > 0
        ? [
            ...names.slice(0, 3),
            plural("home.fold.more", rest, {
              count: formatNumber(rest, locale),
            }),
          ]
        : names;
    return listFormat(locale, { type: "conjunction" }).format(listed);
  };
}

function allPill(
  header: HomeDeals["header"],
  count: number,
  plural: ReturnType<typeof usePlural>,
  t: ReturnType<typeof useT>,
  locale: ReturnType<typeof useLocale>["locale"],
) {
  if (header.amount_total_minor === 0) {
    return { value: "all" as const, label: t("home.deals.all"), count };
  }
  return {
    value: "all" as const,
    label: plural("home.deals.allPill", count, {
      count: formatNumber(count, locale),
      total: formatMoneyCompact(
        header.amount_total_minor,
        header.currency,
        locale,
      ),
    }),
  };
}

function sumNote(
  header: HomeDeals["header"],
  plural: ReturnType<typeof usePlural>,
  t: ReturnType<typeof useT>,
  locale: ReturnType<typeof useLocale>["locale"],
): string | undefined {
  const parts = [
    header.masked_amounts_left_out ? t("home.deals.maskedLeftOut") : "",
    header.unpriced_deals > 0
      ? plural("home.deals.unpriced", header.unpriced_deals, {
          count: formatNumber(header.unpriced_deals, locale),
        })
      : "",
  ].filter(Boolean);
  return parts.length ? parts.join(" · ") : undefined;
}

function DealList({
  data,
  filter,
  selected,
  row,
}: Readonly<{
  data: HomeDeals;
  filter: DealFilter;
  selected: string | undefined;
  row: (deal: HomeDealRow) => ReactNode;
}>) {
  const t = useT();
  const plural = usePlural();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const now = useNow(60_000);
  const names = useFoldNames();
  const keyOf = (deal: HomeDealRow) =>
    dealFoldKey(deal, { t, locale, zone, now });
  const [revealed, setRevealed] = useState<ReadonlySet<string>>(new Set());
  const reveal = (key: string) => setRevealed((was) => new Set([...was, key]));
  const linked = data.deals.find((deal) => deal.id === selected);
  const open = new Set(revealed);
  if (linked) open.add(keyOf(linked));
  const count = (n: number) => formatNumber(n, locale);
  const lines = (folded: readonly Folded<HomeDealRow>[]) =>
    folded.map((entry) =>
      entry.kind === "row" ? (
        row(entry.row)
      ) : (
        <HomeFoldLine
          key={entry.key}
          text={plural("home.deals.fold", entry.rows.length, {
            count: count(entry.rows.length),
            sentence: entry.rows[0]?.sentence.text ?? "",
          })}
          names={names(entry.rows.map((deal) => deal.name))}
          onShow={() => reveal(entry.key)}
        />
      ),
    );
  const entries = (rows: readonly HomeDealRow[]) =>
    lines(foldAlike(rows, keyOf, open));
  if (filter !== "all") return <>{entries(dealsIn(data.deals, filter))}</>;
  const { needYou, quiet } = dealsAtGlance(data, now, locale, zone);
  const folded = foldAlike(needYou, keyOf, open);
  const linkedAt = folded.findIndex(
    (entry) => entry.kind === "row" && entry.row.id === selected,
  );
  const glance = glanceOf(folded, revealed.has("more") || linkedAt >= 5);
  const quietOpen =
    revealed.has("quiet") || quiet.some((deal) => deal.id === selected);
  return (
    <>
      {lines(glance.shown)}
      {glance.hiddenRows > 0 && (
        <HomeFoldLine
          text={plural("home.deals.moreNeedYou", glance.hiddenRows, {
            count: count(glance.hiddenRows),
          })}
          onShow={() => reveal("more")}
        />
      )}
      {quiet.length > 0 &&
        (quietOpen ? (
          entries(quiet)
        ) : (
          <HomeFoldLine
            text={plural("home.deals.quietMore", quiet.length, {
              count: count(quiet.length),
            })}
            onShow={() => reveal("quiet")}
          />
        ))}
    </>
  );
}

/**
 * Deals: the bar, the state filters, full rows for what needs the seller and one
 * line each for what waits. The bar, the filters and the list are read from the
 * same rows, so they always agree on how many deals each state holds.
 */
export function DealsSection({
  data,
  read,
  onOpenActivity,
}: Readonly<{
  data: HomeDeals | undefined;
  read: SectionRead;
  onOpenActivity: (id: string) => void;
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
  const view = useSectionView(
    data?.sections.deals,
    deals.length,
    read,
    "home.deals.empty",
  );
  const counts = stateCounts(deals);
  const open = (id: string) => setOpened((seen) => new Set([...seen, id]));
  const fullRows = deals.filter((deal) => isFullRow(deal.state)).length;
  const briefAt = data?.brief_generated_at;
  const freshText = (row: HomeDealRow) => {
    if (!row.new_since_brief || opened.has(row.id)) return undefined;
    const at = row.source.at;
    return at && briefAt && Date.parse(at) > Date.parse(briefAt)
      ? t("home.row.newSinceBrief")
      : t("home.row.notOpened");
  };
  const note = data && sumNote(data.header, plural, t, locale);
  return (
    <Panel
      title={t("home.deals.title")}
      flatHead
      titleAction={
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
      }
    >
      {data && deals.length > 0 && (
        <div className="home-port">
          <DealBar deals={deals} filter={filter} />
          <FilterPills
            label={t("home.deals.filter")}
            value={filter}
            onChange={setFilter}
            pills={[
              allPill(data.header, deals.length, plural, t, locale),
              ...DEAL_STATES.filter(
                (state) => counts[state] > 0 || state === filter,
              ).map((state) => ({
                value: state,
                label: stateWord(state, t),
                count: counts[state],
                mark: state,
              })),
            ]}
          />
          {note && <p className="t-caption home-port-note">{note}</p>}
        </div>
      )}
      <SurfaceState
        state={view.state}
        emptyLabel={view.emptyLabel}
        loadingLabel={t("home.deals.title")}
        detail={view.detail}
      >
        {fullRows === 0 && filter === "all" && (
          <p className="home-foot">{t("home.deals.nothingNeedsYou")}</p>
        )}
        {fullRows === 0 && filter === "all" && (
          <HomeWorkNext items={data?.work_next} />
        )}
        {data && (
          <DealList
            data={data}
            filter={filter}
            selected={selected}
            row={(row) => (
              <DealRow
                key={row.id}
                row={row}
                fresh={freshText(row)}
                selected={row.id === selected}
                onOpen={open}
                onOpenActivity={onOpenActivity}
              />
            )}
          />
        )}
        {filter !== "all" && counts[filter] === 0 && (
          <p className="home-foot">{t("home.deals.noneInState")}</p>
        )}
      </SurfaceState>
    </Panel>
  );
}
