/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { cleanup, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { type ReactNode, useEffect, useState } from "react";
import { afterEach, describe, expect, it } from "vitest";
import { LocaleProvider } from "../i18n";
import { AiRuntimeChip, type AiRuntimeLabels } from "./airuntimechip";
import { Button } from "./atoms";
import { EvidenceMark } from "./evidencemark";
import { useCloseOnOutsideClick } from "./listmenu";
import { OverflowMenu } from "./overflowmenu";
import { Popover } from "./popover";
import { ToastProvider, ToastRegion, useToast } from "./toast";

afterEach(cleanup);

// The message waiting behind takes the pressed one's place, so the press's
// target may be gone before an outside listener reads it.
function TwoToasts() {
  const toast = useToast();
  useEffect(() => {
    toast.show("Hidden", {
      sticky: true,
      action: { kind: "undo", label: "Undo", onAct: () => undefined },
    });
    toast.show("Next in line", { sticky: true });
  }, [toast]);
  return null;
}

// The filter line's menus, through the hook that closes them.
function FilterMenu() {
  const [open, setOpen] = useState(false);
  useCloseOnOutsideClick(() => setOpen(false));
  return (
    <div className="lt-menu-wrap">
      <Button aria-expanded={open} onClick={() => setOpen(true)}>
        Stage
      </Button>
    </div>
  );
}

const CHIP_LABELS: AiRuntimeLabels = {
  configured: "Configured",
  used: "Answered by",
  route: "Route",
  calls: "Calls",
  tokens: "Tokens",
  latency: "Latency",
  estimatedCost: "Estimated cost",
  partial: "Partial",
  awaiting: "Shown after the first model call",
  unavailable: "Not available yet",
  chip: "Active model and cost",
  answering: "Answering right now",
  scope: "This run only",
};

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
  ["filter menu", <FilterMenu key="filter" />, "Stage"],
  [
    "AiRuntimeChip",
    <AiRuntimeChip
      key="chip"
      configured="ollama/gemma3"
      labels={CHIP_LABELS}
      locale="en"
    />,
    /Active model/,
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
    const opener = screen.getByRole("button", { name: trigger });
    await user.click(opener);
    expect(opener).toHaveAttribute("aria-expanded", "true");

    await user.click(screen.getByRole("button", { name: "Undo" }));
    // Pressed again on a message that stays, so its target is still on the page.
    await user.click(await screen.findByText("Next in line"));
    expect(opener).toHaveAttribute("aria-expanded", "true");

    await user.click(screen.getByText("The page behind"));
    await waitFor(() =>
      expect(opener).toHaveAttribute("aria-expanded", "false"),
    );
  });
});
