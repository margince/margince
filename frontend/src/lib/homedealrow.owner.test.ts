// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { expect, it } from "vitest";
import { browserZone } from "../format/timezone";
import { en } from "../i18n/en";
import { dealRow } from "../testing/home.fixtures";
import { colleagueNotes, type RowWords } from "./homedealrow";

const words = {
  t: (key: keyof typeof en, params?: Record<string, string>) =>
    en[key].replace(/\{(\w+)\}/g, (_, name: string) => params?.[name] ?? ""),
  locale: "en",
  zone: browserZone(),
  now: Date.parse("2030-01-15T10:00:00Z"),
} as unknown as RowWords;

const row = (answering?: { id: string; name: string }) => ({
  ...dealRow("d1", "act_now", { reader_role: "viewer" }),
  colleague: { answering },
});

it("says whose deal a colleague's row is", () => {
  const notes = colleagueNotes(
    row({ id: "u1", name: "Anna Schmidt" }),
    words,
  ).map((note) => note.text);
  expect(notes).toEqual(["Anna Schmidt’s deal"]);
});

it("says a colleague's deal when the owner has no name to show", () => {
  const notes = colleagueNotes(row({ id: "u1", name: "" }), words).map(
    (note) => note.text,
  );
  expect(notes).toEqual(["A colleague’s deal"]);
});

it("says an unowned deal has no owner yet", () => {
  const notes = colleagueNotes(row(), words).map((note) => note.text);
  expect(notes).toEqual(["No owner yet"]);
});

it("says nothing about an owner on the reader's own row", () => {
  expect(colleagueNotes(dealRow("d2", "act_now"), words)).toEqual([]);
});
