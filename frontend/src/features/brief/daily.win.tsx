// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { ArrowRight, Minus, X } from "lucide-react";
import { useId, useState } from "react";
import { AppLink } from "../../design-system/applink";
import { Heading } from "../../design-system/heading";
import { formatMoneyWhole } from "../../format/format";
import { formatDayMonth } from "../../format/format.dates";
import { type Translator, useLocale, useT } from "../../i18n";
import { useDeal } from "../../lib/dealread";
import { recordRoute } from "../../lib/entity";
import { amountOf, dealHref } from "../../lib/homedealrow";
import type { HomeDeals } from "../../lib/homedeals";
import { routeHash } from "../../lib/router";
import { readStoredJson, STORAGE_KEYS, writeStored } from "../../lib/storage";
import { useViewerZone } from "../../lib/viewerzone";
import { DailyPlate, sceneOf } from "./daily.art";

type Milestone = NonNullable<HomeDeals["progress"]>[number];

/** What the reader did with a milestone the paper showed: folded it, or closed it. */
type Kept = "folded" | "closed";

const keptOf = (value: unknown): Record<string, Kept> | null => {
  if (typeof value !== "object" || value === null) return null;
  const kept: Record<string, Kept> = {};
  for (const [id, state] of Object.entries(value)) {
    if (state === "folded" || state === "closed") kept[id] = state;
  }
  return kept;
};

/**
 * Each milestone's fold or close, by event id, on this device. A closed one
 * is gone from the strip and stays in the record's history; a new milestone
 * shows again.
 */
function useKept() {
  const [kept, setKept] = useState<Record<string, Kept>>(
    () => readStoredJson(STORAGE_KEYS.dailyMilestones, keptOf) ?? {},
  );
  const keep = (id: string, state: Kept | undefined) => {
    const next = { ...kept };
    if (state) next[id] = state;
    else delete next[id];
    setKept(next);
    writeStored(STORAGE_KEYS.dailyMilestones, JSON.stringify(next));
  };
  return [kept, keep] as const;
}

const newestFirst = (progress: readonly Milestone[]) =>
  [...progress].sort(
    (a, b) => Date.parse(b.occurred_at) - Date.parse(a.occurred_at),
  );

/**
 * The record a milestone is about: its name, amount and link. An open deal or
 * a lead on Home is read from Home; a deal that left it, a won one, is read
 * once by itself.
 */
function useMilestoneRecord(milestone: Milestone, data: HomeDeals | undefined) {
  const { locale } = useLocale();
  const id = milestone.record_id;
  const deal = milestone.record_type === "deal";
  const row = deal ? data?.deals.find((d) => d.id === id) : undefined;
  const read = useDeal(id, deal && data !== undefined && !row);
  if (!deal) {
    const lead = data?.leads.rows.find((l) => l.id === id);
    const route = recordRoute("lead", id);
    return { name: lead?.name, href: route ? routeHash(route) : undefined };
  }
  const rowAmount = row ? amountOf(row, locale) : undefined;
  const fetched = read.data;
  const amount =
    rowAmount?.kind === "amount"
      ? rowAmount.text
      : fetched?.amount_minor && fetched.currency
        ? formatMoneyWhole(fetched.amount_minor, fetched.currency, locale)
        : undefined;
  return { name: row?.name ?? fetched?.name, amount, href: dealHref({ id }) };
}

/** The milestone as one sentence, its outcome set apart. */
const OUTCOME = {
  advanced: "daily.win.advanced",
  won: "daily.win.won",
  qualified: "daily.win.qualified",
} as const;

const KIND = {
  advanced: "daily.moved.advanced",
  won: "daily.moved.won",
  qualified: "daily.moved.qualified",
} as const;

/** A kind this build does not know reads as a step forward, the plainest claim. */
const kindOf = (milestone: Milestone): keyof typeof OUTCOME =>
  Object.hasOwn(OUTCOME, milestone.kind) ? milestone.kind : "advanced";

function headline(
  milestone: Milestone,
  name: string | undefined,
  t: Translator,
) {
  const outcome = t(OUTCOME[kindOf(milestone)]);
  const unnamed =
    milestone.record_type === "lead" ? "daily.win.lead" : "daily.win.deal";
  return { name: name ?? t(unnamed), outcome };
}

const viewWord = (milestone: Milestone, t: Translator) =>
  milestone.record_type === "deal"
    ? t("daily.win.viewDeal")
    : t("daily.win.viewLead");

