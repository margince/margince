// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { useState } from "react";
import type { ActivityGate } from "../../components/activitygate";
import {
  installFetchStub,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { type LogDrawer, ProjectLogVerbs } from "./projectlogverbs";

const meta: Meta = {
  title: "Records/Project 360/Log verbs",
  parameters: { layout: "padded" },
};
export default meta;

type Story = StoryObj;

const OPEN: ActivityGate = {
  refusedId: undefined,
  pending: false,
  sentenceId: "log-refused",
};

function ProjectLogStory({
  activity,
  opened,
}: Readonly<{ activity: ActivityGate; opened: LogDrawer }>) {
  const [drawer, setDrawer] = useState<LogDrawer>(opened);
  return (
    <ProjectLogVerbs
      projectId="pr-1"
      offered
      activity={activity}
      drawer={drawer}
      onDrawer={setDrawer}
    />
  );
}

function verbs(activity: ActivityGate, opened: LogDrawer = null) {
  return () => {
    installFetchStub({ "GET /me": meRoute({ activity: ["create"] }) });
    return (
      <StoryProviders>
        <ProjectLogStory activity={activity} opened={opened} />
      </StoryProviders>
    );
  };
}

export const Live: Story = { render: verbs(OPEN) };

/** The drawer the menu's Add task opens, on the task form. */
export const AddTaskOpen: Story = { render: verbs(OPEN, "task") };
