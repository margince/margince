// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import type { HomeDealRow } from "../../lib/homedeals";
import { dealRow } from "../../testing/home.fixtures";
import {
  installFetchStub,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { BoardHomeRow } from "./dealboard.homerow";

// A pipeline card's line from Home: the state, Home's sentence, where it came
// from, the labelled due time and the main action. A deal Home leaves alone
// carries its state and sentence only.

const meta: Meta = {
  title: "Records/Deals/Pipeline card recommendation",
  parameters: { layout: "padded" },
  // The action reads the session for the seat's grants.
  beforeEach: () => {
    installFetchStub({ "GET /me": meRoute({ activity: ["read", "create"] }) });
  },
  decorators: [
    (Story) => (
      <StoryProviders>
        <div style={{ maxInlineSize: 280 }}>
          <Story />
        </div>
      </StoryProviders>
    ),
  ],
};
export default meta;
type Story = StoryObj;

const permitted = {
  permitted: true,
  verdict: "allowed",
  consent_recorded: true,
} as const;

const askedForACall: HomeDealRow = dealRow("d1", "act_now", {
  name: "Fleet retrofit",
  sentence: {
    text: "Mira Keller asked for a call before 11:00.",
    made_by: "rule",
    made_at: "2026-12-11T06:00:00Z",
  },
  source: {
    kind: "request",
    party: { id: "c1", name: "Mira Keller" },
    at: "2026-12-11T06:40:00Z",
  },
  due: { at: "2026-12-11T10:00:00Z", has_time: true, owner: "buyer" },
  action: { kind: "call", label: { verb: "call", object: "Mira Keller" } },
  contact: {
    id: "c1",
    name: "Mira Keller",
    has_phone: true,
    has_email: true,
    call: permitted,
    email: permitted,
    missing: [],
  },
});

const waiting: HomeDealRow = dealRow("d2", "waiting", {
  name: "Harbour crane",
  sentence: {
    text: "The buyer asked to wait until the January budget round.",
    made_by: "model",
    made_at: "2026-12-11T06:00:00Z",
  },
  due: { at: "2027-01-12T09:00:00Z", has_time: false, owner: "buyer" },
});

export const ActNowWithCall: Story = {
  render: () => <BoardHomeRow row={askedForACall} />,
};

/** A sentence of the night's review, long enough to wrap under the bubble's mark. */
export const LongSentence: Story = {
  render: () => (
    <BoardHomeRow
      row={{
        ...askedForACall,
        sentence: {
          ...askedForACall.sentence,
          text: "Mira needs the revised terms before the board meets on Thursday.",
          made_by: "model",
        },
      }}
    />
  ),
};

/** The buyer's own words, from the mail the row cites: plain, in quotation marks. */
export const QuotesTheBuyer: Story = {
  render: () => (
    <BoardHomeRow
      row={{
        ...waiting,
        sentence: { ...waiting.sentence, made_by: "rule" },
        source: {
          kind: "exchange",
          activity_kind: "email",
          email_excerpt: "We come back to this after the January budget round.",
        },
      }}
    />
  ),
};

/** An absence is the record's, not Margince's: plain text, no bubble. */
export const NothingRecorded: Story = {
  render: () => (
    <BoardHomeRow
      row={dealRow("d3", "waiting", {
        sentence: {
          text: "No next step recorded.",
          made_by: "rule",
          made_at: "2026-12-11T06:00:00Z",
          states_absence: true,
        },
        source: { kind: "none" },
      })}
    />
  ),
};

export const WaitingWithoutAction: Story = {
  render: () => <BoardHomeRow row={waiting} />,
};

/** State, source and due time each take a line; a dot stands only inside the source. */
export const AssignedTask: Story = {
  render: () => (
    <BoardHomeRow
      row={dealRow("d4", "act_now", {
        source: {
          kind: "task",
          activity_kind: "task",
          task_title: "Send revised proposal with volume pricing",
          task_assignee: "Demo Admin",
          at: "2026-12-10T04:16:00Z",
        },
        due: { at: "2026-12-11T10:00:00Z", has_time: false, owner: "seller" },
      })}
    />
  ),
};

export const ActNowWithCallDark: Story = {
  ...ActNowWithCall,
  globals: { theme: "dark" },
};
