/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { act, cleanup, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { renderSelect } from "./select.testkit";

// Where the open list stands against its trigger and the viewport. Its edges,
// its side, its room, and when it follows the page.

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

// jsdom lays nothing out, so every box it reports is zeros. A test that needs the
// geometry decisions (flip above, close when gone) states the box the browser
// would have measured.
function rectAt(left: number, top: number, width: number, height: number) {
  return {
    x: left,
    y: top,
    left,
    top,
    width,
    height,
    right: left + width,
    bottom: top + height,
    toJSON: () => ({}),
  } satisfies DOMRect;
}

describe("the popup", () => {
  it("closes when the trigger scrolls out of view", async () => {
    const user = userEvent.setup();
    const { trigger } = renderSelect();
    await user.click(trigger);
    expect(screen.getByRole("listbox")).toBeTruthy();

    // A toolbar scrolled past the top of the window reports this box.
    vi.spyOn(trigger, "getBoundingClientRect").mockReturnValue(
      rectAt(0, -80, 200, 34),
    );
    act(() => {
      globalThis.dispatchEvent(new Event("scroll"));
    });

    expect(screen.queryByRole("listbox")).toBeNull();
  });

  it("flips above the trigger when there is no room below it", async () => {
    const user = userEvent.setup();
    const { trigger } = renderSelect();
    // A trigger near the bottom of the window has a few pixels of room below.
    // The popup has to open upwards to be readable at all.
    vi.spyOn(trigger, "getBoundingClientRect").mockReturnValue(
      rectAt(40, globalThis.innerHeight - 40, 200, 34),
    );

    await user.click(trigger);

    const box = screen.getByRole("listbox");
    expect(box?.dataset.above).toBe("true");
    expect(box?.style.bottom).not.toBe("");
    expect(box?.style.top).toBe("");
    // The trigger's width is the list's least width; select.css widens it to
    // the menu floor only under a narrower trigger.
    expect(box?.style.minWidth).toBe("200px");
    expect(box?.style.width).toBe("");
  });

  // A trigger inside the viewport's margin keeps its list under it: a list
  // nudged inward would part from its trigger's edges.
  it("starts the list at the trigger's left edge, even beside the viewport's edge", async () => {
    const user = userEvent.setup();
    const { trigger } = renderSelect();
    const left = globalThis.innerWidth - 200 - 2;
    vi.spyOn(trigger, "getBoundingClientRect").mockReturnValue(
      rectAt(left, 40, 200, 34),
    );

    await user.click(trigger);

    const box = screen.getByRole("listbox");
    expect(box.style.left).toBe(`${left}px`);
    expect(box.style.minWidth).toBe("200px");
  });

  // A trigger cut by the viewport's left edge, as in a table scrolled sideways.
  // The list gives way to the viewport rather than hang off it.
  it("keeps the list inside the viewport for a trigger partly outside it", async () => {
    const user = userEvent.setup();
    const { trigger } = renderSelect();
    vi.spyOn(trigger, "getBoundingClientRect").mockReturnValue(
      rectAt(-60, 40, 200, 34),
    );

    await user.click(trigger);

    expect(screen.getByRole("listbox").style.left).toBe("0px");
  });

  describe("under a trigger narrower than the menu floor", () => {
    // The floor as tokens.css declares it, which the suite does not load.
    const floor = document.createElement("style");
    floor.textContent = ":root { --menuMinInlineSize: 250px; }";
    beforeEach(() => {
      document.head.append(floor);
    });
    afterEach(() => {
      floor.remove();
    });

    it("grows leftward from the trigger's right edge when the room to the right runs out", async () => {
      const user = userEvent.setup();
      const { trigger } = renderSelect();
      const right = 20;
      const left = globalThis.innerWidth - right - 80;
      vi.spyOn(trigger, "getBoundingClientRect").mockReturnValue(
        rectAt(left, 40, 80, 34),
      );

      await user.click(trigger);

      const box = screen.getByRole("listbox");
      expect(box.style.left).toBe("");
      expect(box.style.right).toBe(`${right}px`);
      expect(box.style.getPropertyValue("--popupRoom")).toBe(
        `${globalThis.innerWidth - right - 8}px`,
      );
    });

    it("keeps the trigger's left edge where the floor fits to the right", async () => {
      const user = userEvent.setup();
      const { trigger } = renderSelect();
      vi.spyOn(trigger, "getBoundingClientRect").mockReturnValue(
        rectAt(40, 40, 80, 34),
      );

      await user.click(trigger);

      const box = screen.getByRole("listbox");
      expect(box.style.left).toBe("40px");
      expect(box.style.right).toBe("");
    });
  });

  // The room a list may widen into past a narrow trigger, from its left edge
  // to the viewport's margin. A control at a header's trailing end stays on screen.
  it("hands the stylesheet the room left beside the popup", async () => {
    const user = userEvent.setup();
    const { trigger } = renderSelect();
    // Near the trailing edge, which is where the room actually runs out.
    const width = 120;
    const left = globalThis.innerWidth - width - 8;
    vi.spyOn(trigger, "getBoundingClientRect").mockReturnValue(
      rectAt(left, 40, width, 34),
    );

    await user.click(trigger);

    const box = screen.getByRole("listbox");
    // The popup opens at the trigger, so the room is the trigger's own width
    // plus nothing: everything past it is off the screen.
    expect(box?.style.getPropertyValue("--popupRoom")).toBe(`${width}px`);
  });

  // The same measurement is generous where there is room. So the property reads
  // the page rather than a constant that fits one case. A control at the
  // leading edge may grow across the whole viewport.
  it("leaves the room open for a popup with the page in front of it", async () => {
    const user = userEvent.setup();
    const { trigger } = renderSelect();
    vi.spyOn(trigger, "getBoundingClientRect").mockReturnValue(
      rectAt(8, 40, 120, 34),
    );

    await user.click(trigger);

    const box = screen.getByRole("listbox");
    expect(box?.style.getPropertyValue("--popupRoom")).toBe(
      `${globalThis.innerWidth - 16}px`,
    );
  });

  // Less than the 96px flip threshold on either side of the trigger. A short
  // window does this, as does any window at 200% zoom in CSS pixels.
  // Flipping cannot buy room that is not there. So the popup takes the room it
  // has and scrolls inside it. A floor here would hang the last options off the
  // screen where nothing can reach them.
  it("never claims more height than the side it opened into has", async () => {
    const user = userEvent.setup();
    vi.stubGlobal("innerHeight", 140);

    const near = renderSelect();
    vi.spyOn(near.trigger, "getBoundingClientRect").mockReturnValue(
      rectAt(40, 50, 200, 34),
    );
    await user.click(near.trigger);

    // Down, because 44px below beats 38px above, and clamped to that 44. The
    // trigger's bottom (84) plus the 4px gap plus 44 lands on the 8px margin.
    const below = screen.getByRole("listbox");
    expect(below?.dataset.above).toBeUndefined();
    expect(below?.style.top).toBe("88px");
    expect(below?.style.maxHeight).toBe("44px");

    cleanup();
    const low = renderSelect();
    vi.spyOn(low.trigger, "getBoundingClientRect").mockReturnValue(
      rectAt(40, 90, 200, 34),
    );
    await user.click(low.trigger);

    // Flipped, with 4px below and 78px above, and clamped to that 78. A popup
    // anchored 54px off the bottom and taller than 78 starts above the window.
    const above = screen.getByRole("listbox");
    expect(above?.dataset.above).toBe("true");
    expect(above?.style.bottom).toBe("54px");
    expect(above?.style.maxHeight).toBe("78px");
  });

  it("re-anchors on a page scroll, but not when its own list is scrolled", async () => {
    const user = userEvent.setup();
    const { trigger } = renderSelect();
    const box = vi
      .spyOn(trigger, "getBoundingClientRect")
      .mockReturnValue(rectAt(40, 100, 200, 34));

    await user.click(trigger);
    const listbox = screen.getByRole("listbox");
    expect(listbox.style.top).toBe("138px");

    // The trigger has moved, but this scroll came from the popup's own scroller.
    // The reader is working down a long option list. Re-anchoring on every
    // wheel tick moves the list out from under them.
    box.mockReturnValue(rectAt(40, 200, 200, 34));
    act(() => {
      listbox.dispatchEvent(new Event("scroll"));
    });
    expect(listbox.style.top).toBe("138px");

    // The same moved trigger, reported by a scroll of the page: that one counts.
    act(() => {
      globalThis.dispatchEvent(new Event("scroll"));
    });
    expect(listbox.style.top).toBe("238px");
  });
});
