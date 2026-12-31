// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { userEvent, within } from "storybook/test";
import { en } from "../../i18n/en";
import {
  installFetchStub,
  jsonResponse,
  StoryProviders,
} from "../../testing/story-utils";
import { AssistantPanel } from "./companyassistant";

// "Ask about this company" at the top of the record's side column, with the
// details panels' head and the AI mark in it.
//
// The answer arrives only from a press, so the story routes the question and
// leaves the pressing to the reviewer — a story that rendered a sentence the
// component never produced would review a fixture rather than the panel.

const meta: Meta = {
  title: "Records/Company 360/Ask about this account",
  parameters: { layout: "padded" },
};
export default meta;

type Story = StoryObj;

const answer = {
  company_id: "o-1",
  question: "whats_open",
  generated_at: "2026-06-01T09:00:00Z",
  generated_by: "model",
  sentences: [
    {
      text: "Two open deals, worth about €57,000 together, both waiting on us.",
      evidence: [{ entity_type: "deal", entity_id: "d-1" }],
    },
  ],
};

export const Default: Story = {
  render: () => {
    installFetchStub({
      "POST /companies/o-1/ask": () => jsonResponse(answer),
    });
    return (
      <StoryProviders>
        <div style={{ maxWidth: 340 }}>
          <AssistantPanel companyId="o-1" onOpenRecord={() => {}} />
        </div>
      </StoryProviders>
    );
  },
};

export const DefaultDark: Story = {
  ...Default,
  globals: { theme: "dark" },
};

/** The answer on its plate: the question, the reply, its sources, its date. */
export const Answered: Story = {
  ...Default,
  play: async ({ canvasElement }) => {
    // state: only a press asks the question
    await userEvent.click(
      await within(canvasElement).findByRole("button", {
        name: en["co.ask.q.whats_open"],
      }),
    );
    await within(canvasElement).findByText(/Two open deals/);
  },
};

/** A phone keeps it shut, so the tab's content stays near the top. */
export const ShutOnAPhone: Story = {
  ...Default,
  globals: { viewport: { value: "phone" } },
};
