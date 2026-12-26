// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { type ReactNode, useId, useState } from "react";
import type { components } from "../../api/schema";
import { ChevronDown, ChevronUp } from "../../design-system/icons";
import { SurfaceState } from "../../design-system/surfacestate";
import { formatNumber } from "../../format/format";
import { useLocale, usePlural, useT } from "../../i18n";
import { useHoldsOperatorSeat } from "../../lib/capability";
import type { HomeDeals } from "../../lib/homedeals";
import { dueToday } from "../../lib/homerows";
import { navigate } from "../../lib/router";
import { useRowWords } from "../../lib/rowwords";
import { useUrlParams } from "../../lib/urlstate";
import { worklistLaneTarget } from "../../lib/worklistrouting";
import { viewOfCategory } from "../../lib/worklistviews";
import { itemDueWhen } from "../../lib/worktime";
import { frontDeals, ownDeals } from "./daily.deals.shown";
import { SectionHead } from "./daily.section";
import { type DealTasks, displayedTask } from "./daily.tasks";
import { useSectionView } from "./home.currency";
import { DEAL_PARAM } from "./home.focuslink";
import { earliest, rowKey } from "./home.otherdue";
import { OtherRow, withHeld } from "./home.otherwork";
import { currentRows, housekeeping } from "./home.queue";

import { useHomeSectionVisible } from "./home.sections";

type WorklistItem = components["schemas"]["WorklistItem"];

type SectionRead = Parameters<typeof useSectionView>[2];

type Held = ReadonlyMap<string, Readonly<{ item: WorklistItem; at: number }>>;

const GROUPS = [
  "tasks",
  "waiting",
  "decisions",
  "outcomes",
  "cleanup",
] as const;
type Group = (typeof GROUPS)[number];

/** Which fold a row of other work sits in: a decision, a reply the reader waits for, or a task. */
function groupOf(item: WorklistItem): Group {
  const group = housekeeping(item);
  if (group) return group;
  if (viewOfCategory(item.category) === "decisions") return "decisions";
  if (item.source === "awaiting_reply") return "waiting";
  return "tasks";
}

/** One fold: its name and count on a line that opens it, the rows under it. */
function OtherFold({
  group,
  open,
  onToggle,
  rows,
  onHold,
}: Readonly<{
  group: Group;
  open: boolean;
  onToggle: () => void;
  rows: readonly WorklistItem[];
  onHold: (item: WorklistItem, held: boolean) => void;
}>) {
  const t = useT();
  const { locale } = useLocale();
  const listId = useId();
  return (
    <li className="daily-fold">
      <button
        type="button"
        className="daily-fold-head"
        aria-expanded={open}
        aria-controls={listId}
        onClick={onToggle}
      >
        <span>{t(`daily.other.${group}`)}</span>{" "}
        <span className="daily-count t-num">
          {formatNumber(rows.length, locale)}
        </span>
        {open ? (
          <ChevronUp aria-hidden="true" />
        ) : (
          <ChevronDown aria-hidden="true" />
        )}
      </button>
      {open && (
        <div className="daily-fold-body" id={listId}>
          {rows.map((item) => (
            <OtherRow key={rowKey(item)} item={item} onHold={onHold} />
          ))}
        </div>
      )}
    </li>
  );
}

/** The groups that hold work today, each behind its own fold. */
function OtherFolds({
  rows,
  expanded,
  onToggle,
  onHold,
}: Readonly<{
  rows: readonly WorklistItem[];
  expanded: Partial<Record<Group, boolean>>;
  onToggle: (group: Group) => void;
  onHold: (item: WorklistItem, held: boolean) => void;
}>) {
  return (
    <ul className="daily-folds">
      {GROUPS.map((group) => {
        const inGroup = rows.filter((item) => groupOf(item) === group);
        return inGroup.length > 0 ? (
          <OtherFold
            key={group}
            group={group}
            open={expanded[group] ?? false}
            onToggle={() => onToggle(group)}
            rows={inGroup}
            onHold={onHold}
          />
        ) : null;
      })}
    </ul>
  );
}

