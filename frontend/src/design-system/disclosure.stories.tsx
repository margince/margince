// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import type { CSSProperties } from "react";
import { useState } from "react";
import { expect, userEvent, waitFor, within } from "storybook/test";
import { Button } from "./atoms";
import { Disclosure, DisclosureGroup } from "./disclosure";
import { Panel, PanelBody, PanelIntro } from "./panel";
import { SettingList, SettingRow } from "./settingrow";

const meta = {
  title: "Components/Layout and structure/Disclosure",
  component: Disclosure,
  parameters: { layout: "padded" },
  args: { summary: "Matching rules", children: null },
} satisfies Meta<typeof Disclosure>;
export default meta;

type Story = StoryObj<typeof meta>;

const stack: CSSProperties = {
  display: "flex",
  flexDirection: "column",
  gap: "1rem",
};

async function summaryNamed(canvasElement: HTMLElement, name: string) {
  const label = await within(canvasElement).findByText(name);
  const summary = label.closest("summary");
  if (summary === null) {
    throw new Error(`no summary reads ${name}`);
  }
  return summary;
}

// The fold is over once the box has let go of its measured height.
async function settled(summary: HTMLElement) {
  const box = summary.closest("details");
  await waitFor(() => expect(box?.hasAttribute("data-folding")).toBe(false));
}

export const ClosedAndOpen: Story = {
  render: () => (
    <div style={stack}>
      <Disclosure summary="Matching rules">
        <p className="t-caption">
          Closed by default for details the reader rarely needs.
        </p>
      </Disclosure>
      <Disclosure summary="Import log" open>
        <p className="t-caption">Open for a run or a new result.</p>
      </Disclosure>
    </div>
  ),
};

function ControlledExample() {
  const [open, setOpen] = useState(false);
  return (
    <>
      <Button onClick={() => setOpen(true)}>Open details</Button>
      <Disclosure summary="Editable details" open={open} onToggle={setOpen}>
        <p>The reader can close and reopen this section.</p>
      </Disclosure>
    </>
  );
}

export const Controlled: Story = {
  render: () => <ControlledExample />,
  play: async ({ canvasElement }) => {
    // state: the caller's own control opens it; no prop shows it open at first.
    const summary = await summaryNamed(canvasElement, "Editable details");
    await userEvent.click(
      within(canvasElement).getByRole("button", { name: "Open details" }),
    );
    await waitFor(() =>
      expect(summary).toHaveAttribute("aria-expanded", "true"),
    );
  },
};

const PARAGRAPHS = [
  "Every inbound lead is matched against the open deals of its company first, so a second contact at a customer joins the deal already in motion.",
  "A lead with no company match is scored against the ideal customer profile, and only a score above the threshold reaches a rep's worklist.",
  "Leads under the threshold wait in the nurture queue for thirty days, then leave it with a note on the record saying why.",
  "A rep who claims a lead by hand overrides every rule above, and the record keeps who claimed it and when.",
];

// Long enough that the fold takes its whole duration.
export const LongContent: Story = {
  render: () => (
    <Disclosure summary="How leads are routed">
      {PARAGRAPHS.map((text) => (
        <p key={text}>{text}</p>
      ))}
    </Disclosure>
  ),
  play: async ({ canvasElement }) => {
    // state: the long body shows only after a press on its summary.
    const summary = await summaryNamed(canvasElement, "How leads are routed");
    await userEvent.click(summary);
    await waitFor(() =>
      expect(summary).toHaveAttribute("aria-expanded", "true"),
    );
  },
};

export const MultiOpen: Story = {
  render: () => (
    <div>
      <Disclosure summary="Matching rules">
        <p>Rules run top to bottom.</p>
      </Disclosure>
      <Disclosure summary="Import log">
        <p>Last run: 214 rows, 3 skipped.</p>
      </Disclosure>
    </div>
  ),
  play: async ({ canvasElement }) => {
    // state: both sections open only through two presses.
    const rules = await summaryNamed(canvasElement, "Matching rules");
    const log = await summaryNamed(canvasElement, "Import log");
    await userEvent.click(rules);
    await userEvent.click(log);
    await waitFor(() => expect(log).toHaveAttribute("aria-expanded", "true"));
  },
};

// A section drawn by a component of its own still joins the group around it.
function StagesSection() {
  return (
    <Disclosure summary="Stages">
      <p>Lead, Qualified, Proposal, Won, Lost.</p>
      <p>Won and Lost close a deal and always stay last.</p>
    </Disclosure>
  );
}

function GroupExample() {
  return (
    <DisclosureGroup>
      <Disclosure summary="Matching rules">
        {PARAGRAPHS.slice(0, 2).map((text) => (
          <p key={text}>{text}</p>
        ))}
      </Disclosure>
      <StagesSection />
      <Disclosure summary="Import log">
        <p>Last run: 214 rows, 3 skipped.</p>
      </Disclosure>
    </DisclosureGroup>
  );
}

