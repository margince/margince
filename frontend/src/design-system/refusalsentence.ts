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
// sentence hidden from sight has no box, and one drawn for a screen reader alone
// sits in a 1px one, so neither stands beside anything.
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
