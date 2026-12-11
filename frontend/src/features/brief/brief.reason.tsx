// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// The task in hand on Home says why it matters in words written for it, from
// its own records. Opening its details reads the same cached answer.

import { type ReactNode, useRef } from "react";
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
  if (text) return <ReasonLine text={text} />;
  const stock = cardLine(item, t, clock);
  return stock && titles.some((title) => quotes(stock, title))
    ? null
    : undefined;
}

function quotes(line: string, title: string): boolean {
  return /["“„«‚‘]/.test(line) && line.includes(title);
}

// The line keeps the card's own class, so it takes the place the card's
// stock line had.
function ReasonLine({ text }: Readonly<{ text: string }>) {
  const line = useRef<HTMLParagraphElement>(null);
  useAiReveal(line, text);
  return (
    <p ref={line} className="t-body worklist-row-ask">
      {text}
    </p>
  );
}
