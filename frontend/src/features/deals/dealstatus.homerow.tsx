// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { ReactNode } from "react";
import { DealAction } from "../../components/homedealaction";
import { Button } from "../../design-system/atoms";
import type { Translator } from "../../i18n";
import {
  actionText,
  dealSentence,
  dealStateWord,
  displayState,
  dueText,
  type RowWords,
  sourceText,
} from "../../lib/homedealrow";
import type { HomeDealRow } from "../../lib/homedeals";
import type { DealStandingHead } from "./deal360/dealhowitstands";
import type { DealMoveFocus } from "./dealstatus";

// The deal overview heads with the row Home shows for the same deal. The words
// come from Home's own helpers. The state, the source line and the labelled due
// time are the strings of the Home row. The card step carries the action.
// The server builds the row with the code that builds Home's. The sentence is
// the same too.

/** The facts under the sentence: source and labelled due time. */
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

/** The source and due lines of Home's row, each as Home words it. The action is the card's step. */
export function homeRowLines(row: HomeDealRow, words: RowWords): string[] {
  return [sourceText(row, words), dueText(row, words)].filter(
    (line): line is string => !!line,
  );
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
  const lines = homeRowLines(row, words);
  const receipts: ReactNode = lines.length ? (
    <HomeRowFacts lines={lines} />
  ) : undefined;
  return {
    ...head,
    verdict: {
      word: dealStateWord(row, words.t),
      tone: displayState(row) === "act_now" ? "warning" : "neutral",
      sentence: dealSentence(row, words.t) ? (
        <span className="deal-home-say t-voice">
          {dealSentence(row, words.t)}
        </span>
      ) : null,
    },
    receipts,
    receiptIds: undefined,
    readAt: head.readAt ?? row.sentence.made_at,
    fromHome: true,
  };
}

/**
 * The Focus card's one step from Home's row: the action the row authorizes and
 * nothing else. The card's own `next` is not read when the row is present, so
 * the page holds one recommendation. A row without an action, such as a
 * colleague's deal, draws no control.
 */
export function homeRowMove(
  row: HomeDealRow,
  t: Translator,
  openTask: (taskId: string) => void,
): DealMoveFocus {
  const label = actionText(row, t);
  if (!row.action || !label) return { about: [] };
  const taskId = row.action.task_id;
  const action =
    row.action.kind === "open_task" && taskId && !row.action.follow_up_move ? (
      <Button variant="primary" onClick={() => openTask(taskId)}>
        {label}
      </Button>
    ) : (
      <DealAction row={row} onOpen={() => undefined} onOpenTask={openTask} />
    );
  return {
    step: { key: `home-${row.id}`, kind: "urgent", title: label, action },
    about: [],
  };
}
