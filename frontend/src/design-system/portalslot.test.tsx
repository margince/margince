/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import "@testing-library/jest-dom/vitest";

import { cleanup, render, screen, within } from "@testing-library/react";
import { useState } from "react";
import { afterEach, describe, expect, it } from "vitest";
import { LocaleProvider } from "../i18n";
import { Button } from "./atoms";
import { Panel, PanelBody } from "./panel";
import { createPortalSlot, SlotFill } from "./portalslot";

afterEach(cleanup);

const DemoSlot = createPortalSlot();

function Host() {
  const [slot, setSlot] = useState<HTMLElement | null>(null);
  return (
    <LocaleProvider initial="en">
      <Panel title="Host" titleAction={<span ref={setSlot} />}>
        <DemoSlot.Provider value={slot}>
          <PanelBody>
            <SlotFill slot={DemoSlot} className="demo-fill">
              <Button>Add</Button>
            </SlotFill>
          </PanelBody>
        </DemoSlot.Provider>
      </Panel>
    </LocaleProvider>
  );
}

describe("SlotFill", () => {
  it("draws its children in the box the host's slot names", async () => {
    const { container } = render(<Host />);
    const head = container.querySelector(".panel-head");
    if (!(head instanceof HTMLElement)) throw new Error("no panel head");

    expect(
      await within(head).findByRole("button", { name: "Add" }),
    ).toBeVisible();
  });

  it("draws its children where it stands when no host gives a slot", () => {
    const { container } = render(
      <SlotFill slot={DemoSlot} className="demo-fill">
        <Button>Add</Button>
      </SlotFill>,
    );

    expect(
      within(container).getByRole("button", { name: "Add" }),
    ).toBeVisible();
    expect(screen.getAllByRole("button", { name: "Add" })).toHaveLength(1);
  });
});
