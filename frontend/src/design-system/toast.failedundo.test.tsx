/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { act, cleanup, renderHook, screen } from "@testing-library/react";
import type { ReactNode } from "react";
import { afterEach, describe, expect, it } from "vitest";
import { LocaleProvider } from "../i18n";
import { steppedClock } from "../testing/steppedclock";
import { ToastProvider, ToastRegion, undoAction, useToast } from "./toast";

afterEach(cleanup);

const wrapper = ({ children }: { children: ReactNode }) => (
  <LocaleProvider initial="en">
    <ToastProvider>
      {children}
      <ToastRegion />
    </ToastProvider>
  </LocaleProvider>
);

const undo = { action: undoAction("Undo", () => {}) };
const failed = {
  tone: "danger",
  action: undoAction("Retry", () => {}),
} as const;

describe("an undo that failed", () => {
  it("follows a newer undo, without its Retry", () => {
    steppedClock();
    const { result } = renderHook(useToast, { wrapper });
    act(() => {
      result.current.show("Second hidden", undo);
      result.current.show("First not put back", failed);
    });
    expect(screen.getByRole("status")).toHaveTextContent("Second hidden");

    act(() => result.current.dismiss());
    expect(screen.getByRole("status")).toHaveTextContent("First not put back");
    expect(screen.queryByRole("button", { name: "Retry" })).toBeNull();
  });

  it("keeps its Retry in the place of an older failed one", () => {
    steppedClock();
    const { result } = renderHook(useToast, { wrapper });
    act(() => {
      result.current.show("First not put back", failed);
      result.current.show("Second not put back", failed);
    });
    expect(screen.getByRole("status")).toHaveTextContent("Second not put back");
    expect(screen.getByRole("button", { name: "Retry" })).toBeVisible();

    act(() => result.current.dismiss());
    expect(screen.queryByRole("status")).toBeNull();
  });
});
