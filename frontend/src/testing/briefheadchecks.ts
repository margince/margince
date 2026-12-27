// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { expect, waitFor, within } from "storybook/test";
import { en } from "../i18n/en";
import { PHONE_MAX_WIDTH, widthMedia } from "../lib/viewport";

// The width at which brief.css stacks the head and drops the dial under it.
const HEAD_STACK_MAX_PX = 640;

function viewDial(canvas: HTMLElement) {
  const phone = globalThis.matchMedia(widthMedia(PHONE_MAX_WIDTH)).matches;
  if (phone)
    return within(canvas).findByRole("button", {
      name: (name) =>
        name === en["brief.view.weeklyReport"] ||
        name === en["brief.view.morning"],
    });
  return within(canvas).findByRole("group", { name: en["brief.view.label"] });
}

function drawn(rect: DOMRect | null | undefined, what: string): DOMRect {
  if (!rect) throw new Error(`the head drew no ${what}`);
  return rect;
}

/** The view dial ends the head's last line, or stands under the head on a phone. */
export async function expectDialPlacement(canvasElement: HTMLElement) {
  const dial = await viewDial(canvasElement);
  const at = dial.getBoundingClientRect();
  const glance = dial.closest(".glance");
  const head = drawn(
    glance?.querySelector(".glance-head")?.getBoundingClientRect(),
    "head",
  );
  if (globalThis.matchMedia(`(max-width: ${HEAD_STACK_MAX_PX}px)`).matches) {
    await expect(at.top).toBeGreaterThanOrEqual(head.bottom - 0.5);
    return;
  }
  const end = drawn(glance?.getBoundingClientRect(), "glance").right;
  await expect(Math.abs(at.right - end)).toBeLessThan(1);
  await expect(at.left).toBeGreaterThanOrEqual(head.right - 0.5);
  await expect(at.bottom).toBeLessThanOrEqual(head.bottom + 0.5);
}

/** On Today the dial heads the page's top row, ending where the day's card ends. */
export async function expectTodayHeadRow(canvasElement: HTMLElement) {
  const dial = await viewDial(canvasElement);
  const row = drawn(dial.closest(".hz-head")?.getBoundingClientRect(), "row");
  const card = await waitFor(() =>
    drawn(
      canvasElement.querySelector(".hz-card")?.getBoundingClientRect(),
      "card",
    ),
  );
  await expect(Math.abs(row.right - card.right)).toBeLessThan(1);
  await expect(dial.getBoundingClientRect().bottom).toBeLessThanOrEqual(
    card.top,
  );
}

/** The weekly report runs the whole inner width of its work pane. */
export async function expectReportFillsPane(canvasElement: HTMLElement) {
  const { report, pane } = await waitFor(() => {
    const found = canvasElement.querySelector(
      ".brief-weekly-page .page-pane > .brief-report",
    );
    if (!found?.parentElement) {
      throw new Error("the weekly drew no report on a pane");
    }
    return { report: found, pane: found.parentElement };
  });
  const style = getComputedStyle(pane);
  const inset =
    Number.parseFloat(style.paddingLeft) +
    Number.parseFloat(style.paddingRight);
  await expect(
    Math.abs(report.getBoundingClientRect().width - (pane.clientWidth - inset)),
  ).toBeLessThan(1);
}
