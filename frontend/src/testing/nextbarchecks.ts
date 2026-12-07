// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { expect, waitFor, within } from "storybook/test";
import { expectTextFits } from "./unbrokentext";

/** Where a bar keeps its text lines, the row they sit in, the body they must
 *  fit and the verbs they must stay clear of. */
type BarParts = Readonly<{
  text: string;
  row: string;
  body: string;
  verbs: string;
}>;

const NEXT_BAR: BarParts = {
  text: ".next-bar-title, .next-bar-sub, .next-bar-none, .next-bar-detail",
  row: ".next-bar-row",
  body: ".next-bar-body",
  verbs: ".next-bar-verbs",
};

/** The step slot of a Focus card, read the same way as a Next bar. */
export const FOCUS_STEP: BarParts = {
  text: ".focus-card-move, .focus-card-row-title, .focus-card-sub, .focus-card-none, .focus-card-detail",
  row: ".focus-card-move-body, .focus-card-row, .focus-card-none-row",
  body: ".focus-card-move-text, .focus-card-none",
  verbs: ".focus-card-verbs",
};

function overlaps(a: DOMRect, b: DOMRect): boolean {
  return (
    a.left < b.right - 0.5 &&
    b.left < a.right - 0.5 &&
    a.top < b.bottom - 0.5 &&
    b.top < a.bottom - 0.5
  );
}

/**
 * The bar showing `words` keeps every text line inside its body. Its verbs
 * stay inside the bar and clear of that text.
 */
export async function expectNextBarHoldsItsText(
  canvasElement: HTMLElement,
  words: string,
  parts: BarParts = NEXT_BAR,
) {
  const [shown] = await within(canvasElement).findAllByText(
    (_, element) =>
      element?.matches(parts.text) === true &&
      (element.textContent ?? "").includes(words),
  );
  const row = await waitFor(() => {
    const found = shown?.closest(parts.row);
    if (!found) throw new Error("the text is not inside a bar");
    return found;
  });
  const bar = row.getBoundingClientRect();
  const body = row.querySelector(parts.body)?.getBoundingClientRect();
  const verbs = row.querySelector(parts.verbs)?.getBoundingClientRect();
  if (!body) throw new Error("the bar drew no body");
  for (const line of row.querySelectorAll(parts.text)) {
    await expectTextFits(line, body);
    if (verbs) {
      await expect(overlaps(line.getBoundingClientRect(), verbs)).toBe(false);
    }
  }
  if (verbs) {
    await expect(verbs.left).toBeGreaterThanOrEqual(bar.left - 0.5);
    await expect(verbs.right).toBeLessThanOrEqual(bar.right + 0.5);
  }
}
