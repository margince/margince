// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, userEvent, within } from "storybook/test";
import { Button } from "../../../design-system/atoms";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../../../testing/story-utils";
import type { DealMoveFocus } from "../dealstatus";
import { DealFocusCard } from "./dealfocus";
import type { DealStandingHead } from "./dealhowitstands";
import type { DealStandingInputs } from "./dealstanding";
import {
  AS_OF,
  DEAL,
  DEAL_ID,
  drifting,
  read,
  stageHistory,
} from "./dealstanding.fixtures";

// The deal's Focus card as its Overview draws it. It holds the call and its
// driver, the move with its verbs, what the move rests on, and four signals.

const meta: Meta = {
  title: "Records/Deal 360/Focus card",
  parameters: { layout: "padded" },
};
export default meta;

type Story = StoryObj;

const PHONE = {
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
};

const move: DealMoveFocus = {
  step: {
    key: "move",
    kind: "urgent",
    title: "Book a meeting with Dana Buyer, the champion.",
    writtenBy: "typed",
    sub: "Offer v2 went out 12 days ago and nobody has answered.",
    action: <Button variant="primary">Create follow-up</Button>,
    snooze: { onSnooze: () => undefined },
  },
  about: [],
  evidence: {
    head: "1 Aug",
    quote: "Re: retrofit timeline",
    onOpen: () => undefined,
    openLabel: "Open message",
  },
};

function card(
  head: DealStandingHead,
  inputs: DealStandingInputs,
  over: Partial<{ move: DealMoveFocus; statement: string }> = {},
) {
  return () => {
    installFetchStub({
      "GET /me": meRoute({
        deal: ["read", "update"],
        activity: ["read", "create"],
      }),
      "GET /field-history": stageHistory,
      "GET /loss-reasons": () =>
        jsonResponse({
          data: [
            {
              id: "r-1",
              key: "no_fit",
              label: "Product did not fit",
              active: true,
              sort_order: 10,
              system: false,
              version: 1,
              created_at: "2026-08-01T08:00:00Z",
              updated_at: "2026-08-01T08:00:00Z",
            },
          ],
        }),
    });
    return (
      <StoryProviders>
        <DealFocusCard
          head={head}
          move={over.move ?? move}
          inputs={inputs}
          statement={over.statement}
          more={{ count: 2, onOpen: () => undefined }}
        />
      </StoryProviders>
    );
  };
}

/** A deal the model read as drifting, with everything on hand. */
export const Rich: Story = { render: card(read, drifting) };
export const RichPhone: Story = { ...Rich, ...PHONE };

/** The records call the deal live, but a finding is open: it reads Active,
 *  never On track, and names the finding. AI is off: no source label. */
export const ActiveWithFindingAiOff: Story = {
  render: card(
    {
      verdict: {
        word: "On track",
        tone: "success",
        writtenBy: "deterministic",
      },
      standing: "live",
      sources: { by: "records" },
      readAt: AS_OF,
    },
    {
      ...drifting,
      card: {
        deal_id: DEAL_ID,
        story: { sentences: [] },
        generated_at: AS_OF,
        generated_by: "deterministic",
      },
    },
  ),
};

/** A deal with nothing on it: the card shrinks to the status, "No next step
 *  set" with Add task, and the facts it has. */
export const Sparse: Story = {
  render: card(
    {
      verdict: {
        word: "Not assessed",
        tone: "neutral",
        writtenBy: "deterministic",
      },
      sources: { by: "records" },
    },
    {
      ...drifting,
      deal: {
        ...DEAL,
        stage_id: "s1",
        amount_minor: null,
        currency: null,
        expected_close_date: null,
        last_activity_at: null,
      },
      activities: [],
      coverage: { withheld: false, pending: true },
      card: undefined,
    },
    { move: { about: [] } },
  ),
};
export const SparsePhone: Story = { ...Sparse, ...PHONE };

/** A reader who may not change the deal reads why, in place of every verb. */
export const ReadOnly: Story = {
  render: card(read, drifting, {
    move: { ...move, step: move.step && { ...move.step, action: undefined } },
    statement:
      "You can view this deal but not change it or add to it. Ask its owner to share it with you.",
  }),
};

/** A won deal heads with the win; it has no step slot unless the card names one. */
export const Won: Story = {
  render: card(
    read,
    {
      ...drifting,
      deal: { ...DEAL, status: "won", closed_at: "2026-08-12T12:00:00Z" },
    },
    { move: { about: [] } },
  ),
};

/** A lost deal says why, and what the rep wrote is its evidence, two lines
 *  until Show more. */
export const LostWithLongNote: Story = {
  render: card(
    read,
    {
      ...drifting,
      deal: {
        ...DEAL,
        status: "lost",
        closed_at: "2026-08-12T12:00:00Z",
        lost_reason_code: "no_fit",
        lost_reason:
          "The club's board turned the rollout down. Its members would rather keep the way they work today, so the project met resistance at board level. The sponsor thanked us for the groundwork and is closing the deal on their side. Clubs are not in the customer's target market, so they will not take it further.",
      },
    },
    { move: { about: [] } },
  ),
  play: async ({ canvasElement }) => {
    // browser: layout, the note clamps to two lines and Show more offers the rest
    const canvas = within(canvasElement);
    const more = await canvas.findByRole("button", { name: "Show more" });
    await userEvent.click(more);
    await expect(
      canvas.getByRole("button", { name: "Show less" }),
    ).toHaveAttribute("aria-expanded", "true");
  },
};
