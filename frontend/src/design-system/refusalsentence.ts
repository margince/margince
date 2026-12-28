// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

function sentencesAt(ids: string): HTMLElement[] {
  return ids.split(/\s+/).flatMap((id) => document.getElementById(id) ?? []);
}

/** What the sentences with these ids say, as the page holds them now. */
export function sentenceOf(ids: string): string {
  return sentencesAt(ids)
    .map((element) => element.textContent?.trim())
    .filter(Boolean)
    .join(" ");
}

// How near a printed sentence stands to read as the button's own line. A tip
// raised over one this near would cover it.
const BESIDE = 48;

// The words are measured, since their paragraph may run on to the button. A
// hidden sentence has no box, and a screen reader's own sits in a 1px one.
// Neither stands beside anything.
export function printedBeside(anchor: HTMLElement, ids: string): boolean {
  const own = anchor.getBoundingClientRect();
  return sentencesAt(ids).every((element) => {
    const words = document.createRange();
    words.selectNodeContents(element);
    const line = words.getBoundingClientRect();
    return (
      line.width > 0 &&
      element.getBoundingClientRect().width > 1 &&
      Math.max(own.left - line.right, line.left - own.right) <= BESIDE &&
      Math.max(own.top - line.bottom, line.top - own.bottom) <= BESIDE
    );
  });
}

/**
 * What a verb's hover shows: its name, then the one sentence beside it. A
 * worded verb whose hover is its `title` uses it for the same text.
 */
export function tipText(label: string, sentence?: string): string {
  return sentence ? `${label}. ${sentence}` : label;
}
