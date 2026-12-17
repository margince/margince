// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { ArrowRight, Minus, Plus } from "lucide-react";
import { type ReactNode, useEffect, useId, useState } from "react";
import { AppLink } from "../../design-system/applink";
import { Badge } from "../../design-system/atoms";
import { Heading } from "../../design-system/heading";
import { SurfaceState } from "../../design-system/surfacestate";
import { calendarDay } from "../../format/calendarday";
import { formatDate, formatMoney, formatNumber } from "../../format/format";
import { useNow } from "../../format/now";
import { useLocale, usePlural, useT } from "../../i18n";
import { useCompanyZone } from "../../lib/companyzone";
import { recordRoute } from "../../lib/entity";
import {
  actionText,
  amountOf,
  dealHref,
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
} from "../../lib/homedealrow";
import type { HomeDealRow, HomeDeals } from "../../lib/homedeals";
import { routeHash } from "../../lib/router";
import { useViewerZone } from "../../lib/viewerzone";
import { openQueue } from "./brief.queue";
import { DailyAdd, DailyEmptyLine, DailyStrip } from "./daily.empty";
import { dealGroups, dealSaid } from "./daily.model";
import { SectionHead, SeeSection } from "./daily.section";
import { useSectionView } from "./home.currency";
import { useLinkedDeal } from "./home.focuslink";
import { HomeForecast } from "./home.forecast";

type SectionRead = Parameters<typeof useSectionView>[2];

/** How many deals the front page lists, the reader's own first, before "See all". */
const DEALS_ON_FRONT = 5;

/** A reason longer than this shows its first lines, and Details opens the rest. */
const SHORT_REASON = 140;

const longReason = (row: HomeDealRow, t: RowWords["t"]) =>
  (dealSaid(row, t)?.text.length ?? 0) > SHORT_REASON;

const TONE: Partial<Record<HomeDealRow["state"], "accent" | "ai">> = {
  act_now: "accent",
  suggested: "ai",
};

/**
 * What the row's link does. A deal the reader works on opens in the Worklist,
 * on its task when the step is one; any other deal opens its record.
 */
function rowGo(row: HomeDealRow) {
  const task = row.action?.kind === "open_task" ? row.action.task_id : null;
  const opens =
    readersOwn(row) &&
    (row.counts_for_today || !row.action || row.action.kind === "create_task");
  return opens
    ? {
        press: () =>
          task
            ? openQueue(`task:${task}`)
            : openQueue(`deal:${row.id}`, "deals"),
      }
    : { href: dealHref(row) };
}

// Keep supporting facts off the face of the row so each appears once.

export function dealDetails(row: HomeDealRow, words: RowWords): string[] {
  const facts = [
    sourceText(row, words),
    ...exchangeNotes(row, words).map((note) => note.text),
    ...softNotes(row, words.t).map((note) => note.text),
    heldText(row, words),
  ].filter((fact): fact is string => !!fact);
  return [...new Set(facts)];
}

/**
 * What every row of the section reads from it: the words, each row's facts,
 * and which rows the reader has opened.
 */
type RowKit = Readonly<{
  words: RowWords;
  facts: ReadonlyMap<string, readonly string[]>;
  opened: ReadonlySet<string>;
  toggle: (id: string) => void;
  /** The deal a mailed link selects. */
  linked: string | undefined;
}>;

function DealName({ row }: Readonly<{ row: HomeDealRow }>) {
  const go = rowGo(row);
  if (go.href) return <AppLink href={go.href}>{row.name}</AppLink>;
  return (
    <button type="button" className="link-button" onClick={go.press}>
      {row.name}
    </button>
  );
}

