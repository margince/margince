/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { act, cleanup, renderHook, screen } from "@testing-library/react";
import type { ReactNode } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { LocaleProvider } from "../i18n";
import { steppedClock } from "../testing/steppedclock";
import {
  ToastProvider,
  ToastRegion,
  undoAction,
  useEndToastSession,
  useToast,
} from "./toast";

afterEach(cleanup);

const wrapper = ({ children }: { children: ReactNode }) => (
  <LocaleProvider initial="en">
    <ToastProvider>
      {children}
      <ToastRegion />
    </ToastProvider>
  </LocaleProvider>
);

const undo = undoAction("Undo", () => {});

// Shows an undo whose watch can be told that the message is no longer true.
function watched() {
  steppedClock();
  const { result } = renderHook(
    () => ({ toast: useToast(), endSession: useEndToastSession() }),
    { wrapper },
  );
  const stopped = vi.fn();
  let withdraw = () => {};
  const show = () =>
    act(() => {
      result.current.toast.show("Shared", {
        action: undo,
        until: (end) => {
          withdraw = end;
          return stopped;
        },
      });
    });
  return { result, stopped, show, withdraw: () => act(() => withdraw()) };
}

describe("a message shown until something makes it untrue", () => {
  it("leaves when told, from behind another message too", () => {
    const { result, stopped, show, withdraw } = watched();
    show();
    act(() => {
      result.current.toast.show("Not saved", { tone: "danger", sticky: true });
    });
    withdraw();
    expect(stopped).toHaveBeenCalledOnce();
    act(() => result.current.toast.dismiss());
    expect(screen.queryByRole("status")).toBeNull();
  });

  it.each<[string, (now: ReturnType<typeof watched>["result"]) => void]>([
    ["expires", () => vi.advanceTimersByTime(60_000)],
    ["is put down", (now) => now.current.toast.dismiss()],
    [
      "is replaced",
      (now) => {
        now.current.toast.show("Shared again", { action: undo });
      },
    ],
    ["ends with the session", (now) => now.current.endSession()],
  ])("stops the watch when it %s", (_how, leave) => {
    const { result, stopped, show } = watched();
    show();
    expect(stopped).not.toHaveBeenCalled();
    act(() => leave(result));
    expect(stopped).toHaveBeenCalledOnce();
  });
});
