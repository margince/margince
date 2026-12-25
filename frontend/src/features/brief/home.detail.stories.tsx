// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, within } from "storybook/test";
import { dealRow } from "../../testing/home.fixtures";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { HomeDealDetail } from "./home.detail";
import "./home.css";
import "./home.drawer.css";

// A deal the Worklist lists as waiting: its sentence, Open deal and the open
// task filed on it.

const meta: Meta = {
  title: "Shell/Home/Deal detail",
  parameters: { layout: "padded" },
};
export default meta;
type Story = StoryObj;

const SUBJECT =
  "Scope the negotiated-pricing cases from the buyer's list before the procurement call, then send the revised rate card to everyone on the thread";

const row = dealRow("pilot", "review", { name: "Pilot rollout" });

function Frame() {
  installFetchStub({
    "GET /me": meRoute({ deal: ["read"], activity: ["read", "create"] }),
    "GET /deals/pilot": () =>
      jsonResponse({
        id: "pilot",
        name: "Pilot rollout",
        expected_close_date: "2027-03-15",
      }),
    "GET /activities": () =>
      jsonResponse({
        data: [{ id: "task-1", kind: "task", subject: SUBJECT }],
        page: { has_more: false },
      }),
  });
  return (
    <StoryProviders>
      <div className="home-focus">
        <HomeDealDetail row={row} onOpenTask={() => {}} />
      </div>
    </StoryProviders>
  );
}

export const LongTaskSubject: Story = {
  render: () => <Frame />,
  play: async ({ canvasElement }) => {
    // browser: layout, a long task subject ends in an ellipsis inside its button and its pane
    const button = await within(canvasElement).findByRole("button", {
      name: /Open task/,
    });
    const pane = canvasElement.querySelector(".home-focus");
    const label = button.querySelector("span");
    if (!pane || !label) throw new Error("the detail pane did not render");
    expect(button.getBoundingClientRect().right).toBeLessThanOrEqual(
      pane.getBoundingClientRect().right,
    );
    expect(label.scrollWidth).toBeGreaterThan(label.clientWidth);
    expect(button).toHaveAttribute("title", expect.stringContaining(SUBJECT));
  },
};
export const LongTaskSubjectPhone: Story = {
  ...LongTaskSubject,
  tags: ["uat-phone"],
};
