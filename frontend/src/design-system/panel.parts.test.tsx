/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import "@testing-library/jest-dom/vitest";

import { cleanup, render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { useState } from "react";
import { afterEach, describe, expect, it } from "vitest";
import { LocaleProvider } from "../i18n";
import { Button, OverflowMenu } from "./atoms";
import {
  FlatPanelHeads,
  Panel,
  PanelBody,
  PanelGroupHead,
  PanelRow,
} from "./panel";
import { RowOpen } from "./rowopen";

afterEach(cleanup);

describe("a panel's head", () => {
  it("draws flat, with its action beside the title, when the panel asks", () => {
    render(
      <LocaleProvider initial="en">
        <Panel
          flatHead
          title="Other open tasks"
          titleAction={<Button variant="link">All tasks</Button>}
        >
          <PanelBody>Rows sit inside the card's own padding.</PanelBody>
        </Panel>
      </LocaleProvider>,
    );
    const region = screen.getByRole("region", { name: "Other open tasks" });
    expect(region.querySelector(".panel-head-flat")).not.toBeNull();
  });

  it("draws flat in a sheet, except the agent's panel, which keeps its band", () => {
    const { container } = render(
      <LocaleProvider initial="en">
        <FlatPanelHeads value>
          <Panel title="Bookings this quarter">
            <PanelBody>Booked.</PanelBody>
          </Panel>
          <Panel title="What stands out" tone="ai">
            <PanelBody>Two deals moved.</PanelBody>
          </Panel>
        </FlatPanelHeads>
      </LocaleProvider>,
    );
    const heads = container.querySelectorAll(".panel-head");
    expect(heads[0]).toHaveClass("panel-head-flat");
    expect(heads[1]).not.toHaveClass("panel-head-flat");
  });

  it("names a group under the title as a level-three heading", () => {
    render(
      <LocaleProvider initial="en">
        <Panel title="Spend">
          <PanelGroupHead title="Spend by task" level="h3" />
        </Panel>
      </LocaleProvider>,
    );
    const group = screen.getByRole("heading", { name: "Spend by task" });
    expect(group.tagName).toBe("H3");
  });
});

const SETS = ["Pricing playbook", "Security answers"];

function OpeningRows() {
  const [opened, setOpened] = useState("nothing yet");
  return (
    <Panel title="Document sets">
      {SETS.map((name) => (
        <PanelRow key={name} record onOpen={() => setOpened(name)}>
          <span style={{ flex: 1 }}>{name}</span>
          <OverflowMenu label={`Actions for ${name}`}>
            <Button>Archive</Button>
          </OverflowMenu>
          <RowOpen label={`Open ${name}`} onOpen={() => setOpened(name)} />
        </PanelRow>
      ))}
      <PanelBody>
        <p>Opened: {opened}</p>
      </PanelBody>
    </Panel>
  );
}

describe("a row that opens on a press", () => {
  it("opens on a press anywhere on it, leaves its own menu to the menu, and opens from the chevron by key", async () => {
    const user = userEvent.setup({ delay: null });
    render(
      <LocaleProvider initial="en">
        <OpeningRows />
      </LocaleProvider>,
    );
    const page = within(document.body);

    await user.click(page.getByText("Pricing playbook"));
    expect(page.getByText("Opened: Pricing playbook")).toBeVisible();

    await user.click(
      page.getByRole("button", { name: "Actions for Security answers" }),
    );
    expect(page.getByText("Opened: Pricing playbook")).toBeVisible();

    await user.keyboard("{Escape}");
    page.getByRole("button", { name: "Open Security answers" }).focus();
    await user.keyboard("{Enter}");
    expect(page.getByText("Opened: Security answers")).toBeVisible();
  });
});
