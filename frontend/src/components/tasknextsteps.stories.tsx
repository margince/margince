// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, waitFor, within } from "storybook/test";
import type { components } from "../api/schema";
import { en } from "../i18n/en";
import { WriteToProvider } from "../lib/writeto";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../testing/story-utils";
import { TaskNextSteps } from "./tasknextsteps";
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
    "GET /me": meRoute({ activity: ["read"] }),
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

const offers = (name: string) => async () => {
  await within(document.body).findByRole("link", { name });
};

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
  play: async () => {
    // state: the email link and the number draw only once the task's call has loaded
    await offers(en["record.verb.email"])();
    await within(document.body).findByRole("button", {
      name: en["task.next.copyNumber"],
    });
  },
};

/** A reply to a call answers by phone: the number and a filled Call. */
export const ReplyByCall: Story = {
  render: () => <Steps task={CALL} />,
  play: async () => {
    // state: the number draws only once the call being answered has loaded
    await within(document.body).findByRole("button", {
      name: en["task.next.copyNumber"],
    });
  },
};

export const Meet: Story = {
  render: () => (
    <Steps
      task={{ ...CALL, subject: "Book the site visit", task_type: "meet" }}
    />
  ),
  play: async () => {
    // state: the booking link draws only once the contact has loaded
    await offers(en["scheduling.bookContact"])();
  },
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
  play: async () => {
    // state: the lead link draws only once the task's records have loaded
    await offers(en["task.next.reviewLead"])();
  },
};

export const NoAddress: Story = {
  render: () => (
    <Steps
      contact={{ primary_email: null }}
      task={{ ...TASK, email_target: { ...TARGET, refusal: "no_address" } }}
    />
  ),
  play: async () => {
    // state: the refusal notice draws only once the contact has loaded
    await within(document.body).findByText(en["task.next.noAddress"]);
  },
};

export const ArchivedContact: Story = {
  render: () => (
    <Steps
      contact={{ archived_at: "2026-09-01T00:00:00Z" }}
      task={{ ...TASK, email_target: { ...TARGET, refusal: "archived" } }}
    />
  ),
  play: async () => {
    // state: the contact link draws only once the archived contact has loaded
    await offers(en["task.next.openContact"])();
  },
};

export const OnALead: Story = {
  render: () => <Steps task={ON_LEAD} composer />,
  play: async () => {
    // state: the draft button draws only once the session has loaded
    await within(document.body).findByRole("button", {
      name: en["task.next.draftEmail"],
    });
  },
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
  play: async () => {
    // state: the closed-lead notice draws only once the lead has loaded
    await within(document.body).findByText(en["lead.terminalReadOnly"]);
  },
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
