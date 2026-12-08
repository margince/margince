/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import "@testing-library/jest-dom/vitest";
import { cleanup, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, it, vi } from "vitest";
import { en as englishCopy } from "../i18n/en";
import { MENU_EDGE_GAP } from "./anchored";
import { type ListChip, ListTable } from "./listtable";
import { columns, render } from "./listtable.testkit";

// An applied filter's menus leave the list for the body and hang beside their
// segment. Inside the content column the navigation beside it covered them.

afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
});

const chips: readonly ListChip[] = [
  {
    key: "owner",
    label: "Owner",
    allLabel: "Any owner",
    options: [{ value: "me", label: "You" }],
  },
];

function mountApplied() {
  return render(
    <ListTable
      rows={[]}
      columns={columns}
      rowKey={(row) => row.id}
      unit="rows"
      chips={chips}
      chosen={{ owner: "me" }}
    />,
  );
}

// The open one: the value menu, closed, carries the same heading.
const openMenu = () =>
  screen
    .getAllByRole("group", { name: "Owner" })
    .find((menu) => menu.classList.contains("open"));

const more = () =>
  screen.getByRole("button", { name: "More actions for the Owner filter" });

it("draws the chip's menu on the body, fixed beside its segment", async () => {
  const user = userEvent.setup();
  const { container } = mountApplied();
  await user.click(more());
  const menu = openMenu();
  expect(menu).toHaveClass("lt-menu", "anchored");
  expect(menu?.parentElement).toBe(document.body);
  expect(container.contains(menu ?? null)).toBe(false);
});

it("keeps a menu that opens from a chip at the content's left edge inside the window", async () => {
  // The chip sits right of the navigation; its menu is wider than the room to
  // the left of the button it hangs from.
  vi.spyOn(HTMLElement.prototype, "getBoundingClientRect").mockReturnValue(
    DOMRect.fromRect({ x: 10, y: 100, width: 30, height: 24 }),
  );
  vi.spyOn(HTMLElement.prototype, "offsetWidth", "get").mockReturnValue(250);
  const user = userEvent.setup();
  mountApplied();
  await user.click(more());
  expect(openMenu()?.style.left).toBe(`${MENU_EDGE_GAP}px`);
  expect(openMenu()?.style.top).toBe(`${124 + MENU_EDGE_GAP}px`);
});

it("carries Tab from the trigger into the menu and back", async () => {
  const user = userEvent.setup();
  mountApplied();
  await user.click(more());
  expect(more()).toHaveFocus();
  await user.tab();
  const remove = screen.getByRole("button", {
    name: englishCopy["table.deleteFilter"],
  });
  expect(remove).toHaveFocus();
  await user.tab({ shift: true });
  expect(more()).toHaveFocus();
  // Past the menu's last stop, Tab goes on to what follows the trigger.
  await user.tab();
  await user.tab();
  expect(document.activeElement).not.toBe(document.body);
  expect(openMenu()?.contains(document.activeElement)).toBe(false);
  expect(document.activeElement).not.toBe(more());
});

it("closes on Escape and gives focus back to the trigger", async () => {
  const user = userEvent.setup();
  mountApplied();
  await user.click(more());
  await user.tab();
  await user.keyboard("{Escape}");
  expect(openMenu()).toBeUndefined();
  expect(more()).toHaveFocus();
});

it("takes Shift+Tab from the chosen value back to its trigger", async () => {
  const user = userEvent.setup();
  const { container } = render(
    <ListTable
      rows={[]}
      columns={columns}
      rowKey={(row) => row.id}
      unit="rows"
      chips={[
        {
          key: "owner",
          label: "Owner",
          allLabel: "Any owner",
          options: [
            { value: "ada", label: "Ada" },
            { value: "me", label: "You" },
          ],
        },
      ]}
      chosen={{ owner: "me" }}
    />,
  );
  const trigger = container.querySelector<HTMLElement>(".lt-frow-value");
  if (!trigger) {
    throw new Error("the value trigger did not render");
  }
  await user.click(trigger);
  // Tab reaches a radio group at its chosen radio, past the unchosen above it.
  await user.tab();
  const chosen = openMenu()?.querySelector<HTMLElement>("input:checked");
  chosen?.focus();
  await user.tab({ shift: true });
  expect(trigger).toHaveFocus();
});