export const Group: Story = {
  render: () => <GroupExample />,
  play: async ({ canvasElement }) => {
    // state: the second section is open and the first shut only after two presses.
    const rules = await summaryNamed(canvasElement, "Matching rules");
    const stages = await summaryNamed(canvasElement, "Stages");
    await userEvent.click(rules);
    await userEvent.click(stages);
    await waitFor(() =>
      expect(stages).toHaveAttribute("aria-expanded", "true"),
    );
  },
};
export const GroupDark: Story = {
  ...Group,
  globals: { theme: "dark" },
};
export const GroupPhone: Story = {
  ...Group,
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
};

export const WithAction: Story = {
  render: () => (
    <Disclosure summary="Thread" action={<Button>Full history</Button>}>
      <p>Three messages since Monday.</p>
    </Disclosure>
  ),
  play: async ({ canvasElement }) => {
    // state: the body shows only after a press on the summary, not on the verb.
    const summary = await summaryNamed(canvasElement, "Thread");
    await userEvent.click(summary);
    await waitFor(() =>
      expect(summary).toHaveAttribute("aria-expanded", "true"),
    );
  },
};

// In a pane body the line over a section with a verb runs edge to edge, over
// the verb too. First in the body, it gives way to the seam above.
export const WithActionInPanel: Story = {
  render: () => (
    <Panel title="Mail">
      <PanelBody>
        <Disclosure summary="Thread" action={<Button>Full history</Button>}>
          <p>Three messages since Monday.</p>
        </Disclosure>
      </PanelBody>
      <PanelBody>
        <PanelIntro>Mail with this account.</PanelIntro>
        <Disclosure summary="Drafts" action={<Button>New draft</Button>}>
          <p>One draft waits.</p>
        </Disclosure>
      </PanelBody>
    </Panel>
  ),
  play: async ({ canvasElement }) => {
    // browser: layout, the line over a verbed section runs edge to edge
    const pane = canvasElement.querySelector(".panel");
    const [first, second] = canvasElement.querySelectorAll<HTMLElement>(
      ".panel-body > .disclosure-wrap",
    );
    if (pane === null || first === undefined || second === undefined) {
      throw new Error("the pane drew no section with a verb");
    }
    const edges = pane.getBoundingClientRect();
    const line = second.getBoundingClientRect();
    await expect(getComputedStyle(first).borderTopWidth).toBe("0px");
    await expect(getComputedStyle(second).borderTopWidth).toBe("1px");
    await expect(Math.round(line.left - edges.left)).toBeLessThanOrEqual(1);
    await expect(Math.round(edges.right - line.right)).toBeLessThanOrEqual(1);
  },
};

// The verb keeps the summary's line, and the open body runs under it. A list
// inside then bleeds to the pane's edges, as in a section without a verb.
export const WithActionAndList: Story = {
  render: () => (
    <Panel title="Account">
      <PanelBody>
        <PanelIntro>Changes made to this account.</PanelIntro>
        <Disclosure summary="Audit" action={<Button>Export</Button>} open>
          <SettingList>
            <SettingRow label="Renamed" control={<span>Today</span>} />
            <SettingRow label="Added" control={<span>Monday</span>} />
          </SettingList>
        </Disclosure>
      </PanelBody>
    </Panel>
  ),
  play: async ({ canvasElement }) => {
    // browser: layout, the verb keeps the summary's line and the list bleeds to the edges
    const summary = await summaryNamed(canvasElement, "Audit");
    await settled(summary);
    const pane = canvasElement.querySelector(".panel");
    const body = canvasElement.querySelector(".disclosure-body");
    const action = canvasElement.querySelector(".disclosure-action");
    const verb = within(canvasElement).getByRole("button", { name: "Export" });
    const rows = canvasElement.querySelectorAll(".settingrow");
    if (pane === null || body === null || action === null) {
      throw new Error("the pane drew no section with a verb");
    }
    await expect(rows).toHaveLength(2);
    const edges = pane.getBoundingClientRect();
    for (const row of rows) {
      const line = row.getBoundingClientRect();
      await expect(Math.round(line.left - edges.left)).toBeLessThanOrEqual(1);
      await expect(Math.round(edges.right - line.right)).toBeLessThanOrEqual(1);
    }
    const head = summary.getBoundingClientRect();
    const button = verb.getBoundingClientRect();
    const open = body.getBoundingClientRect();
    await expect(Math.abs(button.top - head.top)).toBeLessThanOrEqual(1);
    await expect(button.left).toBeGreaterThanOrEqual(head.right);
    await expect(button.bottom).toBeLessThanOrEqual(open.top + 1);
    await expect(
      Math.abs(open.right - action.getBoundingClientRect().right),
    ).toBeLessThanOrEqual(1);
  },
};
export const WithActionAndListPhone: Story = {
  ...WithActionAndList,
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
};
