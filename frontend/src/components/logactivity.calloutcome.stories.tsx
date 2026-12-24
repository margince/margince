// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { useState } from "react";
import { expect, userEvent, waitFor, within } from "storybook/test";
import { en as englishCopy } from "../i18n/en";
import type { CallOutcome } from "../lib/activitybody";
import {
  installFetchStub,
  jsonResponse,
  StoryProviders,
} from "../testing/story-utils";
import { CallOutcomeField } from "./logactivity.calloutcome";

const meta: Meta<typeof CallOutcomeField> = {
  title: "Patterns/Call outcome",
  component: CallOutcomeField,
};
export default meta;
type Story = StoryObj<typeof CallOutcomeField>;

function Outcomes({ initial }: Readonly<{ initial: CallOutcome | "" }>) {
  const [callOutcome, setCallOutcome] = useState<CallOutcome | "">(initial);
  return (
    <CallOutcomeField
      draft={{ kind: "call", callOutcome }}
      onChange={(patch) => setCallOutcome(patch.callOutcome)}
    />
  );
}

/** A call opens on "No outcome": saving it as is logs a whole call. */
export const NoOutcomeYet: Story = { render: () => <Outcomes initial="" /> };

/** One press on an answer picks it. */
export const Picked: Story = {
  render: () => <Outcomes initial="" />,
  play: async ({ canvasElement }) => {
    // state: the pick is a press on an answer
    const canvas = within(canvasElement);
    const answer = await canvas.findByRole("radio", {
      name: englishCopy["activity.callOutcome.voicemail"],
    });
    await userEvent.click(answer);
    await waitFor(() => expect(answer).toBeChecked());
  },
};

export const PickedDark: Story = { ...Picked, globals: { theme: "dark" } };

export const Phone: Story = {
  render: () => <Outcomes initial="call_back_later" />,
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
};

export const PhoneDark: Story = {
  ...Phone,
  globals: { viewport: { value: "phone" }, theme: "dark" },
};

/** On a lead still waiting for a first reply, a line says what the answer does to it. */
export const OnALeadThatWaits: Story = {
  render: () => {
    installFetchStub({
      "GET /leads/l1": () =>
        jsonResponse({ id: "l1", status: "new", reply_due: true, version: 1 }),
    });
    return (
      <StoryProviders>
        <CallOutcomeField
          draft={{ kind: "call", callOutcome: "" }}
          entityType="lead"
          entityId="l1"
          onChange={() => {}}
        />
      </StoryProviders>
    );
  },
};

export const OnALeadThatWaitsDark: Story = {
  ...OnALeadThatWaits,
  globals: { theme: "dark" },
};
