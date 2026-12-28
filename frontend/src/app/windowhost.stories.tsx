// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { useTaskUpdate } from "../components/taskactions";
import { useHostedWindows } from "../lib/hostedwindows";
import { useViewerZone } from "../lib/viewerzone";
import { ACTIVITY, presentation } from "../testing/emailpresentation.fixtures";
import {
  emptyPage,
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../testing/story-utils";
import { WindowHost } from "./windowhost";

const TASK = {
  id: "demo-task",
  kind: "task",
  subject: "Send the revised offer",
  is_done: false,
  writable: true,
  version: 1,
  occurred_at: "2026-08-24T12:00:00Z",
  occurred_precision: "instant",
  source: "manual",
  links: [],
};

function Opened({ window: asked }: Readonly<{ window: "task" | "email" }>) {
  const windows = useHostedWindows();
  const update = useTaskUpdate([]);
  const zone = useViewerZone();
  const onClose = () => {};
  return asked === "task"
    ? windows?.task({
        activityId: TASK.id,
        readOnly: false,
        onClose,
        update,
      })
    : windows?.email({
        activityId: ACTIVITY,
        zone,
        onClose,
      });
}

const meta: Meta<typeof Opened> = {
  title: "Shell/Window host",
  component: Opened,
  render: (args) => {
    installFetchStub({
      "GET /me": meRoute({ activity: ["read", "update"] }),
      [`GET /activities/${TASK.id}`]: () => jsonResponse(TASK),
      [`GET /activities/${ACTIVITY}/email-presentation`]: () =>
        jsonResponse(presentation()),
      [`GET /activities/${ACTIVITY}`]: () =>
        jsonResponse({ ...TASK, id: ACTIVITY, kind: "email" }),
      "GET /scheduled-sends": () => jsonResponse(emptyPage),
    });
    return (
      <StoryProviders>
        <WindowHost>
          <Opened {...args} />
        </WindowHost>
      </StoryProviders>
    );
  },
};
export default meta;
type Story = StoryObj<typeof Opened>;

export const Task: Story = { args: { window: "task" } };
export const TaskDark: Story = { ...Task, globals: { theme: "dark" } };
export const Email: Story = { args: { window: "email" } };
export const EmailDark: Story = { ...Email, globals: { theme: "dark" } };
