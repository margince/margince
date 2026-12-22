/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { cleanup, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { type ReactNode, useEffect } from "react";
import { afterEach, describe, expect, it } from "vitest";
import { LocaleProvider } from "../i18n";
import { EvidenceMark } from "./evidencemark";
import { Button } from "./atoms";
import { OverflowMenu } from "./overflowmenu";
import { Popover } from "./popover";
import { ToastProvider, ToastRegion, useToast } from "./toast";

afterEach(cleanup);

// The message waiting behind takes the pressed one's place, so the press's own
// target has left the page by the time an outside listener may read it.
function TwoToasts() {
  const toast = useToast();
  useEffect(() => {
    toast.show("Hidden", {
      action: { kind: "undo", label: "Undo", onAct: () => undefined },
    });
    toast.show("Next in line", { sticky: true });
  }, [toast]);
  return null;
}

const LAYERS: readonly (readonly [string, ReactNode, string | RegExp])[] = [
  [
    "Popover",
    <Popover key="popover" label="How it stands">
      <button type="button">Full history</button>
    </Popover>,
    "How it stands",
  ],
  [
    "EvidenceMark",
    <EvidenceMark
      key="mark"
      value="Google"
      source={{ provenance: { kind: "agent", agent: "capture" } }}
      onOpenHistory={() => {}}
      historyLabel="Full history"
    />,
    /Google/,
  ],
  [
    "OverflowMenu",
    <OverflowMenu key="menu" label="Globex">
      <Button>Full history</Button>
    </OverflowMenu>,
    /Globex/,
  ],
];

describe.each(LAYERS)("an open %s", (_, layer, trigger) => {
  it("stays open for a press on a toast, and closes for one on the page", async () => {
    const user = userEvent.setup();
    render(
      <LocaleProvider initial="en">
        <ToastProvider>
          <p>The page behind</p>
          {layer}
          <TwoToasts />
          <ToastRegion />
        </ToastProvider>
      </LocaleProvider>,
    );
    await user.click(screen.getByRole("button", { name: trigger }));
    expect(await screen.findByText("Full history")).toBeVisible();

    await user.click(screen.getByRole("button", { name: "Undo" }));
    expect(await screen.findByText("Next in line")).toBeTruthy();
    expect(screen.getByText("Full history")).toBeVisible();

    await user.click(screen.getByText("The page behind"));
    await waitFor(() =>
      expect(
        screen.queryByRole("button", { name: "Full history" }) ??
          screen.queryByRole("menuitem", { name: "Full history" }),
      ).toBeNull(),
    );
  });
});
