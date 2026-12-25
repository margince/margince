// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { FocusSays, FocusStep } from "../../../design-system/focuscard";
import { valueFor } from "../../../lib/labelfor";
import { oneSentence } from "../../../lib/sentences";
import { type WrittenByWriter, writtenByRule } from "../../../lib/writtenby";

/** The rules the server picks a deal's move by (`recommendation.rule`). */
type DealMoveRule =
  | "prepare_meeting"
  | "open_task"
  | "open_review"
  | "request_reminder"
  | "request_replied"
  | "accept_request"
  | "future_meeting"
  | "first_outreach"
  | "next_step"
  | "meeting_request"
  | "bring_in_manager";

type MoveWords = Readonly<{
  says: FocusSays;
  // Which sentence of the server's reason is the title: the ask closes it, a
  // fact opens it. "all" is a reason that ends in a subject somebody typed.
  title: "first" | "last" | "all";
  // The rest is something the reader acts on, so it stays under the step.
  onFace?: true;
}>;

const MOVE_WORDS: Readonly<Record<DealMoveRule, MoveWords>> = {
  prepare_meeting: { says: "suggestion", title: "last" },
  open_task: { says: "suggestion", title: "all" },
  open_review: { says: "fact", title: "first", onFace: true },
  request_reminder: { says: "fact", title: "first", onFace: true },
  request_replied: { says: "fact", title: "first", onFace: true },
  accept_request: { says: "suggestion", title: "all" },
  future_meeting: { says: "fact", title: "first" },
  first_outreach: { says: "suggestion", title: "last" },
  next_step: { says: "suggestion", title: "last" },
  meeting_request: { says: "suggestion", title: "last" },
  bring_in_manager: { says: "suggestion", title: "all" },
};

// A move with no rule this build knows claims no more than a fact.
const UNKNOWN_MOVE: MoveWords = { says: "fact", title: "first", onFace: true };

/**
 * The move's reason as the step's words. A rule's reason splits into its title
 * and the rest of it, under the step or behind the Breakdown. A model's, or one
 * whose writer the card does not name, has a shape of its own and stays whole.
 */
export function moveWords(
  reason: string,
  rule: string | undefined,
  writtenBy: WrittenByWriter | undefined,
): Pick<FocusStep, "title" | "sub" | "why" | "says"> {
  const { says, title, onFace } = valueFor<string, MoveWords>(
    MOVE_WORDS,
    rule ?? "",
    UNKNOWN_MOVE,
  );
  const { said, rest }: ReturnType<typeof oneSentence> =
    title === "all" || !writtenByRule(writtenBy)
      ? { said: reason }
      : oneSentence(reason, title);
  return {
    title: said,
    says,
    ...(onFace ? { sub: rest } : { why: rest }),
  };
}
