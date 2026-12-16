// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { describe, expect, it } from "vitest";
import { subjectByMargince } from "./systemdisplay";

describe("whose words a task's subject is", () => {
  it("is Margince's when the server renders its own sentence for it", () => {
    expect(
      subjectByMargince({
        system_display: { locale: "en", subject: "Send Alice the offer" },
      }),
    ).toBe(true);
  });

  it("is Margince's when its model wrote the subject", () => {
    expect(
      subjectByMargince({
        system_display: { locale: "de", generated_parts: ["subject"] },
      }),
    ).toBe(true);
  });

  it("is the author's when only the body is Margince's, or nothing is", () => {
    expect(
      subjectByMargince({
        system_display: {
          locale: "en",
          body: "Alice asked twice.",
          generated_parts: ["body"],
        },
      }),
    ).toBe(false);
    expect(subjectByMargince({})).toBe(false);
  });
});
