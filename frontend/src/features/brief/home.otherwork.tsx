// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { Flag } from "lucide-react";
import { useEffect, useRef, useState } from "react";
import type { components } from "../../api/schema";
import { AppLink } from "../../design-system/applink";
import { Button } from "../../design-system/atoms";
import { Panel } from "../../design-system/panel";
import { SurfaceState } from "../../design-system/surfacestate";
import { formatNumber } from "../../format/format";
import { useNow } from "../../format/now";
import { useLocale, usePlural, useT } from "../../i18n";
import type { MessageKey } from "../../i18n/en";
import { approvalHref } from "../../lib/approvalhref";
import { useCompanyZone } from "../../lib/companyzone";
import { navigate } from "../../lib/router";
import { useViewerZone } from "../../lib/viewerzone";
import { itemTitle } from "../../lib/worklistcopy";
import { whenText } from "../../lib/worklistcopyreasons";
import { worklistLaneTarget } from "../../lib/worklistrouting";
import { usePutDown } from "../worklist/worklist.dispositions";
import { useSectionView } from "./home.currency";
import { HomeRow } from "./home.row";

type WorklistItem = components["schemas"]["WorklistItem"];

const KIND_WORD: Partial<Record<WorklistItem["source"], MessageKey>> = {
  task: "home.kind.task",
  approval: "home.kind.decision",
  meeting: "home.kind.meeting",
  meeting_outcome: "home.kind.meeting",
  meeting_follow_up: "home.kind.meeting",
};

const kindOf = (item: WorklistItem): MessageKey =>
  KIND_WORD[item.source] ?? "home.kind.other";

/** Dismiss is the Worklist's "not mine": it leaves this list and no other. */
const DISMISS = "not_mine";

/**
 * When the row comes due, in the Worklist's own words for its kind of time.
 */
function useWhen(): (item: WorklistItem, now: number) => string | undefined {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const companyZone = useCompanyZone();
  return (item, now) =>
    whenText(item, t, locale, zone, companyZone, new Date(now)) ?? undefined;
}

/**
 * The five things a row of Other work can do. Open and Review leave the row
 * where it is: one opens the item, the other opens the decision. Done, Snooze
 * and Dismiss are the Worklist's own write (usePutDown), so Home shares its
 * one-write-at-a-time lock, its refusal texts, its receipts with Undo and its
 * Done for each source. The write takes the row off Home's cached read.
 */
function OtherRow({
  item,
  onOpen,
  onHold,
}: Readonly<{
  item: WorklistItem;
  onOpen: (item: WorklistItem) => void;
  /** Keeps this row mounted while its write is out, so its receipt can show. */
  onHold: (item: WorklistItem, held: boolean) => void;
}>) {
  const t = useT();
  const { locale } = useLocale();
  const now = useNow(60_000);
  const write = usePutDown(item);
  const due = useWhen()(item, now);
  const title = itemTitle(item, t, locale);
  const { offered, put, writing } = write;
  const busy = writing !== undefined;
  // Released when the write answers, so only its flip to idle counts.
  const latest = useRef({ item, onHold });
  latest.current = { item, onHold };
  useEffect(() => {
    if (!busy) latest.current.onHold(latest.current.item, false);
  }, [busy]);
  const press = (...args: Parameters<typeof put>) => {
    onHold(item, true);
    put(...args);
  };
  const named = (verb: string) => t("home.row.verbFor", { verb, title });
  const decides = item.source === "approval" && item.actions.includes("decide");
  const completes = item.source === "task" && offered.includes("handled");
  const action = decides ? (
    <AppLink
      className="btn btn-primary"
      href={approvalHref(item.id)}
      aria-label={named(t("home.other.review"))}
    >
      {t("home.other.review")}
    </AppLink>
  ) : completes ? (
    <Button
      variant="primary"
      pending={writing?.disposition === "handled"}
      aria-label={named(t("home.other.done"))}
      onClick={() => press("handled")}
    >
      {t("home.other.done")}
    </Button>
  ) : (
    <Button
      variant="primary"
      aria-label={named(t("home.other.open"))}
      onClick={() => onOpen(item)}
    >
      {t("home.other.open")}
    </Button>
  );
  return (
    <HomeRow
      mark="other"
      title={title}
      onTitle={() => onOpen(item)}
      context={t(kindOf(item))}
      sentence={item.detail ?? item.why?.text}
      due={due}
      urgent={item.overdue}
      action={action}
      aside={
        <>
          {offered.includes("snooze") && (
            <button
              type="button"
              className="link-button"
              disabled={busy}
              aria-label={named(t("home.other.snooze"))}
              onClick={() => press("snooze")}
            >
              {t("home.other.snooze")}
            </button>
          )}
          {offered.includes(DISMISS) && (
            <button
              type="button"
              className="link-button"
              disabled={busy}
              aria-label={named(t("home.other.dismiss"))}
              onClick={() => press(DISMISS)}
            >
              {t("home.other.dismiss")}
            </button>
          )}
        </>
      }
    />
  );
}

