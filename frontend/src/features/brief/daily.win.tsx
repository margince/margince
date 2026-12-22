// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { ArrowRight, Check, Minus, X } from "lucide-react";
import { useEffect, useId, useState } from "react";
import { AppLink } from "../../design-system/applink";
import { Modal } from "../../design-system/atoms";
import {
  DrawerBody,
  DrawerFoot,
  DrawerHead,
} from "../../design-system/drawerbands";
import { EmailReference } from "../../design-system/emailreference";
import { Heading } from "../../design-system/heading";
import { formatMoneyWhole } from "../../format/format";
import { formatDayMonth } from "../../format/format.dates";
import { type Locale, type Translator, useLocale, useT } from "../../i18n";
import { recordRoute } from "../../lib/entity";
import { amountOf, dealHref } from "../../lib/homedealrow";
import type { HomeDealRow, HomeDeals } from "../../lib/homedeals";
import { valueFor } from "../../lib/labelfor";
import { routeHash } from "../../lib/router";
import { readStoredJson, STORAGE_KEYS, writeStored } from "../../lib/storage";
import { useViewerZone } from "../../lib/viewerzone";
import { waitingMessageHref } from "../../lib/worklistrouting";
import { DailyPlate, sceneOf } from "./daily.art";
import { sentFiles } from "./daily.sentfiles";
import "./daily.win.css";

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

/** A milestone in words: its record, what became of it, and the facts beside it. */
export function milestoneWords(
  milestone: Known,
  data: HomeDeals | undefined,
  {
    t,
    locale,
    zone,
  }: Readonly<{ t: Translator; locale: Locale; zone: string }>,
) {
  const record = milestoneRecord(milestone, data, locale);
  const stages = stagesOf(milestone, t);
  const kind = t(milestone.words.kind);
  return {
    ...headline(milestone, record.name, t),
    href: record.href,
    amount: record.amount,
    when: formatDayMonth(milestone.occurred_at, locale, zone),
    stages,
    step: milestone.kind === "advanced" ? (stages ?? kind) : kind,
  };
}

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
        className="link-button daily-arrow-link"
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
          <p className="daily-win-title t-voice-headline" data-voice>
            <em>{said.name}</em> {said.outcome}
          </p>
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

/** The milestone a printed front page carries: the newest win, else the newest step, unless the reader closed it. */
export function printedMilestone(data: HomeDeals): Known | undefined {
  const kept = readStoredJson(STORAGE_KEYS.dailyMilestones, keptOf) ?? {};
  const open = newestFirst(data.progress ?? []).filter(
    (story) => kept[story.event_id] !== "closed",
  );
  return open.find((story) => story.kind === "won") ?? open[0];
}

/**
 * The newest verified milestone, between the week and the lead: a small
 * engraving, the sentence, its date. The reader folds it to one line or closes
 * it; nothing is drawn on a day without one.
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
      state={kept[shown.event_id]}
      onFold={(folded) => keep(shown.event_id, folded ? "folded" : "seen")}
      onClose={() => keep(shown.event_id, "closed")}
    />
  );
}

function WinStrip({
  milestone,
  data,
  state,
  onFold,
  onClose,
}: Readonly<{
  milestone: Known;
  data: HomeDeals | undefined;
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
  const said = milestoneWords(milestone, data, { t, locale, zone });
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
          <em>{said.name}</em> {said.outcome}
        </p>
        {!folded && (
          <p className="daily-win-proof">
            {[said.when, said.stages, said.amount].filter(Boolean).join(" · ")}
            <WinStory
              milestone={milestone}
              data={data}
              said={said}
              href={said.href}
            />
            {said.href && (
              <AppLink className="daily-arrow-link" href={said.href}>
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

/** What the look back holds: the newest milestones, or the files sent when there are none. */
export function recentWork(
  data: HomeDeals | undefined,
  locale: Locale,
  zone: string,
) {
  const recent = newestFirst(data?.progress ?? []).slice(0, MOVED_ROWS);
  const files = recent.length
    ? []
    : sentFiles(data, locale, zone).slice(0, MOVED_ROWS);
  return { recent, files };
}

/** The look back beside the deals: the newest milestones, each linked to its record. */
export function DailyMoved({
  data,
}: Readonly<{ data: HomeDeals | undefined }>) {
  const t = useT();
  const titleId = useId();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const { recent, files } = recentWork(data, locale, zone);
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
        {t(files.length ? "daily.moved.awaiting" : "daily.moved.title")}
      </Heading>
      <ul>
        {recent.map((milestone) => (
          <MovedRow
            key={milestone.event_id}
            milestone={milestone}
            data={data}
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
}: Readonly<{
  milestone: Known;
  data: HomeDeals | undefined;
}>) {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const said = milestoneWords(milestone, data, { t, locale, zone });
  return (
    <li>
      <p className="daily-moved-when t-num">
        {[said.when, said.amount].filter(Boolean).join(" · ")}
      </p>
      <p className="daily-moved-line">
        <b>{said.name}</b>
        <span className="daily-moved-kind">{said.step}</span>
      </p>
      {said.href && (
        <AppLink className="daily-arrow-link" href={said.href}>
          {viewWord(milestone, t)}
          <ArrowRight aria-hidden="true" />
        </AppLink>
      )}
    </li>
  );
}
