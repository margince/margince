/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import {
  act,
  cleanup,
  fireEvent,
  render,
  screen,
} from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { Modal } from "./atoms";
import { Heading } from "./heading";
import { armHoverIntent, takeHoverClock } from "./hoverintent-testing";

afterEach(() => {
  cleanup();
  vi.useRealTimers();
});

const WHY = "Save the codes, then choose Done.";

function Codes({ closeReason }: Readonly<{ closeReason?: string }>) {
  return (
    <Modal
      open
      onClose={() => undefined}
      labelledBy="codes"
      intent="form"
      closeReason={closeReason}
    >
      <Heading size="large" id="codes">
        Your recovery codes
      </Heading>
    </Modal>
  );
}

function restOnClose(): HTMLElement {
  const close = screen.getByRole("button", { name: "Close" });
  fireEvent.pointerEnter(close.parentElement ?? close);
  act(() => {
    vi.advanceTimersByTime(2000);
  });
  return close;
}

it("names the live X in its tip", () => {
  takeHoverClock();
  armHoverIntent();
  render(<Codes />);
  restOnClose();
  expect(screen.getByRole("tooltip").textContent).toBe("Close");
});

it("prints why the dialog cannot be left as one line, with no tip over it", () => {
  takeHoverClock();
  armHoverIntent();
  render(<Codes closeReason={WHY} />);
  const close = restOnClose();

  expect(close.getAttribute("aria-disabled")).toBe("true");
  const line = screen.getByText(WHY);
  expect(close.getAttribute("aria-describedby")).toBe(line.id);
  expect(screen.queryByRole("tooltip")).toBeNull();
});
