// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import {
  cleanup,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it } from "vitest";
import { pickOption } from "../design-system/select-testing";
import { Rail } from "./railfield.testkit";

afterEach(cleanup);

describe("a record's rail field", () => {
  it("offers each value as a Change button and keeps a link a link", async () => {
    render(<Rail />);
    expect(
      await screen.findByRole("button", {
        name: "Change Name Fleet renewal 2027",
      }),
    ).toBeInTheDocument();
    expect(
      screen.getByRole("link", { name: /brandt\.example/ }),
    ).toHaveAttribute("href", "https://brandt.example/");
  });

  it("lets a reader copy values and follow links without offering edits", async () => {
    render(<Rail canEdit={false} />);
    expect(
      await screen.findByRole("link", { name: /brandt\.example/ }),
    ).toBeInTheDocument();
    expect(
      screen.getByRole("button", { name: "Copy Name" }),
    ).toBeInTheDocument();
    for (const button of screen.getAllByRole("button")) {
      expect(button).toHaveAccessibleName(/^Copy /);
    }
  });

  it("holds a choice's pick until Save", async () => {
    const user = userEvent.setup();
    render(<Rail />);
    await user.click(
      await screen.findByRole("button", { name: /^Change Stage/ }),
    );
    const dialog = await screen.findByRole("dialog", { name: "Stage" });
    await pickOption(user, within(dialog).getByRole("combobox"), "Won");
    expect(
      screen.getByRole("button", { name: "Change Stage Proposal" }),
    ).toBeInTheDocument();
    await user.click(within(dialog).getByRole("button", { name: "Save" }));
    expect(
      await screen.findByRole("button", { name: "Change Stage Won" }),
    ).toBeInTheDocument();
  });

  it("opens the edit form from a link's pill", async () => {
    const user = userEvent.setup();
    render(<Rail />);
    await user.click(
      await screen.findByRole("button", { name: /^Change Website/ }),
    );
    const dialog = await screen.findByRole("dialog", { name: "Website" });
    await waitFor(() =>
      expect(
        within(dialog).getByDisplayValue("https://brandt.example/"),
      ).toBeInTheDocument(),
    );
  });
});
