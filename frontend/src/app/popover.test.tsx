/** @vitest-environment happy-dom */
import { cleanup, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { useCallback, useEffect, useRef, useState } from "react";
import { afterEach, describe, expect, it } from "vitest";
import { ToastProvider, ToastRegion, useToast } from "../design-system/toast";
import { LocaleProvider } from "../i18n";
import { usePopoverDismiss } from "./popover";

afterEach(cleanup);

function Chrome() {
  const [open, setOpen] = useState(true);
  const panel = useRef<HTMLDivElement>(null);
  usePopoverDismiss(
    open,
    panel,
    useCallback(() => setOpen(false), []),
  );
  const toast = useToast();
  useEffect(() => {
    toast.show("Saved", {
      sticky: true,
      action: { kind: "undo", label: "Undo", onAct: () => undefined },
    });
    toast.show("Next in line", { sticky: true });
  }, [toast]);
  return (
    <>
      <p>The page behind</p>
      {open && (
        <div ref={panel} role="dialog">
          Panel
        </div>
      )}
    </>
  );
}

function renderChrome() {
  render(
    <LocaleProvider initial="en">
      <ToastProvider>
        <Chrome />
        <ToastRegion />
      </ToastProvider>
    </LocaleProvider>,
  );
}

describe("a chrome popover", () => {
  it("closes on a press on the page behind it", async () => {
    renderChrome();
    const user = userEvent.setup();
    await user.click(screen.getByText("The page behind"));
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
  });

  it("stays open for a press on a toast, whose message the press replaces", async () => {
    renderChrome();
    const user = userEvent.setup();
    await user.click(await screen.findByRole("button", { name: "Undo" }));
    expect(await screen.findByText("Next in line")).toBeTruthy();
    expect(screen.getByRole("dialog")).toBeTruthy();
    await user.click(screen.getByText("The page behind"));
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
  });
});
