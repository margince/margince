// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";

import { act, cleanup, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { stubFontSet } from "./fontsloaded-testing";
import { hidesLines, useLineClamped } from "./lineclamp";

afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
});

function Note() {
  const [ref, clipped] = useLineClamped(false, "The board stayed put.");
  return (
    <p ref={ref} data-testid="note" data-clipped={clipped || undefined}>
      The board stayed put.
    </p>
  );
}

// happy-dom lays nothing out, so each case sets the two heights it measures.
function boxHeights(scroll: { value: number }, client: number) {
  vi.spyOn(HTMLElement.prototype, "scrollHeight", "get").mockImplementation(
    () => scroll.value,
  );
  vi.spyOn(HTMLElement.prototype, "clientHeight", "get").mockReturnValue(
    client,
  );
}

describe("useLineClamped", () => {
  it("reads a box whose text fills it exactly as not clipped", () => {
    boxHeights({ value: 40 }, 40);
    render(<Note />);
    expect(screen.getByTestId("note")).not.toHaveAttribute("data-clipped");
  });

  it("measures again once the web fonts have loaded", () => {
    const scroll = { value: 40 };
    boxHeights(scroll, 40);
    const { land } = stubFontSet();
    render(<Note />);
    expect(screen.getByTestId("note")).not.toHaveAttribute("data-clipped");
    scroll.value = 60;
    act(land);
    expect(screen.getByTestId("note")).toHaveAttribute("data-clipped");
  });

  it("measures nothing once unmounted and a font lands", () => {
    const { land } = stubFontSet();
    const { unmount } = render(<Note />);
    unmount();
    const scrollRead = vi.spyOn(HTMLElement.prototype, "scrollHeight", "get");

    land();

    expect(scrollRead).not.toHaveBeenCalled();
  });

  it("measures again when the box is resized", () => {
    const scroll = { value: 40 };
    boxHeights(scroll, 40);
    let resized: () => void = () => {};
    vi.stubGlobal(
      "ResizeObserver",
      class {
        constructor(fire: () => void) {
          resized = fire;
        }
        observe() {}
        disconnect() {}
      },
    );
    render(<Note />);
    expect(screen.getByTestId("note")).not.toHaveAttribute("data-clipped");
    scroll.value = 60;
    act(() => resized());
    expect(screen.getByTestId("note")).toHaveAttribute("data-clipped");
  });
});

describe("hidesLines", () => {
  it("allows a pixel of rounding before it calls a box's text hidden", () => {
    const box = document.createElement("p");
    boxHeights({ value: 41 }, 40);
    expect(hidesLines(box)).toBe(false);
    boxHeights({ value: 42 }, 40);
    expect(hidesLines(box)).toBe(true);
  });
});

it("offers expansion for a preview clipped horizontally", () => {
  boxHeights({ value: 20 }, 20);
  vi.spyOn(HTMLElement.prototype, "scrollWidth", "get").mockReturnValue(300);
  vi.spyOn(HTMLElement.prototype, "clientWidth", "get").mockReturnValue(100);
  render(<Note />);
  expect(screen.getByTestId("note")).toHaveAttribute("data-clipped", "true");
});
