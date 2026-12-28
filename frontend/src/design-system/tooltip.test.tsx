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
  waitForElementToBeRemoved,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { useLayoutEffect } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { stubFontSet } from "./fontsloaded-testing";
import { armHoverIntent, takeHoverClock } from "./hoverintent-testing";
import { useTooltip, useTruncationTooltip } from "./tooltip";
import { stubLineClamp } from "./tooltip-testing";

// The specs for the tip that reveals a string its row could not fit. The
// promise the three call sites depend on is narrow and worth stating twice: the
// tip appears for text that IS clipped and stays away from text that is not,
// because a tip repeating a name already fully on screen is noise on every row
// of a page.

afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
  vi.useRealTimers();
});

const LONG = "In contact, but one contact carries the whole account.";

// jsdom lays nothing out, so every element reports a width of zero and no text
// is ever clipped. These are the two measurements the hook reads, and stubbing
// them is what lets a test say "this string did not fit" at all.
function stubWidths({ scroll, client }: { scroll: number; client: number }) {
  vi.spyOn(HTMLElement.prototype, "scrollWidth", "get").mockReturnValue(scroll);
  vi.spyOn(HTMLElement.prototype, "clientWidth", "get").mockReturnValue(client);
}

function Row({ text }: Readonly<{ text: string }>) {
  const tip = useTruncationTooltip<HTMLSpanElement>(text);
  return (
    <span ref={tip.ref} {...tip.trigger}>
      {text}
      {tip.tip}
    </span>
  );
}

describe("a string too long for its row", () => {
  it("reveals the whole of it once the pointer has settled", async () => {
    armHoverIntent();
    stubWidths({ scroll: 480, client: 220 });
    render(<Row text={LONG} />);
    expect(screen.queryByRole("tooltip")).toBeNull();

    await userEvent.hover(screen.getByText(LONG));

    // Found rather than got: the tip waits for the pointer to stop moving, so
    // a reader crossing a column of rows is not shown every one of them.
    expect(await screen.findByRole("tooltip")).toHaveTextContent(LONG);
  });

  it("takes the tip away again when the pointer leaves", async () => {
    armHoverIntent();
    stubWidths({ scroll: 480, client: 220 });
    render(<Row text={LONG} />);
    const row = screen.getByText(LONG);

    await userEvent.hover(row);
    await screen.findByRole("tooltip");
    await userEvent.unhover(row);

    // It lingers first, for exactly as long as it takes a pointer to cross the
    // gap between the row and the panel under it.
    await waitForElementToBeRemoved(() => screen.queryByRole("tooltip"));
  });

  it("describes the row it belongs to, so a screen reader reads the two as one", async () => {
    armHoverIntent();
    stubWidths({ scroll: 480, client: 220 });
    render(<Row text={LONG} />);
    const row = screen.getByText(LONG);

    await userEvent.hover(row);

    const tip = await screen.findByRole("tooltip");
    expect(row).toHaveAttribute("aria-describedby", tip.id);
  });

  it("is reachable by keyboard and answers focus, not only a pointer", async () => {
    stubWidths({ scroll: 480, client: 220 });
    render(<Row text={LONG} />);
    // Captured before the tip opens: once it is up, the row and the tip carry
    // the same string and a text query matches both.
    const row = screen.getByText(LONG);

    await userEvent.tab();

    expect(row).toHaveFocus();
    expect(screen.getByRole("tooltip")).toHaveTextContent(LONG);
  });

  it("stays up while the row keeps focus, after the pointer has left", () => {
    takeHoverClock();
    armHoverIntent();
    stubWidths({ scroll: 480, client: 220 });
    render(<Row text={LONG} />);
    const row = screen.getByText(LONG);
    act(() => row.focus());

    fireEvent.pointerEnter(row);
    act(() => {
      vi.advanceTimersByTime(10_000);
    });
    fireEvent.pointerLeave(row);
    act(() => {
      vi.advanceTimersByTime(10_000);
    });

    const tip = screen.getByRole("tooltip");
    expect(tip).toHaveTextContent(LONG);
    expect(row).toHaveAttribute("aria-describedby", tip.id);
  });

  it("dismisses on Escape without waiting for focus to move", async () => {
    stubWidths({ scroll: 480, client: 220 });
    render(<Row text={LONG} />);
    const row = screen.getByText(LONG);
    await userEvent.tab();

    await userEvent.keyboard("{Escape}");

    expect(screen.queryByRole("tooltip")).toBeNull();
    // Still focused: Escape dismissed the tip, it did not leave the row.
    expect(row).toHaveFocus();
  });
});

// The icon action's shape: the tip's anchor wraps the control that takes focus.
function WrappedButton() {
  const tip = useTooltip<HTMLSpanElement>("Archive");
  return (
    <span ref={tip.ref} {...tip.trigger}>
      <button type="button">x</button>
      {tip.tip}
    </span>
  );
}

describe("a tip whose anchor wraps a focusable control", () => {
  it("stays up while that control keeps focus, after the pointer has left", () => {
    takeHoverClock();
    armHoverIntent();
    render(<WrappedButton />);
    const button = screen.getByRole("button");
    act(() => button.focus());

    fireEvent.pointerEnter(button);
    act(() => {
      vi.advanceTimersByTime(10_000);
    });
    fireEvent.pointerLeave(button);
    act(() => {
      vi.advanceTimersByTime(10_000);
    });

    expect(screen.getByRole("tooltip")).toHaveTextContent("Archive");
  });
});

