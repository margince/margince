// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, expect, it } from "vitest";
import { LocaleProvider } from "../i18n";
import { en } from "../i18n/en";
import { StageChip } from "./stagechip";

afterEach(cleanup);

function chip() {
  render(
    <LocaleProvider initial="en">
      <StageChip name="Phase" word="Delivering">
        {(close) => (
          <button type="button" onClick={close}>
            Close project
          </button>
        )}
      </StageChip>
    </LocaleProvider>,
  );
  return screen.getByRole("button", { name: /Phase: Delivering/ });
}

it("names what the chip is before its word, and opens a dialog", () => {
  const trigger = chip();
  expect(trigger).toHaveAttribute("aria-haspopup", "dialog");
  expect(screen.queryByRole("dialog")).toBeNull();
  fireEvent.click(trigger);
  expect(screen.getByRole("dialog")).toBeInTheDocument();
});

it("puts the panel away when a move asks it to", () => {
  const trigger = chip();
  fireEvent.click(trigger);
  fireEvent.click(
    screen.getByRole("button", { name: en["project.advance.close"] }),
  );
  expect(screen.queryByRole("dialog")).toBeNull();
  expect(trigger).toHaveAttribute("aria-expanded", "false");
});
