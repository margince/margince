// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { composeStories } from "@storybook/react-vite";
import { cleanup, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, it, vi } from "vitest";
import { en } from "../../i18n/en";
import { pretendReaderZone } from "../../testing/readerzone.testkit";
import * as stories from "./contacthowitstands.stories";

afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
});

const { DayOnlyVisit, GoneQuietAfterWarming } = composeStories(stories);

// Fourteen hours ahead of UTC, so the stored noon is already the next day for
// this reader. A day entry still reads its own date.
it("names a visit logged by its day without a clock", async () => {
  pretendReaderZone("Pacific/Kiritimati");
  render(<DayOnlyVisit />);

  await userEvent.click(
    await screen.findByRole("button", { name: "Note, 13 Aug" }),
  );
  const row = (await screen.findAllByText("Site visit"))
    .map((subject) => subject.closest("li"))
    .find((item) => item !== null);
  expect(row?.textContent).toMatch(/13 Aug/);
  expect(row?.textContent).not.toMatch(/\d{1,2}:\d{2}/);
});

it("does not print a band move that points the other way from the heading", async () => {
  render(<GoneQuietAfterWarming />);

  await screen.findByText(en["contact.moment.rule.gone_quiet"]);
  expect(
    screen.queryByText("The relationship moved from weak to moderate."),
  ).toBeNull();
});