describe("a string its row can already show in full", () => {
  it("gets no tip on hover, having nothing left to reveal", () => {
    // An absence, so asked past the hook's ceiling on a clock this case owns:
    // on the real clock it would hold before the tip could have opened at all.
    takeHoverClock();
    armHoverIntent();
    stubWidths({ scroll: 220, client: 220 });
    render(<Row text="Sontana" />);

    fireEvent.pointerEnter(screen.getByText("Sontana"));
    act(() => {
      vi.advanceTimersByTime(10_000);
    });

    expect(screen.queryByRole("tooltip")).toBeNull();
  });

  it("takes a tab stop once a late web font leaves it cut", () => {
    const scroll = { value: 220 };
    vi.spyOn(HTMLElement.prototype, "scrollWidth", "get").mockImplementation(
      () => scroll.value,
    );
    vi.spyOn(HTMLElement.prototype, "clientWidth", "get").mockReturnValue(220);
    const { land } = stubFontSet();
    render(<Row text="Sontana" />);
    expect(screen.getByText("Sontana")).not.toHaveAttribute("tabindex");

    scroll.value = 480;
    act(land);

    expect(screen.getByText("Sontana")).toHaveAttribute("tabindex", "0");
  });

  it("takes a tab stop for a font that landed before it listened", () => {
    const scroll = { value: 220 };
    vi.spyOn(HTMLElement.prototype, "scrollWidth", "get").mockImplementation(
      () => scroll.value,
    );
    vi.spyOn(HTMLElement.prototype, "clientWidth", "get").mockReturnValue(220);
    stubFontSet();
    // Its layout effect runs after the row's and before any passive effect.
    function FontLands() {
      useLayoutEffect(() => {
        scroll.value = 480;
      });
      return null;
    }

    render(
      <>
        <Row text="Sontana" />
        <FontLands />
      </>,
    );

    expect(screen.getByText("Sontana")).toHaveAttribute("tabindex", "0");
  });

  // Unmounted, the anchor is null and a stray measure reads nothing, so the
  // font set's listeners are what show a subscription left behind.
  it("stops hearing the web fonts once unmounted", () => {
    stubWidths({ scroll: 220, client: 220 });
    const { listening } = stubFontSet();
    const { unmount } = render(<Row text="Sontana" />);
    expect(listening()).toBeGreaterThan(0);

    unmount();

    expect(listening()).toBe(0);
  });

  it("takes no tab stop, so a page of short names adds none", () => {
    stubWidths({ scroll: 220, client: 220 });
    render(<Row text="Sontana" />);

    expect(screen.getByText("Sontana")).not.toHaveAttribute("tabindex");
  });
});

describe("a string held to its lines by a clamp", () => {
  it("reveals the whole of it when the clamp hides the rest", async () => {
    stubLineClamp({ lines: "2", scroll: 72, client: 40 });
    render(<Row text={LONG} />);
    const row = screen.getByText(LONG);

    await userEvent.tab();

    expect(row).toHaveFocus();
    expect(screen.getByRole("tooltip")).toHaveTextContent(LONG);
  });

  it("gets no tip when every line fits under the clamp", () => {
    stubLineClamp({ lines: "2", scroll: 41, client: 40 });
    render(<Row text="Sontana" />);

    expect(screen.getByText("Sontana")).not.toHaveAttribute("tabindex");
  });

  it("gets no tip when taller text is drawn whole, with no clamp to cut it", () => {
    stubLineClamp({ lines: "none", scroll: 72, client: 40 });
    render(<Row text={LONG} />);

    expect(screen.getByText(LONG)).not.toHaveAttribute("tabindex");
  });
});

// The anchor sits clear of every viewport edge, so only the side decides.
function stubBoxes() {
  vi.spyOn(HTMLElement.prototype, "getBoundingClientRect").mockImplementation(
    function (this: HTMLElement) {
      const tip = this.getAttribute("role") === "tooltip";
      return tip ? new DOMRect(0, 0, 120, 30) : new DOMRect(400, 300, 32, 32);
    },
  );
}

function SidedButton({ side }: Readonly<{ side?: "below-end" }>) {
  const tip = useTooltip<HTMLSpanElement>("Refresh", side);
  return (
    <span ref={tip.ref} {...tip.trigger}>
      <button type="button">x</button>
      {tip.tip}
    </span>
  );
}

describe("where a tip hangs", () => {
  it("sits above its anchor, from the anchor's start edge, by default", () => {
    stubBoxes();
    render(<SidedButton />);
    act(() => screen.getByRole("button").focus());
    const tip = screen.getByRole("tooltip");
    expect(tip.style.left).toBe("400px");
    expect(tip.style.bottom).toBe(`${globalThis.innerHeight - 300 + 6}px`);
  });

  it("hangs under its anchor, flush with the end edge, for below-end", () => {
    stubBoxes();
    render(<SidedButton side="below-end" />);
    act(() => screen.getByRole("button").focus());
    const tip = screen.getByRole("tooltip");
    expect(tip.style.left).toBe(`${432 - 120}px`);
    expect(tip.style.top).toBe(`${332 + 6}px`);
  });
});
