/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { cleanup, render } from "@testing-library/react";
import { afterEach, expect, it } from "vitest";
import { ScoreWords } from "./scorewords";

afterEach(cleanup);

it("reads as one line: the name, the figure and what it counts to", () => {
  const { container } = render(
    <ScoreWords percent={39} figure="39" after="of 100">
      Potential
    </ScoreWords>,
  );
  expect(container.textContent).toBe("Potential 39 of 100");
  expect(container.querySelector("svg")).toBeNull();
});

it("fills the meter to the score and keeps it from a screen reader", () => {
  const { container } = render(
    <ScoreWords percent={0} figure="0%" meter>
      Chance
    </ScoreWords>,
  );
  expect(container.textContent).toBe("Chance 0%");
  const meter = container.querySelector("svg");
  expect(meter?.getAttribute("aria-hidden")).toBe("true");
  expect(
    [...(meter?.querySelectorAll("rect") ?? [])].map((r) =>
      r.getAttribute("width"),
    ),
  ).toEqual(["100", "0"]);
});