function DealGo({ row }: Readonly<{ row: HomeDealRow }>) {
  const t = useT();
  const go = rowGo(row);
  const verb = actionText(row, t) ?? t("daily.deals.preview");
  if (go.href) {
    return (
      <AppLink className="daily-arrow-link" href={go.href}>
        {verb}
        <ArrowRight aria-hidden="true" />
      </AppLink>
    );
  }
  return (
    <button
      type="button"
      className="link-button daily-arrow-link"
      aria-label={t("home.row.verbFor", { verb, title: row.name })}
      onClick={go.press}
    >
      {verb}
      <ArrowRight aria-hidden="true" />
    </button>
  );
}

function DealSide({ row, kit }: Readonly<{ row: HomeDealRow; kit: RowKit }>) {
  const amount = amountOf(row, kit.words.locale);
  return (
    <div className="daily-deal-side">
      {amount?.kind === "amount" && (
        <span className="daily-deal-amount t-num">{amount.text}</span>
      )}
      {row.win_probability != null && (
        <span className="daily-deal-forecast">
          <HomeForecast row={row} compact />
        </span>
      )}
      <DealGo row={row} />
    </div>
  );
}

function DealCompany({ row }: Readonly<{ row: HomeDealRow }>) {
  const company = row.company;
  const route = company ? recordRoute("company", company.id) : null;
  if (!company || !route) return null;
  return (
    <AppLink className="daily-deal-company" href={routeHash(route)}>
      {company.name}
    </AppLink>
  );
}

function CloseDate({
  row,
  words,
}: Readonly<{ row: HomeDealRow; words: RowWords }>) {
  const companyZone = useCompanyZone();
  const close = row.expected_close_date;
  if (!close) return null;
  const past = close < calendarDay(new Date(words.now), companyZone);
  return (
    <span data-urgent={past || undefined}>
      {words.t(past ? "daily.deals.past" : "daily.deals.close", {
        date: formatDate(close, words.locale, companyZone),
      })}
    </span>
  );
}

/** The row's deadline and the control that opens what the face leaves out. */
function DealMeta({
  row,
  kit,
  open,
  opens,
  controls,
}: Readonly<{
  row: HomeDealRow;
  kit: RowKit;
  open: boolean;
  opens: boolean;
  controls: string;
}>) {
  const { t, now } = kit.words;
  const due = dueText(row, kit.words);
  return (
    <p className="daily-deal-meta">
      <CloseDate row={row} words={kit.words} />
      {due && <span data-urgent={isUrgent(row, now) || undefined}>{due}</span>}
      {opens && (
        <button
          type="button"
          className="link-button daily-deal-more"
          aria-expanded={open}
          aria-controls={open ? controls : undefined}
          onClick={() => kit.toggle(row.id)}
        >
          {t("daily.deals.details")}
          {open ? <Minus aria-hidden="true" /> : <Plus aria-hidden="true" />}
        </button>
      )}
    </p>
  );
}

function DealRow({ row, kit }: Readonly<{ row: HomeDealRow; kit: RowKit }>) {
  const { t } = kit.words;
  const details = kit.facts.get(row.id) ?? [];
  const said = dealSaid(row, t);
  const long = longReason(row, t);
  const opens = details.length > 0 || long;
  const open = opens && kit.opened.has(row.id);
  const detailsId = useId();
  const state = displayState(row);
  return (
    <li
      className="daily-deal"
      aria-current={kit.linked === row.id || undefined}
    >
      <div className="daily-deal-main">
        <Heading size="small" as="h4" className="daily-deal-name">
          <DealName row={row} />
        </Heading>
        <DealCompany row={row} />
        <p className="daily-deal-who">
          <Badge job="status" tone={TONE[state] ?? "default"}>
            {dealStateWord(row, t)}
          </Badge>
          <span>{ownerText(row, t) ?? t("daily.deals.yours")}</span>
        </p>
        {said && (
          <p
            className={`daily-deal-say${said.voice ? " t-voice-story" : ""}`}
            id={details.length > 0 ? undefined : detailsId}
            data-voice={said.voice || undefined}
            data-clamp={(long && !open) || undefined}
          >
            {said.text}
          </p>
        )}
        <DealMeta
          row={row}
          kit={kit}
          open={open}
          opens={opens}
          controls={detailsId}
        />
        {open && details.length > 0 && (
          <ul className="daily-deal-details" id={detailsId}>
            {details.map((fact) => (
              <li key={fact}>{fact}</li>
            ))}
          </ul>
        )}
      </div>
      <DealSide row={row} kit={kit} />
    </li>
  );
}

