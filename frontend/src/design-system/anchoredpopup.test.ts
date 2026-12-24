/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { cleanup, renderHook } from "@testing-library/react";
import { useLayoutEffect } from "react";
import { afterEach, describe, expect, it } from "vitest";
import { type PopupFrame, useAnchoredPopup } from "./anchoredpopup";

afterEach(cleanup);

describe("useAnchoredPopup", () => {
  it("never hands a reopened popup the place it had last", () => {
    let left = 10;
    const trigger = document.createElement("button");
    trigger.getBoundingClientRect = () => new DOMRect(left, 20, 120, 30);
    const anchor = { current: trigger };
    const popup = { current: null };
    const lost = () => undefined;
    const handed: (PopupFrame | null)[] = [];
    const { rerender } = renderHook(
      ({ open }) => {
        const frame = useAnchoredPopup(anchor, popup, open, lost);
        useLayoutEffect(() => {
          handed.push(frame);
        });
      },
      { initialProps: { open: true } },
    );
    expect(handed.at(-1)?.left).toBe(10);

    rerender({ open: false });
    expect(handed.at(-1)).toBeNull();
    handed.length = 0;
    left = 200;
    rerender({ open: true });
    expect(handed.map((frame) => frame?.left)).toEqual([undefined, 200]);
  });
});
