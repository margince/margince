// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { Minus, Plus } from "lucide-react";
import { type ReactNode, useId, useState } from "react";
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
  amountOf,
  dealStateWord,
  displayState,
  dueText,
  exchangeNotes,
  heldText,
  isUrgent,
  ownerText,
  type RowWords,
  softNotes,
  sourceText,
} from "../../lib/homedealrow";
import type { HomeDealRow, HomeDeals } from "../../lib/homedeals";
import { routeHash } from "../../lib/router";
import { useViewerZone } from "../../lib/viewerzone";
import { DealGo, DealName } from "./daily.dealactions";
import { useShownDeals } from "./daily.deals.shown";
import { DailyAdd, DailyEmptyLine, DailyStrip } from "./daily.empty";
import { dealGroups, dealSaid, recommendations } from "./daily.model";
import { pipelineValue } from "./daily.pipeline";
import { SectionHead, SeeSection } from "./daily.section";
import { useSectionView } from "./home.currency";
import { HomeForecast } from "./home.forecast";
import { activeDecisions, dealReviewAction } from "./home.queue";

type SectionRead = Parameters<typeof useSectionView>[2];

/** A reason longer than this shows its first lines, and Details opens the rest. */
const SHORT_REASON = 140;

const longReason = (row: HomeDealRow, t: RowWords["t"]) =>
  (dealSaid(row, t)?.text.length ?? 0) > SHORT_REASON;

const TONE: Partial<Record<HomeDealRow["state"], "accent" | "ai">> = {
  act_now: "accent",
  suggested: "ai",
};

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
  active: ReturnType<typeof activeDecisions>;
  words: RowWords;
  facts: ReadonlyMap<string, readonly string[]>;
  opened: ReadonlySet<string>;
  toggle: (id: string) => void;
  /** The deal a mailed link selects. */
  linked: string | undefined;
}>;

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
      <DealGo row={row} check={dealReviewAction(row, kit.active) === "check"} />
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
          <DealName
            row={row}
            check={dealReviewAction(row, kit.active) === "check"}
          />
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
  portfolio,
  current,
  kit,
  tools,
}: Readonly<{
  /** The reader's own deals, or the deals at companies they own. */
  group: "mine" | "other";
  title: string;
  rows: readonly HomeDealRow[];
  portfolio: readonly HomeDealRow[];
  current: HomeDeals | undefined;
  kit: RowKit;
  tools?: ReactNode;
}>) {
  const plural = usePlural();
  const { locale } = useLocale();
  const zone = useCompanyZone();
  if (portfolio.length === 0) return null;
  const total = portfolio.length;
  const value = current && pipelineValue(current, portfolio, locale, plural);
  const today = calendarDay(new Date(kit.words.now), zone);
  const past =
    current &&
    portfolio.filter(
      (r) => r.expected_close_date && r.expected_close_date < today,
    ).length;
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
          {value && <span className="daily-count t-num">{value}</span>}
          {!!past && (
            <span className="daily-count t-num">
              {plural("daily.deals.pastCount", past, {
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
 * opens every row with more to say, or closes every row, whatever each was.
 */
function useRowKit(
  active: ReturnType<typeof activeDecisions>,
  rows: readonly HomeDealRow[],
  linked: string | undefined,
) {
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
  const kit: RowKit = { active, words, facts, opened, toggle, linked };
  return {
    kit,
    anyFacts: expandable.length > 0,
    allOpen,
    toggleAll: () => setOpened(new Set(allOpen ? [] : expandable)),
  };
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
  const { linked, shownMine, shownOthers } = useShownDeals(
    mine,
    others,
    full,
    background,
  );
  const { kit, anyFacts, allOpen, toggleAll } = useRowKit(
    activeDecisions(data?.review),
    [...shownMine, ...shownOthers],
    linked,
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
      data-full={full || undefined}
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
                group="mine"
                title={t("daily.deals.mine")}
                rows={shownMine}
                portfolio={mine}
                current={current}
                kit={kit}
                tools={shownMine.length > 0 && detailsToggle}
              />
              <DealGroup
                group="other"
                title={t("daily.deals.others")}
                rows={shownOthers}
                portfolio={others}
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
