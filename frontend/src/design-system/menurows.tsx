// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { createContext, type ReactNode, useContext } from "react";
import { ActionGlyph, type ActionKey } from "./actionicons";

/** Whether a menu's rows lead with their `action` glyph: all of them, or none. */
export type MenuGlyphs = "action" | "none";

// Null outside a menu. Inside one, the menu decides the glyphs for every row,
// so no row can draw one while its neighbours do not.
const MenuRowsGlyphs = createContext<MenuGlyphs | null>(null);

/** Marks an `OverflowMenu`'s rows: a refused row keeps its face and prints its reason as a line. */
export function MenuRows({
  glyphs,
  children,
}: Readonly<{ glyphs: MenuGlyphs; children: ReactNode }>) {
  return (
    <MenuRowsGlyphs.Provider value={glyphs}>{children}</MenuRowsGlyphs.Provider>
  );
}

/**
 * Ends a menu's rows for what an item opened. React's context runs on through
 * the portal, and a dialog's buttons are no rows.
 */
export function OutsideMenu({ children }: Readonly<{ children: ReactNode }>) {
  return (
    <MenuRowsGlyphs.Provider value={null}>{children}</MenuRowsGlyphs.Provider>
  );
}

/**
 * The glyph a row leads with when it is no `Button action`, such as a link or
 * a component's own face. Same rule: only inside a menu that draws glyphs.
 */
export function useActionGlyph(action: ActionKey): ReactNode {
  return useContext(MenuRowsGlyphs) === "action" ? (
    <ActionGlyph action={action} />
  ) : null;
}

/** The glyph a `Button action` leads with, or null where the mark of a write or a plain row takes its place. */
export function useActionMark(
  action: ActionKey | undefined,
  iconOnly: boolean,
  busy: boolean,
): ReactNode {
  const glyphs = useContext(MenuRowsGlyphs);
  // A glyph leads only the rows of a menu of glyphs, where every row has one.
  // Inline, a verb among worded verbs would be the one line with a picture.
  if (action === undefined || glyphs !== "action") {
    return null;
  }
  // A glyph button's glyph is its label, so it stays under the turning mark.
  // A worded row gives its lead to the mark; refused, it keeps its glyph,
  // since the reason line says why.
  if (!iconOnly && busy) {
    return null;
  }
  return <ActionGlyph action={action} />;
}

/** Whether this renders as a menu's row, where a refusal's sentence is a line. */
export function useInMenuRows(): boolean {
  return useContext(MenuRowsGlyphs) !== null;
}