/** What is due after today, and the way to what a system could not finish. */
function LaterAndIssues({
  later,
  issues,
}: Readonly<{ later: readonly WorklistItem[]; issues: number }>) {
  const t = useT();
  const plural = usePlural();
  const { locale } = useLocale();
  const words = useRowWords();
  const next = earliest(later);
  return (
    <>
      {next && (
        <p className="daily-foot">
          {plural("home.other.later", later.length, {
            count: formatNumber(later.length, locale),
            when: itemDueWhen(next, words),
          })}
        </p>
      )}
      {issues > 0 && (
        <p className="daily-foot">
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
        </p>
      )}
    </>
  );
}

/**
 * The paper's last row. `beside` stands before it: what the reader moved
 * forward and what they sent. An open fold takes the paper's width, so its rows
 * have room for their verbs.
 *
 * Other work: what is due today and belongs to no deal on the page, folded
 * into tasks, decisions and replies the reader waits for. Each fold opens to
 * the same rows, with the same verbs, as the classic Home.
 */
export function DailyOther({
  tasks,
  featured,
  data,
  read,
  beside,
}: Readonly<{
  data: HomeDeals | undefined;
  read: SectionRead;
  beside?: ReactNode;
  tasks?: DealTasks;
  featured?: ReadonlySet<string>;
}>) {
  const t = useT();
  const titleId = useId();
  // Undo can bring back the last row after its fold has left the page.
  const [expanded, setExpanded] = useState<Partial<Record<Group, boolean>>>({});
  const [held, setHeld] = useState<Held>(new Map());
  const [params] = useUrlParams();
  const queueVisible = useHomeSectionVisible("work_queue");
  const pipelineVisible = useHomeSectionVisible("pipeline");
  const shown = frontDeals(
    pipelineVisible ? ownDeals(data?.deals ?? []) : [],
    params.get(DEAL_PARAM) ?? undefined,
  );
  const covered = new Set(shown.map((row) => displayedTask(row, tasks)));
  const items = currentRows(data?.other_work ?? []);
  const today = items.filter(
    (item) =>
      dueToday(item) &&
      !(
        item.source === "task" &&
        !item.batch &&
        (covered.has(item.id) || (queueVisible && featured?.has(item.id)))
      ),
  );
  const rows = withHeld(today, held);
  const later = items.filter((item) => !dueToday(item));
  const issues = useHoldsOperatorSeat() ? (data?.counts.system_issues ?? 0) : 0;
  const view = useSectionView(data?.sections.other_work, rows.length, read);
  const hold = (item: WorklistItem, on: boolean) =>
    setHeld((was) => {
      const key = rowKey(item);
      if (on === was.has(key)) return was;
      const changed = new Map(was);
      if (on)
        changed.set(key, {
          item,
          at: today.findIndex((i) => rowKey(i) === key),
        });
      else changed.delete(key);
      return changed;
    });
  // Only an answered, empty read may leave the section out; a failed or
  // partial one says so where the rows would be.
  const nothing = rows.length === 0 && later.length === 0 && issues === 0;
  if (!data) return null;
  if (nothing && view.answered)
    return beside && <div className="daily-last">{beside}</div>;
  const systemOnly = !rows.length && !later.length && view.answered;
  const open = GROUPS.some((group) => expanded[group]);
  return (
    <div className="daily-last">
      {beside}
      <section
        className="daily-last-column"
        data-wide={open || undefined}
        id="home-other"
        aria-labelledby={systemOnly ? undefined : titleId}
      >
        {!systemOnly && (
          <>
            <SectionHead column id={titleId} title={t("daily.other.title")} />
            <SurfaceState
              state={view.state}
              emptyLabel={view.emptyLabel}
              loadingLabel={t("daily.other.title")}
              detail={view.detail}
            >
              <OtherFolds
                rows={rows}
                expanded={expanded}
                onToggle={(group) =>
                  setExpanded((previous) => ({
                    ...previous,
                    [group]: !previous[group],
                  }))
                }
                onHold={hold}
              />
            </SurfaceState>
          </>
        )}
        <LaterAndIssues later={later} issues={issues} />
      </section>
    </div>
  );
}
