// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import type { components } from "../../api/schema";
import { Panel } from "../../design-system/panel";
import {
  emptyListAnswer,
  StoryProviders,
  stubWithSession,
} from "../../testing/story-utils";
import { WorklistRow } from "./worklist.row";
import "./worklist.css";

// What a row says about itself UNDER its title — whose row it is and which
// side wrote last, then when, worth, why and cost. Every frame goes through
// `WorklistRow`, because the captions are the row's own account of itself and
// a frame that drew them alone would be a picture of a part nobody ships.
//
// What to check in each frame:
//   · the contact is linked in the facts line only where the title does not
//     already name them;
//   · "Last from / Last to this contact" stand on a line of their own, the dates
//     in the reading ink, "Never" where a side never wrote;
//   · a row whose moments the server withheld draws no line at all;
//   · a row about an account draws the account's pair, naming the company.

type WorklistItem = components["schemas"]["WorklistItem"];

const SONYA = "01a05500-0000-7000-8000-000000000009";
const DEAL = "01a05500-0000-7000-8000-0000000000da";
const ACCOUNT = "01a05500-0000-7000-8000-0000000000c0";

/** A thread filed under a deal, from a contact the server named beside it. */
function dealFiledThread(): WorklistItem {
  return {
    occurred_precision: "instant",
    id: "waiting-1",
    source: "customer_waiting",
    category: "customer_waiting",
    band: "now",
    level: 1,
    consequence: "buyer_waits",
    title: "Re: pricing for the retrofit",
    because: [
      { kind: "buyer_wrote_last" },
      { kind: "waiting_days", value: { kind: "days", days: 13 } },
    ],
    subject: { type: "deal", id: DEAL, label: "Turbinenbau retrofit" },
    contact: {
      id: SONYA,
      label: "Sonya Beck",
      touch: {
        last_inbound_at: "2026-09-03T16:46:00Z",
        last_outbound_at: null,
      },
    },
    actions: ["open"],
    dispositions: ["snooze", "not_mine"],
  } as WorklistItem;
}

/** Nothing this row's frames press reaches a real API. */
function stubRow() {
  globalThis.fetch = (async (input: RequestInfo | URL): Promise<Response> =>
    emptyListAnswer(input)) as typeof fetch;
}

const meta: Meta<typeof WorklistRow> = {
  title: "Records/Worklist/Row captions",
  component: WorklistRow,
  parameters: { layout: "padded" },
  decorators: [
    (Story) => (
      <StoryProviders>
        <Panel title="Today">
          <ol className="worklist-list">
            <li>
              <Story />
            </li>
          </ol>
        </Panel>
      </StoryProviders>
    ),
  ],
};
export default meta;

type Story = StoryObj<typeof WorklistRow>;

// The sender named beside the deal the thread is filed under, and the silence
// in both directions: she wrote, nobody here has.
export const WhoseRowAndWhoWroteLast: Story = {
  args: { item: dealFiledThread(), position: 1, owner: "" },
  render: (args) => {
    stubRow();
    return <WorklistRow {...args} />;
  },
};

// The reader may see the contact and not the activity: the name stands, and
// no date is claimed either way.
export const MomentsWithheld: Story = {
  args: {
    item: {
      ...dealFiledThread(),
      contact: { id: SONYA, label: "Sonya Beck" },
    },
    position: 1,
    owner: "",
  },
  render: (args) => {
    stubRow();
    return <WorklistRow {...args} />;
  },
};

// A row about an account says which side wrote last, in terms that name the
// company: they wrote in March, nobody here has since.
export const AccountWhoWroteLast: Story = {
  args: {
    item: {
      occurred_precision: "instant",
      id: "task-renewal",
      source: "task",
      category: "tasks",
      level: 2,
      consequence: "task_slips",
      title: "Send the renewal terms",
      because: [],
      subject: { type: "company", id: ACCOUNT, label: "Turbinenbau GmbH" },
      company: {
        id: ACCOUNT,
        touch: {
          last_inbound_at: "2026-03-12T10:05:00Z",
          last_outbound_at: null,
        },
      },
      actions: ["complete", "open"],
    },
    position: 1,
    owner: "",
  },
  render: (args) => {
    stubRow();
    return <WorklistRow {...args} />;
  },
};

export const SupplierRequest: Story = {
  ...WhoseRowAndWhoWroteLast,
  args: {
    item: {
      ...dealFiledThread(),
      subject: { type: "company", id: ACCOUNT, label: "Example supplier" },
      title: "Please confirm the delivery schedule",
      band: "review",
      level: 6,
      consequence: "none",
      because: [{ kind: "non_buyer_request" }],
    },
    position: 1,
    owner: "",
  },
};
export const SupplierRequestDark: Story = {
  ...SupplierRequest,
  globals: { theme: "dark" },
};

export const SharedDeliverable: Story = {
  args: {
    item: {
      occurred_precision: "instant",
      id: "recording-task",
      source: "task",
      category: "tasks",
      level: 2,
      title: "Send the recording",
      consequence: "task_slips",
      because: [],
      actions: ["open"],
      promise_recipients: [
        {
          claim_id: "claim-ines",
          contact_id: "ines",
          display_name: "Ines Huber",
          status: "done",
        },
        {
          claim_id: "claim-morgan",
          contact_id: "morgan",
          display_name: "Morgan Recipient",
          status: "open",
        },
      ],
    },
    position: 1,
    owner: "",
  },
  render: (args) => {
    stubRow();
    return <WorklistRow {...args} />;
  },
};
export const CompactSharedDeliverable: Story = {
  ...SharedDeliverable,
  args: { item: SharedDeliverable.args?.item, owner: "", density: "compact" },
};

export const RecipientsAtAKnownCompany: Story = {
  render: (args) => {
    stubWithSession({}, { contact: ["create", "read"], lead: ["create"] });
    return <WorklistRow {...args} />;
  },
  args: {
    position: 1,
    owner: "",
    item: {
      id: "new-recipients",
      source: "recipient_suggestion",
      category: "decisions",
      level: 3,
      consequence: "none",
      occurred_precision: "instant",
      title: "Turbinenbau recipients",
      actions: ["decide"],
      dispositions: ["handled", "snooze"],
      because: [],
      source_record: { type: "activity", id: "mail-one" },
      conversation_suggestions: [
        {
          address: "greta@turbinenbau.example",
          display_name: "Greta Weber",
          activity_id: "mail-one",
        },
      ],
    },
  },
};
