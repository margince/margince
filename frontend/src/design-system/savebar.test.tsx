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
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { SaveBar } from "./savebar";

// happy-dom lays nothing out, so the boxes are set by hand: a 600px scroller
// with the bar's top at 500, and a field whose foot starts at 540.
const FIELD_TOP = 500;
const FIELD_BOTTOM = 540;
let barTop: number;
let report: () => void;

class ReportsWhenAsked {
  constructor(callback: () => void) {
    report = callback;
  }
  observe() {}
  disconnect() {}
}

beforeEach(() => {
  barTop = 500;
  vi.stubGlobal("ResizeObserver", ReportsWhenAsked);
  vi.spyOn(Element.prototype, "getBoundingClientRect").mockImplementation(
    function (this: Element) {
      if (this.matches(".save-bar")) return new DOMRect(0, barTop, 390, 80);
      if (this.matches("input")) {
        const { scrollTop } = scroller();
        return new DOMRect(
          0,
          FIELD_TOP - scrollTop,
          300,
          FIELD_BOTTOM - FIELD_TOP,
        );
      }
      return new DOMRect(0, 0, 390, 600);
    },
  );
});

afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
});

const scroller = () => screen.getByTestId("scroller");

function mount() {
  render(
    <div data-testid="scroller" style={{ overflowY: "auto" }}>
      <input aria-label="Name" />
      <SaveBar label="Unsaved changes">
        <button type="button">Save</button>
      </SaveBar>
    </div>,
  );
  act(() => screen.getByRole("textbox").focus());
}

// The field's foot stands 8px over the bar once it is clear.
const CLEAR = FIELD_BOTTOM + 8 - 500;

it("scrolls the focused field out from under the bar, and again when it grows", () => {
  mount();
  report();
  expect(scroller().scrollTop).toBe(CLEAR);

  barTop = 470;
  report();
  expect(scroller().scrollTop).toBe(CLEAR + 30);
});

it("leaves the page where a touch pan put it, until a key returns to the field", () => {
  mount();
  report();
  fireEvent.pointerDown(document.body);
  fireEvent.pointerCancel(document.body);
  scroller().scrollTop = 0;
  report();
  expect(scroller().scrollTop).toBe(0);

  fireEvent.keyDown(screen.getByRole("textbox"), { key: "a" });
  report();
  expect(scroller().scrollTop).toBe(CLEAR);
});

it("leaves the page where the wheel put it", () => {
  mount();
  report();
  fireEvent.wheel(document.body);
  scroller().scrollTop = 0;
  report();
  expect(scroller().scrollTop).toBe(0);
});

it("holds the scroll while the pointer is pressed", () => {
  mount();
  fireEvent.pointerDown(document.body);
  report();
  expect(scroller().scrollTop).toBe(0);

  fireEvent.pointerUp(document.body);
  report();
  expect(scroller().scrollTop).toBe(CLEAR);
});
