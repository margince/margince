// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// The task in hand on Home says why it matters in words written for it, from
// its own records. Opening its details reads the same cached answer.

import { type ReactNode, useRef } from "react";
import { WrittenBy, type WrittenByWriter } from "../../components/citations";
import {
  explanationParts,
  useTaskExplanation,
} from "../../components/taskexplanation";
import { AiPending } from "../../design-system/aipending";
import { useAiReveal } from "../../design-system/aireveal";
import { useT } from "../../i18n";
import { cardLine, useHappenedClock } from "../../lib/worklisthappened";
import type { WorklistItem } from "../../lib/worklisttypes";

/** What happened and what waiting costs. Undefined keeps the card's own line;
 *  null withholds it, as it only quotes the name of a task in the day. */
export function useLeadReason(
  item: WorklistItem,
  enabled: boolean,
  titles: readonly string[],
): ReactNode {
  const t = useT();
  const clock = useHappenedClock();
  const explained = enabled && item.source === "task";
  const explanation = useTaskExplanation(item.id, explained);
  if (!enabled) return undefined;
  if (explained && explanation.isPending) {
    return (
      <div className="worklist-row-ask">
        <AiPending label={t("worklist.why.writing")} lines={2} />
      </div>
    );
  }
  const parts = explanationParts(explanation.data?.sentences ?? []);
  const text = [parts.happened[0], parts.stakes[0]]
    .filter((sentence) => sentence !== undefined)
    .map((sentence) => sentence.text)
    .join(" ");
  if (text && explanation.data) {
    return <ReasonLine text={text} by={explanation.data.generated_by} />;
  }
  const stock = cardLine(item, t, clock);
  return stock && titles.some((title) => quotesTitle(stock, title))
    ? null
    : undefined;
}

const OPENING_QUOTES = new Set(['"', "“", "„", "«", "‚", "‘"]);
const CLOSING_QUOTES = new Set(['"', "”", "“", "»", "‘", "’"]);

/** Whether the line sets the title itself between quote marks. */
export function quotesTitle(line: string, title: string): boolean {
  if (!title) return false;
  for (
    let at = line.indexOf(title);
    at >= 0;
    at = line.indexOf(title, at + 1)
  ) {
    const before = line[at - 1] ?? "";
    const after = line[at + title.length] ?? "";
    if (OPENING_QUOTES.has(before) && CLOSING_QUOTES.has(after)) return true;
  }
  return false;
}

// The line keeps the card's own class, so it takes the place the card's
// stock line had. The writer leads it, so a two-line clamp never hides who wrote it.
function ReasonLine({
  text,
  by,
}: Readonly<{ text: string; by: WrittenByWriter }>) {
  const line = useRef<HTMLParagraphElement>(null);
  useAiReveal(line, text);
  return (
    <p ref={line} className="t-body worklist-row-ask">
      <WrittenBy by={by} /> {text}
    </p>
  );
}
