// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { ReactNode } from "react";
import { DealAction } from "../../components/homedealaction";
import { Button } from "../../design-system/atoms";
import type { FocusStep } from "../../design-system/focuscard";
import { taskDueZone } from "../../format/calendarday";
import type { PluralTranslator } from "../../i18n";
import {
  actionText,
  dealSentence,
  dealSentenceByMargince,
  dealStateWord,
  displayState,
  dueText,
  type RowWords,
  sourceText,
} from "../../lib/homedealrow";
import type { HomeDealRow } from "../../lib/homedeals";
import { latePromise } from "../../lib/latepromise";
import type { DealStandingHead } from "./deal360/dealhowitstands";
import type { DealMoveFocus } from "./dealstatus";

// The deal overview heads with the row Home shows for the same deal. The words
// come from Home's own helpers, and the server builds the row with the code
// that builds Home's. A row about a task has the task as its step, with the
// source and the labelled due time under it. Any other row keeps its sentence
// and those facts by the state word, and its action is the step's verb.

/** Home's words, and what counts how late a task is. */
export type DealRowWords = RowWords &
  Readonly<{ plural: PluralTranslator; companyZone: string }>;

/** The source and labelled due time, as one line. */
function HomeRowFacts({ lines }: Readonly<{ lines: readonly string[] }>) {
  return (
    <>
      {lines.map((line) => (
        <span key={line} className="deal-home-fact">
          {line}
        </span>
      ))}
    </>
  );
}

function rowFacts(row: HomeDealRow, words: RowWords): ReactNode {
  const lines = [sourceText(row, words), dueText(row, words)].filter(
    (line): line is string => !!line,
  );
  return lines.length > 0 ? <HomeRowFacts lines={lines} /> : undefined;
}

const taskTitle = (row: HomeDealRow) => row.source.task_title?.trim();

// The row for what it says besides its task, or nothing when it says no more.
// The rule's own line for a task only counts its due day, which the step gives.
function besideTheTask(row: HomeDealRow): HomeDealRow | undefined {
  if (!taskTitle(row)) {
    return row;
  }
  const { made_by, text } = row.sentence;
  const own =
    made_by === "model" || row.pause_ends_at || row.source.email_excerpt;
  return own && text && text !== row.source.task_title
    ? { ...row, source: { ...row.source, task_title: undefined } }
    : undefined;
}

/**
 * The head of the Focus card made from Home's row. The state word and the
 * sentence replace the card's own verdict line.
 */
export function homeRowHead(
  row: HomeDealRow,
  head: DealStandingHead,
  words: RowWords,
): DealStandingHead {
  const said = besideTheTask(row);
  return {
    ...head,
    verdict: {
      word: dealStateWord(row, words.t),
      tone: displayState(row) === "act_now" ? "warning" : "neutral",
      sentence: (said && dealSentence(said, words.t)) || null,
      writtenBy:
        said && dealSentenceByMargince(said) ? "model" : "deterministic",
    },
    // The count of sources is the card's own call's, which this row replaces.
    sources: { by: "records" },
    receipts: taskTitle(row) ? undefined : rowFacts(row, words),
    receiptIds: undefined,
    readAt: head.readAt ?? row.sentence.made_at,
    fromHome: true,
  };
}

/**
 * The Focus card's one step from Home's row: the row's task, else the action it
 * authorizes. The card's own `next` is not read when the row is present, so the
 * page holds one recommendation. A row with neither draws no step.
 */
export function homeRowMove(
  row: HomeDealRow,
  words: DealRowWords,
  openTask: (taskId: string) => void,
): DealMoveFocus {
  const label = actionText(row, words.t);
  const action = label ? rowVerb(row, label, openTask) : undefined;
  const task = taskTitle(row);
  const step = { key: `home-${row.id}`, kind: "urgent", action } as const;
  if (task) {
    const taskId = row.action?.task_id ?? citedTask(row);
    return {
      step: {
        ...step,
        title: task,
        writtenBy: "typed",
        late: taskLateness(row, words),
        sub: rowFacts(row, words),
        // Opening the task writes nothing, so a row with no action offers it.
        open: !action && taskId && (
          <Button onClick={() => openTask(taskId)}>
            {words.t("deal360.openTask")}
          </Button>
        ),
      },
      taskId,
      about: [],
    };
  }
  if (!label) return { about: [] };
  return {
    step: {
      ...step,
      title: label,
      writtenBy: "deterministic",
      // A thread to review brings its own verb, which does not say the label.
      titleInVerb: !row.action?.follow_up_move,
    },
    about: [],
  };
}

function rowVerb(
  row: HomeDealRow,
  label: string,
  openTask: (taskId: string) => void,
): ReactNode {
  const taskId = row.action?.task_id;
  return row.action?.kind === "open_task" &&
    taskId &&
    !row.action.follow_up_move ? (
    <Button variant="primary" onClick={() => openTask(taskId)}>
      {label}
    </Button>
  ) : (
    <DealAction row={row} onOpen={() => undefined} onOpenTask={openTask} />
  );
}

function citedTask({ source }: HomeDealRow): string | undefined {
  return source.activity_kind === "task" ? source.ref?.id : undefined;
}

function taskLateness(
  { due }: HomeDealRow,
  { t, plural, locale, zone, companyZone, now }: DealRowWords,
): FocusStep["late"] {
  const late =
    due?.owner === "seller" &&
    latePromise(
      due.at,
      new Date(now).toISOString(),
      taskDueZone(due.has_time, zone, companyZone),
      "task",
      { t, plural, locale },
    );
  return late ? { label: late.badge, tone: "danger" } : undefined;
}
