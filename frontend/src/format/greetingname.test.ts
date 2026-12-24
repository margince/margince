// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { describe, expect, it } from "vitest";
import { greetingNameOf } from "./greetingname";

describe("greetingNameOf", () => {
  it("uses a name or neutral greeting when an imported address occupies a name field", () => {
    expect(
      greetingNameOf({
        greeting_name: "ava@example.test",
        display_name: "Ava Rivers",
      }),
    ).toBe("Ava");
    expect(greetingNameOf({ display_name: "ava@example.test" })).toBeNull();
  });
  it("greets the name a colleague chose", () => {
    expect(
      greetingNameOf({
        greeting_name: "Sofia",
        display_name: "Dr. Sofia Meier",
      }),
    ).toBe("Sofia");
  });

  it("falls back to the display name's first word when none was chosen", () => {
    expect(greetingNameOf({ display_name: "  Ada Lovelace " })).toBe("Ada");
    expect(
      greetingNameOf({ greeting_name: null, display_name: "Ada Lovelace" }),
    ).toBe("Ada");
  });

  // A blank greeting name is not a choice; greeting " " would greet nobody.
  it("reads a blank greeting name as none", () => {
    expect(
      greetingNameOf({ greeting_name: "   ", display_name: "Ada Lovelace" }),
    ).toBe("Ada");
  });

  it("answers null when nothing names the seat", () => {
    expect(greetingNameOf(undefined)).toBeNull();
    expect(greetingNameOf({ display_name: "  " })).toBeNull();
  });
});

it("greets a Vietnamese colleague by the given name, written last", () => {
  expect(greetingNameOf({ display_name: "Phan Phương Chi" })).toBe("Chi");
  expect(greetingNameOf({ display_name: "Nguyen Van An" })).toBe("An");
  expect(greetingNameOf({ display_name: "Đặng Thu Hà" })).toBe("Hà");
  expect(greetingNameOf({ display_name: "Anna Le" })).toBe("Anna");
  expect(greetingNameOf({ display_name: "Nguyen" })).toBe("Nguyen");
  expect(greetingNameOf({ display_name: "Thai Nguyen" })).toBe("Thai");
});

it.each(["van Dijk", "von der Au"])(
  "greets %s by the whole surname",
  (name) => {
    expect(greetingNameOf({ display_name: name })).toBe(name);
  },
);

describe("a display name with a title in front", () => {
  it.each([
    ["Dr. Sofia Meier", "Sofia"],
    ["Prof. Dr. Jan Weber", "Jan"],
    ["TS. Nguyễn Thu Hà", "Hà"],
    ["Dr Sofia Meier", "Sofia"],
    ["DR. Sofia Meier", "Sofia"],
    ["Dipl.-Ing. Max Bauer", "Max"],
    ["Dr.-Ing. Max Bauer", "Max"],
    ["PGS.TS. Nguyễn Văn An", "An"],
    ["Dr. med. Anna Schmidt", "Anna"],
    ["Dr. rer. nat. Jan Weber", "Jan"],
    ["Prof. Dr. h.c. Eva Lang", "Eva"],
    ["Mag. Eva Huber", "Eva"],
    ["Dr. C. Weber", "C."],
    ["Dr. van Dijk", "van Dijk"],
    ["Dr. von der Au", "von der Au"],
    ["Dr. Van Dijk", "Van Dijk"],
    ["Dr. Al Gore", "Al Gore"],
    ["Dr. Jan van Dijk", "Jan"],
    ["Dr. Le Van Minh", "Minh"],
    ["Dr. Le Minh", "Minh"],
    ["Dr. Van", "Van"],
    ["Dr med Weiss", "Weiss"],
    ["Dr rer nat Jan Weber", "Jan"],
    ["Dr. Phil Weiss", "Phil"],
    ["Dipl Weber", "Weber"],
    ["Dipl Ing Weber", "Weber"],
    ["Dr Ing Weber", "Weber"],
    ["Dipl Ing Anna Weber", "Anna"],
    ["PGS TS Nguyễn Văn An", "An"],
    ["Dr. Mag Olsen", "Olsen"],
  ])("greets %s as %s", (display_name, name) => {
    expect(greetingNameOf({ display_name })).toBe(name);
  });

  it.each([
    ["Mag Olsen", "Mag"],
    ["Ing Verhoeven", "Ing"],
    ["TS Nguyen", "TS"],
    ["J. Robert Hale", "J."],
    ["Med. Anna Schmidt", "Med."],
    ["Van Nguyen", "Van"],
    ["Al Gore", "Al"],
    ["van", "van"],
  ])("reads the first word of %s as a name", (display_name, name) => {
    expect(greetingNameOf({ display_name })).toBe(name);
  });

  it.each(["Dr.", "Prof. Dr.", "Dr. sofia@example.test"])(
    "finds no name in %s",
    (display_name) => {
      expect(greetingNameOf({ display_name })).toBeNull();
    },
  );
});
