// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { ReactNode } from "react";
import { Button } from "../../design-system/atoms";
import { Heading } from "../../design-system/heading";
import { ArrowLeft } from "../../design-system/icons";
import { ProgressBar } from "../../design-system/progressbar";
import { formatNumber } from "../../format/format";
import { useLocale, usePlural, useT } from "../../i18n";
import { replaceDial } from "../../lib/urlstate";
import type { Round } from "./daily.round";
import type { QueueEntry } from "./home.queue";
import { entryTitle } from "./home.queuelist";

/** The tabs a Daily drawer lists rows in, Today aside. */
export type DailyListView =
  | "focus"
  | "deals"
  | "leads"
  | "decisions"
  | "waiting";

/**
 * The Focus list's head: how much of the round is left, as a count and a
 * line. Both count the rows the round began with, so a finished row moves the
 * line and no other row takes its place.
 */
export function DailyRoundHead({ round }: Readonly<{ round: Round }>) {
  const t = useT();
  const plural = usePlural();
  const { locale } = useLocale();
  const left = round.rows.length;
  const words = plural("daily.round.left", left, {
    count: formatNumber(left, locale),
  });
  return (
    <div className="daily-round-head">
      <p className="daily-round-line">
        <span>{t("daily.round.title")}</span>
        <span className="t-num">
          {round.cleared === null ? t("state.partial") : words}
        </span>
      </p>
      {round.total > 0 && round.cleared !== null && (
        <ProgressBar
          fraction={round.cleared / round.total}
          label={t("daily.round.title")}
          valueText={t("daily.round.cleared", {
            cleared: formatNumber(round.cleared, locale),
            total: formatNumber(round.total, locale),
          })}
        />
      )}
      <p className="t-caption">{t("daily.round.caption")}</p>
    </div>
  );
}

/**
 * The panel when the row it showed left the queue: done here, handed on or
 * removed elsewhere. It names the row and waits; the next row is the reader's
 * press, never a silent swap to someone else.
 */
export function DailyLeftPane({
  entry,
  next,
  onNext,
  onBack,
}: Readonly<{
  entry: QueueEntry | undefined;
  next: QueueEntry | undefined;
  onNext: (next: QueueEntry) => void;
  onBack: () => void;
}>) {
  const t = useT();
  const { locale } = useLocale();
  return (
    <section className="daily-drawer-note" aria-live="polite">
      <Heading size="medium" as="h2" tabIndex={-1}>
        {t("daily.drawer.left.title")}
      </Heading>
      <p className="t-body">
        {entry
          ? t("daily.drawer.left.named", {
              title: entryTitle(entry, t, locale),
            })
          : t("daily.drawer.left.unnamed")}
      </p>
      <div className="daily-drawer-note-go">
        {next && (
          <Button variant="primary" onClick={() => onNext(next)}>
            {t("daily.drawer.left.next", {
              title: entryTitle(next, t, locale),
            })}
          </Button>
        )}
        <Button variant="ghost" onClick={onBack}>
          <ArrowLeft aria-hidden="true" />
          {t("daily.drawer.left.back")}
        </Button>
      </div>
    </section>
  );
}

const EMPTY = {
  deals: "daily.drawer.empty.deals",
  leads: "daily.drawer.empty.leads",
  decisions: "daily.drawer.empty.decisions",
  waiting: "daily.drawer.empty.waiting",
} as const;

// An empty tab says nothing about the other tabs. The reader starts each round.

export function DailyEmptyTab({
  view,
  round,
  nextRound,
  today,
  onStartRound,
  onToday,
}: Readonly<{
  view: DailyListView;
  round: Round;
  /** How many rows a new round would begin with. */
  nextRound: number;
  /** How many rows Today lists. */
  today: number;
  onStartRound: () => void;
  onToday: () => void;
}>) {
  const t = useT();
  const plural = usePlural();
  const { locale } = useLocale();
  const finished =
    view === "focus" &&
    round.begun &&
    round.total > 0 &&
    round.cleared === round.total;
  return (
    <section className="daily-drawer-note">
      <Heading size="medium" as="h2" tabIndex={-1}>
        {view === "focus" && round.cleared === null
          ? t("state.partial")
          : finished
            ? t("daily.round.done")
            : t(view === "focus" ? "daily.drawer.empty.focus" : EMPTY[view])}
      </Heading>
      {finished && (
        <p className="t-body">
          {t("daily.round.doneBody", {
            cleared: formatNumber(round.total, locale),
            total: formatNumber(round.total, locale),
          })}
        </p>
      )}
      <div className="daily-drawer-note-go">
        {finished && nextRound > 0 && (
          <Button variant="primary" onClick={onStartRound}>
            {plural("daily.round.next", nextRound, {
              count: formatNumber(nextRound, locale),
            })}
          </Button>
        )}
        {today > 0 && (
          <Button variant="ghost" onClick={onToday}>
            {plural("daily.drawer.empty.today", today, {
              count: formatNumber(today, locale),
            })}
          </Button>
        )}
      </div>
    </section>
  );
}

/** One row: leave this item for later, how much is left, and the full list. */
export function DrawerFoot({
  count,
  onLeave,
  skip,
}: Readonly<{ count: number; onLeave: () => void; skip?: ReactNode }>) {
  const t = useT();
  const plural = usePlural();
  const { locale } = useLocale();
  return (
    <div className="home-drawer-foot">
      {skip}
      <span className="t-caption">
        {plural("home.drawer.left", count, {
          count: formatNumber(count, locale),
        })}
      </span>
      <button
        type="button"
        className="link-button"
        onClick={() => {
          onLeave();
          replaceDial("queue_scope", "mine");
        }}
      >
        {t("home.drawer.fullWorklist")}
      </button>
    </div>
  );
}
