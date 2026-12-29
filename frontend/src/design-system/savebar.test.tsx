/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import "@testing-library/jest-dom/vitest";
import {
  act,
  cleanup,
  createEvent,
  fireEvent,
  render,
  screen,
} from "@testing-library/react";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { SaveBar } from "./savebar";

// happy-dom lays nothing out, so the boxes are set by hand. The scroller is
// 600px tall, the bar's top is at 500 and the field's foot starts at 540.
const FIELD_TOP = 500;
const FIELD_BOTTOM = 540;
let barTop: number;
let observer: FrameObserver;

// Reports as a browser does: once per frame for a target observed since the
// last one, and again for a box that resized.
class FrameObserver {
  readonly targets = new Set<Element>();
  #due = false;
  readonly #callback: () => void;
  constructor(callback: () => void) {
    this.#callback = callback;
    observer = this;
  }
  observe(target: Element) {
    this.targets.add(target);
    this.#due = true;
  }
  disconnect() {
    this.targets.clear();
    this.#due = false;
  }
  frame(resized?: Element) {
    if (this.#due || (resized && this.targets.has(resized))) {
      this.#due = false;
      this.#callback();
    }
  }
}

beforeEach(() => {
  barTop = 500;
  vi.stubGlobal("ResizeObserver", FrameObserver);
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

const field = () => screen.getByRole("textbox");
const bar = () => screen.getByRole("region");

function growBar() {
  barTop = 470;
  observer.frame(bar());
}

function panTo(scrollTop: number) {
  fireEvent.pointerDown(document.body);
  fireEvent.pointerCancel(document.body);
  scroller().scrollTop = scrollTop;
}

it("scrolls the focused field out from under the bar, and again when it grows", () => {
  mount();
  observer.frame();
  expect(scroller().scrollTop).toBe(CLEAR);

  growBar();
  expect(scroller().scrollTop).toBe(CLEAR + 30);
});

it("scrolls again when the field grows an error", () => {
  mount();
  observer.frame();
  scroller().scrollTop = 0;
  observer.frame(field());
  expect(scroller().scrollTop).toBe(CLEAR);
});

it("leaves the page where a touch pan put it, though the bar grows", () => {
  mount();
  observer.frame();
  panTo(0);
  observer.frame();
  growBar();
  expect(scroller().scrollTop).toBe(0);
});

it("leaves the page where the wheel put it, though the bar grows", () => {
  mount();
  observer.frame();
  fireEvent.wheel(document.body);
  scroller().scrollTop = 0;
  growBar();
  expect(scroller().scrollTop).toBe(0);
});

it("brings the field back once the reader types in it, with no key reported", () => {
  mount();
  observer.frame();
  panTo(0);
  fireEvent.input(field(), { target: { value: "a" } });
  observer.frame();
  expect(scroller().scrollTop).toBe(CLEAR);
});

it("brings the field back when focus moves after a pan", () => {
  mount();
  observer.frame();
  panTo(0);
  act(() => screen.getByRole("button").focus());
  act(() => field().focus());
  observer.frame();
  expect(scroller().scrollTop).toBe(CLEAR);
});

it.each([
  { end: "the pointer lifts", lift: () => fireEvent.pointerUp(document.body) },
  {
    end: "a key follows a press whose release never came",
    lift: () => fireEvent.keyDown(field(), { key: "Tab" }),
  },
  {
    end: "typing follows one, with no key reported",
    lift: () => fireEvent.input(field(), { target: { value: "a" } }),
  },
])("holds a scroll owed during a press until $end", ({ lift }) => {
  mount();
  fireEvent.pointerDown(document.body);
  observer.frame();
  expect(scroller().scrollTop).toBe(0);

  lift();
  observer.frame();
  expect(scroller().scrollTop).toBe(CLEAR);
});

it("does not move the page on a press and release that changed nothing", () => {
  mount();
  observer.frame();
  scroller().scrollTop = 0;
  fireEvent.pointerDown(document.body);
  fireEvent.pointerUp(document.body);
  observer.frame();
  expect(scroller().scrollTop).toBe(0);
});

it.each(["ArrowUp", "ArrowDown", "PageUp", "PageDown", "Home", "End", " "])(
  "leaves the page where the key %j scrolled it from outside a text field",
  (key) => {
    mount();
    observer.frame();
    fireEvent.keyDown(document.body, { key });
    scroller().scrollTop = 0;
    growBar();
    expect(scroller().scrollTop).toBe(0);
  },
);

it("uncovers the field when the bar grows after a caret key in it", () => {
  mount();
  observer.frame();
  fireEvent.keyDown(field(), { key: "Home" });
  growBar();
  expect(scroller().scrollTop).toBe(CLEAR + 30);
});

it("does not take a key a control used for itself as a scroll", () => {
  mount();
  observer.frame();
  const used = createEvent.keyDown(document.body, { key: "ArrowDown" });
  used.preventDefault();
  fireEvent(document.body, used);
  growBar();
  expect(scroller().scrollTop).toBe(CLEAR + 30);
});

it("takes Space on a button as a press, not a scroll", () => {
  mount();
  observer.frame();
  fireEvent.keyDown(screen.getByRole("button"), { key: " " });
  growBar();
  expect(scroller().scrollTop).toBe(CLEAR + 30);
});
