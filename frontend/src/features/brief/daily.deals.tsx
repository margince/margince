// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { ArrowRight, Minus, Plus } from "lucide-react";
import { type ReactNode, useId, useState } from "react";
import { AppLink } from "../../design-system/applink";
import { Badge } from "../../design-system/atoms";
import { Heading } from "../../design-system/heading";
import { SurfaceState } from "../../design-system/surfacestate";
import { formatNumber } from "../../format/format";
import { useNow } from "../../format/now";
import { useLocale, usePlural, useT } from "../../i18n";
import { recordRoute } from "../../lib/entity";
import {
  actionText,
  amountOf,
  colleagueNotes,
  dealHref,
  dealStateWord,
  displayState,
  dueText,
  exchangeNotes,
  heldText,
  isUrgent,
  ownerText,
  readersOwn,
  softNotes,
  sourceText,
} from "../../lib/homedealrow";
import type { HomeDealRow, HomeDeals } from "../../lib/homedeals";
import { routeHash } from "../../lib/router";
import { useViewerZone } from "../../lib/viewerzone";
import { openQueue } from "./brief.queue";
import { dealGroups, dealSaid } from "./daily.model";
import { DailyMoved } from "./daily.win";
import { useSectionView } from "./home.currency";
import { HOME_DEALS_ID } from "./home.top";

type SectionRead = Parameters<typeof useSectionView>[2];

/** How many deals of the account owner's kind the front page lists before "See all". */
const OTHERS_ON_FRONT = 4;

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
    ? { press: () => openQueue(task ? `task:${task}` : `deal:${row.id}`) }
    : { href: dealHref(row) };
}

/** Each fact behind a row, said once: what happened, who acts, when, and from where. */
function useDetails(row: HomeDealRow): string[] {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const now = useNow(60_000);
  const words = { t, locale, zone, now };
  return [
    sourceText(row, words),
    ...exchangeNotes(row, words).map((note) => note.text),
    ...colleagueNotes(row, words).map((note) => note.text),
    ...softNotes(row, t).map((note) => note.text),
    readersOwn(row) ? heldText(row, words) : undefined,
  ].filter((fact): fact is string => !!fact);
}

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

function DealRow({
  row,
  allOpen,
}: Readonly<{ row: HomeDealRow; allOpen: boolean }>) {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const now = useNow(60_000);
  const words = { t, locale, zone, now };
  const [own, setOwn] = useState<boolean | null>(null);
  const open = own ?? allOpen;
  const detailsId = useId();
  const amount = amountOf(row, locale);
  const said = dealSaid(row, t);
  const due = dueText(row, words);
  const details = useDetails(row);
  const company = row.company;
  const companyRoute = company ? recordRoute("company", company.id) : null;
  const state = displayState(row);
  return (
    <li className="daily-deal">
      <div className="daily-deal-main">
        <Heading size="small" as="h4" className="daily-deal-name">
          <DealName row={row} />
        </Heading>
        {company && companyRoute && (
          <AppLink
            className="daily-deal-company"
            href={routeHash(companyRoute)}
          >
            {company.name}
          </AppLink>
        )}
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
          {due && (
            <span data-urgent={isUrgent(row, now) || undefined}>{due}</span>
          )}
          {details.length > 0 && (
            <button
              type="button"
              className="link-button daily-deal-more"
              aria-expanded={open}
              aria-controls={detailsId}
              onClick={() => setOwn(!open)}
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
        {open && details.length > 0 && (
          <ul className="daily-deal-details" id={detailsId}>
            {details.map((fact) => (
              <li key={fact}>{fact}</li>
            ))}
          </ul>
        )}
      </div>
      <div className="daily-deal-side">
        {amount?.kind === "amount" && (
          <span className="daily-deal-amount t-num">{amount.text}</span>
        )}
        <DealGo row={row} />
      </div>
    </li>
  );
}

function DealGroup({
  title,
  rows,
  total,
  allOpen,
  onAllOpen,
}: Readonly<{
  title: string;
  rows: readonly HomeDealRow[];
  total: number;
  allOpen?: boolean;
  onAllOpen?: () => void;
}>) {
  const t = useT();
  const plural = usePlural();
  const { locale } = useLocale();
  if (total === 0) return null;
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
        </Heading>
        {onAllOpen && (
          <button
            type="button"
            className="link-button"
            aria-pressed={allOpen}
            onClick={onAllOpen}
          >
            {allOpen
              ? t("daily.deals.hideDetails")
              : t("daily.deals.allDetails")}
          </button>
        )}
      </div>
      <ul className="daily-deal-list">
        {rows.map((row) => (
          <DealRow key={row.id} row={row} allOpen={!!allOpen} />
        ))}
      </ul>
    </div>
  );
}

/** A section's head: its serif title on the double rule, and the way to all of it. */
export function SectionHead({
  id,
  title,
  more,
}: Readonly<{ id: string; title: string; more?: ReactNode }>) {
  return (
    <div className="daily-section-head">
      <Heading
        size="large"
        as="h2"
        id={id}
        className="daily-section-title t-voice-lead"
        tabIndex={-1}
      >
        {title}
      </Heading>
      {more}
    </div>
  );
}

/**
 * Deals: the reader's own, then the deals at the companies the reader owns.
 * Two thirds for the rows, a third beside them for what moved forward and
 * what customers owe. The front page lists a few of the second group; the
 * Deals page lists them all.
 */
export function DailyDeals({
  data,
  read,
  idle,
  aside,
  full = false,
}: Readonly<{
  data: HomeDeals | undefined;
  read: SectionRead;
  idle: boolean;
  aside?: ReactNode;
  full?: boolean;
}>) {
  const t = useT();
  const plural = usePlural();
  const { locale } = useLocale();
  const titleId = useId();
  const [allOpen, setAllOpen] = useState(false);
  const deals = data?.deals ?? [];
  const { mine, others } = dealGroups(deals);
  const shownOthers = full ? others : others.slice(0, OTHERS_ON_FRONT);
  const view = useSectionView(data?.sections.deals, deals.length, read);
  const open = data?.header.open_deals ?? 0;
  return (
    <section
      className="daily-section"
      id={HOME_DEALS_ID}
      aria-labelledby={titleId}
    >
      <SectionHead
        id={titleId}
        title={t("daily.page.deals")}
        more={
          open > 0 && (
            <AppLink
              className="daily-arrow-link"
              href={routeHash({ screen: "deals" })}
            >
              {plural("daily.deals.seeAll", open, {
                count: formatNumber(open, locale),
              })}
            </AppLink>
          )
        }
      />
      <div className="daily-deals-cols">
        <div className="daily-deals-main">
          <SurfaceState
            state={view.state}
            emptyLabel={t("daily.deals.empty")}
            loadingLabel={t("daily.page.deals")}
            detail={view.detail}
          >
            <DealGroup
              title={t("daily.deals.mine")}
              rows={mine}
              total={mine.length}
              allOpen={allOpen}
              onAllOpen={() => setAllOpen(!allOpen)}
            />
            <DealGroup
              title={t("daily.deals.others")}
              rows={shownOthers}
              total={others.length}
              allOpen={allOpen}
            />
          </SurfaceState>
        </div>
        <aside className="daily-deals-side" aria-label={t("daily.deals.side")}>
          {idle && <DailyMoved data={data} />}
          {aside}
        </aside>
      </div>
    </section>
  );
}
