// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import * as lucide from "lucide-react";
import { describe, expect, it } from "vitest";
import { ACTION_ICONS, isActionKey } from "./actionicons";

describe("the action glyph table", () => {
  it("draws every verb with a glyph the icon set exports", () => {
    const exported = new Set<unknown>(Object.values(lucide));
    const strays = Object.entries(ACTION_ICONS)
      .filter(([, glyph]) => !exported.has(glyph))
      .map(([key]) => key);
    expect(strays).toEqual([]);
  });

  it("draws an edit as a pencil and an email as a letter, on every surface", () => {
    expect(ACTION_ICONS.edit).toBe(lucide.Pencil);
    expect(ACTION_ICONS.writeEmail).toBe(lucide.Mail);
  });

  it("knows its own keys and nothing an object inherits", () => {
    expect(isActionKey("archive")).toBe(true);
    expect(isActionKey("toString")).toBe(false);
    expect(isActionKey("")).toBe(false);
  });
});
