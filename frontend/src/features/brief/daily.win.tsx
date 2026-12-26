// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { type ReactNode, useEffect, useId, useState } from "react";
import { AppLink } from "../../design-system/applink";
import { Modal } from "../../design-system/atoms";
import {
  DrawerBody,
  DrawerFoot,
  DrawerHead,
} from "../../design-system/drawerbands";
import { EmailReference } from "../../design-system/emailreference";
import { Heading } from "../../design-system/heading";
import {
  ArrowRight,
  Check,
  ChevronDown,
  ChevronUp,
  X,
} from "../../design-system/icons";
import { Voice } from "../../design-system/voice";
import { formatMoneyWhole, formatNumber } from "../../format/format";
import { formatDayMonth } from "../../format/format.dates";
import { type Locale, type Translator, useLocale, useT } from "../../i18n";
import { recordRoute } from "../../lib/entity";
import { amountOf, dealHref } from "../../lib/homedealrow";
import type { HomeDealRow, HomeDeals } from "../../lib/homedeals";
import { valueFor } from "../../lib/labelfor";
import { routeHash } from "../../lib/router";
import { readStoredJson, STORAGE_KEYS, writeStored } from "../../lib/storage";
import { useViewerZone } from "../../lib/viewerzone";
import { usePhoneViewport } from "../../lib/viewport";
import { waitingMessageHref } from "../../lib/worklistrouting";
import { DailyPlate, sceneOf } from "./daily.art";
import { SectionHead, ShowMore } from "./daily.section";
import { sentFiles } from "./daily.sentfiles";
import "./daily.win.css";

type Milestone = NonNullable<HomeDeals["progress"]>[number];

/** What became of a milestone the paper showed: seen once, or closed. */
type Kept = "seen" | "closed";

