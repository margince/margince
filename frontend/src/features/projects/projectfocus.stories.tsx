// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, within } from "storybook/test";
import { useTaskUpdate } from "../../components/taskactions";
import { en } from "../../i18n/en";
import { taskWriteKeys } from "../../lib/activitykeys";
import { project, project360 } from "../../testing/projects.fixtures";
import {
  installFetchStub,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { ProjectFocusCard } from "./projectfocus";
import type { Project360 } from "./projectsections";
import {
  aiJudgedProject360,
  deliveringProject360,
} from "./projectstanding.fixtures";

// The project's Focus card. Its status is a rating, the schedule or the phase.
// Its step is the soonest task or "Rate delivery". Its signals are the planned
// end, overdue tasks, the customer's last word and the value won.

const meta: Meta = {
  title: "Records/Project 360/Focus card",
  parameters: { layout: "padded" },
};
export default meta;
type Story = StoryObj;

const PHONE = {
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
};

function Card({
  view,
  mayChange = true,
}: Readonly<{ view: Project360; mayChange?: boolean }>) {
  const update = useTaskUpdate(taskWriteKeys("project", view.project.id));
  return (
    <ProjectFocusCard
      view={view}
      mayChange={mayChange}
      taskUpdate={update}
      canUpdateTask={mayChange}
      onOpenTask={() => undefined}
      onRate={() => undefined}
      onOpenHistory={() => undefined}
    />
  );
}

function card(view: Project360, mayChange = true) {
  return () => {
    installFetchStub({
      "GET /me": meRoute({
        project: mayChange ? ["read", "update"] : ["read"],
        activity: ["read", "update"],
      }),
    });
    return (
      <StoryProviders>
        <Card view={view} mayChange={mayChange} />
      </StoryProviders>
    );
  };
}

/** Mid-delivery with a late task: the task is the step, with its own verbs. */
export const Delivering: Story = { render: card(deliveringProject360()) };
export const DeliveringPhone: Story = { ...Delivering, ...PHONE };

/** Nobody has rated delivery and nothing is dated: the card asks for the
 *  rating as its step, never a "Not assessed" headline. */
export const Unrated: Story = {
  render: card(project360()),
  play: async ({ canvasElement }) => {
    // state: the heading is the phase, and the step asks for the rating
    const canvas = within(canvasElement);
    const heading = await canvas.findByRole("heading");
    await expect(heading).not.toHaveTextContent(en["standing.notAssessed"]);
    await expect(canvas.getByText(en["project.focus.rate"])).toBeVisible();
  },
};
export const UnratedPhone: Story = { ...Unrated, ...PHONE };

/** The health job judged it: its tag sits under the line, and the undo waits
 *  behind Details. */
export const JudgedByTheAI: Story = { render: card(aiJudgedProject360()) };

/** A closed project heads with its close, and has no step slot. */
export const Closed: Story = {
  render: card(
    deliveringProject360({
      project: project({
        name: "Depot rollout",
        phase: "closed",
        started_at: "2026-03-01",
        target_end_date: "2026-11-30",
        ended_at: "2026-11-28T10:00:00Z",
      }),
      health: undefined,
    }),
  ),
};

/** A seat that may only read: no rating step and no task verbs. */
export const ReadOnly: Story = { render: card(project360(), false) };
