// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { Flag } from "lucide-react";
import { useState } from "react";
import type { components } from "../../api/schema";
import { AppLink } from "../../design-system/applink";
import { Button } from "../../design-system/atoms";
import { Panel } from "../../design-system/panel";
import { SurfaceState } from "../../design-system/surfacestate";
import { useToast } from "../../design-system/toast";
import { activityDay, formatActivityWhen } from "../../format/activitywhen";
import { calendarDay } from "../../format/calendarday";
import { formatDueCompact, formatNumber } from "../../format/format";
import { useNow } from "../../format/now";
import type { Locale } from "../../i18n";
import { useLocale, usePlural, useT } from "../../i18n";
import type { MessageKey } from "../../i18n/en";
import { approvalHref } from "../../lib/approvalhref";
import { navigate } from "../../lib/router";
import { calendarSnooze } from "../../lib/snoozetime";
import { useViewerZone } from "../../lib/viewerzone";
import { itemTitle } from "../../lib/worklistcopy";
import { useMarkRowsDone } from "../../lib/worklistdone";
import { worklistLaneTarget } from "../../lib/worklistrouting";
import {
  useClearDisposition,
  useSetDisposition,
} from "../../lib/worklistwrites";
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

/** One snooze lasts a working day, as the Worklist's own default does. */
const SNOOZE_DAYS = 1;

/** Dismiss is the Worklist's "not mine": it leaves this list and no other. */
const DISMISS = "not_mine";

type Effect = "dismiss" | "snooze" | "complete";

const RECEIPT: Record<Effect, MessageKey> = {
  dismiss: "home.receipt.dismissed",
  snooze: "home.receipt.snoozed",
  complete: "home.receipt.completed",
};

/**
 * The five things a row of Other work can do, each with its own result. Open
 * and Review leave the row where it is: one opens the item, the other opens the
 * decision. Dismiss, snooze and complete are the Worklist's own writes, and
 * each says what it did, with Undo. Only complete finishes the item.
 */
function useEffects(item: WorklistItem, onGone: (gone: boolean) => void) {
  const t = useT();
  const zone = useViewerZone();
  const toast = useToast();
  const set = useSetDisposition();
  const clear = useClearDisposition();
  const done = useMarkRowsDone();
  const title = itemTitle(item, t, useLocale().locale);
  const receipt = (effect: Effect, undo: () => void) => {
    onGone(true);
    toast.show(t(RECEIPT[effect], { title }), {
      action: { kind: "undo", label: t("home.receipt.undo"), onAct: undo },
    });
  };
  const failed = () => {
    onGone(false);
    toast.show(t("home.receipt.failed"), { tone: "danger" });
  };
  const back = () => {
    onGone(false);
    clear.mutate({ activityId: item.id, scope: "mine" }, { onError: failed });
  };
  const write = (effect: "dismiss" | "snooze") =>
    set.mutate(
      {
        activityId: item.id,
        source: item.source,
        disposition: effect === "dismiss" ? DISMISS : "snooze",
        ...(effect === "snooze"
          ? {
              reopenOn: "time" as const,
              ...calendarSnooze(Date.now(), SNOOZE_DAYS, zone),
            }
          : {}),
      },
      { onSuccess: () => receipt(effect, back), onError: failed },
    );
  const row = { source: item.source, row_id: item.id };
  return {
    dismiss: () => write("dismiss"),
    snooze: () => write("snooze"),
    complete: () =>
      done.mutate(
        { rows: [row] },
        {
          onSuccess: () =>
            receipt("complete", () => {
              onGone(false);
              done.mutate({ rows: [row], reopen: true }, { onError: failed });
            }),
          onError: failed,
        },
      ),
    pending: set.isPending || done.isPending,
  };
}

function OtherRow({
  item,
  gone,
  onGone,
  onOpen,
}: Readonly<{
  item: WorklistItem;
  gone: boolean;
  onGone: (gone: boolean) => void;
  onOpen: (item: WorklistItem) => void;
}>) {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const now = useNow(60_000);
  const effects = useEffects(item, onGone);
  if (gone) return null;
  const offered = item.dispositions ?? [];
  const decides = item.source === "approval" && item.actions.includes("decide");
  const completes = item.source === "task" && offered.includes("handled");
  const due = dueText(item, locale, zone, now);
  const action = decides ? (
    <AppLink className="btn btn-primary" href={approvalHref(item.id)}>
      {t("home.other.review")}
    </AppLink>
  ) : completes ? (
    <Button
      variant="primary"
      pending={effects.pending}
      onClick={effects.complete}
    >
      {t("home.other.done")}
    </Button>
  ) : (
    <Button variant="primary" onClick={() => onOpen(item)}>
      {t("home.other.open")}
    </Button>
  );
  return (
    <HomeRow
      mark="other"
      title={itemTitle(item, t, locale)}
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
              disabled={effects.pending}
              onClick={effects.snooze}
            >
              {t("home.other.snooze")}
            </button>
          )}
          {offered.includes(DISMISS) && (
            <button
              type="button"
              className="link-button"
              disabled={effects.pending}
              onClick={effects.dismiss}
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
 * Items due by the end of today, or with no date at all, are rows. The server
 * sorts each item into a due group in the installation's zone; a row that
 * arrives without one falls back to the reader's own calendar day.
 */
function dueToday(
  item: WorklistItem,
  now: number,
  locale: Locale,
  zone: string,
): boolean {
  if (item.due_group) {
    return item.due_group === "overdue" || item.due_group === "today";
  }
  if (!item.due_at) return true;
  const day = activityDay(
    item.due_at,
    item.occurred_precision,
    locale,
    zone,
    (at, _locale, read) => calendarDay(new Date(at), read),
  );
  return day <= calendarDay(new Date(now), zone);
}

/** When the row comes due, drawn by the formatter for its kind of time. */
function dueText(
  item: WorklistItem,
  locale: Locale,
  zone: string,
  now: number,
): string | undefined {
  if (!item.due_at) return undefined;
  if (item.source !== "meeting") {
    return formatDueCompact(
      item.due_at,
      item.due_has_time,
      locale,
      zone,
      undefined,
      new Date(now),
    );
  }
  return formatActivityWhen(item.due_at, item.occurred_precision, locale, zone);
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
 * one line that opens the Worklist on its System view.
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
  const zone = useViewerZone();
  const now = useNow(60_000);
  const [gone, setGone] = useState<ReadonlySet<string>>(new Set());
  const today = items.filter((item) => dueToday(item, now, locale, zone));
  const later = items.filter((item) => !dueToday(item, now, locale, zone));
  const next = earliest(later);
  const view = useSectionView(section, today.length, read);
  const mark = (id: string) => (away: boolean) =>
    setGone((was) => {
      const next = new Set(was);
      if (away) next.add(id);
      else next.delete(id);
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
        {today.map((item) => (
          <OtherRow
            key={`${item.source}:${item.id}`}
            item={item}
            gone={gone.has(item.id)}
            onGone={mark(item.id)}
            onOpen={onOpen}
          />
        ))}
      </SurfaceState>
      {later.length > 0 && next && (
        <p className="home-foot">
          {plural("home.other.later", later.length, {
            count: formatNumber(later.length, locale),
            when: dueText(next, locale, zone, now) ?? "",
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
