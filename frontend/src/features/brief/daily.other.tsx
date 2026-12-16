// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { ArrowRight, Flag, Minus, Plus } from "lucide-react";
import { useId, useState } from "react";
import type { components } from "../../api/schema";
import { formatNumber } from "../../format/format";
import { useNow } from "../../format/now";
import { useLocale, usePlural, useT } from "../../i18n";
import type { HomeDeals } from "../../lib/homedeals";
import { dueToday } from "../../lib/homerows";
import { navigate } from "../../lib/router";
import { worklistLaneTarget } from "../../lib/worklistrouting";
import { viewOfCategory } from "../../lib/worklistviews";
import { openQueue } from "./brief.queue";
import { SectionHead } from "./daily.deals";
import { earliest, rowKey, useWhen } from "./home.otherdue";
import { OtherRow, withHeld } from "./home.otherwork";
import { HOME_OTHER_ID } from "./home.top";

type WorklistItem = components["schemas"]["WorklistItem"];

type Held = ReadonlyMap<string, Readonly<{ item: WorklistItem; at: number }>>;

const GROUPS = ["tasks", "decisions", "waiting"] as const;
type Group = (typeof GROUPS)[number];

/** Which fold a row of other work sits in: a decision, a reply the reader waits for, or a task. */
function groupOf(item: WorklistItem): Group {
  if (viewOfCategory(item.category) === "decisions") return "decisions";
  if (item.source === "awaiting_reply") return "waiting";
  return "tasks";
}

/** One fold: its name and count on a line that opens it, the rows under it. */
function OtherFold({
  group,
  rows,
  onHold,
}: Readonly<{
  group: Group;
  rows: readonly WorklistItem[];
  onHold: (item: WorklistItem, held: boolean) => void;
}>) {
  const t = useT();
  const { locale } = useLocale();
  const [open, setOpen] = useState(false);
  const listId = useId();
  return (
    <li className="daily-fold">
      <button
        type="button"
        className="daily-fold-head"
        aria-expanded={open}
        aria-controls={listId}
        onClick={() => setOpen(!open)}
      >
        <span>
          {t(`daily.other.${group}`)}
          <span className="daily-count t-num">
            {formatNumber(rows.length, locale)}
          </span>
        </span>
        {open ? <Minus aria-hidden="true" /> : <Plus aria-hidden="true" />}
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

/**
 * Other work: what is due today and belongs to no deal on the page, folded
 * into tasks, decisions and replies the reader waits for. Each fold opens to
 * the same rows, with the same verbs, as the classic Home.
 */
export function DailyOther({
  data,
}: Readonly<{ data: HomeDeals | undefined }>) {
  const t = useT();
  const plural = usePlural();
  const { locale } = useLocale();
  const now = useNow(60_000);
  const when = useWhen();
  const titleId = useId();
  const [held, setHeld] = useState<Held>(new Map());
  const items = data?.other_work ?? [];
  const today = items.filter(dueToday);
  const rows = withHeld(today, held);
  const later = items.filter((item) => !dueToday(item));
  const next = earliest(later);
  const issues = data?.counts.system_issues ?? 0;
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
  if (!data || (rows.length === 0 && later.length === 0 && issues === 0))
    return null;
  return (
    <section
      className="daily-section daily-other"
      id={HOME_OTHER_ID}
      aria-labelledby={titleId}
    >
      <SectionHead
        id={titleId}
        title={t("daily.other.title")}
        more={
          <button
            type="button"
            className="link-button daily-arrow-link"
            onClick={() => openQueue()}
          >
            {t("home.workThrough")}
            <ArrowRight aria-hidden="true" />
          </button>
        }
      />
      <ul className="daily-folds">
        {GROUPS.map((group) => {
          const inGroup = rows.filter((item) => groupOf(item) === group);
          return inGroup.length > 0 ? (
            <OtherFold key={group} group={group} rows={inGroup} onHold={hold} />
          ) : null;
        })}
      </ul>
      {later.length > 0 && next && (
        <p className="daily-foot">
          {plural("home.other.later", later.length, {
            count: formatNumber(later.length, locale),
            when: when(next, now) ?? "",
          })}
        </p>
      )}
      {issues > 0 && (
        <p className="daily-foot">
          <Flag aria-hidden="true" />
          <span>
            {plural("home.other.system", issues, {
              count: formatNumber(issues, locale),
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
        </p>
      )}
    </section>
  );
}