/**
 * The newest verified milestone, between the week and the lead: a small
 * engraving, the sentence, its date. The reader folds it to one line or closes
 * it; nothing is drawn on a day without one.
 */
export function DailyWin({ data }: Readonly<{ data: HomeDeals | undefined }>) {
  const [kept, keep] = useKept();
  const shown = newestFirst(data?.progress ?? []).find(
    (milestone) => kept[milestone.event_id] !== "closed",
  );
  if (!shown) return null;
  return (
    <WinStrip
      key={shown.event_id}
      milestone={shown}
      data={data}
      folded={kept[shown.event_id] === "folded"}
      onFold={(folded) => keep(shown.event_id, folded ? "folded" : undefined)}
      onClose={() => keep(shown.event_id, "closed")}
    />
  );
}

function WinStrip({
  milestone,
  data,
  folded,
  onFold,
  onClose,
}: Readonly<{
  milestone: Milestone;
  data: HomeDeals | undefined;
  folded: boolean;
  onFold: (folded: boolean) => void;
  onClose: () => void;
}>) {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const record = useMilestoneRecord(milestone, data);
  const said = headline(milestone, record.name, t);
  const when = formatDayMonth(milestone.occurred_at, locale, zone);
  return (
    <section
      className="daily-win"
      data-folded={folded || undefined}
      aria-label={t("daily.win.label")}
    >
      {!folded && <DailyPlate scene={sceneOf(milestone)} />}
      <div className="daily-win-text">
        <p
          className={`daily-win-title ${folded ? "t-voice" : "t-voice-lead"}`}
          data-voice
        >
          {said.name} <em>{said.outcome}</em>
        </p>
        {!folded && (
          <p className="daily-win-proof">
            {[when, record.amount].filter(Boolean).join(" · ")}
            {record.href && (
              <AppLink className="daily-arrow-link" href={record.href}>
                {viewWord(milestone, t)}
                <ArrowRight aria-hidden="true" />
              </AppLink>
            )}
          </p>
        )}
      </div>
      <div className="daily-win-tools">
        {folded ? (
          <button
            type="button"
            className="link-button"
            onClick={() => onFold(false)}
          >
            {t("daily.win.unfold")}
          </button>
        ) : (
          <button
            type="button"
            className="daily-icon-button"
            aria-label={t("daily.win.fold")}
            title={t("daily.win.fold")}
            onClick={() => onFold(true)}
          >
            <Minus aria-hidden="true" />
          </button>
        )}
        <button
          type="button"
          className="daily-icon-button"
          aria-label={t("daily.win.close")}
          title={t("daily.win.close")}
          onClick={onClose}
        >
          <X aria-hidden="true" />
        </button>
      </div>
    </section>
  );
}

/** How many milestones the Deals column looks back on. */
const MOVED_ROWS = 3;

/** The look back beside the deals: the newest milestones, each linked to its record. */
export function DailyMoved({
  data,
}: Readonly<{ data: HomeDeals | undefined }>) {
  const t = useT();
  const recent = newestFirst(data?.progress ?? []).slice(0, MOVED_ROWS);
  const titleId = useId();
  if (recent.length === 0) return null;
  return (
    <section className="daily-moved" aria-labelledby={titleId}>
      <p className="daily-moved-eyebrow">{t("daily.moved.eyebrow")}</p>
      <Heading
        size="medium"
        as="h3"
        id={titleId}
        className="daily-moved-title t-voice-lead"
      >
        {t("daily.moved.title")}
      </Heading>
      <ul>
        {recent.map((milestone) => (
          <MovedRow
            key={milestone.event_id}
            milestone={milestone}
            data={data}
          />
        ))}
      </ul>
    </section>
  );
}

function MovedRow({
  milestone,
  data,
}: Readonly<{ milestone: Milestone; data: HomeDeals | undefined }>) {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const record = useMilestoneRecord(milestone, data);
  const said = headline(milestone, record.name, t);
  return (
    <li>
      <p className="daily-moved-when t-num">
        {[formatDayMonth(milestone.occurred_at, locale, zone), record.amount]
          .filter(Boolean)
          .join(" · ")}
      </p>
      <p className="daily-moved-line">
        <b>{said.name}</b>
        <span className="daily-moved-kind">{t(KIND[kindOf(milestone)])}</span>
      </p>
      {record.href && (
        <AppLink className="daily-arrow-link" href={record.href}>
          {viewWord(milestone, t)}
          <ArrowRight aria-hidden="true" />
        </AppLink>
      )}
    </li>
  );
}
