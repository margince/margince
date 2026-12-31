// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { ACTION_ICONS, isActionKey } from "./actionicons";
import type { LineIcon } from "./icons";
import type { MenuGlyphs } from "./menurows";

// A row's lead: its verb's glyph, or the turning mark in its place. An AI
// verb's variant draws ✦ in place of a glyph.
const LEAD =
  ":scope > .action-glyph, :scope > .busy-mark, :scope > .sparks-mark";

/**
 * Where the rows as drawn break the menu's contract, one sentence each. Read
 * from the DOM, because each row is the caller's own component and decides by
 * its own grants whether it renders at all.
 */
export function menuFaults(panel: HTMLElement, glyphs: MenuGlyphs): string[] {
  const rows = [...panel.querySelectorAll<HTMLElement>(".btn, a[href]")];
  const named = (row: Element) => `"${row.textContent?.trim() ?? ""}"`;
  const faults: string[] = [];
  if (panel.querySelector(".overflow-menu-group")) {
    for (const row of rows.filter(
      (each) => !each.closest(".overflow-menu-group"),
    )) {
      faults.push(
        `${named(row)} sits outside every MenuGroup of a grouped menu`,
      );
    }
  }
  if (glyphs === "none") {
    return faults;
  }
  for (const row of rows.filter((each) => !each.querySelector(LEAD))) {
    faults.push(`${named(row)} has no action= glyph in a menu that draws them`);
  }
  const byGlyph = new Map<LineIcon | string, string>();
  for (const mark of panel.querySelectorAll<SVGElement>(".action-glyph")) {
    const key = mark.getAttribute("data-action") ?? "";
    const glyph = isActionKey(key) ? ACTION_ICONS[key] : key;
    const before = byGlyph.get(glyph);
    if (before !== undefined && before !== key) {
      faults.push(`${before} and ${key} draw one glyph in one menu`);
    }
    byGlyph.set(glyph, key);
  }
  return faults;
}
