// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, screen } from "storybook/test";
import { leadRow } from "../../testing/home.fixtures";
import {
  callMessengersRoute,
  installFetchStub,
  meRoute,
  refuseUnrouted,
  StoryProviders,
} from "../../testing/story-utils";
import { LeadFocus } from "./home.leadfocus";
import type { QueueEntry } from "./home.queue";
import type { HomeLeadRow } from "./homeleadrow";
import "./home.css";
import "./home.drawer.css";

// A lead in the Worklist drawer's focus panel. It shows what the lead asked for,
// when the first reply is owed, and its call or next step.

const soon = new Date(Date.now() + 42 * 60_000).toISOString();
const late = new Date(Date.now() - 61 * 60_000).toISOString();

function Focus({ lead }: Readonly<{ lead: HomeLeadRow }>) {
  installFetchStub(
    {
      "GET /me": meRoute({ lead: ["read", "update"] }),
      "GET /installation/settings": callMessengersRoute(),
    },
    refuseUnrouted,
  );
  const entry: Extract<QueueEntry, { kind: "lead" }> = {
    key: `lead:${lead.id}`,
    kind: "lead",
    lead,
  };
  return (
    <StoryProviders>
      <section className="home-focus">
        <LeadFocus entry={entry} onDial={() => {}} />
      </section>
    </StoryProviders>
  );
}

const meta: Meta = {
  title: "Shell/Home/Lead focus",
  parameters: { layout: "padded" },
};
export default meta;
type Story = StoryObj;

/** A lead the reader owns and should call: the number is a link that dials. */
export const ACallToMake: Story = {
  render: () => (
    <Focus
      lead={leadRow("018f3a1b-0000-7000-8000-0000000011a1", {
        name: "Priya Nair",
        company: "Nair Freight",
        score: 62,
        reply: { sla_deadline_at: soon, state: "at_risk" },
        channels: { email: false, call: true, phone: "+49 151 5550 0198" },
        action: { kind: "call" },
      })}
    />
  ),
  play: async () => {
    // state: the call is the main action, with the number beside it
    await expect(
      await screen.findByRole("link", { name: /Call Priya Nair/ }),
    ).toBeVisible();
  },
};

export const ACallToMakeDark: Story = {
  ...ACallToMake,
  globals: { theme: "dark" },
};

/**
 * A lead nobody owns whose first reply is late. It is taken before it is
 * called, so the panel shows the take, not the number as a link.
 */
export const UnassignedAndLate: Story = {
  render: () => (
    <Focus
      lead={leadRow("018f3a1b-0000-7000-8000-0000000011a2", {
        name: "Jonas Keller",
        company: "Keller Logistik",
        unassigned: true,
        new_since_brief: true,
        score: 86,
        reply: { sla_deadline_at: late, state: "breached" },
        channels: { email: true, call: true, phone: "+49 151 5550 0144" },
        action: { kind: "call" },
      })}
    />
  ),
};

/** A lead whose next step is a mail. */
export const AMailToWrite: Story = {
  render: () => (
    <Focus
      lead={leadRow("018f3a1b-0000-7000-8000-0000000011a3", {
        name: "Mei Lin",
        company: "Lin Retail",
        score: 44,
        reply: { sla_deadline_at: soon, state: "within_target" },
      })}
    />
  ),
};

export const AutomaticReply: Story = {
  render: () => (
    <Focus
      lead={leadRow("a", {
        assessment_status: "automatic_reply",
        assessment_reason:
          "The buyer is away until Monday. There is no personal reply yet.",
        state: "attempt_due",
        reply: undefined,
        action: { kind: "open_lead" },
      })}
    />
  ),
};
