/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { cleanup, render, screen } from "@testing-library/react";
import type { ComponentProps } from "react";
import { afterEach, expect, it } from "vitest";
import { LocaleProvider } from "../i18n";
import { en } from "../i18n/en";
import { DealSay } from "./dealsay";

afterEach(cleanup);

const draw = (props: ComponentProps<typeof DealSay>) =>
  render(
    <LocaleProvider initial="en">
      <DealSay {...props} />
    </LocaleProvider>,
  );

it.each([true, false])(
  "draws an absence as text nobody speaks (inline %s)",
  (inline) => {
    draw({ words: { plain: "No next step recorded." }, inline });
    expect(screen.getByText("No next step recorded.")).toBeTruthy();
    expect(document.querySelector("[data-voice]")).toBeNull();
  },
);

it.each([
  [true, "voiceKind.suggestion"],
  [false, "voiceKind.insight"],
] as const)("names a step apart from a reading (step %s)", (step, kind) => {
  draw({ words: { said: "Call Ana", step } });
  expect(screen.getByRole("note").textContent).toContain(en[kind]);
});

it("draws the meta line alone where there are no words", () => {
  const { container } = draw({ words: {}, inline: true, meta: "Mail · 2 Dec" });
  expect(container.textContent).toBe("Mail · 2 Dec");
});

it("draws nothing where there is nothing to draw", () => {
  expect(draw({ words: {} }).container.innerHTML).toBe("");
});

it.each([true, false])(
  "keeps the buyer's quote out of the bubble Margince speaks in (inline %s)",
  (inline) => {
    draw({ words: { said: "On hold.", quote: "“Next week.”" }, inline });
    expect(screen.getByText("On hold.").closest("[data-voice]")).not.toBeNull();
    expect(screen.getByText("“Next week.”").closest("[data-voice]")).toBeNull();
  },
);
