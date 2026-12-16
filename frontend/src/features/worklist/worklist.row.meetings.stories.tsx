// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { Panel } from "../../design-system/panel";
import {
  installFetchStub,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { WorklistRow } from "./worklist.row";
import "./worklist.css";

// The meeting rows name their host against the reader's own session; unrouted,
// the stub's list-shaped answer reads as a malformed session.
const meta: Meta<typeof WorklistRow> = {
  title: "Records/Worklist/Meeting row",
  component: WorklistRow,
  parameters: { layout: "padded" },
  decorators: [
    (Story) => {
      installFetchStub({ "GET /me": meRoute({}, { roles: ["rep"] }) });
      return (
        <StoryProviders>
          <Panel title="What to do next">
            <ol className="worklist-list">
              <li>
                <Story />
              </li>
            </ol>
          </Panel>
        </StoryProviders>
      );
    },
  ],
};
export default meta;

type Story = StoryObj<typeof WorklistRow>;

const baseArgs = {
  position: 1,
  owner: "",
  selected: false,
  onSelect: () => undefined,
  onReview: () => undefined,
};

/**
 * A meeting that happened, and nobody has said how it went.
 *
 * The row has no `due_at`: the meeting already began, so a deadline would draw
 * an overdue mark. `occurred_at` carries when it started instead.
 */
export const AMeetingWithNoOutcomeRecorded: Story = {
  args: {
    ...baseArgs,
    item: {
      occurred_precision: "instant",
      id: "m2",
      source: "meeting_outcome",
      category: "meetings",
      level: 1,
      consequence: "data_drifts",
      title: "Quarterly review with Turbinenbau",
      occurred_at: "2026-09-02T09:00:00Z",
      because: [{ kind: "outcome_unrecorded" }],
      // The seat may answer it, so the row draws Held, Add notes and Cancel.
      actions: ["decide", "cancel"],
      subject: { type: "activity", id: "11111111-1111-7111-8111-111111111111" },
    },
  },
};

/**
 * A colleague's meeting the reader attended but may not change. It reminds them
 * that no outcome is recorded and says why they cannot record it.
 */
export const AMeetingTheReaderMayOnlyRead: Story = {
  args: {
    ...baseArgs,
    item: {
      ...AMeetingWithNoOutcomeRecorded.args?.item,
      occurred_precision: "instant",
      id: "m4",
      source: "meeting_outcome",
      category: "meetings",
      level: 1,
      consequence: "data_drifts",
      title: "Quarterly review with Turbinenbau",
      because: [{ kind: "outcome_unrecorded" }, { kind: "read_only" }],
      actions: [],
      dispositions: ["snooze"],
    },
  },
};

/**
 * The same row naming who the meeting was with, the account they work for and
 * who hosted it. A host whose name the reader may not resolve arrives with no
 * label and is not drawn.
 */
export const AMeetingNamingItsCustomerAndHost: Story = {
  args: {
    ...baseArgs,
    item: {
      occurred_precision: "instant",
      ...AMeetingWithNoOutcomeRecorded.args?.item,
      id: "m3",
      source: "meeting_outcome",
      category: "meetings",
      level: 1,
      consequence: "data_drifts",
      because: [{ kind: "outcome_unrecorded" }],
      actions: [],
      title: "Weekly sync",
      contact: {
        id: "22222222-2222-7222-8222-222222222222",
        label: "Sonya Beck",
        employer: {
          company_id: "33333333-3333-7333-8333-333333333333",
          company_name: "Turbinenbau GmbH",
        },
      },
      host: {
        kind: "user",
        id: "44444444-4444-7444-8444-444444444444",
        label: "Lena Fischer",
      },
    },
  },
};
