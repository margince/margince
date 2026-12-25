// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import {
  emptyListAnswer,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { ItemDetailModal } from "./taskdetailmodal";
import { row } from "./worklist.fixtures";
import "./worklist.css";

// A row's details, one story for each shape of row: the record, why now, the
// verbs side by side and the facts. A fold holds only what these leave out.

const ANA = {
  id: "c1",
  label: "Ana Kessler",
  employer: { company_id: "co1", company_name: "Kessler Maschinenbau" },
  touch: {
    last_inbound_at: "2026-08-30T18:20:00Z",
    last_outbound_at: "2026-08-27T09:00:00Z",
  },
};

const MESSAGE = {
  id: "mail",
  kind: "email",
  subject: "Question about the offer",
  body: "Is the discount from last week still open? We decide on Friday.",
  version: 1,
  occurred_at: "2026-08-30T18:20:00Z",
  occurred_precision: "instant",
  content_state: "available",
  links: [],
  source: "capture",
  is_done: false,
};

const ANSWERS: Readonly<Record<string, () => Response>> = {
  "/contacts/c1/360": () =>
    jsonResponse({
      contact: {
        id: "c1",
        full_name: "Ana Kessler",
        title: "Head of Purchasing",
      },
      last_inbound_at: ANA.touch.last_inbound_at,
      last_outbound_at: ANA.touch.last_outbound_at,
    }),
  "/deals/d1": () =>
    jsonResponse({
      id: "d1",
      name: "Pilot rollout",
      amount_minor: 5_080_000,
      currency: "EUR",
      pipeline_id: "p1",
      stage_id: "s1",
      expected_close_date: "2027-02-19",
      last_activity_at: "2026-09-29T09:00:00Z",
    }),
  "/pipelines": () =>
    jsonResponse({
      data: [{ id: "p1", stages: [{ id: "s1", name: "Qualified" }] }],
    }),
  "/activities/mail": () => jsonResponse(MESSAGE),
  "/activities/mail/email-presentation": () => jsonResponse({}, 404),
  "/approvals/a1": () =>
    jsonResponse({
      id: "a1",
      kind: "send_email",
      status: "pending",
      summary: "Send the follow-up to Ana Kessler",
      proposed_change: {
        subject: "Pilot rollout: next step",
        body: "Hello Ana, shall we fix the start date this week?",
      },
      proposed_by: "agent:runtime",
      created_at: "2026-12-20T09:00:00Z",
    }),
};

function answers() {
  const me = meRoute({
    activity: ["read", "update"],
    contact: ["read", "update"],
    deal: ["read", "update"],
    company: ["read", "update"],
  });
  globalThis.fetch = (async (input: RequestInfo | URL): Promise<Response> => {
    const url = String(input instanceof Request ? input.url : input);
    const path = new URL(url, "https://storybook.local").pathname.replace(
      "/v1/",
      "/",
    );
    if (path === "/me") return me();
    return ANSWERS[path]?.() ?? emptyListAnswer(input);
  }) as typeof fetch;
}

const meta: Meta<typeof ItemDetailModal> = {
  title: "Records/Worklist/Details",
  component: ItemDetailModal,
  parameters: { layout: "fullscreen" },
  args: { onClose: () => {} },
  decorators: [
    (Story) => {
      answers();
      return (
        <StoryProviders>
          <Story />
        </StoryProviders>
      );
    },
  ],
};
export default meta;
type Story = StoryObj<typeof ItemDetailModal>;

const phone = {
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
} satisfies Partial<Story>;

/** A deal that has gone quiet: the silence and its reasons in one line, each figure once. */
export const ADeal: Story = {
  args: {
    item: row({
      id: "deal-1",
      source: "deal_at_risk",
      category: "deals_at_risk",
      level: 3,
      consequence: "deal_drifts",
      subject: { type: "deal", id: "d1", label: "Pilot rollout" },
      deal_company: { id: "co1", name: "Kessler Maschinenbau" },
      deal: {
        amount_minor: 5_080_000,
        currency: "EUR",
        expected_close_date: "2027-02-19",
        quiet_days: 87,
      },
      because: [
        { kind: "no_champion" },
        { kind: "quiet_days", value: { kind: "days", days: 87 } },
      ],
      actions: ["open"],
      dispositions: ["handled", "snooze"],
    }),
  },
};
export const ADealPhone: Story = { ...ADeal, ...phone };
export const ADealDark: Story = { ...ADeal, globals: { theme: "dark" } };

