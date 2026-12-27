// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Locale, Translator } from "../../i18n";
import { dealTaskInstructions, readersOwn } from "../../lib/homedealrow";
import type { HomeDealRow, HomeDeals } from "../../lib/homedeals";
import { dueToday, isFullRow } from "../../lib/homerows";
import { germanReviewDates, reviewCopy } from "../../lib/reviewcopy";
import { itemTitle } from "../../lib/worklistcopy";
import { titleByMargince } from "../../lib/worklistvoice";
import type { DailyFront, Recommendation } from "./daily.model";
import { currentRows, homePriorities, type QueueEntry } from "./home.queue";

type Task = HomeDeals["other_work"][number];

// A request and a task can share a story without becoming one completable step.
// Never choose between competing tasks or use another seller's instructions.
export function dealTasks(data: HomeDeals | undefined, viewer?: string) {
  const tasks = new Map<string, Task>();
  if (!data || !viewer) return tasks;
  const priorities = homePriorities(data);
  const open = new Map(
    data.deals
      .filter(
        (row) =>
          priorities.get(`deal:${row.id}`)?.decision?.action !== "check" &&
          readersOwn(row) &&
          row.counts_for_today &&
          row.source.kind === "request" &&
          !row.sentence.states_absence &&
          !!reviewCopy(row.sentence.text) &&
          !row.more_requests &&
          !row.more_requests_at_least &&
          !row.source.delivery_issue &&
          !row.pause_ends_at &&
          !row.private_check &&
          row.action?.kind === "create_task",
      )
      .map((row) => [row.id, row.source.ref]),
  );
  for (const item of currentRows(data.other_work)) {
    if (
      item.source !== "task" ||
      item.subject?.type !== "deal" ||
      item.owner?.kind !== "user" ||
      item.owner.id !== viewer ||
      item.batch ||
      !dueToday(item) ||
      !open.has(item.subject.id)
    )
      continue;
    const id = item.subject.id;
    const ref = open.get(id);
    if (
      priorities.get(`activity:${item.id}`)?.decision?.action === "check" ||
      (item.source_record &&
        (item.source_record.type !== ref?.type ||
          item.source_record.id !== ref?.id)) ||
      tasks.has(id) ||
      !item.why?.text.trim() ||
      !item.title?.trim()
    ) {
      tasks.delete(id);
      open.delete(id);
    } else tasks.set(id, item);
  }
  return tasks;
}

export type DealTasks = ReturnType<typeof dealTasks>;

export function groupDealStories(rows: Recommendation[], tasks: DealTasks) {
  if (!tasks.size) return rows;
  const actions = new Map(
    rows
      .filter(
        (row) =>
          row.entry?.kind === "other" &&
          row.item?.source === "task" &&
          row.action === "act",
      )
      .map((row) => [row.item?.id, row]),
  );
  const paired = new Map<Recommendation, Recommendation>();
  for (const row of rows) {
    if (!row.deal || row.kind !== "deal" || row.action !== "act" || !row.live)
      continue;
    const task = tasks.get(row.deal.id);
    const action = task && actions.get(task.id);
    if (!action) continue;
    const story = { ...action, deal: row.deal };
    paired.set(row, story);
    paired.set(action, story);
  }
  return [...new Set(rows.map((row) => paired.get(row) ?? row))];
}

export function displayedTask(row: HomeDealRow, tasks?: DealTasks) {
  if (
    !row.counts_for_today ||
    row.pause_ends_at ||
    !isFullRow(row.state) ||
    row.source.task_assignee_id ||
    row.private_check ||
    !readersOwn(row)
  )
    return;
  return tasks?.get(row.id)?.id ?? row.action?.task_id;
}

function queueTask(entry: QueueEntry | undefined) {
  if (entry?.kind === "other" && entry.item.source === "task")
    return entry.item.id;
  if (
    entry?.kind === "deal" &&
    entry.reviewAction !== "check" &&
    entry.deal.action?.kind === "open_task"
  )
    return displayedTask(entry.deal);
}

export function featuredTasks(front: DailyFront, lead?: string) {
  const { advice } = front;
  const pending =
    advice.state === "pending" && advice.next?.key === lead
      ? queueTask(advice.next)
      : undefined;
  const rows =
    advice.state === "reviewed" ? [advice.first, ...advice.upNext] : [];
  return new Set(
    [
      pending,
      ...rows.map((row) =>
        row?.item?.source === "task" ? row.item.id : queueTask(row?.entry),
      ),
      ...front.urgent
        .filter(({ item }) => item.source === "task")
        .map(({ item }) => item.id),
    ].filter((id) => id != null),
  );
}

function taskWords(rec: Recommendation) {
  // A check may concern a colleague on the same deal.
  if (rec.action !== "act" && !rec.priorityOnly) return;
  if (rec.item?.source === "task" && rec.item.why?.text.trim())
    return rec.item.why.text.trim();
  if (rec.lead?.state === "attempt_due" && rec.lead.next_attempt?.subject)
    return rec.lead.next_attempt?.instructions?.trim();
  if (rec.deal && rec.kind === "activity")
    return dealTaskInstructions(rec.deal);
}

export function storyWords(rec: Recommendation, t: Translator, locale: Locale) {
  const instructions = taskWords(rec);
  if (!instructions) return;
  if (rec.deal?.source.kind !== "request" || !rec.item?.title) {
    const explanation =
      !rec.priorityOnly && reviewCopy(rec.more, rec.deal?.name);
    const more =
      explanation && locale === "de"
        ? germanReviewDates(explanation)
        : explanation;
    return {
      ...rec,
      title: instructions,
      more: more && !instructions.includes(more) ? more : "",
      named: true,
      step: true,
    };
  }
  const title = itemTitle(rec.item, t, locale, true);
  const request = reviewCopy(rec.deal.sentence.text);
  const context =
    request && locale === "de" && rec.deal.sentence.made_by === "model"
      ? germanReviewDates(request)
      : request;
  return {
    ...rec,
    title,
    more: context === instructions ? "" : (context ?? ""),
    plain: instructions === title ? undefined : instructions,
    named: !titleByMargince(rec.item, title),
    step: true,
  };
}
