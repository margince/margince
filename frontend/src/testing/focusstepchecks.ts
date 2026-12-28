// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { expect, waitFor, within } from "storybook/test";
import { expectTextFits } from "./unbrokentext";

// Where a Focus card's step slot keeps its text lines and the row they sit in.
// Also the body they must fit, and the verbs they must stay clear of. A step's
// fact stands in the card's head, clear of the Breakdown there.
const TEXT =
  ".focus-card-driver, .focus-card-move, .focus-card-row-title, .focus-card-sub, .focus-card-none, .focus-card-detail";
const ROW =
  ".focus-card-head, .focus-card-move-body, .focus-card-row, .focus-card-none-row";
const BODY = ".focus-card-line, .focus-card-move-text, .focus-card-none";
const VERBS = ".focus-card-verbs, .focus-card-measures-toggle";

function overlaps(a: DOMRect, b: DOMRect): boolean {
  return (
    a.left < b.right - 0.5 &&
    b.left < a.right - 0.5 &&
    a.top < b.bottom - 0.5 &&
    b.top < a.bottom - 0.5
  );
}

/**
 * The step showing `words` keeps every text line inside its body. Its verbs
 * stay inside the row and clear of that text.
 */
export async function expectFocusStepHoldsItsText(
  canvasElement: HTMLElement,
  words: string,
) {
  const [shown] = await within(canvasElement).findAllByText(
    (_, element) =>
      element?.matches(TEXT) === true &&
      (element.textContent ?? "").includes(words),
  );
  const row = await waitFor(() => {
    const found = shown?.closest(ROW);
    if (!found) throw new Error("the text is not inside a step");
    return found;
  });
  const box = row.getBoundingClientRect();
  const body = row.querySelector(BODY)?.getBoundingClientRect();
  const verbs = row.querySelector(VERBS)?.getBoundingClientRect();
  if (!body) throw new Error("the step drew no body");
  for (const line of row.querySelectorAll(TEXT)) {
    await expectTextFits(line, body);
    if (verbs) {
      await expect(overlaps(line.getBoundingClientRect(), verbs)).toBe(false);
    }
  }
  if (verbs) {
    await expect(verbs.left).toBeGreaterThanOrEqual(box.left - 0.5);
    await expect(verbs.right).toBeLessThanOrEqual(box.right + 0.5);
  }
}
