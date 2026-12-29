/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import "@testing-library/jest-dom/vitest";

import { cleanup, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it } from "vitest";
import { LocaleProvider } from "../i18n";
import { Button, OverflowMenu } from "./atoms";
import { ListPopover } from "./listpopover";
import { useCloseOverflowMenu } from "./overflowmenu";

afterEach(cleanup);

// A pick in a list an item opened closes the menu too.
function MoveToStage() {
  const closeMenu = useCloseOverflowMenu();
  return (
    <ListPopover
      label="Move deal along"
      title="Move deal along"
      searchLabel="Pick a stage"
      options={[
        { id: "qualified", name: "Qualified" },
        { id: "won", name: "Won" },
      ]}
      selected="qualified"
      onPick={(_stage, done) => {
        done();
        closeMenu();
      }}
    />
  );
}

describe("OverflowMenu", () => {
  it("marks its trigger expanded once the items are open", async () => {
    const user = userEvent.setup({ delay: null });
    render(
      <LocaleProvider initial="en">
        <OverflowMenu label="More actions">
          <Button>Merge with…</Button>
        </OverflowMenu>
      </LocaleProvider>,
    );
    const trigger = screen.getByRole("button", { name: "More actions" });
    expect(trigger).toHaveAttribute("aria-expanded", "false");

    await user.click(trigger);

    expect(
      await screen.findByRole("button", { name: "Merge with…" }),
    ).toBeVisible();
    expect(trigger).toHaveAttribute("aria-expanded", "true");
  });

  it("speaks a glyph trigger's name once, though its tip shows it", async () => {
    const user = userEvent.setup({ delay: null });
    render(
      <LocaleProvider initial="en">
        <OverflowMenu label="More actions">
          <Button>Merge with…</Button>
        </OverflowMenu>
      </LocaleProvider>,
    );

    await user.tab();

    const trigger = screen.getByRole("button", { name: "More actions" });
    expect(trigger).toHaveFocus();
    expect(await screen.findByRole("tooltip")).toHaveTextContent(
      "More actions",
    );
    expect(trigger).toHaveAccessibleDescription("");
  });

  it.each([
    { face: "three dots", text: undefined },
    { face: "a printed verb", text: "Edit" },
  ])("points $face at a refusal while one stands", ({ text }) => {
    const menu = (describedBy?: string) => (
      <LocaleProvider initial="en">
        <OverflowMenu
          label="Edit picture"
          text={text}
          describedBy={describedBy}
        >
          <Button>Upload picture</Button>
        </OverflowMenu>
        <p id="refusal">Use a file up to 5 MB.</p>
      </LocaleProvider>
    );
    const { rerender } = render(menu("refusal"));
    const trigger = screen.getByRole("button", { name: "Edit picture" });
    expect(trigger).toHaveAccessibleDescription("Use a file up to 5 MB.");

    rerender(menu());
    expect(trigger).not.toHaveAttribute("aria-describedby");
  });

  it("stays open while a nested list opens, then closes and refocuses its trigger on a pick", async () => {
    const user = userEvent.setup({ delay: null });
    render(
      <LocaleProvider initial="en">
        <OverflowMenu label="More actions">
          <MoveToStage />
          <Button>Merge with…</Button>
        </OverflowMenu>
      </LocaleProvider>,
    );
    const trigger = screen.getByRole("button", { name: "More actions" });
    await user.click(trigger);
    await user.click(
      await screen.findByRole("button", { name: "Move deal along" }),
    );
    expect(trigger).toHaveAttribute("aria-expanded", "true");

    await user.click(await screen.findByRole("option", { name: "Won" }));

    expect(trigger).toHaveAttribute("aria-expanded", "false");
    expect(trigger).toHaveFocus();
  });
});
