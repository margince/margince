import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, screen, waitFor, within } from "storybook/test";
import type { components } from "../../api/schema";
import { en } from "../../i18n/en";
import {
  installFetchStub,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { expectTextFits, UNBROKEN_SUBJECT } from "../../testing/unbrokentext";
import { ContactFocusCard } from "./contactfocus";

const view: components["schemas"]["Contact360"] = {
  as_of: "2026-08-13T09:00:00Z",
  contact: {
    id: "contact-1",
    full_name: "Dana Buyer",
    source: "referral",
    captured_by: "human:u-1",
    created_at: "2026-08-01T09:00:00Z",
    updated_at: "2026-08-01T09:00:00Z",
  },
  sections_omitted: [],
  privacy_notice_duties: [
    {
      id: "case-1",
      rule: "art14",
      due_at: "2026-08-12T09:00:00Z",
      blocked: false,
    },
  ],
};
type Moment = components["schemas"]["ContactMoment"];

// The step slot of the contact's Focus card, as the moment the server picked
// fills it.
function withMoment(moment?: Moment, base = view) {
  return { ...base, moment };
}

const meta: Meta<typeof ContactFocusCard> = {
  title: "Records/Contact 360/Next privacy duty",
  component: ContactFocusCard,
  decorators: [
    (Story) => {
      installFetchStub({
        "GET /me": meRoute({ activity: ["read", "create"] }),
      });
      return (
        <StoryProviders>
          <Story />
        </StoryProviders>
      );
    },
  ],
  args: { view, onAction: () => undefined, onOpenTab: () => undefined },
};
export default meta;
type Story = StoryObj<typeof ContactFocusCard>;
export const PrivacyDuty: Story = {
  args: {
    view: withMoment({
      rule: "privacy_notice_due",
      claim_key: "moment:privacy_notice:case-1",
      evidence_fingerprint: "case-1",
      headline: "Privacy notice owed",
      why_now: "A disclosure duty is due by 2026-08-12.",
      confidence: "observed_fact",
      evidence: [],
      recommended_action: {
        kind: "open_record",
        label: "Review privacy duty",
        state: "available",
        destination: { surface: "privacy_notice", entity_id: "case-1" },
      },
    }),
  },
};
export const Quiet: Story = { args: { view: withMoment(undefined) } };

// The server names the verb, and a label with no space in it wraps inside the
// button and the bar.
export const UnbrokenVerbLabelPhone: Story = {
  args: {
    view: withMoment({
      rule: "privacy_notice_due",
      claim_key: "moment:privacy_notice:case-1",
      evidence_fingerprint: "case-1",
      headline: "Privacy notice owed",
      why_now: "A disclosure duty is due by 2026-08-12.",
      confidence: "observed_fact",
      evidence: [],
      recommended_action: {
        kind: "open_record",
        label: UNBROKEN_SUBJECT,
        state: "available",
        destination: { surface: "privacy_notice", entity_id: "case-1" },
      },
    }),
  },
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
  play: async ({ canvasElement }) => {
    // browser: layout, a verb label with no space wraps inside the button and the bar
    const verb = await within(canvasElement).findByRole("button", {
      name: UNBROKEN_SUBJECT,
    });
    const bar = verb.closest(".focus-card-move-body");
    await expect(bar).not.toBeNull();
    if (bar) await expectTextFits(verb, bar.getBoundingClientRect());
  },
};

// A seat without activity.create: the step keeps its words and draws no
// verb that would draft a mail the server refuses.
export const DraftNotOfferedWithoutGrant: Story = {
  decorators: [
    (Story) => {
      installFetchStub({ "GET /me": meRoute({ activity: ["read"] }) });
      return <Story />;
    },
  ],
  args: {
    view: withMoment({
      rule: "gone_quiet",
      claim_key: "moment:gone_quiet",
      evidence_fingerprint: "quiet-1",
      headline: "No reply recorded for 233 days",
      why_now: "The last message went out and nothing came back.",
      confidence: "observed_fact",
      evidence: [],
      recommended_action: {
        kind: "draft_reply",
        label: "Draft a follow-up",
        state: "available",
        destination: { surface: "composer", prefill: { intent: "follow_up" } },
      },
    }),
  },
};

// A contact shared read-only: the send would file under it, so the verb is
// drawn refused with the reason.
export const DraftRefusedOnReadShareContact: Story = {
  // A role that may change contacts, so the refusal is this contact's read share and not the role.
  decorators: [
    (Story) => {
      installFetchStub({
        "GET /me": meRoute({
          activity: ["read", "create"],
          contact: ["read", "update"],
        }),
      });
      return <Story />;
    },
  ],
  args: {
    view: withMoment(
      {
        rule: "gone_quiet",
        claim_key: "moment:gone_quiet",
        evidence_fingerprint: "quiet-1",
        headline: "No reply recorded for 233 days",
        why_now: "The last message went out and nothing came back.",
        confidence: "observed_fact",
        evidence: [],
        recommended_action: {
          kind: "draft_reply",
          label: "Draft a follow-up",
          state: "available",
          destination: {
            surface: "composer",
            prefill: { intent: "follow_up" },
          },
        },
      },
      { ...view, contact: { ...view.contact, attachable: false } },
    ),
  },
  play: async ({ canvasElement }) => {
    // browser: layout, the refusal tip wraps at a readable width and keeps clear of the set-aside
    const canvas = within(canvasElement);
    const verb = await canvas.findByRole("button", {
      name: "Draft a follow-up",
    });
    // Refused with a sentence, the verb keeps its tab stop, and focus opens the tip that says why.
    await expect(verb).toHaveAttribute("aria-disabled", "true");
    verb.focus();
    const tip = await screen.findByRole("tooltip");
    await waitFor(() =>
      expect(tip).toHaveTextContent(en["contact.attachRefused"]),
    );
    await waitFor(() => expect(getComputedStyle(tip).opacity).toBe("1"));
    const reason = tip.getBoundingClientRect();
    // A contact the reader may only read sets the moment aside for them alone.
    const snooze = canvas
      .getByRole("button", { name: en["record.setAside.forMe"] })
      .getBoundingClientRect();
    // The tip wraps at a readable width and keeps clear of the set-aside.
    await expect(reason.width).toBeGreaterThan(120);
    const overlaps =
      reason.left < snooze.right &&
      snooze.left < reason.right &&
      reason.top < snooze.bottom &&
      snooze.top < reason.bottom;
    await expect(overlaps).toBe(false);
  },
};
