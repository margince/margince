// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { describe, expect, it } from "vitest";
import { ACTION_ICONS, isActionKey } from "./actionicons";
import * as icons from "./icons";

describe("the action glyph table", () => {
  it("draws every verb with a glyph the icon set exports", () => {
    const exported = new Set<unknown>(Object.values(icons));
    const strays = Object.entries(ACTION_ICONS)
      .filter(([, glyph]) => !exported.has(glyph))
      .map(([key]) => key);
    expect(strays).toEqual([]);
  });

  it("draws an edit as a pencil and an email as a letter, on every surface", () => {
    expect(ACTION_ICONS.edit).toBe(icons.Pencil);
    expect(ACTION_ICONS.writeEmail).toBe(icons.Mail);
  });

  it("knows its own keys and nothing an object inherits", () => {
    expect(isActionKey("archive")).toBe(true);
    expect(isActionKey("toString")).toBe(false);
    expect(isActionKey("")).toBe(false);
  });
});