/**
 * Items due today or earlier, or with no date at all, are rows: the server's
 * `due_group` decides, the same one that counts them. Anything else is later.
 */
function dueToday(item: WorklistItem): boolean {
  if (!item.due_at) return true;
  return item.due_group === "overdue" || item.due_group === "today";
}

const rowKey = (item: WorklistItem) => `${item.source}:${item.id}`;

/**
 * The rows, and with them those whose write is still out and which the read no
 * longer lists. A row whose write has not answered stays mounted, because the
 * receipt and the Undo belong to the press that is still waiting.
 */
function withHeld(
  rows: readonly WorklistItem[],
  held: ReadonlyMap<string, Readonly<{ item: WorklistItem; at: number }>>,
): WorklistItem[] {
  const shown = [...rows];
  const here = new Set(rows.map(rowKey));
  for (const [key, { item, at }] of held) {
    if (!here.has(key))
      shown.splice(Math.min(Math.max(at, 0), shown.length), 0, item);
  }
  return shown;
}

/** The row that comes due first. */
function earliest(items: readonly WorklistItem[]): WorklistItem | undefined {
  let first: WorklistItem | undefined;
  for (const item of items) {
    if (!item.due_at) continue;
    if (!first?.due_at || Date.parse(item.due_at) < Date.parse(first.due_at)) {
      first = item;
    }
  }
  return first;
}

/**
 * Other work: tasks, decisions and meetings that belong to no open deal. Those
 * due today are rows, later ones fold into one line, and system problems are
 * one line that opens the Worklist on its System view. A row the reader acts on
 * leaves Home's cached read, counts included, and returns with the next read
 * if the server still lists it.
 */
export function OtherWorkSection({
  items,
  systemIssues,
  section,
  read,
  onOpen,
}: Readonly<{
  items: readonly WorklistItem[];
  systemIssues: number;
  section: Parameters<typeof useSectionView>[0];
  read: Parameters<typeof useSectionView>[2];
  onOpen: (item: WorklistItem) => void;
}>) {
  const t = useT();
  const plural = usePlural();
  const { locale } = useLocale();
  const now = useNow(60_000);
  const when = useWhen();
  const [held, setHeld] = useState<
    ReadonlyMap<string, Readonly<{ item: WorklistItem; at: number }>>
  >(new Map());
  const today = items.filter(dueToday);
  const rows = withHeld(today, held);
  const later = items.filter((item) => !dueToday(item));
  const next = earliest(later);
  const view = useSectionView(section, today.length, read);
  const hold = (item: WorklistItem, on: boolean) =>
    setHeld((was) => {
      const key = rowKey(item);
      if (on === was.has(key)) return was;
      const next = new Map(was);
      if (on)
        next.set(key, { item, at: today.findIndex((i) => rowKey(i) === key) });
      else next.delete(key);
      return next;
    });
  return (
    <Panel
      title={t("home.other.title")}
      titleAction={
        <span className="t-caption home-section-meta">
          {plural("home.other.meta", today.length, {
            count: formatNumber(today.length, locale),
          })}
        </span>
      }
    >
      <SurfaceState
        state={view.state}
        emptyLabel={view.emptyLabel}
        loadingLabel={t("home.other.title")}
        detail={view.detail}
      >
        {rows.map((item) => (
          <OtherRow
            key={rowKey(item)}
            item={item}
            onOpen={onOpen}
            onHold={hold}
          />
        ))}
      </SurfaceState>
      {later.length > 0 && next && (
        <p className="home-foot">
          {plural("home.other.later", later.length, {
            count: formatNumber(later.length, locale),
            when: when(next, now) ?? "",
          })}
        </p>
      )}
      {systemIssues > 0 && (
        <div className="home-foot">
          <Flag size={14} aria-hidden="true" />
          <span>
            {plural("home.other.system", systemIssues, {
              count: formatNumber(systemIssues, locale),
            })}
          </span>
          <button
            type="button"
            className="link-button"
            onClick={() => {
              const target = worklistLaneTarget("system");
              navigate(target.route, target.params);
            }}
          >
            {t("home.other.showSystem")}
          </button>
        </div>
      )}
    </Panel>
  );
}
