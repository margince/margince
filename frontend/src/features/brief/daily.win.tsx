// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { ArrowRight, Minus, X } from "lucide-react";
import { useEffect, useId, useState } from "react";
import { AppLink } from "../../design-system/applink";
import { attachmentCount } from "../../design-system/emailentry";
import { EmailReference } from "../../design-system/emailreference";
import { Heading } from "../../design-system/heading";
import { activityDay } from "../../format/activitywhen";
import { formatMoneyWhole } from "../../format/format";
import { formatDayMonth } from "../../format/format.dates";
import { type Locale, type Translator, useLocale, useT } from "../../i18n";
import { useDeal } from "../../lib/dealread";
import { recordRoute } from "../../lib/entity";
import { amountOf, dealHref } from "../../lib/homedealrow";
import type { HomeDealRow, HomeDeals } from "../../lib/homedeals";
import { valueFor } from "../../lib/labelfor";
import { routeHash } from "../../lib/router";
import { readStoredJson, STORAGE_KEYS, writeStored } from "../../lib/storage";
import { useViewerZone } from "../../lib/viewerzone";
import { waitingMessageHref } from "../../lib/worklistrouting";
import { DailyPlate, sceneOf } from "./daily.art";

type Milestone = NonNullable<HomeDeals["progress"]>[number];

/** What became of a milestone the paper showed: seen once, folded, or closed. */
type Kept = "seen" | "folded" | "closed";

const keptOf = (value: unknown): Record<string, Kept> | null => {
  if (typeof value !== "object" || value === null) return null;
  const kept: Record<string, Kept> = {};
  for (const [id, state] of Object.entries(value)) {
    if (state === "seen" || state === "folded" || state === "closed") {
      // Only a new visit folds a seen story. The reader can reopen it here.
      kept[id] = state === "seen" ? "folded" : state;
    }
  }
  return kept;
};

/**
 * Each milestone's state by event id, for the seat signed in on this browser.
 * Any state at all means it was shown, so it never enters a second time.
 */
function useKept() {
  const [kept, setKept] = useState<Record<string, Kept>>(
    () => readStoredJson(STORAGE_KEYS.dailyMilestones, keptOf) ?? {},
  );
  const keep = (id: string, state: Kept) => {
    const next = { ...kept, [id]: state };
    setKept(next);
    writeStored(STORAGE_KEYS.dailyMilestones, JSON.stringify(next));
  };
  return [kept, keep] as const;
}

/** Notes a milestone as shown without drawing again: only its next mount reads it. */
function markSeen(id: string) {
  const stored = readStoredJson(STORAGE_KEYS.dailyMilestones, keptOf) ?? {};
  if (stored[id]) return;
  writeStored(
    STORAGE_KEYS.dailyMilestones,
    JSON.stringify({ ...stored, [id]: "seen" }),
  );
}

const newestFirst = (progress: readonly Milestone[]) =>
  progress
    .flatMap(withWords)
    .sort((a, b) => Date.parse(b.occurred_at) - Date.parse(a.occurred_at));

type DealRead = Pick<
  ReturnType<typeof useDeal>,
  "data" | "isSuccess" | "isRefetchError" | "isStale"
>;

/**
 * The amount a milestone may show. A deal on Home shows only what its Home
 * row permits, so a masked or empty row stays without an amount whatever the
 * cache holds. A deal that left Home shows its own read's amount only while
 * that read is fresh and succeeded, and only when it withholds nothing.
 */
export function milestoneAmount(
  row: HomeDealRow | undefined,
  read: DealRead,
  locale: Locale,
): string | undefined {
  if (row) {
    const permitted = amountOf(row, locale);
    return permitted?.kind === "amount" ? permitted.text : undefined;
  }
  const deal = read.data;
  if (!deal || !read.isSuccess || read.isRefetchError || read.isStale) {
    return undefined;
  }
  const withheld = deal.masked_fields ?? [];
  if (withheld.includes("amount_minor") || withheld.includes("currency")) {
    return undefined;
  }
  return deal.amount_minor != null && deal.currency
    ? formatMoneyWhole(deal.amount_minor, deal.currency, locale)
    : undefined;
}

// Read the deal separately only if it has left Home, as a won deal does.

function useMilestoneRecord(
  milestone: Milestone,
  data: HomeDeals | undefined,
  reads: boolean,
) {
  const { locale } = useLocale();
  const id = milestone.record_id;
  const deal = milestone.record_type === "deal";
  const row = deal ? data?.deals.find((d) => d.id === id) : undefined;
  const read = useDeal(id, reads && deal && data !== undefined && !row);
  if (!deal) {
    const lead = data?.leads.rows.find((l) => l.id === id);
    const route = recordRoute("lead", id);
    return {
      name: lead?.name ?? milestone.record_name,
      href: route ? routeHash(route) : undefined,
    };
  }
  const named =
    row?.name ??
    milestone.record_name ??
    (read.isSuccess ? read.data?.name : undefined);
  return {
    name: named,
    amount: milestoneAmount(row, read, locale),
    href: dealHref({ id }),
  };
}

/** Each kind's words: the win line's outcome, and the recap's kind. */
const WORDS = {
  advanced: { outcome: "daily.win.advanced", kind: "daily.moved.advanced" },
  won: { outcome: "daily.win.won", kind: "daily.moved.won" },
  qualified: { outcome: "daily.win.qualified", kind: "daily.moved.qualified" },
} as const;

