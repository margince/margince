// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { dealRow, leadRow } from "../../testing/home.fixtures";
import { StoryProviders, stubWithSession } from "../../testing/story-utils";
import { HomeOutcome } from "./home.outcome";
import { type FormKind, OutcomeForm } from "./home.outcome.forms";
import { CloseAsk, OutcomeReceipt } from "./home.outcome.receipt";
import { dealTarget, leadTarget } from "./home.outcome.write";
import "./home.css";
import "./home.drawer.css";

// The outcome panel of a call row, its inputs, the proposal to close a deal as
// lost and the day's receipts. The panel's writes go to the story's own client.
// The seat may update the deal it logs a call on; the outcome log is kept per seat.
const meta: Meta = {
  title: "Shell/Home/Outcome",
  parameters: { layout: "padded" },
  decorators: [
    (Story) => {
      stubWithSession({}, { deal: ["read", "update"] });
      return (
        <StoryProviders>
          <div className="home-focus" style={{ maxInlineSize: 520 }}>
            <Story />
          </div>
        </StoryProviders>
      );
    },
  ],
};
export default meta;

type Story = StoryObj;

const deal = dealRow("a", "act_now", { name: "Kessler lenses" });
const none = {
  companyId: "co-a",
  contactId: "c1",
  item: { kind: "deal" as const, id: "a" },
  pending: false,
  error: null,
  onSend: () => {},
  onCancel: () => {},
};

export const Panel: Story = {
  render: () => <HomeOutcome target={dealTarget(deal)} />,
};

const lead = leadRow("l1", { name: "Pat Prospect", action: { kind: "call" } });

export const LeadPanel: Story = {
  render: () => <HomeOutcome target={leadTarget(lead)} />,
};

export const LeadMeetingBooked: Story = {
  render: () => (
    <OutcomeForm
      kind="meeting_booked"
      {...none}
      item={{ kind: "lead", id: "l1" }}
    />
  ),
};

const form = (kind: FormKind): Story => ({
  render: () => <OutcomeForm kind={kind} {...none} />,
});

export const CallBackLater = form("call_back_later");
export const MeetingBooked = form("meeting_booked");
export const FollowUpSet = form("follow_up_set");
export const WrongContact = form("wrong_contact");
export const NotInterested = form("not_interested");

export const FormFailed: Story = {
  render: () => (
    <OutcomeForm kind="call_back_later" {...none} error={new Error("down")} />
  ),
};

export const CloseProposal: Story = {
  render: () => (
    <CloseAsk
      name="Kessler lenses"
      reason="Went with another supplier"
      pending={false}
      error={null}
      onClose={() => {}}
      onKeep={() => {}}
    />
  ),
};

const logged = {
  call_id: "call-1",
  item_kind: "deal",
  item_id: "a",
  item_name: "Kessler lenses",
  outcome: "no_answer",
  at: "2026-12-14T09:12:00Z",
  attempts: 2,
  next_at: "2026-12-14T14:00:00Z",
  next_has_time: true,
} as const;

export const LoggedToday: Story = {
  render: () => <OutcomeReceipt entry={logged} full />,
};

export const OpenedDeal: Story = {
  render: () => (
    <OutcomeReceipt
      entry={{
        ...logged,
        item_kind: "lead",
        item_name: "Pat Prospect",
        outcome: "meeting_booked",
        opened_deal_id: "d1",
      }}
    />
  ),
};

export const ThirdTryProposesEmail: Story = {
  render: () => (
    <OutcomeReceipt
      entry={{ ...logged, attempts: 3, propose_email: true }}
      full
    />
  ),
};

export const WindowCannotBeMet: Story = {
  render: () => (
    <OutcomeReceipt entry={{ ...logged, window_missed: true }} full />
  ),
};
