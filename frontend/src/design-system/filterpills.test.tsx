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
import { afterEach, describe, expect, it, vi } from "vitest";
import { en } from "../i18n/en";
import { QuickFilters } from "./filterpills";

afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
});

// The strip hides its scrollbar, so the fade is the sign that pills run past
// an edge.
describe("QuickFilters marks only an end that hides pills", () => {
  function sized(scrollWidth: number, clientWidth: number) {
    vi.spyOn(HTMLElement.prototype, "scrollWidth", "get").mockReturnValue(
      scrollWidth,
    );
    vi.spyOn(HTMLElement.prototype, "clientWidth", "get").mockReturnValue(
      clientWidth,
    );
    render(
      <QuickFilters
        label={en["list.quickFilters"]}
        filters={[
          { id: "hot", label: "Hot", pressed: false, onToggle: vi.fn() },
          { id: "new", label: "New", pressed: false, onToggle: vi.fn() },
        ]}
      />,
    );
    return screen.getByRole("group", { name: en["list.quickFilters"] });
  }

  it("marks the far end of a strip wider than its row", () => {
    const strip = sized(600, 300);
    expect(strip).toHaveClass("is-clipped-end");
    expect(strip).not.toHaveClass("is-clipped-start");
  });

  it("marks the start once the strip is scrolled to its end", () => {
    const strip = sized(600, 300);
    act(() => {
      strip.scrollLeft = 300;
      fireEvent.scroll(strip);
    });
    expect(strip).toHaveClass("is-clipped-start");
    expect(strip).not.toHaveClass("is-clipped-end");
  });

  it("marks nothing on a strip that fits", () => {
    const strip = sized(300, 300);
    expect(strip).toHaveClass("filterpills", { exact: true });
  });
});
