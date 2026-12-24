// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { describe, expect, it } from "vitest";
import { shortNameOf, withoutTitles } from "./nametitle";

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
    ["Dr med Weiss", "Weiss"],
    ["Dr rer nat Jan Weber", "Jan Weber"],
    ["Dr. Phil Weiss", "Phil Weiss"],
    ["Dr. van Dijk", "van Dijk"],
    ["Dr. von der Au", "von der Au"],
    ["Dr. Van Dijk", "Van Dijk"],
    ["Dr. Al Gore", "Al Gore"],
    ["Dr. Jan van Dijk", "Jan van Dijk"],
    ["Dr. Le Van Minh", "Le Van Minh"],
    ["Dr. Le Minh", "Le Minh"],
    ["Dr. Van", "Van"],
    ["Dipl Weber", "Weber"],
    ["Ths Nguyen", "Nguyen"],
    ["Dipl Ing Weber", "Weber"],
    ["Dr Ing Weber", "Weber"],
    ["Dipl Ing Anna Weber", "Anna Weber"],
    ["Dipl-Ing Anna Weber", "Anna Weber"],
    ["PGS TS Nguyễn Văn An", "Nguyễn Văn An"],
    ["Dr. Mag Olsen", "Olsen"],
    ["Ms Mag Olsen", "Mag Olsen"],
    ["Mr. Ing Verhoeven", "Ing Verhoeven"],
    ["Mr phil Collins", "phil Collins"],
    ["Mr Dr med Weiss", "Weiss"],
    ["Dipl Kfm Weber", "Weber"],
    ["Dipl Ing FH Weber", "Weber"],
    ["Prof Dr Ir Jansen", "Jansen"],
    ["Prof Dr PD Weiss", "Weiss"],
    ["Dr. med.univ. Anna Huber", "Anna Huber"],
    ["Dr. theol.habil. Weiss", "Weiss"],
    ["Dipl.-Kfm. Weber", "Weber"],
    ["Dipl-Kfm Weber", "Weber"],
    ["Univ-Prof Weiss", "Weiss"],
    ["Dr. Univ. Weiss", "Weiss"],
    ["Ir. Jansen", "Jansen"],
    ["Drs Jansen", "Jansen"],
    ["Univ.-Prof. Dr. Weiss", "Weiss"],
    ["Dr med univ Anna Huber", "Anna Huber"],
    ["Prof Dr theol mult Weiss", "Weiss"],
  ])("drops the titles of %s", (name, rest) => {
    expect(withoutTitles(name.split(" ")).join(" ")).toBe(rest);
  });

  it.each([
    "Sofia Meier",
    "Mag Olsen",
    "Ing Verhoeven",
    "TS Nguyen",
    "PD Weber",
    "Inf. Weber",
    "Univ. Wien",
    "Univ. Bibliothek Wien",
    "J. Robert Hale",
    "Med. Anna Schmidt",
    "med. Anna Schmidt",
    "Sofia Dr. Meier",
    "van Dijk",
    "von der Au",
    "Van Nguyen",
    "Al Gore",
    "van",
    "Mag med",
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

describe("shortNameOf", () => {
  it.each([
    ["Dr. van Dijk", "van Dijk"],
    ["Dr. von der Au", "von der Au"],
    ["Dr. Van Dijk", "Van Dijk"],
    ["van Dijk", "van Dijk"],
    ["von der Au", "von der Au"],
    ["Van Nguyen", "Van"],
    ["Al Gore", "Al"],
    ["Dr. Al Gore", "Al Gore"],
    ["Dr. Jan van Dijk", "Jan"],
    ["Dr. Le Van Minh", "Le Van Minh"],
    ["Dr. Le Minh", "Le Minh"],
    ["van", "van"],
    ["Dr. Van", "Van"],
    ["Dr med Weiss", "Weiss"],
    ["Dr rer nat Jan Weber", "Jan"],
    ["Dr. Phil Weiss", "Phil"],
    ["Mag Olsen", "Mag"],
    ["Ing Verhoeven", "Ing"],
    ["TS Nguyen", "TS"],
    ["Dipl Ing Weber", "Weber"],
    ["Dr Ing Weber", "Weber"],
    ["Dipl Ing Anna Weber", "Anna"],
    ["Dr. Mag Olsen", "Olsen"],
  ])("calls %s %s", (name, short) => {
    expect(shortNameOf(name)).toBe(short);
  });

  it("reads the name across any spacing", () => {
    expect(shortNameOf("  Dr.  Anne\u00a0Weiss ")).toBe("Anne");
    expect(shortNameOf(" Dr.  van\u00a0 Dijk ")).toBe("van Dijk");
    expect(shortNameOf("Nguyễn Thu Hà")).toBe("Nguyễn");
  });

  it("answers an empty word for a title alone or a blank name", () => {
    expect(shortNameOf("Dr.")).toBe("");
    expect(shortNameOf("  ")).toBe("");
  });
});
