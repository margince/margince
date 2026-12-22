// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import {
  installFetchStub,
  meRoute,
  StoryProviders,
} from "../../../testing/story-utils";
import { DealFactsCard } from "./dealfactscard";
import type { DealStandingInputs } from "./dealstanding";
import { AS_OF, DEAL, drifting } from "./dealstanding.fixtures";

// The deal's Facts card: the next step's three facts, each on its own line,
// and where the deal's figures come from.

const meta: Meta = {
  title: "Records/Deal 360/Facts",
  parameters: { layout: "padded" },
};
export default meta;

type Story = StoryObj;

function render(inputs: DealStandingInputs) {
  return () => {
    installFetchStub({ "GET /me": meRoute({ deal: ["read"] }) });
    return (
      <StoryProviders>
        <DealFactsCard inputs={inputs} />
      </StoryProviders>
    );
  };
}

const card: NonNullable<DealStandingInputs["card"]> = {
  deal_id: DEAL.id,
  story: { sentences: [] },
  generated_at: AS_OF,
  generated_by: "model",
};

/** A booked meeting, a step the buyer agreed, a review gone past its day, and
 *  a probability a colleague set. */
export const Stated: Story = {
  render: render({
    ...drifting,
    deal: {
      ...DEAL,
      win_probability: 60,
      win_probability_source: "human",
      win_probability_set_by_name: "Mara Seller",
      close_date_provisional: true,
    },
    card: {
      ...card,
      evidence: {
        next_meeting: {
          activity_id: "01a03000-0000-7000-8000-0000000000c1",
          subject: "Walkthrough",
          at: "2026-08-20T09:00:00Z",
          at_precision: "instant",
        },
        last_held_meeting: {
          activity_id: "01a03000-0000-7000-8000-0000000000c2",
          subject: "Discovery call",
          at: "2026-08-04T10:00:00Z",
          at_precision: "instant",
          filed_at: "2026-08-05T08:00:00Z",
        },
        next_steps: [
          {
            task_id: "01a03000-0000-7000-8000-0000000000d1",
            subject: "Send the signed order form",
            due_at: "2026-08-25T23:59:59Z",
            due_has_time: false,
            assigned_to_you: true,
            origin: "buyer_agreed",
          },
        ],
        review: {
          task_id: "01a03000-0000-7000-8000-0000000000d2",
          due_at: "2026-08-10T23:59:59Z",
          due_has_time: false,
          origin: "margince",
        },
      },
    },
  }),
};

export const StatedDark: Story = { ...Stated, globals: { theme: "dark" } };

/** No meeting is booked and the buyer agreed nothing. A colleague holds the
 *  only reminder, and the line names them. */
export const NothingAgreed: Story = {
  render: render({
    ...drifting,
    card: {
      ...card,
      evidence: {
        next_steps: [
          {
            task_id: "01a03000-0000-7000-8000-0000000000d3",
            subject: "Chase the pricing answer",
            due_at: "2026-08-18T23:59:59Z",
            due_has_time: false,
            assigned_to_you: false,
            assignee_name: "Jonas Keller",
            origin: "own",
          },
        ],
      },
    },
  }),
};

export const AdjustedProbability: Story = {
  render: render({
    ...drifting,
    deal: {
      ...DEAL,
      status: "open",
      win_probability: 25,
      win_probability_source: "stage",
      win_chance: {
        typed: 60,
        in_use: 50,
        evidence_n: 40,
        won_share: 45,
        self_correcting: true,
        effect_signal: "quiet",
        effect_days: 12,
        effect_learned: false,
        explanation: "",
      },
    },
  }),
};
export const AdjustedProbabilityDark: Story = {
  ...AdjustedProbability,
  globals: { theme: "dark" },
};
