// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { type ReactNode, useEffect, useRef } from "react";
import { useCompanyMarksByID } from "../../components/companymarks";
import { WorkText } from "../../components/worktext";
import {
  WORK_GROUP_FOLD,
  WorkGroup,
  WorkRow,
} from "../../design-system/workrow";
import { type useLocale, useT } from "../../i18n";
import { dealStateWord } from "../../lib/homedealrow";
import { useMailsOut } from "../../lib/mailsending";
import { useHash } from "../../lib/router";
import { useScrollMemory } from "../../lib/scrollmemory";
import { itemTitle } from "../../lib/worklistcopy";
import { entryWords, useWorkWords, type WorkRowWords } from "../../lib/workrow";
import { checkLabel, colleague } from "./home.check";
import type { QueueEntry } from "./home.queue";
import { type QueueGroup, START_GROUP } from "./home.queuegroups";

/** An entry's name in a sentence, such as the receipt that says what comes next. */
export function entryTitle(
  entry: QueueEntry,
  t: ReturnType<typeof useT>,
  locale: ReturnType<typeof useLocale>["locale"],
): string {
  if (entry.kind === "lead") return entry.lead.name;
  if (entry.kind === "deal") return entry.deal.name;
  return itemTitle(entry.item, t, locale);
}

/** A state that must be seen in place of the row's own second line. */
function rowState(
  entry: QueueEntry,
  mails: ReturnType<typeof useMailsOut>,
  t: ReturnType<typeof useT>,
): Readonly<{ detail: string; detailTone?: "warning" }> | undefined {
  if (entry.kind !== "deal") return undefined;
  const { deal, reviewAction } = entry;
  if (mails.get(deal.id) === "checking")
    return { detail: t("compose.checkingSent") };
  if (deal.source.delivery_issue)
    return { detail: dealStateWord(deal, t), detailTone: "warning" };
  return reviewAction === "check" && colleague(deal)
    ? { detail: checkLabel(deal, t) }
    : undefined;
}

const rowText = (entry: QueueEntry, text: string) =>
  entry.kind === "other" ? <WorkText item={entry.item} text={text} /> : text;

/** Each row's words, with the logo of the company it is about. */
function useRowWords(groups: readonly QueueGroup[]) {
  const words = useWorkWords();
  const rows = new Map<string, WorkRowWords>(
    groups.flatMap((group) =>
      group.rows.map((entry) => [entry.key, entryWords(entry, words)] as const),
    ),
  );
  const companies = [...rows.values()].flatMap(({ mark }) =>
    mark?.kind === "company" ? [mark.identity] : [],
  );
  const { marks } = useCompanyMarksByID(companies);
  return (entry: QueueEntry): WorkRowWords => {
    const row = rows.get(entry.key) ?? entryWords(entry, words);
    const logo = row.mark && marks.get(row.mark.identity)?.logoUrl;
    return row.mark && logo ? { ...row, mark: { ...row.mark, logo } } : row;
  };
}

const inFoldedPart = (
  { rows }: QueueGroup,
  selectedKey: string | undefined,
): boolean =>
  rows.findIndex((entry) => entry.key === selectedKey) >= WORK_GROUP_FOLD.shown;

/**
 * The tab's rows in their groups, under an optional head. The selected row is
 * marked as the current one, and a folded group opens for it. The list keeps
 * its scroll for the page load under `lane`, so a reopened drawer is where it
 * was.
 */
export function HomeQueueList({
  groups,
  selectedKey,
  onPick,
  head,
  lane,
}: Readonly<{
  groups: readonly QueueGroup[];
  selectedKey: string | undefined;
  onPick: (entry: QueueEntry) => void;
  head?: ReactNode;
  lane: string;
}>) {
  const t = useT();
  const mails = useMailsOut();
  const wordsOf = useRowWords(groups);
  const box = useRef<HTMLDivElement>(null);
  useScrollMemory(box, useHash(), { lane, span: "load" });
  // A row selected from outside the list is brought into view.
  useEffect(() => {
    if (selectedKey === undefined) return;
    box.current
      ?.querySelector<HTMLElement>(`[data-key="${CSS.escape(selectedKey)}"]`)
      ?.scrollIntoView?.({ block: "nearest" });
  }, [selectedKey]);
  const row = (entry: QueueEntry) => {
    const { who, what, mark, time } = wordsOf(entry);
    return (
      <WorkRow
        key={entry.key}
        rowKey={entry.key}
        mark={mark}
        title={rowText(entry, who)}
        detail={what && rowText(entry, what)}
        {...rowState(entry, mails, t)}
        time={time}
        current={entry.key === selectedKey}
        onPress={() => onPick(entry)}
      />
    );
  };
  return (
    <div ref={box} className="home-queue">
      {head}
      <ul className="home-queue-rows" aria-label={t("brief.queue.title")}>
        {groups.map((group) =>
          group.label ? (
            <li key={`${lane}:${group.key}`}>
              <WorkGroup
                heading={t(group.label)}
                // One row under its own heading needs no figure.
                count={group.key === START_GROUP ? "" : undefined}
                open={inFoldedPart(group, selectedKey)}
                sticky
              >
                {group.rows.map(row)}
              </WorkGroup>
            </li>
          ) : (
            group.rows.map((entry) => <li key={entry.key}>{row(entry)}</li>)
          ),
        )}
      </ul>
    </div>
  );
}
