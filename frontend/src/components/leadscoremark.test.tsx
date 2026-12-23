// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { LocaleProvider } from "../i18n";
import { LeadScoreMark } from "./leadscoremark";

function mark(score: number) {
  return render(
    <LocaleProvider initial="en">
      <LeadScoreMark
        lead={{ score, score_override_reason: "Reviewed by owner" }}
      />
    </LocaleProvider>,
  );
}

afterEach(cleanup);

describe("LeadScoreMark", () => {
  it.each([
    [100, "Hot"],
    [65, "Warm"],
    [40, "Cool"],
    [15, ""],
    [0, ""],
  ])("shows %i points with the band and override reason", (score, word) => {
    const { container } = mark(score);
    const image = screen.getByRole("img");
    expect(image).toHaveAccessibleName(
      [`Potential ${score}/100`, word, "Human override: Reviewed by owner"]
        .filter(Boolean)
        .join(" · "),
    );
    expect(image).toHaveTextContent(String(score));
    expect(container.querySelector("circle:last-child")).toHaveAttribute(
      "stroke-dasharray",
      `${score} 100`,
    );
  });
});