const keptOf = (value: unknown): Record<string, Kept> | null => {
  if (typeof value !== "object" || value === null) return null;
  const kept: Record<string, Kept> = {};
  for (const [id, state] of Object.entries(value)) {
    // An older build also folded a story; it is one line now, so that is seen.
    if (state === "closed") kept[id] = state;
    else if (state === "seen" || state === "folded") kept[id] = "seen";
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

/**
 * The amount a milestone may show: the value the deal had at the milestone,
 * as the server sent it when visible. A deal still on Home shows one only
 * while its Home row permits an amount, so a masked row stays without one.
 */
export function milestoneAmount(
  milestone: Milestone,
  row: HomeDealRow | undefined,
  locale: Locale,
  recordedOnly = false,
): string | undefined {
  const permitted = row ? amountOf(row, locale) : undefined;
  if (row && permitted?.kind !== "amount") return undefined;
  if (milestone.amount_minor != null && milestone.currency) {
    return formatMoneyWhole(milestone.amount_minor, milestone.currency, locale);
  }
  // A step told in the trail keeps the amount of its own moment, or none.
  if (recordedOnly) return undefined;
  return permitted?.kind === "amount" ? permitted.text : undefined;
}

/**
 * The record a milestone is about: its name, amount and link, all from the
 * Home answer. A record the reader may not read comes without a name and is
 * named by its kind. So no milestone sends a read of its own.
 */
function milestoneRecord(
  milestone: Milestone,
  data: HomeDeals | undefined,
  locale: Locale,
) {
  const id = milestone.record_id;
  if (milestone.record_type !== "deal") {
    const lead = data?.leads.rows.find((l) => l.id === id);
    const route = recordRoute("lead", id);
    return {
      name: lead?.name ?? milestone.record_name,
      href: route ? routeHash(route) : undefined,
    };
  }
  const row = data?.deals.find((d) => d.id === id);
  return {
    name: row?.name ?? milestone.record_name,
    amount: milestoneAmount(milestone, row, locale),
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

/** The stages a deal moved between, when the server named both. */
const stagesOf = (milestone: Milestone, t: Translator) =>
  milestone.from_stage && milestone.to_stage
    ? t("daily.win.stages", {
        from: milestone.from_stage,
        to: milestone.to_stage,
      })
    : undefined;

/**
 * Every milestone the Home answer holds for this record, oldest first: what
 * happened, when, and between which stages. It is the evidence the server
 * verified and nothing more, so it never says why a step happened.
 */
export function milestoneTrail(
  milestone: Milestone,
  progress: readonly Milestone[],
): readonly Known[] {
  return progress
    .filter((step) => step.record_id === milestone.record_id)
    .flatMap(withWords)
    .sort((a, b) => Date.parse(a.occurred_at) - Date.parse(b.occurred_at));
}

/**
 * The milestone told in a side drawer: its engraving, the sentence, and every
 * verified step of the record that led there, the newest one checked.
 */
function WinStory({
  milestone,
  data,
  said,
  href,
}: Readonly<{
  milestone: Known;
  data: HomeDeals | undefined;
  said: { name: string; outcome: string };
  href: string | undefined;
}>) {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const [open, setOpen] = useState(false);
  const titleId = useId();
  const trail = milestoneTrail(milestone, data?.progress ?? []);
  const row =
    milestone.record_type === "deal"
      ? data?.deals.find((deal) => deal.id === milestone.record_id)
      : undefined;
  return (
    <>
      <button
        type="button"
        className="link-button daily-quiet-link"
        aria-haspopup="dialog"
        onClick={() => setOpen(true)}
      >
        {t("daily.win.trail")}
      </button>
      <Modal
        open={open}
        onClose={() => setOpen(false)}
        labelledBy={titleId}
        intent="drawer"
      >
        <DrawerHead
          className="daily-story-head"
          mark={
            <time className="t-num" dateTime={milestone.occurred_at}>
              {formatDayMonth(milestone.occurred_at, locale, zone)}
            </time>
          }
        >
          <Heading size="medium" id={titleId} className="modal-title">
            {t(milestone.words.kind)}
          </Heading>
        </DrawerHead>
        <DrawerBody className="daily-story">
          <DailyPlate scene={sceneOf(milestone)} />
          <div className="daily-win-title">
            <Voice kind="update">
              <em>{said.name}</em> {said.outcome}
            </Voice>
          </div>
          <p className="daily-story-title">{t("daily.win.trailTitle")}</p>
          <ol className="daily-win-trail-steps">
            {trail.map((step) => (
              <li
                key={step.event_id}
                data-latest={step === trail.at(-1) || undefined}
              >
                {step === trail.at(-1) && <Check aria-hidden="true" />}
                <span className="daily-win-trail-kind">
                  {t(step.words.kind)}
                </span>
                <time
                  className="daily-win-trail-when t-num"
                  dateTime={step.occurred_at}
                >
                  {formatDayMonth(step.occurred_at, locale, zone)}
                </time>
                <span className="daily-win-trail-detail">
                  {[stagesOf(step, t), milestoneAmount(step, row, locale, true)]
                    .filter(Boolean)
                    .join(" · ")}
                </span>
              </li>
            ))}
          </ol>
        </DrawerBody>
        {href && (
          <DrawerFoot className="daily-story-foot">
            <AppLink className="daily-arrow-link" href={href}>
              {viewWord(milestone, t)}
              <ArrowRight aria-hidden="true" />
            </AppLink>
          </DrawerFoot>
        )}
      </Modal>
    </>
  );
}

const viewWord = (milestone: Milestone, t: Translator) =>
  milestone.record_type === "deal"
    ? t("daily.win.viewDeal")
    : t("daily.win.viewLead");

/**
 * The newest verified milestone, one line between the week and the lead: a
 * small engraving, what happened, the record, its amount and day. The reader
 * closes it; nothing is drawn on a day without one.
 */
export function DailyWin({ data }: Readonly<{ data: HomeDeals | undefined }>) {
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
      entering={kept[shown.event_id] === undefined}
      onClose={() => keep(shown.event_id, "closed")}
    />
  );
}

function WinStrip({
  milestone,
  data,
  entering: first,
  onClose,
}: Readonly<{
  milestone: Known;
  data: HomeDeals | undefined;
  /** It was never shown before in this browser. */
  entering: boolean;
  onClose: () => void;
}>) {
  const t = useT();
  // Read once at mount: the first showing enters, every later one is still.
  const [entering] = useState(first);
  const id = milestone.event_id;
  useEffect(() => markSeen(id), [id]);
  const { locale } = useLocale();
  const zone = useViewerZone();
  const record = milestoneRecord(milestone, data, locale);
  const said = headline(milestone, record.name, t);
  return (
    <section
      className="daily-win"
      data-enter={entering || undefined}
      aria-label={t("daily.win.label")}
    >
      <DailyPlate scene={sceneOf(milestone)} />
      <p className="daily-win-text">
        <b className="daily-win-kind">{t(milestone.words.kind)}</b>
        <strong className="daily-win-name">{said.name}</strong>
        <span className="daily-win-proof t-num">
          {[
            record.amount,
            stagesOf(milestone, t),
            formatDayMonth(milestone.occurred_at, locale, zone),
          ]
            .filter(Boolean)
            .join(" · ")}
        </span>
      </p>
      <div className="daily-win-tools">
        {record.href && (
          <AppLink className="daily-arrow-link" href={record.href}>
            {viewWord(milestone, t)}
          </AppLink>
        )}
        <WinStory
          milestone={milestone}
          data={data}
          said={said}
          href={record.href}
        />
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

/** How many rows each column of the look back shows. */
const LAST_ROWS = 2;

type LastRow = Readonly<{
  key: string;
  /** What the row is about, and the control that opens it. */
  title: ReactNode;
  about?: string;
  when: string;
}>;

/** One column of the paper's last row: a head and a few dated lines. */
function LastColumn({
  title,
  rows,
}: Readonly<{ title: string; rows: readonly LastRow[] }>) {
  const { locale } = useLocale();
  const phone = usePhoneViewport();
  const titleId = useId();
  const listId = useId();
  const [open, setOpen] = useState(false);
  if (!rows.length) return null;
  // A phone keeps the heads and opens each on a press.
  const shown = phone
    ? open
      ? rows
      : []
    : open
      ? rows
      : rows.slice(0, LAST_ROWS);
  return (
    <section className="daily-last-column" aria-labelledby={titleId}>
      {phone ? (
        <button
          type="button"
          id={titleId}
          className="daily-fold-head daily-last-fold"
          aria-expanded={open}
          aria-controls={open ? listId : undefined}
          onClick={() => setOpen(!open)}
        >
          <span>{title}</span>{" "}
          <span className="daily-count t-num">
            {formatNumber(rows.length, locale)}
          </span>
          {open ? (
            <ChevronUp aria-hidden="true" />
          ) : (
            <ChevronDown aria-hidden="true" />
          )}
        </button>
      ) : (
        <SectionHead column id={titleId} title={title} />
      )}
      {shown.length > 0 && (
        <ul className="daily-last-rows" id={listId}>
          {shown.map((row) => (
            <li key={row.key}>
              <span className="daily-last-title">{row.title}</span>
              <span className="daily-last-when t-num">{row.when}</span>
              {row.about && (
                <span className="daily-last-about">{row.about}</span>
              )}
            </li>
          ))}
        </ul>
      )}
      {!phone && (
        <ShowMore
          hidden={rows.length - LAST_ROWS}
          open={open}
          controls={listId}
          onToggle={() => setOpen(!open)}
        />
      )}
    </section>
  );
}

/** The look back: what the reader moved forward, and what they sent that waits for an answer. */
export function DailyMoved({
  data,
}: Readonly<{ data: HomeDeals | undefined }>) {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const moved = newestFirst(data?.progress ?? []).map((milestone): LastRow => {
    const record = milestoneRecord(milestone, data, locale);
    const { name } = headline(milestone, record.name, t);
    return {
      key: milestone.event_id,
      title: record.href ? <AppLink href={record.href}>{name}</AppLink> : name,
      about: [
        t(milestone.words.kind),
        [milestone.kind === "advanced" && stagesOf(milestone, t), record.amount]
          .filter(Boolean)
          .join(" · "),
      ]
        .filter(Boolean)
        .join(": "),
      when: formatDayMonth(milestone.occurred_at, locale, zone),
    };
  });
  const sent = sentFiles(data, locale, zone).map(
    ([id, file]): LastRow => ({
      key: id,
      title: (
        <AppLink href={waitingMessageHref(id)}>
          <EmailReference subject={file.subject} />
        </AppLink>
      ),
      about: file.recipient,
      when: file.date,
    }),
  );
  return (
    <>
      <LastColumn title={t("daily.moved.title")} rows={moved} />
      <LastColumn title={t("daily.moved.awaiting")} rows={sent} />
    </>
  );
}
