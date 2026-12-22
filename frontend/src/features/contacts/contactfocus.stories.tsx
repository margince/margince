// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, within } from "storybook/test";
import type { components } from "../../api/schema";
import { Button } from "../../design-system/atoms";
import type { FocusStep } from "../../design-system/focuscard";
import { en } from "../../i18n/en";
import { expectFocusStepHoldsItsText } from "../../testing/focusstepchecks";
import {
  installFetchStub,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { ContactFocusCard } from "./contactfocus";
import { meetingPrepMoment, populated } from "./contactpage.fixtures";
import "./contact360.css";

// The contact's Focus card: the moment's word with its reason, the step with
// its verbs, the newest thing said, and the four signals.

type Contact360 = components["schemas"]["Contact360"];

const meta = {
  title: "Records/Contact 360/Focus card",
  parameters: { layout: "padded" },
} satisfies Meta;
export default meta;

type Story = StoryObj<typeof meta>;

function render(
  view: Contact360,
  extra: Readonly<{ draft?: FocusStep; statement?: string }> = {},
) {
  return () => {
    installFetchStub({
      "GET /me": meRoute({ activity: ["read", "create"] }),
    });
    return (
      <StoryProviders>
        <ContactFocusCard
          view={view}
          onAction={() => undefined}
          onOpenTab={() => undefined}
          onAddTask={() => undefined}
          {...extra}
        />
      </StoryProviders>
    );
  };
}

// They wrote back after a long silence, on a weak relationship. The word is
// good news but never reads green, and the reply shows as owed.
const reEngaged: Contact360 = {
  ...populated,
  relationship_direction: "inbound_only",
  strength: {
    score: 18,
    bucket: "weak",
    factors: { recency: 0, frequency: 0, reciprocity: 0, direction: 0 },
    inbound_90d: 1,
    outbound_90d: 0,
  },
  moment: {
    ...meetingPrepMoment,
    rule: "re_engaged",
    claim_key: "re_engaged:p-1",
    headline: "They wrote back; your last message was 106 days earlier",
    why_now: "Their latest message has no later outgoing message recorded.",
    recommended_action: {
      kind: "draft_reply",
      label: "Draft a reply",
      state: "available",
      destination: { surface: "composer", prefill: { intent: "reply" } },
    },
    secondary_actions: [],
  },
};

export const ReEngagedOnAWeakRelationship: Story = {
  render: render(reEngaged),
  play: async ({ canvasElement }) => {
    // state: the step and its verbs wait on the stubbed reads behind the card
    const canvas = within(canvasElement);
    const status = await canvas.findByRole("heading", { level: 2 });
    await expect(status.textContent).toContain(
      en["contact.moment.rule.re_engaged"],
    );
    const owe = canvas
      .getByText(en["contact.focus.owe"])
      .closest(".focus-card-signal");
    await expect(owe?.textContent).toContain(
      en["contact.focus.replies_one"].replace("{count}", "1"),
    );
  },
};

// A meeting about to happen leads the step, with its verbs.
export const MeetingPrep: Story = {
  render: render({ ...populated, moment: meetingPrepMoment }),
};

// Nothing asked and no task: the slot says no follow-up task is recorded and
// offers to add one.
export const NothingNext: Story = {
  render: render({
    ...populated,
    moment: { ...meetingPrepMoment, rule: "nothing_needed" },
  }),
};

// A draft the reader saved waits on the contact: it takes the step slot from
// an ordinary move, and the move waits behind "+1 more".
export const DraftWaiting: Story = {
  render: render(
    { ...populated, moment: { ...meetingPrepMoment, rule: "gone_quiet" } },
    {
      draft: {
        key: "draft",
        kind: "draft",
        title: en["compose.waitingDraftTitle"],
        writtenBy: "typed",
        sub: "The unsent email “Retrofit timeline” was saved from the composer.",
        action: (
          <Button variant="primary">{en["compose.waitingDraftOpen"]}</Button>
        ),
      },
    },
  ),
};

// A reader who may only view the contact reads why, in place of every verb.
export const ReadOnlySeat: Story = {
  render: render(reEngaged, {
    statement: "You cannot edit this contact. Ask the owner to hand it over.",
  }),
  play: async ({ canvasElement }) => {
    // state: the refusal waits on the stubbed reads behind the card
    const canvas = within(canvasElement);
    await canvas.findByText(/You cannot edit this contact/);
    await expect(
      canvas.queryByRole("button", { name: "Draft a reply" }),
    ).toBeNull();
  },
};

// The step's words and verbs stay inside the card on a phone.
export const ReEngagedPhone: Story = {
  render: render(reEngaged),
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
  play: ({ canvasElement }) => {
    // browser: layout, the step's words and verbs stay inside the card on a phone
    return expectFocusStepHoldsItsText(canvasElement, "They wrote back");
  },
};