/** A quiet contact. */
export const AContact: Story = {
  args: {
    item: row({
      id: "c1",
      source: "relationship_decay",
      category: "relationships",
      consequence: "none",
      occurred_at: ANA.touch.last_inbound_at,
      because: [{ kind: "quiet_days", value: { kind: "days", days: 116 } }],
      actions: ["dismiss"],
      subject: { type: "contact", id: "c1", label: "Ana Kessler" },
      contact: ANA,
    }),
  },
};

/** A mail that waits for us, opened from its row's Details. */
export const AMail: Story = {
  args: {
    item: row({
      id: "mail",
      source: "customer_waiting",
      category: "customer_waiting",
      level: 1,
      consequence: "buyer_waits",
      title: "Question about the offer",
      occurred_at: MESSAGE.occurred_at,
      because: [
        { kind: "buyer_wrote_last" },
        { kind: "waiting_days", value: { kind: "days", days: 116 } },
      ],
      actions: ["open", "reply"],
      dispositions: ["handled", "snooze"],
      subject: { type: "deal", id: "d1", label: "Pilot rollout" },
      contact: ANA,
      email_summary: {
        activity_id: "mail",
        occurred_at: MESSAGE.occurred_at,
        occurred_precision: "instant",
        version: 1,
        subject: MESSAGE.subject,
        preview: "Is the discount from last week still open?",
        counterparty: "Ana Kessler",
        counterparty_contact_id: "c1",
        direction: "inbound",
        display_status: "team",
        move: "needs_reply",
        attachment_count: 0,
      },
    }),
  },
};
export const AMailPhone: Story = { ...AMail, ...phone };

/** A decision, answered by its own card. */
export const AnApproval: Story = {
  args: {
    item: row({
      id: "a1",
      source: "approval",
      category: "decisions",
      consequence: "work_blocked",
      title: "Send the follow-up to Ana Kessler",
      actions: ["decide"],
      subject: { type: "contact", id: "c1", label: "Ana Kessler" },
    }),
  },
};

/** Whether a domain is a company of ours. */
export const ADomainQuestion: Story = {
  args: {
    item: row({
      id: "kessler.example",
      source: "domain_question",
      category: "decisions",
      consequence: "data_drifts",
      title: "kessler.example",
      detail: "12 messages from 3 contacts use this domain.",
      actions: ["keep", "keep_as_vendor", "discard"],
    }),
  },
};

/** Something that stopped: the fault as plain text, and the page that fixes it. */
export const AFault: Story = {
  args: {
    item: row({
      id: "run-1",
      source: "automation_run",
      category: "system",
      consequence: "you_believe_it_happened",
      occurred_at: "2026-12-22T06:00:00Z",
      title: "Welcome sequence",
      cause_label: "Welcome sequence",
      detail: "The mailbox it sends from is disconnected.",
      because: [{ kind: "repeated_failure" }],
      actions: ["retry"],
    }),
  },
};

/** What the morning brief asks of a deal. */
export const ABriefItem: Story = {
  args: {
    item: row({
      id: "brief-1",
      source: "brief_item",
      category: "deals_at_risk",
      consequence: "deal_drifts",
      title: "Agree the delivery plan",
      detail: "Ana asked for the delivery plan twice and nobody has answered.",
      because: [{ kind: "no_next_step" }],
      actions: ["act", "set_aside", "dismiss"],
      subject: { type: "deal", id: "d1", label: "Pilot rollout" },
      deal_company: { id: "co1", name: "Kessler Maschinenbau" },
    }),
  },
};
