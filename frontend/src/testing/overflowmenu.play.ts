// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { userEvent, waitFor } from "storybook/test";

const SEPARATOR = ".overflow-menu-sep";

/**
 * Opens a menu and reads what it draws, top to bottom: each row's name, and
 * "|" for each separator a reader sees. Only a real browser evaluates the
 * `:has()` that hides an emptied group, so this belongs in a story's play.
 */
export async function openedMenuLines(trigger: HTMLElement): Promise<string[]> {
  await userEvent.click(trigger);
  const panel = await waitFor(() => {
    const opened = trigger.ownerDocument.getElementById(
      trigger.getAttribute("aria-controls") ?? "",
    );
    if (opened?.querySelector(".btn") == null) {
      throw new Error("the menu has drawn no row yet");
    }
    return opened;
  });
  return [...panel.querySelectorAll(`.btn, ${SEPARATOR}`)]
    .filter((line) => line.checkVisibility())
    .map((line) =>
      line.matches(SEPARATOR) ? "|" : (line.textContent ?? "").trim(),
    );
}
