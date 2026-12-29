/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import "@testing-library/jest-dom/vitest";

import { cleanup, render, screen, waitFor } from "@testing-library/react";
import { StrictMode, useLayoutEffect, useRef } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { useFocusHandoff } from "./focushandoff";

function Row({
  landing,
  ready = true,
  preventScroll,
}: Readonly<{
  landing: () => HTMLElement | null;
  ready?: boolean;
  preventScroll?: boolean;
}>) {
  const row = useRef<HTMLDivElement | null>(null);
  useFocusHandoff(row, landing, { preventScroll });
  return ready ? (
    <div ref={row}>
      <button type="button">Remove</button>
    </div>
  ) : null;
}

function Strip({
  withRow,
  ready = true,
  landOn = "strip",
  preventScroll,
  focusRow = false,
}: Readonly<{
  withRow: boolean;
  focusRow?: boolean;
  ready?: boolean;
  landOn?: "strip" | "aside";
  preventScroll?: boolean;
}>) {
  const strip = useRef<HTMLDivElement | null>(null);
  const aside = useRef<HTMLDivElement | null>(null);
  useLayoutEffect(() => {
    if (focusRow) strip.current?.querySelector("button")?.focus();
  }, [focusRow]);
  return (
    <>
      <div ref={strip} tabIndex={-1} data-testid="strip">
        {withRow && (
          <Row
            ready={ready}
            preventScroll={preventScroll}
            landing={() => (landOn === "strip" ? strip.current : aside.current)}
          />
        )}
        <button type="button">Elsewhere</button>
      </div>
      <div ref={aside} tabIndex={-1} data-testid="aside" />
    </>
  );
}

afterEach(cleanup);

describe("useFocusHandoff", () => {
  it("hands the focus a leaving row held to the landing", () => {
    const { rerender } = render(<Strip withRow />);
    screen.getByRole("button", { name: "Remove" }).focus();

    rerender(<Strip withRow={false} />);

    expect(screen.getByTestId("strip")).toHaveFocus();
  });

  it("leaves focus the row did not hold where it is", () => {
    const { rerender } = render(<Strip withRow />);
    const elsewhere = screen.getByRole("button", { name: "Elsewhere" });
    elsewhere.focus();

    rerender(<Strip withRow={false} />);

    expect(elsewhere).toHaveFocus();
  });

  it("keeps focus on the row while it re-renders with a new landing", () => {
    const { rerender } = render(<Strip withRow />);
    const remove = screen.getByRole("button", { name: "Remove" });
    remove.focus();

    rerender(<Strip withRow landOn="aside" />);

    expect(remove).toHaveFocus();
  });

  it("hands focus to the landing named last when the row leaves", () => {
    const { rerender } = render(<Strip withRow />);
    screen.getByRole("button", { name: "Remove" }).focus();
    rerender(<Strip withRow landOn="aside" />);

    rerender(<Strip withRow={false} landOn="aside" />);

    expect(screen.getByTestId("aside")).toHaveFocus();
  });

  it("follows a source that mounts after the hook", () => {
    const { rerender } = render(<Strip withRow ready={false} />);
    rerender(<Strip withRow />);
    screen.getByRole("button", { name: "Remove" }).focus();

    rerender(<Strip withRow={false} />);

    expect(screen.getByTestId("strip")).toHaveFocus();
  });

  it("scrolls the landing into view", () => {
    const { rerender } = render(<Strip withRow />);
    screen.getByRole("button", { name: "Remove" }).focus();
    const focused = vi.spyOn(screen.getByTestId("strip"), "focus");

    rerender(<Strip withRow={false} />);

    expect(focused).toHaveBeenCalledWith({ preventScroll: false });
  });

  it("keeps the page still when the caller asks for it", () => {
    const { rerender } = render(<Strip withRow preventScroll />);
    screen.getByRole("button", { name: "Remove" }).focus();
    const focused = vi.spyOn(screen.getByTestId("strip"), "focus");

    rerender(<Strip withRow={false} preventScroll />);

    expect(focused).toHaveBeenCalledWith({ preventScroll: true });
  });

  it("lands on what the same commit draws, with afterCommit", async () => {
    function Closing() {
      const button = useRef<HTMLButtonElement | null>(null);
      useFocusHandoff(button, () => screen.queryByTestId("drawn"), {
        afterCommit: true,
      });
      return (
        <button type="button" ref={button}>
          Close
        </button>
      );
    }
    const { rerender } = render(
      <div>
        <Closing />
      </div>,
    );
    screen.getByRole("button", { name: "Close" }).focus();

    rerender(
      <div>
        <p data-testid="drawn" tabIndex={-1} />
      </div>,
    );

    await waitFor(() => expect(screen.getByTestId("drawn")).toHaveFocus());
  });

  // StrictMode unmounts a new component and mounts it again at once.
  it("leaves focus on a new row that StrictMode mounts twice", () => {
    const { rerender } = render(<Strip withRow={false} />, {
      wrapper: StrictMode,
    });

    rerender(<Strip withRow focusRow />);

    expect(screen.getByRole("button", { name: "Remove" })).toHaveFocus();
  });
});
