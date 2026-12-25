/** @vitest-environment happy-dom */
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, cleanup, renderHook, screen } from "@testing-library/react";
import type { ReactNode } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import {
  ACTION_TOAST_MS,
  ToastProvider,
  ToastRegion,
  useToast,
} from "../design-system/toast";
import { LocaleProvider } from "../i18n";
import { en } from "../i18n/en";
import { signIn } from "../testing/seat.testkit";
import { steppedClock } from "../testing/steppedclock";
import { useSeatUndo } from "./seatundo";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

// Shows an Undo per choice and presses it, with every seat check held open.
function choices() {
  const user = steppedClock();
  const checks: (() => void)[] = [];
  vi.stubGlobal(
    "fetch",
    vi.fn(
      () =>
        new Promise<Response>((resolve) => {
          checks.push(() => resolve(Response.json({}, { status: 502 })));
        }),
    ),
  );
  const client = signIn(new QueryClient());
  const wrapper = ({ children }: { children: ReactNode }) => (
    <QueryClientProvider client={client}>
      <LocaleProvider initial="en">
        <ToastProvider>
          {children}
          <ToastRegion />
        </ToastProvider>
      </LocaleProvider>
    </QueryClientProvider>
  );
  const { result } = renderHook(
    () => ({ toast: useToast(), seatUndo: useSeatUndo() }),
    { wrapper },
  );
  const settle = () => act(() => vi.advanceTimersByTimeAsync(100));
  return {
    choose: (name: string, retry?: { sticky: true }) =>
      act(() => {
        const undo = result.current.seatUndo("Undo", vi.fn(), retry);
        result.current.toast.show(name, { action: undo });
      }),
    pressUndo: async () => {
      await user.click(screen.getByRole("button", { name: "Undo" }));
      await settle();
    },
    failCheck: async (at: number) => {
      const fail = checks[at];
      if (!fail) throw new Error(`no seat check ${at} was asked`);
      fail();
      await settle();
    },
  };
}

const retry = () => screen.queryByRole("button", { name: en["common.retry"] });

describe("the Retry of an Undo whose seat check failed", () => {
  it("stays the newer choice's when the older check fails last", async () => {
    const { choose, pressUndo, failCheck } = choices();
    choose("First done");
    await pressUndo();
    choose("Second done");
    await pressUndo();

    await failCheck(1);
    const newer = retry();
    expect(newer).not.toBeNull();
    await failCheck(0);
    expect(retry()).toBe(newer);

    // The older failure follows it, and offers nothing.
    act(() => vi.advanceTimersByTime(ACTION_TOAST_MS));
    expect(screen.queryByRole("status")).not.toBeNull();
    expect(retry()).toBeNull();
  });

  it("is not offered once a newer choice was made, though its Undo has gone", async () => {
    const { choose, pressUndo, failCheck } = choices();
    choose("First done");
    await pressUndo();
    choose("Second done");
    act(() => vi.advanceTimersByTime(ACTION_TOAST_MS));

    await failCheck(0);
    expect(screen.queryByRole("status")).not.toBeNull();
    expect(retry()).toBeNull();
  });

  it("is offered after a newer choice when the caller keeps it", async () => {
    const { choose, pressUndo, failCheck } = choices();
    choose("Draft deleted", { sticky: true });
    await pressUndo();
    choose("Second done");

    await failCheck(0);
    expect(retry()).not.toBeNull();
  });
});