function DealGroup({
  group,
  title,
  rows,
  total,
  kit,
  tools,
}: Readonly<{
  /** The reader's own deals, or the deals at companies they own. */
  group: "mine" | "other";
  title: string;
  rows: readonly HomeDealRow[];
  total: number;
  kit: RowKit;
  tools?: ReactNode;
}>) {
  const plural = usePlural();
  const { locale } = useLocale();
  if (rows.length === 0) return null;
  return (
    <div className="daily-deal-group" data-group={group}>
      <div className="daily-deal-group-head">
        <Heading size="xxsmall" as="h3">
          {title}
          <span className="daily-count t-num">
            {rows.length < total
              ? plural("daily.deals.shown", total, {
                  shown: formatNumber(rows.length, locale),
                  count: formatNumber(total, locale),
                })
              : formatNumber(total, locale)}
          </span>
        </Heading>
        {tools}
      </div>
      <ul className="daily-deal-list">
        {rows.map((row) => (
          <DealRow key={row.id} row={row} kit={kit} />
        ))}
      </ul>
    </div>
  );
}

/**
 * The rows' shared reading and which of them are open. The section's command
 * opens every row with more to say, or closes every row, whatever each was.
 */
function useRowKit(rows: readonly HomeDealRow[], linked: string | undefined) {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const now = useNow(60_000);
  const [opened, setOpened] = useState<ReadonlySet<string>>(() => new Set());
  const words: RowWords = { t, locale, zone, now };
  const facts = new Map(rows.map((row) => [row.id, dealDetails(row, words)]));
  const expandable = rows
    .filter((row) => (facts.get(row.id)?.length ?? 0) > 0 || longReason(row, t))
    .map((row) => row.id);
  const allOpen =
    expandable.length > 0 && expandable.every((id) => opened.has(id));
  const toggle = (id: string) => {
    const next = new Set(opened);
    if (!next.delete(id)) next.add(id);
    setOpened(next);
  };
  const kit: RowKit = { words, facts, opened, toggle, linked };
  return {
    kit,
    anyFacts: expandable.length > 0,
    allOpen,
    toggleAll: () => setOpened(new Set(allOpen ? [] : expandable)),
  };
}

/** The front page's few rows, plus the row a mailed link names when it is further down. */
function withLinked(
  shown: readonly HomeDealRow[],
  all: readonly HomeDealRow[],
  linked: string | undefined,
): readonly HomeDealRow[] {
  const row = linked ? all.find((deal) => deal.id === linked) : undefined;
  return row && !shown.includes(row) ? [...shown, row] : shown;
}

function Pipeline({ data }: Readonly<{ data: HomeDeals }>) {
  const plural = usePlural();
  const { locale } = useLocale();
  const { header, deals } = data;
  if (
    !header ||
    header.masked_amounts_left_out ||
    deals.some((row) => row.amount_masked) ||
    header.open_deals !== deals.length
  )
    return null;
  const priced =
    deals.filter((row) => row.amount != null).length - header.unpriced_deals;
  if (priced <= 0 || !header.currency) return null;
  return (
    <span className="daily-foot t-num">
      {plural("daily.deals.total", header.open_deals, {
        priced: formatNumber(priced, locale),
        count: formatNumber(header.open_deals, locale),
        amount: formatMoney(header.amount_total_minor, header.currency, locale),
      })}
    </span>
  );
}

/**
 * The rows each group shows. The Deals page shows all, the front page the
 * first few. A deal a link points at joins them and scrolls into view.
 */
