// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import {
  installFetchStub,
  meRoute,
  StoryProviders,
} from "../../../testing/story-utils";
import { DealDetails } from "./dealhowitstands";
import { DEAL, drifting, stageHistory } from "./dealstanding.fixtures";

// What the deal's Focus card keeps behind Details: the stage ladder with the
// time spent on each rung, the three readings, the dated story and the four
// figures. The last story is a deal nobody has read yet: every reading says so
// in words, never with a zero.

const meta: Meta = {
  title: "Records/Deal 360/Details",
  parameters: { layout: "padded" },
};
export default meta;

type Story = StoryObj;

/** A deal the model read as drifting: a reply owed, one seat on the deal. */
export const Drifting: Story = {
  render: () => {
    installFetchStub({
      "GET /me": meRoute({ deal: ["read"] }),
      "GET /field-history": stageHistory,
    });
    return (
      <StoryProviders>
        <DealDetails tone="warning" inputs={drifting} />
      </StoryProviders>
    );
  },
};

export const DriftingDark: Story = { ...Drifting, globals: { theme: "dark" } };

/** A won deal stands on a green rung, whatever the last reading said. */
export const Won: Story = {
  render: () => {
    installFetchStub({
      "GET /me": meRoute({ deal: ["read"] }),
      "GET /field-history": stageHistory,
    });
    return (
      <StoryProviders>
        <DealDetails
          tone="warning"
          inputs={{
            ...drifting,
            deal: { ...DEAL, status: "won", closed_at: "2026-08-12T12:00:00Z" },
          }}
        />
      </StoryProviders>
    );
  },
};

/** A new deal nobody has read: no history the reader may see, no committee,
 *  no activity. Every reading names what it lacks. */
export const NotAssessed: Story = {
  render: () => {
    installFetchStub({
      "GET /me": meRoute({ deal: ["read"] }),
      "GET /field-history": () => new Response(null, { status: 403 }),
    });
    return (
      <StoryProviders>
        <DealDetails
          tone="neutral"
          inputs={{
            ...drifting,
            deal: {
              ...DEAL,
              stage_id: "s1",
              amount_minor: null,
              expected_close_date: null,
              last_activity_at: null,
            },
            activities: [],
            coverage: { withheld: true, pending: false },
            card: undefined,
          }}
        />
      </StoryProviders>
    );
  },
};
