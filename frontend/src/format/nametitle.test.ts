// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { describe, expect, it } from "vitest";
import { firstWordOfName, withoutTitles } from "./nametitle";

describe("withoutTitles", () => {
  it.each([
    ["Dr. Sofia Meier", "Sofia Meier"],
    ["DR. Sofia Meier", "Sofia Meier"],
    ["Dr Sofia Meier", "Sofia Meier"],
    ["Prof. Dr. Jan Weber", "Jan Weber"],
    ["Mag. Eva Huber", "Eva Huber"],
    ["Dipl.-Ing. Max Bauer", "Max Bauer"],
    ["Dr.-Ing. Max Bauer", "Max Bauer"],
    ["PGS.TS. Nguyễn Văn An", "Nguyễn Văn An"],
    ["GS.TS Nguyễn Văn An", "Nguyễn Văn An"],
    ["Dr. med. Anna Schmidt", "Anna Schmidt"],
    ["Dr. rer. nat. Jan Weber", "Jan Weber"],
    ["Prof. Dr. h.c. Eva Lang", "Eva Lang"],
  ])("drops the titles of %s", (name, rest) => {
    expect(withoutTitles(name.split(" ")).join(" ")).toBe(rest);
  });

  it.each([
    "Sofia Meier",
    "Mag Olsen",
    "Ing Verhoeven",
    "J. Robert Hale",
    "Med. Anna Schmidt",
    "med. Anna Schmidt",
    "Sofia Dr. Meier",
  ])("leaves %s whole", (name) => {
    expect(withoutTitles(name.split(" ")).join(" ")).toBe(name);
  });

  it("keeps an upper-case initial after a title", () => {
    expect(withoutTitles(["Dr.", "C.", "Weber"])).toEqual(["C.", "Weber"]);
  });

  it("leaves nothing of a title alone", () => {
    expect(withoutTitles(["Prof.", "Dr."])).toEqual([]);
  });
});

describe("firstWordOfName", () => {
  it("reads the first word after the titles, across any spacing", () => {
    expect(firstWordOfName("  Dr.  Anne\u00a0Weiss ")).toBe("Anne");
    expect(firstWordOfName("Nguyễn Thu Hà")).toBe("Nguyễn");
  });

  it("answers an empty word for a title alone or a blank name", () => {
    expect(firstWordOfName("Dr.")).toBe("");
    expect(firstWordOfName("  ")).toBe("");
  });
});