type Known = Milestone & { words: (typeof WORDS)[keyof typeof WORDS] };

/** A kind this build has no words for is left out rather than named as another. */
const withWords = (milestone: Milestone): Known[] => {
  const words = valueFor(WORDS, milestone.kind, undefined);
  return words ? [{ ...milestone, words }] : [];
};

/** The milestone as one sentence, its outcome set apart. */
function headline(milestone: Known, name: string | undefined, t: Translator) {
  const outcome = t(milestone.words.outcome);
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
export function DailyWin({
  data,
  reads,
}: Readonly<{ data: HomeDeals | undefined; reads: boolean }>) {
  const [kept, keep] = useKept();
  const [previousVisit] = useState(kept);
  const stories = newestFirst(data?.progress ?? []);
  const win = stories.find((story) => story.kind === "won");
  const shown =
    win && !previousVisit[win.event_id] && kept[win.event_id] !== "closed"
      ? win
      : stories[0];
  if (!shown || kept[shown.event_id] === "closed") return null;
  return (
    <WinStrip
      key={shown.event_id}
      milestone={shown}
      data={data}
      reads={reads}
      state={kept[shown.event_id]}
      onFold={(folded) => keep(shown.event_id, folded ? "folded" : "seen")}
      onClose={() => keep(shown.event_id, "closed")}
    />
  );
}

function WinStrip({
  milestone,
  data,
  reads,
  state,
  onFold,
  onClose,
}: Readonly<{
  milestone: Known;
  data: HomeDeals | undefined;
  reads: boolean;
  state: Kept | undefined;
  onFold: (folded: boolean) => void;
  onClose: () => void;
}>) {
  const t = useT();
  const folded = state === "folded";
  // Read once at mount: the first showing enters, every later one is still.
  const [entering] = useState(state === undefined);
  const id = milestone.event_id;
  useEffect(() => markSeen(id), [id]);
  const { locale } = useLocale();
  const zone = useViewerZone();
  const record = useMilestoneRecord(milestone, data, reads);
  const said = headline(milestone, record.name, t);
  const when = formatDayMonth(milestone.occurred_at, locale, zone);
  return (
    <section
      className="daily-win"
      data-folded={folded || undefined}
      data-enter={entering || undefined}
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

// A sent file is work the reader completed. It says nothing about a buyer's response.
function sentFiles(data: HomeDeals | undefined, locale: Locale, zone: string) {
  if (!data) return [];
  const now = Date.parse(data.as_of);
  const sent = new Map<
    string,
    { age: number; date: string; subject: string; recipient: string }
  >();
  for (const item of data.other_work ?? []) {
    const mail = item.email_summary;
    if (
      item.source !== "awaiting_reply" ||
      mail?.direction !== "outbound" ||
      mail.activity_id !== item.id ||
      !item.actions.includes("open") ||
      !item.because?.some((reason) => reason.kind === "you_wrote_last") ||
      attachmentCount(mail) < 1 ||
      !mail.subject?.trim() ||
      !mail.occurred_at
    )
      continue;
    const age = now - Date.parse(mail.occurred_at);
    if (age >= 0 && age < 14 * 86400000) {
      sent.set(item.id, {
        age,
        date: activityDay(
          mail.occurred_at,
          mail.occurred_precision,
          locale,
          zone,
          formatDayMonth,
        ),
        subject: mail.subject,
        recipient: mail.counterparty ?? "",
      });
    }
  }
  return [...sent].sort(([, a], [, b]) => a.age - b.age);
}

/** The look back beside the deals: the newest milestones, each linked to its record. */
export function DailyMoved({
  data,
  reads,
}: Readonly<{ data: HomeDeals | undefined; reads: boolean }>) {
  const t = useT();
  const recent = newestFirst(data?.progress ?? []).slice(0, MOVED_ROWS);
  const titleId = useId();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const files = sentFiles(data, locale, zone).slice(
    0,
    MOVED_ROWS - recent.length,
  );
  if (!recent.length && !files.length) return null;
  return (
    <section className="daily-moved" aria-labelledby={titleId}>
      <p className="daily-moved-eyebrow">
        {t(files.length ? "daily.moved.work" : "daily.moved.eyebrow")}
      </p>
      <Heading
        size="medium"
        as="h3"
        id={titleId}
        className="daily-moved-title t-editorial"
      >
        {t("daily.moved.title")}
      </Heading>
      <ul>
        {recent.map((milestone) => (
          <MovedRow
            key={milestone.event_id}
            milestone={milestone}
            data={data}
            reads={reads}
          />
        ))}
        {files.map(([id, file]) => (
          <li key={id}>
            <p className="daily-moved-when t-num">
              {[file.date, file.recipient].filter(Boolean).join(" · ")}
            </p>
            <p className="daily-moved-line">
              <EmailReference subject={file.subject} />
              <span className="daily-moved-kind">{t("daily.moved.sent")}</span>
            </p>
            <AppLink className="daily-arrow-link" href={waitingMessageHref(id)}>
              {t("daily.moved.mail")}
              <ArrowRight aria-hidden="true" />
            </AppLink>
          </li>
        ))}
      </ul>
    </section>
  );
}

function MovedRow({
  milestone,
  data,
  reads,
}: Readonly<{
  milestone: Known;
  data: HomeDeals | undefined;
  reads: boolean;
}>) {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const record = useMilestoneRecord(milestone, data, reads);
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
        <span className="daily-moved-kind">{t(milestone.words.kind)}</span>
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
