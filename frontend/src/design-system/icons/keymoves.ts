// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/**
 * Marks the listbox option the reader's keys moved to, so motion.css can play
 * its icon. A list marks an option of its own as it opens or as a query changes
 * it, and that option was reached by nobody.
 */
export const KEY_REACHED = "data-key-reached";

const WALKS = /^(?:Arrow(?:Up|Down)|Home|End)$/;

/** A letter walks a list by its labels, except in a text box, where it types. */
const walks = (key: string, box: Element) =>
  WALKS.test(key) || (key.length === 1 && !box.matches("input, textarea"));

export function markKeyMoves(doc: Document = document): () => void {
  let marked: Element | null = null;
  const clear = () => {
    marked?.removeAttribute(KEY_REACHED);
    marked = null;
  };
  const onKeyDown = ({ key, target }: KeyboardEvent) => {
    clear();
    if (
      !(target instanceof Element) ||
      target.getAttribute("aria-expanded") !== "true" ||
      !walks(key, target)
    ) {
      return;
    }
    const option = () => target.getAttribute("aria-activedescendant");
    const before = option();
    // The list answers the key after this listener has run.
    requestAnimationFrame(() => {
      const reached = option();
      if (reached === null || reached === before) return;
      clear();
      marked = doc.getElementById(reached);
      marked?.setAttribute(KEY_REACHED, "");
    });
  };
  // Captured, because a list stops the keys it answers.
  doc.addEventListener("keydown", onKeyDown, { capture: true });
  doc.addEventListener("pointerover", clear, { passive: true });
  return () => {
    doc.removeEventListener("keydown", onKeyDown, { capture: true });
    doc.removeEventListener("pointerover", clear);
    clear();
  };
}