function useShownDeals(
  mine: readonly HomeDealRow[],
  others: readonly HomeDealRow[],
  full: boolean,
) {
  const linked = useLinkedDeal();
  const shownMine = full
    ? mine
    : withLinked(mine.slice(0, DEALS_ON_FRONT), mine, linked);
  const shownOthers = full
    ? others
    : withLinked(
        others.slice(0, Math.max(0, DEALS_ON_FRONT - shownMine.length)),
        others,
        linked,
      );
  useEffect(() => {
    if (!linked) return;
    document
      .querySelector('.daily-deal[aria-current="true"]')
      ?.scrollIntoView?.({ block: "center" });
  }, [linked]);
  return { linked, shownMine, shownOthers };
}

/**
 * Deals: the reader's own, then the deals at the companies the reader owns.
 * The front page lists the first few beside its summary column; the Deals
 * page lists them all across the paper.
 */
export function DailyDeals({
  data,
  read,
  aside,
  full = false,
}: Readonly<{
  data: HomeDeals | undefined;
  read: SectionRead;
  /** The front page's summary column; it is drawn only when it holds something. */
  aside?: ReactNode;
  full?: boolean;
}>) {
  const t = useT();
  const plural = usePlural();
  const { locale } = useLocale();
  const titleId = useId();
  const deals = data?.deals ?? [];
  const { mine, others } = dealGroups(deals);
  const { linked, shownMine, shownOthers } = useShownDeals(mine, others, full);
  const { kit, anyFacts, allOpen, toggleAll } = useRowKit(
    [...shownMine, ...shownOthers],
    linked,
  );
  const view = useSectionView(data?.sections.deals, deals.length, read);
  const side = !full && aside;
  const detailsToggle = anyFacts && (
    <button type="button" className="link-button" onClick={toggleAll}>
      {allOpen ? t("daily.deals.hideDetails") : t("daily.deals.allDetails")}
    </button>
  );
  const none = view.currency === "confirmed_empty";
  if (none && full)
    return (
      <DailyStrip
        title={t("daily.deals.empty")}
        note={t("daily.deals.emptyNote")}
        action={<DailyAdd kind="deal" />}
      />
    );
  return (
    <section
      className="daily-section"
      id="home-deals"
      aria-labelledby={titleId}
      data-full={full || undefined}
    >
      <SectionHead
        id={titleId}
        title={t("daily.page.deals")}
        more={
          data &&
          view.answered &&
          !read.refreshFailed && <Pipeline data={data} />
        }
      />
      <div className={side ? "daily-deals-cols" : undefined}>
        <div className="daily-deals-main">
          {none ? (
            <DailyEmptyLine
              text={t("daily.deals.empty")}
              action={<DailyAdd kind="deal" />}
            />
          ) : (
            <SurfaceState
              state={view.state}
              emptyLabel={t("daily.deals.empty")}
              loadingLabel={t("daily.page.deals")}
              detail={view.detail}
            >
              <DealGroup
                group="mine"
                title={t("daily.deals.mine")}
                rows={shownMine}
                total={mine.length}
                kit={kit}
                tools={shownMine.length > 0 && detailsToggle}
              />
              <DealGroup
                group="other"
                title={t("daily.deals.others")}
                rows={shownOthers}
                total={others.length}
                kit={kit}
                tools={shownMine.length === 0 && detailsToggle}
              />
              {!full && deals.length > 0 && (
                <p className="daily-deals-more">
                  <SeeSection
                    page="deals"
                    label={plural("daily.deals.seeAll", deals.length, {
                      count: formatNumber(deals.length, locale),
                    })}
                  />
                </p>
              )}
            </SurfaceState>
          )}
        </div>
        {side && (
          <aside
            className="daily-deals-side"
            aria-label={t("daily.deals.side")}
          >
            {side}
          </aside>
        )}
      </div>
    </section>
  );
}
