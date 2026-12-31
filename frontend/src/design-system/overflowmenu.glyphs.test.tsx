/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import "@testing-library/jest-dom/vitest";
import { cleanup, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import type { ReactNode } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { en } from "../i18n/en";
import { Button } from "./atoms";
import { menuFaults } from "./menufaults";
import { type MenuGlyphs, MenuRows } from "./menurows";
import { Modal } from "./modal";
import { MenuGroup, OverflowMenu } from "./overflowmenu";

afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
});

const glyphOf = (name: string) =>
  screen.getByRole("button", { name }).querySelector(".action-glyph");

async function opened(glyphs: MenuGlyphs | undefined, rows: ReactNode) {
  const user = userEvent.setup();
  render(
    <OverflowMenu label={en["record.moreActions"]} glyphs={glyphs}>
      {rows}
    </OverflowMenu>,
  );
  await user.click(
    screen.getByRole("button", { name: en["record.moreActions"] }),
  );
  return user;
}

describe("a button that names its action", () => {
  it("draws its glyph as a row of a menu of glyphs, and nowhere else", async () => {
    render(<Button action="archive">Archive</Button>);
    expect(glyphOf("Archive")).toBeNull();
    cleanup();
    await opened("action", <Button action="archive">Archive</Button>);
    const glyph = glyphOf("Archive");
    expect(glyph).toHaveAttribute("aria-hidden", "true");
    expect(glyph).toHaveAttribute("data-action", "archive");
  });

  it("draws no mark in place of its own when refused outside a menu", () => {
    render(
      <Button action="archive" reason="An archived record takes no writes.">
        Archive
      </Button>,
    );
    expect(
      screen.getByRole("button", { name: "Archive" }).querySelector("svg"),
    ).toBeNull();
  });

  it("gives its lead to the turning mark while its write is out", async () => {
    await opened(
      "action",
      <Button action="archive" pending>
        Archive
      </Button>,
    );
    expect(glyphOf("Archive")).toBeNull();
    expect(document.querySelector(".busy-mark")).not.toBeNull();
  });
});

describe("a menu's rows", () => {
  it("keep their glyph when refused, with the reason as a line", async () => {
    await opened(
      "action",
      <Button action="share" reason="An archived record takes no writes.">
        Share
      </Button>,
    );
    expect(glyphOf("Share")).not.toBeNull();
    expect(document.querySelector(".btn-reason")).toBeNull();
    expect(
      screen.getByText("An archived record takes no writes."),
    ).toBeVisible();
  });

  it("draw no glyph in a menu of words, nor in one that states nothing", async () => {
    await opened("none", <Button action="share">Share</Button>);
    expect(glyphOf("Share")).toBeNull();
    cleanup();
    await opened(undefined, <Button action="share">Share</Button>);
    expect(glyphOf("Share")).toBeNull();
  });

  it("are walked by the arrows past a group's separator", async () => {
    const user = await opened(
      "action",
      <>
        <MenuGroup>
          <Button action="addTask">Add task</Button>
        </MenuGroup>
        <MenuGroup>
          <Button action="copyLink">Copy link</Button>
        </MenuGroup>
      </>,
    );
    expect(screen.getAllByRole("separator")).toHaveLength(2);
    screen.getByRole("button", { name: "Add task" }).focus();
    await user.keyboard("{ArrowDown}");
    expect(screen.getByRole("button", { name: "Copy link" })).toHaveFocus();
  });

  it("report a row with no glyph in a menu of glyphs, once", async () => {
    const said = vi.spyOn(console, "error").mockImplementation(() => undefined);
    await opened(
      "action",
      <>
        <Button action="merge">Merge</Button>
        <Button>Export</Button>
      </>,
    );
    const told = said.mock.calls.filter(([text]) =>
      String(text).startsWith("OverflowMenu"),
    );
    expect(told).toEqual([
      [
        'OverflowMenu "More actions": "Export" has no action= glyph in a menu that draws them',
      ],
    ]);
  });
});

describe("a dialog a menu's row opened", () => {
  it("draws its buttons as buttons again, their reason a button's own", () => {
    render(
      <MenuRows glyphs="none">
        <Modal open onClose={() => undefined} labelledBy="x" intent="form">
          <Button action="archive" reason="This record is archived already.">
            Archive
          </Button>
        </Modal>
      </MenuRows>,
    );
    expect(document.querySelector(".btn-reason")).not.toBeNull();
  });
});

describe("the faults read off a drawn panel", () => {
  const panelOf = (markup: string) => {
    const panel = document.createElement("div");
    panel.innerHTML = markup;
    return panel;
  };
  const row = (key: string | null, words: string) =>
    `<button class="btn">${key ? `<svg class="action-glyph" data-action="${key}"></svg>` : ""}${words}</button>`;

  it("refuse two keys that draw one glyph, and let one key repeat", () => {
    expect(
      menuFaults(
        panelOf(row("edit", "Edit") + row("rename", "Rename")),
        "action",
      ),
    ).toEqual(["edit and rename draw one glyph in one menu"]);
    expect(
      menuFaults(
        panelOf(row("snooze", "Snooze") + row("snooze", "Snooze for 3 days")),
        "action",
      ),
    ).toEqual([]);
  });

  it("refuse a row outside the groups of a grouped menu, in any menu", () => {
    const panel = panelOf(
      `${row(null, "Loose")}<div class="overflow-menu-group">${row(null, "Held")}</div>`,
    );
    expect(menuFaults(panel, "none")).toEqual([
      '"Loose" sits outside every MenuGroup of a grouped menu',
    ]);
  });

  it("count a busy row's turning mark as its lead", () => {
    const panel = panelOf(
      `<button class="btn"><svg class="busy-mark"></svg>Pause</button>`,
    );
    expect(menuFaults(panel, "action")).toEqual([]);
  });
});
