// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, waitFor, within } from "storybook/test";
import type { components } from "../api/schema";
import { Button } from "../design-system/atoms";
import { en } from "../i18n/en";
import { ChannelReplyProvider, type HostedComposer } from "../lib/channelreply";
import { WriteToProvider } from "../lib/writeto";
import { dealRow } from "../testing/home.fixtures";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../testing/story-utils";
import { DealAction } from "./homedealaction";
import { TaskNextSteps } from "./tasknextsteps";
import { ReviewConversation } from "./tasknextsteps.review";
import { EmailVerb } from "./tasknextsteps.verbs";

// Check: each type shows its one step. A call shows the number to copy and a
// filled Call; a mail task drafts, and a refused Email says why beside it.

const meta: Meta = {
  title: "Patterns/Task next steps",
  parameters: { layout: "padded" },
};
export default meta;

type Story = StoryObj;

const TASK: components["schemas"]["Activity"] = {
  occurred_precision: "instant",
  offers_email: false,
  id: "task-1",
  kind: "task",
  subject: "Send Alice the renewal terms",
  occurred_at: "2026-09-08T09:00:00Z",
  is_done: false,
  task_type: "reach_out",
  source_activity_id: "call-1",
  links: [{ entity_type: "contact", entity_id: "c-1" }],
  email_target: { entity_type: "contact", entity_id: "c-1" },
  source: "manual",
  captured_by: "human:u-1",
  created_at: "2026-09-08T09:00:00Z",
  updated_at: "2026-09-08T09:00:00Z",
};

const TARGET = { entity_type: "contact", entity_id: "c-1" } as const;

const ALICE = {
  id: "c-1",
  full_name: "Alice Brandt",
  primary_email: "alice@brandt.example",
  phones: [{ id: "ph-1", phone: "+491517654321", is_primary: true }],
  archived_at: null,
  attachable: true,
};

const ON_LEAD: components["schemas"]["Activity"] = {
  ...TASK,
  subject: "Email Lena about the pilot",
  source_activity_id: null,
  links: [{ entity_type: "lead", entity_id: "l-1" }],
  email_target: { entity_type: "lead", entity_id: "l-1" },
};

function Steps({
  task = TASK,
  contact = {},
  composer = false,
}: Readonly<{
  task?: components["schemas"]["Activity"];
  contact?: Record<string, unknown>;
  composer?: boolean;
}>) {
  installFetchStub({
    "GET /me": meRoute({
      activity: task.follow_up_move
        ? ["read", "create", "update"]
        : ["read", "create"],
    }),
    "GET /activities/task-1": () => jsonResponse(task),
    "GET /activities/call-1": () =>
      jsonResponse({
        id: "call-1",
        kind: "call",
        content_state: "available",
        occurred_at: "2026-09-08T08:00:00Z",
      }),
    "GET /contacts/c-1": () => jsonResponse({ ...ALICE, ...contact }),
  });
  return (
    <StoryProviders>
      <WriteToProvider writeTo={composer ? () => {} : null}>
        <TaskNextSteps task={task} className="form-actions" />
      </WriteToProvider>
    </StoryProviders>
  );
}

const CALL: components["schemas"]["Activity"] = {
  ...TASK,
  subject: "Call back Alice about the renewal",
  task_type: "reply",
  reply_channel: "call",
  email_target: undefined,
};

/** Email first and filled, then the number and an outlined Call. */
export const ReachOut: Story = {
  render: () => <Steps />,
};

/** A reply to a call answers by phone: the number and a filled Call. */
export const ReplyByCall: Story = {
  render: () => <Steps task={CALL} />,
};

export const Meet: Story = {
  render: () => (
    <Steps
      task={{ ...CALL, subject: "Book the site visit", task_type: "meet" }}
    />
  ),
};

export const Review: Story = {
  render: () => (
    <Steps
      task={{
        ...CALL,
        subject: "Check the new lead from Nordwind",
        task_type: "review",
        links: [{ entity_type: "lead", entity_id: "l-1" }],
      }}
    />
  ),
};

export const NoAddress: Story = {
  render: () => (
    <Steps
      contact={{ primary_email: null }}
      task={{ ...TASK, email_target: { ...TARGET, refusal: "no_address" } }}
    />
  ),
};

