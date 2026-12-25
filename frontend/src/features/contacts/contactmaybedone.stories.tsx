// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, userEvent, within } from "storybook/test";
import type { components } from "../../api/schema";
import { en } from "../../i18n/en";
import {
  installFetchStub,
  meRoute,
  permissionDenied,
  StoryProviders,
} from "../../testing/story-utils";
import { MayBeDoneVerbs, MomentDoneVerb } from "./contactmaybedone";
import "../../components/company360.css";
import "../../components/record360.css";

type Moment = components["schemas"]["ContactMoment"];

const view: components["schemas"]["Contact360"] = {
  as_of: "2026-09-15T09:00:00Z",
  contact: {
    id: "contact-1",
    full_name: "Dana Buyer",
    source: "manual",
    captured_by: "human:u-1",
    created_at: "2026-08-01T09:00:00Z",
    updated_at: "2026-08-01T09:00:00Z",
  },
  sections_omitted: [],
};

const question: components["schemas"]["ContactMomentMayBeDone"] = {
  promise_type: "claim",
  promise_id: "c-3",
  email_activity_id: "e-1",
  wrote_at: "2026-09-13T09:00:00Z",
};

const moment: Moment = {
  claim_key: "moment:may_be_done:c-3",
  evidence_fingerprint: "fp-1",
  rule: "open_promise",
  headline: "This may be done: an email went to them on 2026-09-13",
  why_now: "You owe Dana Buyer the listing details.",
  confidence: "medium",
  evidence: [],
  recommended_action: {
    kind: "complete_task",
    label: "Done",
    state: "available",
  },
  may_be_done: question,
};

function Verbs({ shown = moment }: Readonly<{ shown?: Moment }>) {
  installFetchStub({
    "GET /me": meRoute({ activity: ["read", "update"] }),
    "POST /contacts/contact-1/moment/dismiss": permissionDenied,
  });
  return (
    <StoryProviders>
      <span className="today-actions">
        <MayBeDoneVerbs moment={shown} question={question} view={view} />
      </span>
    </StoryProviders>
  );
}

const meta: Meta<typeof MayBeDoneVerbs> = {
  title: "Records/Contact 360/May be done",
  component: MayBeDoneVerbs,
  parameters: { layout: "padded" },
};
export default meta;
type Story = StoryObj<typeof MayBeDoneVerbs>;

export const Ready: Story = { render: () => <Verbs /> };

export const Blocked: Story = {
  render: () => (
    <Verbs
      shown={{
        ...moment,
        recommended_action: {
          ...moment.recommended_action,
          state: "blocked",
          blocked_reason: "Only the task's owner can complete it.",
        },
      }}
    />
  ),
};

export const NotYetRefused: Story = {
  render: () => <Verbs />,
  play: async ({ canvasElement }) => {
    // state: the error is drawn only after a refused press
    const canvas = within(canvasElement);
    await userEvent.click(
      await canvas.findByRole("button", {
        name: en["contact.mayBeDone.notYet"],
      }),
    );
    await expect(await canvas.findByRole("alert")).toHaveTextContent(
      en["common.permissionDenied"],
    );
  },
};

export const MarkDone: Story = {
  render: () => (
    <StoryProviders>
      <span className="today-actions">
        <MomentDoneVerb done={{ activity_id: "a-1" }} contactId="contact-1" />
      </span>
    </StoryProviders>
  ),
};
