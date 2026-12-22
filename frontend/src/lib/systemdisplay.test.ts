// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { describe, expect, it } from "vitest";
import {
  bodyByModel,
  subjectByMargince,
  subjectByModel,
} from "./systemdisplay";

describe("whose words a task's subject is", () => {
  it("is Margince's when the server says it wrote the subject", () => {
    expect(
      subjectByMargince({
        system_display: {
          locale: "en",
          subject: "Send Alice the offer",
          subject_by_system: true,
        },
      }),
    ).toBe(true);
  });

  it("is the author's when the server does not say so, whatever else the display carries", () => {
    expect(
      subjectByMargince({
        system_display: {
          locale: "en",
          body: "Alice asked twice.",
          generated_parts: ["body"],
          subject_by_system: false,
        },
      }),
    ).toBe(false);
    expect(subjectByMargince({ system_display: { locale: "en" } })).toBe(false);
    expect(subjectByMargince({})).toBe(false);
  });

  it("is a model's only for the part the server names as generated", () => {
    const template = {
      system_display: { locale: "en", subject_by_system: true } as const,
    };
    expect(subjectByModel(template)).toBe(false);
    expect(bodyByModel(template)).toBe(false);
    const body: Parameters<typeof bodyByModel>[0] = {
      system_display: { locale: "en", generated_parts: ["body"] },
    };
    expect(bodyByModel(body)).toBe(true);
    expect(subjectByModel(body)).toBe(false);
  });
});
