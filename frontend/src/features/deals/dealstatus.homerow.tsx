// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { ReactNode } from "react";
import type { HomeDealRow } from "../../lib/homedeals";
import {
  actionText,
  dueText,
  type RowWords,
  sourceText,
  stateWord,
} from "../brief/home.dealrow";
import type { DealStandingHead } from "./deal360/dealhowitstands";

// The deal overview heads with the row Home shows for the same deal. The words
// come from Home's own helpers, so the state, the source line, the labelled due
// time and the action label are the strings of the Home row. The server builds
// the row with the code that builds Home's, so the sentence is the same too.

/** The facts under the sentence: source, labelled due time and action label. */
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

/** The lines of Home's row that the overview repeats, each as Home words it. */
export function homeRowLines(row: HomeDealRow, words: RowWords): string[] {
  return [
    sourceText(row, words),
    dueText(row, words),
    actionText(row, words.t),
  ].filter((line): line is string => !!line);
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
      word: stateWord(row.state, words.t),
      tone: row.state === "act_now" ? "warning" : "neutral",
      sentence: <span className="deal-home-say">{row.sentence.text}</span>,
    },
    receipts,
    receiptIds: undefined,
    readAt: head.readAt ?? row.sentence.made_at,
  };
}
