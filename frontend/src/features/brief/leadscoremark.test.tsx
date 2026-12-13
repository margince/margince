// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { LocaleProvider } from "../../i18n";
import { LeadScoreMark } from "./leadscoremark";

function mark(score: number) {
  return render(
    <LocaleProvider initial="en">
      <LeadScoreMark score={score} />
    </LocaleProvider>,
  );
}

afterEach(cleanup);

describe("LeadScoreMark", () => {
  it.each([
    [90, "Hot", 3],
    [65, "Warm", 2],
    [40, "Cool", 1],
  ])("draws score %i as %s with %i bars lit", (score, word, lit) => {
    const { container } = mark(score);
    const image = screen.getByRole("img", { name: word });
    expect(image).toHaveAttribute("title", word);
    expect(container.querySelectorAll("i[data-on]")).toHaveLength(lit);
  });

  it("draws nothing below the lowest band", () => {
    const { container } = mark(39);
    expect(container).toBeEmptyDOMElement();
  });
});
