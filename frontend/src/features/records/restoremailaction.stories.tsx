// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { userEvent, within } from "storybook/test";
import { ToastProvider, ToastRegion } from "../../design-system/toast";
import { hiddenThread } from "../../testing/hiddenmail.testkit";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { RestoreMailAction } from "./restoremailaction";

// The one verb of a hidden email's timeline row. Where it sits on the row is
// in the hidden mail stories of the timeline list.

const [newest] = hiddenThread;

function Frame({
  answer,
}: Readonly<{ answer: () => Response | Promise<Response> }>) {
  installFetchStub({
    "GET /me": meRoute({ activity: ["update"] }),
    "GET /capture/hidden-mail": () => jsonResponse({ threads: [], digest: "" }),
    [`POST /activities/threads/${newest.thread_key}/restore`]: answer,
  });
  return (
    <StoryProviders>
      <ToastProvider>
        <RestoreMailAction activity={newest} />
        <ToastRegion />
      </ToastProvider>
    </StoryProviders>
  );
}

const meta: Meta<typeof Frame> = {
  title: "Records/Record 360/Restore mail",
  component: Frame,
  parameters: { layout: "padded" },
  args: { answer: () => jsonResponse({ changed: [], skipped: [] }) },
};
export default meta;

type Story = StoryObj<typeof Frame>;

const press: Story["play"] = async ({ canvasElement }) => {
  // state: the write starts only from a press
  await userEvent.click(await within(canvasElement).findByRole("button"));
};

export const CanRestore: Story = {};

export const Restoring: Story = {
  args: { answer: () => new Promise<Response>(() => {}) },
  play: press,
};

/** The refusal is the server's sentence, with Retry beside it. */
export const Refused: Story = {
  args: {
    answer: () =>
      jsonResponse(
        {
          title: "Conflict",
          status: 409,
          detail: "The thread changed while you were reading it.",
        },
        409,
      ),
  },
  play: press,
};
