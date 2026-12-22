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
import { formatDayMonth } from "../../format/format.dates";
import { type Locale, type Translator, useLocale, useT } from "../../i18n";
import type { HomeDeals } from "../../lib/homedeals";
import { readStoredJson, STORAGE_KEYS, writeStored } from "../../lib/storage";
import { useViewerZone } from "../../lib/viewerzone";
import { waitingMessageHref } from "../../lib/worklistrouting";
import { DailyPlate, sceneOf } from "./daily.art";
import {
  type Known,
  type Milestone,
  milestoneAmount,
  milestoneTrail,
  milestoneWords,
  newestFirst,
  stagesOf,
} from "./daily.milestone";
import { sentFiles } from "./daily.sentfiles";
import "./daily.win.css";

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
