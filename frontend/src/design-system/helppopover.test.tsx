/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { cleanup, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, it } from "vitest";
import { HelpPopover } from "./helppopover";

afterEach(cleanup);

it("names its glyph by the label and shows the explanation once pressed", async () => {
  const user = userEvent.setup();
  render(
    <HelpPopover label="About the signing secret">
      <p>Margince signs every delivery with this secret.</p>
    </HelpPopover>,
  );
  expect(
    screen.queryByText("Margince signs every delivery with this secret."),
  ).toBeNull();

  await user.click(
    screen.getByRole("button", { name: "About the signing secret" }),
  );

  expect(
    screen.getByText("Margince signs every delivery with this secret."),
  ).toBeTruthy();
});
