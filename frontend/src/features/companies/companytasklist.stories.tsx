// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import type { ComponentProps } from "react";
import { expect, waitFor, within } from "storybook/test";
import { en } from "../../i18n/en";
import type { Company360 } from "../../lib/company360";
import { installFetchStub, StoryProviders } from "../../testing/story-utils";
import {
  EVERY_GROUP,
  LATER,
  TaskTab,
  tabRoutes,
  UNDATED,
  viewOf,
  WEEK,
} from "./companytask.testkit";
import { CompanyTaskList } from "./companytasklist";

const meta: Meta<typeof CompanyTaskList> = {
  title: "Records/Company 360/Task list",
  component: CompanyTaskList,
  parameters: { layout: "padded" },
};
export default meta;
type Story = StoryObj<typeof CompanyTaskList>;

const suggested: Pick<Company360, "suggestions"> = {
  suggestions: [
    {
      kind: "no_next_step",
      title: 'Agree the next step on "Fleet retrofit 2026"',
      reason:
        '"Fleet retrofit 2026" has been in Proposal for 41 days and nothing is planned after the price list.',
      fingerprint: "fp-1",
      evidence: [{ entity_type: "deal", entity_id: "d-1" }],
      action: {
        kind: "add_task",
        deal_id: "d-1",
        task: {
          subject: 'Agree the next step on "Fleet retrofit 2026"',
          source: "manual",
          links: [{ entity_type: "deal", entity_id: "d-1" }],
        },
      },
    },
  ],
};

function Tab({
  seat,
  ...props
}: ComponentProps<typeof TaskTab> & { seat?: "full" | "read" }) {
  installFetchStub(tabRoutes(props.view, seat));
  return (
    <StoryProviders>
      <div style={{ maxWidth: 880 }}>
        <TaskTab {...props} />
      </div>
    </StoryProviders>
  );
}

export const EveryGroup: Story = {
  render: () => <Tab view={{ ...viewOf(EVERY_GROUP), ...suggested }} />,
  play: async ({ canvasElement }) => {
    // browser: layout, a late heading is red and every row stays on one line
    const canvas = within(canvasElement);
    await canvas.findByRole("group", { name: en["tasks.whose"] });
    await canvas.findByText(en["co.changes.empty"]);
    const inkOf = (name: string) =>
      getComputedStyle(canvas.getByRole("heading", { name })).color;
    await expect(inkOf(en["tasks.group.late"])).not.toBe(
      inkOf(en["tasks.group.today"]),
    );
    await canvas.findByRole("checkbox", { name: /Find a second contact/ });
    for (const row of canvasElement.querySelectorAll(
      ".co-task-group .work-row",
    )) {
      await expect(row.getBoundingClientRect().height).toBeLessThan(60);
    }
  },
};

export const EveryGroupDark: Story = {
  ...EveryGroup,
  globals: { theme: "dark" },
};

// Every word of a text node that the layout broke across two lines. A word cut by
// an ellipsis has two boxes too, but on one line.
function brokenWords(root: Element): string[] {
  const walker = document.createTreeWalker(root, NodeFilter.SHOW_TEXT);
  const broken: string[] = [];
  for (let node = walker.nextNode(); node; node = walker.nextNode()) {
    for (const word of (node.textContent ?? "").matchAll(/\S+/g)) {
      const range = document.createRange();
      range.setStart(node, word.index);
      range.setEnd(node, word.index + word[0].length);
      const lines = new Set(
        Array.from(range.getClientRects(), (box) => box.top),
      );
      if (lines.size > 1) broken.push(word[0]);
    }
  }
  return broken;
}

export const EveryGroupOnPhone: Story = {
  ...EveryGroup,
  play: async ({ canvasElement }) => {
    // browser: layout, the title breaks no word and the menus stand beside it
    const canvas = within(canvasElement);
    const menu = await canvas.findByRole("button", {
      name: `Snooze ${WEEK.subject}`,
    });
    const row = menu.closest(".work-row");
    const detail = row?.querySelector(".work-row-detail");
    if (!row || !detail) throw new Error("the row has no detail line");
    await expect(brokenWords(row)).toEqual([]);
    await expect(menu.getBoundingClientRect().left).toBeGreaterThanOrEqual(
      detail.getBoundingClientRect().right,
    );
  },
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
};

export const NothingToday: Story = {
  render: () => (
    <Tab
      view={viewOf([WEEK, LATER, UNDATED], { has_more: true, total: 140 })}
    />
  ),
  play: async ({ canvasElement }) => {
    // state: nothing due today names the next day, and the cut list its total
    const canvas = within(canvasElement);
    await expect(canvas.getByText(/^Nothing due today\. Next:/)).toBeVisible();
    await expect(canvas.getByText("Showing 3 of 140 open tasks")).toBeVisible();
  },
};

export const NoOpenTasks: Story = {
  render: () => <Tab view={{ ...viewOf([]), ...suggested }} />,
  play: async ({ canvasElement }) => {
    // state: an empty list offers Add task beside its one line
    const canvas = within(canvasElement);
    await expect(canvas.getByText(en["tasks.noneOpen"])).toBeVisible();
    await waitFor(() =>
      expect(
        canvas
          .getAllByRole("button", { name: en["log.addTask"] })
          .some((verb) => verb.closest(".empty")),
      ).toBe(true),
    );
  },
};

export const Loading: Story = { render: () => <Tab view={undefined} /> };

export const Failed: Story = { render: () => <Tab view={undefined} failed /> };

export const Withheld: Story = {
  render: () => (
    <Tab
      view={{
        ...viewOf([]),
        ...suggested,
        next_steps: undefined,
        sections_omitted: ["next_steps"],
      }}
    />
  ),
};

export const ReadOnlySeat: Story = {
  render: () => <Tab seat="read" view={viewOf(EVERY_GROUP)} />,
};
