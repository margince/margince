// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import type { ComponentProps } from "react";
import { expect, screen, userEvent, waitFor, within } from "storybook/test";
import { ToastProvider, ToastRegion } from "../../design-system/toast";
import { en } from "../../i18n/en";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  type RouteMap,
  StoryProviders,
} from "../../testing/story-utils";
import { HideLaterMailAction } from "./hidelatermailaction";

// The verb under an open email that makes a standing rule for its sender. It is
// drawn for mail that came in through the reader's own mailbox.

const meta: Meta = {
  title: "Records/Record 360/Hide later mail",
  parameters: { layout: "padded" },
};
export default meta;

type Story = StoryObj;

const SENDER = "newsletter@updates.example.com";

const OWN_INBOUND: ComponentProps<typeof HideLaterMailAction>["presentation"] =
  {
    access: {
      content_state: "available",
      display_status: "team",
      can_change: true,
      change_mode: "thread_contribution",
    },
    summary: {
      activity_id: "01a05500-0000-7000-8000-0000000000a1",
      occurred_at: "2026-09-01T09:15:00Z",
      occurred_precision: "instant",
      version: 1,
      display_status: "team",
      move: "none",
      attachment_count: 0,
      direction: "inbound",
    },
    from: [{ address: SENDER }],
  };

const answering = (add: RouteMap[string]) => () => {
  installFetchStub({
    "GET /me": meRoute({ activity: ["update"] }),
    "GET /capture/hide-rules": () => jsonResponse({ data: [] }),
    "POST /capture/hide-rules": add,
  });
  return (
    <StoryProviders>
      <ToastProvider>
        <HideLaterMailAction presentation={OWN_INBOUND} />
        <ToastRegion />
      </ToastProvider>
    </StoryProviders>
  );
};

const made = () =>
  jsonResponse({
    id: "01a05500-0000-7000-8000-0000000000d1",
    scope: "sender",
    value: SENDER,
    created_at: "2026-09-01T09:20:00Z",
  });

const press = async (canvasElement: HTMLElement) => {
  const verb = await within(canvasElement).findByRole("button", {
    name: en["hideRules.senderAction"],
  });
  await userEvent.click(verb);
  return verb;
};

export const FromAnInboundEmail: Story = { render: answering(made) };

export const Saving: Story = {
  render: answering(() => new Promise<Response>(() => {})),
  play: async ({ canvasElement }) => {
    // state: a press starts the write, and no prop holds it pending
    const verb = await press(canvasElement);
    await expect(verb).toHaveAttribute("aria-busy", "true");
  },
};

export const RuleInPlace: Story = {
  render: answering(made),
  play: async ({ canvasElement }) => {
    // state: the message follows a press, and no prop opens it
    await press(canvasElement);
    const undo = await screen.findByRole("button", {
      name: en["common.undo"],
    });
    await waitFor(() => expect(undo).toBeVisible());
  },
};

const FULL = "a seat keeps at most 200 rules; lift one first";

export const Refused: Story = {
  render: answering(() =>
    jsonResponse(
      {
        title: "Unprocessable",
        status: 422,
        code: "validation_error",
        detail: FULL,
        details: {
          errors: [
            { field: "value", code: "invalid_hide_rule", message: FULL },
          ],
        },
      },
      422,
    ),
  ),
  play: async ({ canvasElement }) => {
    // state: the refusal follows a press, and no prop sets it
    await press(canvasElement);
    await expect(
      await within(canvasElement).findByText(
        en["hideRules.full"].replace("{max}", "200"),
      ),
    ).toBeVisible();
  },
};
