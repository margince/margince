// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// How a test reads and presses the one row on screen.

import { screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { findRowMenu } from "../../testing/worklist.testkit";

/** What the row says beside its name. */
export const rowDetail = () =>
  document.querySelector(".work-row-detail")?.textContent ?? "";

/** The row's time in full, as a screen reader hears it. */
export const rowTime = () =>
  document.querySelector(".work-row-time .sr-only")?.textContent ?? "";

/** Presses the row and answers with the drawer it opens. */
export async function openDetails(
  name: string | RegExp | ((name: string) => boolean),
): Promise<HTMLElement> {
  await userEvent.setup().click(await screen.findByRole("button", { name }));
  return screen.findByRole("dialog");
}

/** Where the links of a drawer lead. */
export const linksIn = (drawer: HTMLElement): (string | null)[] =>
  [...drawer.querySelectorAll("a")].map((link) => link.getAttribute("href"));

/** Opens the row's menu and answers with its lines, in order. */
export async function openRowMenu(): Promise<HTMLElement[]> {
  const trigger = await findRowMenu();
  await userEvent.setup().click(trigger);
  const panel = document.getElementById(
    trigger.getAttribute("aria-controls") ?? "",
  );
  return [...(panel?.querySelectorAll<HTMLElement>("button, a") ?? [])];
}

/** The words of the row's menu. */
export const rowMenuLines = async () =>
  (await openRowMenu()).map((line) => line.textContent ?? "");

/** Presses one verb of the row's menu. */
export async function pressInRowMenu(name: string | RegExp): Promise<void> {
  await openRowMenu();
  await userEvent.setup().click(await screen.findByRole("button", { name }));
}
