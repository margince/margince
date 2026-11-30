/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import "@testing-library/jest-dom/vitest";

import {
  act,
  cleanup,
  fireEvent,
  render,
  screen,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";
import { armHoverIntent, takeHoverClock } from "./hoverintent-testing";
import { ReadOnlyValue } from "./readonlyvalue";

afterEach(() => {
  cleanup();
  vi.useRealTimers();
});

const REASON = "This company is archived. Restore it to change its stage.";

describe("ReadOnlyValue", () => {
  it("reads its reason as the value's description and raises it when the value takes focus", async () => {
    const user = userEvent.setup();
    render(<ReadOnlyValue reason={REASON}>Customer</ReadOnlyValue>);
    const value = screen.getByText("Customer");
    expect(value).toHaveAccessibleDescription(REASON);

    await user.tab();

    expect(value).toHaveFocus();
    expect(await screen.findByRole("tooltip")).toHaveTextContent(REASON);
  });

  it("raises the reason on a settled pointer, with no tab stop, when the list asks for none", () => {
    takeHoverClock();
    armHoverIntent();
    render(
      <ReadOnlyValue reason={REASON} tabStop={false}>
        Customer
      </ReadOnlyValue>,
    );
    const value = screen.getByText("Customer");
    expect(value).toHaveAccessibleDescription(REASON);
    expect(value).not.toHaveAttribute("tabindex");

    fireEvent.pointerEnter(value);
    act(() => {
      vi.advanceTimersByTime(10_000);
    });

    expect(screen.getByRole("tooltip")).toHaveTextContent(REASON);
  });

  it("is plain text with no tab stop when there is no reason", () => {
    render(<ReadOnlyValue>Customer</ReadOnlyValue>);
    expect(screen.getByText("Customer")).not.toHaveAttribute("tabindex");
  });
});
