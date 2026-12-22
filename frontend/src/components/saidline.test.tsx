/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, expect, it } from "vitest";
import { LocaleProvider } from "../i18n";
import type { Said } from "../lib/writtenby";
import { SaidLine } from "./saidline";

afterEach(cleanup);

const show = (said: Said) =>
  render(
    <LocaleProvider initial="en">
      <SaidLine said={said} />
    </LocaleProvider>,
  );

it("sets a rule's words as plain text", () => {
  show({ text: "The last exchange was yesterday.", voice: false });
  const words = screen.getByText("The last exchange was yesterday.");
  expect(words.tagName).toBe("P");
  expect(document.querySelector("[data-voice]")).toBeNull();
});

it("sets a model's words in the voice, and a task's title before them outside it", () => {
  show({ text: "The board meets at noon.", voice: true, before: "Send scope" });
  expect(
    screen.getByText("The board meets at noon.").closest("[data-voice]"),
  ).not.toBeNull();
  expect(screen.getByText("Send scope").closest("[data-voice]")).toBeNull();
});

it("draws nothing for a sentence with no words", () => {
  const { container } = show({ text: "", voice: true });
  expect(container.childElementCount).toBe(0);
});
