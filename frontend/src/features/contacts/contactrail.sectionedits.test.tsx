// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { composeStories } from "@storybook/react-vite";
import { cleanup, render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, it } from "vitest";
import * as stories from "./contactrail.stories";

afterEach(cleanup);

const { SectionEdits, SectionEditsReadOnly } = composeStories(stories);

it("ends each section that holds a changeable field in Edit", async () => {
  render(<SectionEdits />);

  for (const name of [
    "Edit About",
    "Edit Address",
    "Edit Ownership",
    "Edit Consent and channels",
  ]) {
    expect(await screen.findByRole("button", { name })).toBeVisible();
  }
});

it("keeps the address out of the About dialog", async () => {
  render(<SectionEdits />);

  await userEvent.click(
    await screen.findByRole("button", { name: "Edit About" }),
  );
  const dialog = await screen.findByRole("dialog", { name: "About" });

  expect(within(dialog).queryByRole("textbox", { name: "City" })).toBeNull();
});

it("offers a reader without the write grant no Edit", async () => {
  render(<SectionEditsReadOnly />);

  await screen.findByText("Head of Fleet");
  expect(screen.queryByRole("button", { name: /^Edit / })).toBeNull();
});