export const ArchivedContact: Story = {
  render: () => (
    <Steps
      contact={{ archived_at: "2026-09-01T00:00:00Z" }}
      task={{ ...TASK, email_target: { ...TARGET, refusal: "archived" } }}
    />
  ),
};

export const OnALead: Story = {
  render: () => <Steps task={ON_LEAD} composer />,
};

export const OnAClosedLead: Story = {
  render: () => (
    <Steps
      task={{
        ...ON_LEAD,
        email_target: {
          entity_type: "lead",
          entity_id: "l-1",
          refusal: "lead_closed",
        },
      }}
    />
  ),
};

const ALICE_CONTACT: components["schemas"]["Contact"] = {
  ...ALICE,
  phones: [],
  source: "manual",
  captured_by: "human:u-1",
  created_at: "2026-09-08T09:00:00Z",
  updated_at: "2026-09-08T09:00:00Z",
};

/** Email as a line of a menu (`bare`) beside the verb it is in a row. */
export const EmailAsMenuLine: Story = {
  render: () => (
    <StoryProviders>
      <div className="form-actions">
        <EmailVerb
          contact={ALICE_CONTACT}
          intent="Renewal"
          reasonId={undefined}
        />
        <EmailVerb
          contact={ALICE_CONTACT}
          intent="Renewal"
          reasonId={undefined}
          bare
        />
      </div>
    </StoryProviders>
  ),
  play: async () => {
    // state: both Email verbs draw only once the contact has loaded
    await waitFor(() =>
      expect(
        within(document.body).getAllByRole("link", {
          name: en["record.verb.email"],
        }),
      ).toHaveLength(2),
    );
  },
};

const OFFER: components["schemas"]["Activity"] = {
  ...TASK,
  subject: "Follow up on the renewal offer",
  version: 2,
  task_type: "review",
  source_system: "overnight-reconcile",
  source_activity_id: "offer-1",
  links: [{ entity_type: "deal", entity_id: "deal-1" }],
  email_target: undefined,
  follow_up_move: {
    action: "draft_reply",
    intent: "follow_up",
    direction: "outbound",
    task_id: TASK.id,
    task_version: 2,
    activity_id: "offer-1",
    basis: {
      kind: "email",
      scope: "deal",
      source_activity_id: "offer-1",
      source_at: TASK.occurred_at,
      source_precision: "instant",
      source_version: 1,
      evaluated_at: TASK.occurred_at,
      policy_version: "1",
    },
  },
};
const host: HostedComposer = {
  reply: ({ prepared }) => (
    <Button variant={prepared?.filled ? "ai" : "aiQuiet"}>
      {prepared?.label}
    </Button>
  ),
  compose: () => null,
  relink: () => null,
};
const renewal = dealRow("deal-1", "act_now", {
  name: "Renewal offer",
  action: {
    kind: "open_task",
    task_id: TASK.id,
    task_subject: OFFER.subject ?? undefined,
    label: { verb: "Follow up" },
    follow_up_move: OFFER.follow_up_move,
  },
});

export const ProposalFollowUp: Story = {
  render: () => (
    <ChannelReplyProvider composer={host}>
      <Steps task={OFFER} />
    </ChannelReplyProvider>
  ),
};

export const OnDealWithoutComposer: Story = {
  render: () => {
    installFetchStub({
      "GET /me": meRoute({ activity: ["read", "update"], deal: ["read"] }),
    });
    return (
      <StoryProviders>
        <DealAction row={renewal} onOpen={() => {}} onOpenTask={() => {}} />
      </StoryProviders>
    );
  },
};

export const ChangedConversation: Story = {
  render: () => {
    installFetchStub({
      "GET /me": meRoute({ activity: ["read", "update"], deal: ["read"] }),
    });
    return (
      <StoryProviders>
        <ReviewConversation
          dealId={renewal.id}
          subject={OFFER.subject}
          move={{
            action: "none",
            blocker: "no_longer_waiting",
            task_id: TASK.id,
          }}
          onOpenTask={() => {}}
        />
      </StoryProviders>
    );
  },
};
export const SeveralRecipients: Story = {
  render: () => (
    <Steps
      task={{
        ...OFFER,
        follow_up_move: {
          action: "none",
          task_id: TASK.id,
          task_version: 2,
          blocker: "ambiguous_recipient",
        },
      }}
    />
  ),
};
