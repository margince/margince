// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { ArrowRight, Minus, Plus } from "lucide-react";
import { type ReactNode, useEffect, useId, useState } from "react";
import { AppLink } from "../../design-system/applink";
import { Badge } from "../../design-system/atoms";
import { Heading } from "../../design-system/heading";
import { SurfaceState } from "../../design-system/surfacestate";
import { calendarDay } from "../../format/calendarday";
import { formatDate, formatNumber } from "../../format/format";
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
import { dealGroups, dealSaid, recommendations } from "./daily.model";
import { conciseDealName, pipelineValue } from "./daily.pipeline";
import { SectionHead, SeeSection } from "./daily.section";
import { useSectionView } from "./home.currency";
import { useLinkedDeal } from "./home.focuslink";
import { HomeForecast } from "./home.forecast";

type SectionRead = Parameters<typeof useSectionView>[2];

/** How many deals the front page lists, the reader's own first, before "See all". */
const DEALS_ON_FRONT = 5;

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
  background: ReadonlySet<string>;
  facts: ReadonlyMap<string, readonly string[]>;
  opened: ReadonlySet<string>;
  toggle: (id: string) => void;
  /** The deal a mailed link selects. */
  linked: string | undefined;
}>;

function DealName({ row }: Readonly<{ row: HomeDealRow }>) {
  const go = rowGo(row);
  const name = conciseDealName(row.name);
  if (go.href) return <AppLink href={go.href}>{name}</AppLink>;
  return (
    <button type="button" className="link-button" onClick={go.press}>
      {name}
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
      aria-label={t("home.row.verbFor", {
        verb,
        title: conciseDealName(row.name),
      })}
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

function DealRow({ row, kit }: Readonly<{ row: HomeDealRow; kit: RowKit }>) {
  const { words } = kit;
  const { t, now } = words;
  const details = kit.facts.get(row.id) ?? [];
  const open = details.length > 0 && kit.opened.has(row.id);
  const detailsId = useId();
  const said = kit.background.has(row.id) ? undefined : dealSaid(row, t);
  const due = dueText(row, words);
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
            className={`daily-deal-say${said.voice ? " t-voice" : ""}`}
            data-voice={said.voice || undefined}
          >
            {said.text}
          </p>
        )}
        <p className="daily-deal-meta">
          <CloseDate row={row} words={words} />
          {due && (
            <span data-urgent={isUrgent(row, now) || undefined}>{due}</span>
          )}
          {details.length > 0 && (
            <button
              type="button"
              className="link-button daily-deal-more"
              aria-expanded={open}
              aria-controls={open ? detailsId : undefined}
              onClick={() => kit.toggle(row.id)}
            >
              {t("daily.deals.details")}
              {open ? (
                <Minus aria-hidden="true" />
              ) : (
                <Plus aria-hidden="true" />
              )}
            </button>
          )}
        </p>
        {open && (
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
  title,
  rows,
  group,
  current,
  kit,
  tools,
}: Readonly<{
  title: string;
  rows: readonly HomeDealRow[];
  group: readonly HomeDealRow[];
  current: HomeDeals | undefined;
  kit: RowKit;
  tools?: ReactNode;
}>) {
  const plural = usePlural();
  const { locale } = useLocale();
  const zone = useCompanyZone();
  if (group.length === 0) return null;
  const total = group.length;
  const value = current && pipelineValue(current, group, locale, plural);
  const today = calendarDay(new Date(kit.words.now), zone);
  const past =
    current &&
    group.filter((r) => r.expected_close_date && r.expected_close_date < today)
      .length;
  return (
    <div className="daily-deal-group">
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
          {value && <span className="daily-count t-num">{value}</span>}
          {!!past && (
            <span className="daily-count t-num">
              {kit.words.t("daily.deals.pastCount", {
                count: formatNumber(past, locale),
              })}
            </span>
          )}
        </Heading>
        {tools}
      </div>
      {rows.length > 0 && (
        <ul className="daily-deal-list">
          {rows.map((row) => (
            <DealRow key={row.id} row={row} kit={kit} />
          ))}
        </ul>
      )}
    </div>
  );
}

/**
 * The rows' shared reading and which of them are open. The section's command
 * opens every row that has facts, or closes every row, whatever each was.
 */
function useRowKit(
  rows: readonly HomeDealRow[],
  linked: string | undefined,
  background: ReadonlySet<string>,
) {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const now = useNow(60_000);
  const [opened, setOpened] = useState<ReadonlySet<string>>(() => new Set());
  const words: RowWords = { t, locale, zone, now };
  const facts = new Map(
    rows.map((row) => {
      const details = dealDetails(row, words);
      const context = background.has(row.id) && dealSaid(row, t);
      if (context) details.unshift(context.text);
      return [row.id, details] as const;
    }),
  );
  const withFacts = rows
    .filter((row) => (facts.get(row.id)?.length ?? 0) > 0)
    .map((row) => row.id);
  const allOpen =
    withFacts.length > 0 && withFacts.every((id) => opened.has(id));
  const toggle = (id: string) => {
    const next = new Set(opened);
    if (!next.delete(id)) next.add(id);
    setOpened(next);
  };
  const kit: RowKit = { words, facts, opened, toggle, linked, background };
  return {
    kit,
    anyFacts: withFacts.length > 0,
    allOpen,
    toggleAll: () => setOpened(new Set(allOpen ? [] : withFacts)),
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

function pipelineGroups(data: HomeDeals | undefined) {
  const { mine, others } = dealGroups(data?.deals ?? []);
  const review = data?.review;
  const active =
    data && review
      ? recommendations(data, review, []).flatMap((rec) =>
          rec.deal ? [rec.deal.id] : [],
        )
      : [];
  const priority = new Map(active.map((id, i) => [id, i]));
  others.sort(
    (a, b) =>
      (priority.get(a.id) ?? Infinity) - (priority.get(b.id) ?? Infinity),
  );
  const routine = new Set(
    review?.decisions
      .filter((d) => d.action === "routine")
      .map((d) => d.obligation),
  );
  const background = new Set(
    others
      .filter(
        (row) =>
          !priority.has(row.id) &&
          routine.has(`deal:${row.id}`) &&
          !row.due &&
          !row.source.delivery_issue,
      )
      .map((row) => row.id),
  );
  return { mine, others, background };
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
  const { mine, others, background } = pipelineGroups(data);
  const linked = useLinkedDeal();
  const shownMine = full
    ? mine
    : withLinked(mine.slice(0, DEALS_ON_FRONT), mine, linked);
  const shownOthers = full
    ? others
    : withLinked(
        others
          .filter((row) => !background.has(row.id))
          .slice(0, Math.max(0, DEALS_ON_FRONT - shownMine.length)),
        others,
        linked,
      );
  useEffect(() => {
    if (!linked) return;
    document
      .querySelector('.daily-deal[aria-current="true"]')
      ?.scrollIntoView?.({ block: "center" });
  }, [linked]);
  const { kit, anyFacts, allOpen, toggleAll } = useRowKit(
    [...shownMine, ...shownOthers],
    linked,
    background,
  );
  const view = useSectionView(data?.sections.deals, deals.length, read);
  const current = view.currency === "current" ? data : undefined;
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
    >
      <SectionHead id={titleId} title={t("daily.page.deals")} />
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
                title={t("daily.deals.mine")}
                rows={shownMine}
                group={mine}
                current={current}
                kit={kit}
                tools={shownMine.length > 0 && detailsToggle}
              />
              <DealGroup
                title={t("daily.deals.others")}
                rows={shownOthers}
                group={others}
                current={current}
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
