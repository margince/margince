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

/**
 * What happened and what waiting costs, one sentence each. Undefined when the
 * server has nothing to say, so the card keeps its own line.
 */
export function useLeadReason(taskId: string, enabled: boolean): ReactNode {
  const t = useT();
  const explanation = useTaskExplanation(taskId, enabled);
  if (!enabled) return undefined;
  if (explanation.isPending) {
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
  if (!text || !explanation.data) return undefined;
  return <ReasonLine text={text} by={explanation.data.generated_by} />;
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
