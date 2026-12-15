/** @vitest-environment happy-dom */
import { act, renderHook } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { INTRO_MS, useDocumentIntro } from "./motion";

afterEach(() => {
  vi.useRealTimers();
});

// An entry animation belongs to the page load. A React remount is not one, and
// this is the difference the hook exists to hold: a surface that keys its intro
// to the mount replays the whole choreography every time a query settles or a
// parent re-branches, which reads to the contact watching as the page reloading
// under them.
describe("useDocumentIntro", () => {
  beforeEach(() => {
    // A fresh document per case: the deadline lives on the document element, which
    // one test file shares across all of its cases.
    delete document.documentElement.dataset.marginceIntroUntil;
    vi.useFakeTimers();
  });

  it("plays for the first mount of a document", () => {
    const { result } = renderHook(() => useDocumentIntro());

    expect(result.current).toBe(true);
  });

  it("does not play for a mount that arrives after the intro has run", () => {
    const first = renderHook(() => useDocumentIntro());
    act(() => {
      vi.advanceTimersByTime(INTRO_MS);
    });
    first.unmount();

    const later = renderHook(() => useDocumentIntro());

    expect(later.result.current).toBe(false);
  });

  it("holds the deadline the FIRST mount set, however often the surface remounts", () => {
    // The hole this closes: a countdown owned by a mount is cancelled by its
    // unmount, so a surface that rebuilds every second would restart the window
    // each time and replay its intro indefinitely. The deadline is an instant, and
    // an instant cannot be pushed out.
    for (let elapsed = 0; elapsed < INTRO_MS; elapsed += INTRO_MS / 4) {
      const mount = renderHook(() => useDocumentIntro());
      expect(mount.result.current).toBe(true);
      mount.unmount();
      act(() => {
        vi.advanceTimersByTime(INTRO_MS / 4);
      });
    }

    expect(renderHook(() => useDocumentIntro()).result.current).toBe(false);
  });

  it("still plays for a remount that lands while the intro is mid-flight", () => {
    // React's development double-mount, and it is why the rule is a deadline
    // rather than "one mount gets it": the second mount lands milliseconds after
    // the first, so an intro nobody has seen yet must still be playing.
    const first = renderHook(() => useDocumentIntro());
    act(() => {
      vi.advanceTimersByTime(INTRO_MS / 4);
    });
    first.unmount();

    const second = renderHook(() => useDocumentIntro());

    expect(second.result.current).toBe(true);
  });

  it("keeps playing for the mount that owns an intro already under way", () => {
    // The hook decides once and holds the answer: a surface must not lose its
    // animation halfway through because the deadline passed mid-sequence.
    const { result } = renderHook(() => useDocumentIntro());
    act(() => {
      vi.advanceTimersByTime(INTRO_MS * 2);
    });

    expect(result.current).toBe(true);
    // And the document carries the deadline, which is what the next mount reads.
    expect(
      Number(document.documentElement.dataset.marginceIntroUntil),
    ).toBeGreaterThan(0);
  });
});
