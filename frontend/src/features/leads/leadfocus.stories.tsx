// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, within } from "storybook/test";
import type { components } from "../../api/schema";
import type { RecordTimeline } from "../../design-system/recordtimeline";
import type { Locale } from "../../i18n";
import { en as englishCopy } from "../../i18n/en";
import type { GrantSpec } from "../../testing/mefixture";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { LeadFocusCard } from "./leadfocus";
import type { Lead } from "./leads";
import { useLeadPatch } from "./leads.patch";

// The lead's Focus card: how long the lead has waited or what engaged it, and
// the move with Log call. Its signals are speed, fit, source and an unlinked
// company.

type Activity = components["schemas"]["Activity"];

const meta: Meta = {
  title: "Records/Leads/Focus card",
  parameters: { layout: "padded" },
};
export default meta;

type Story = StoryObj;

const AS_OF = "2026-06-06T15:00:00Z";

const PHONE = {
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
};

const base: Lead = {
  id: "l-1",
  full_name: "Jonas Petersen",
  email: "jonas@nordwind.example",
  company_name: "Nordwind Logistik",
  status: "new",
  score: 35,
  source: "web_form",
  web_form_name: "Fleet demo request",
  captured_by: "human:u-1",
  writable: true,
  version: 1,
  created_at: "2026-06-01T08:00:00Z",
  updated_at: "2026-06-01T08:00:00Z",
};

function thread(activities: Activity[]): RecordTimeline {
  return {
    activities,
    hasNextPage: false,
    isFetchingNextPage: false,
    fetchNextPage: () => undefined,
    isPending: false,
    isSuccess: true,
    isError: false,
    refetch: () => undefined,
  };
}

function Card({ record }: Readonly<{ record: Lead }>) {
  const writer = useLeadPatch(record, record.id, () => undefined);
  return (
    <LeadFocusCard
      lead={record}
      writer={writer}
      thread={thread([])}
      asOf={AS_OF}
    />
  );
}

function card(
  over: Partial<Lead> = {},
  locale: Locale = "en",
  grants: GrantSpec["lead"] = ["read", "update"],
) {
  return () => {
    installFetchStub({
      "GET /me": meRoute({ lead: grants, activity: ["read", "create"] }),
      "GET /leads/l-1/score": () =>
        jsonResponse({
          explained: true,
          current: {
            score: over.score ?? base.score,
            factors:
              over.assessment_status === "dormant"
                ? []
                : [
                    { factor: "decision_maker_title", points: 15 },
                    { factor: "high_intent_source", points: 20 },
                  ],
          },
        }),
      "GET /lead-disqualify-reasons": () => jsonResponse({ data: [] }),
    });
    return (
      <StoryProviders locale={locale}>
        <Card record={{ ...base, ...over }} />
      </StoryProviders>
    );
  };
}

/** A web-form lead five days old with no touch: the wait heads the card and
 *  the first touch is the move, with its verbs. */
export const Untouched: Story = {
  render: card(),
  play: async ({ canvasElement }) => {
    // state: the heading names the wait, never the status word
    const heading = await within(canvasElement).findByRole("heading", {
      name: new RegExp(englishCopy["lead.focus.noTouch"]),
    });
    await expect(heading).not.toHaveTextContent("New");
  },
};
export const UntouchedPhone: Story = { ...Untouched, ...PHONE };

/** A lead nobody owns, as a team's website form leaves it: claiming comes
 *  first, and stands alone for a rep, who may not change it before that. */
export const Unclaimed: Story = {
  render: card({ owner_id: null, writable: false }),
  play: async ({ canvasElement }) => {
    await within(canvasElement).findByRole("button", {
      name: englishCopy["lead.claim.action"],
    });
  },
};
export const UnclaimedPhone: Story = { ...Unclaimed, ...PHONE };

/** Engaged by a reply: the reply is the fact, and Qualify is the move. */
export const ReadyToQualify: Story = {
  render: card({
    status: "engaged",
    first_response_at: "2026-06-02T09:00:00Z",
    company_id: "c-1",
    qualification_evidence: {
      trigger: "inbound_reply",
      occurred_at: "2026-06-04T10:00:00Z",
    },
  }),
};

/** Marked Engaged with no reply or meeting on the record: the card says the
 *  status is not backed, rather than stating the rule as if it happened. */
export const EngagedUnconfirmed: Story = {
  render: card({ status: "engaged", first_response_at: null }),
};

/** A seat that may only read gets the reason in place of every verb. */
export const ReadOnly: Story = {
  render: card({ writable: false }, "en", ["read"]),
};

/** A closed lead names its reason in the reader's language and has no step. */
export const ClosedGerman: Story = {
  render: card(
    {
      status: "disqualified",
      archived_at: "2026-06-05T09:00:00Z",
      disqualify_reason: "No budget",
    },
    "de",
  ),
};

export const DormantImport: Story = {
  render: card({
    assessment_status: "dormant",
    created_at: "2025-12-03T08:00:00Z",
    updated_at: "2025-12-03T08:00:00Z",
    score: 0,
    source: "import",
    web_form_name: null,
  }),
};
export const PersonalReview: Story = {
  render: card({
    assessment_status: "review",
    assessment_reason:
      "The buyer asked for two pricing options. Check which one the team sent.",
  }),
};
export const DeliveryFailed: Story = {
  render: card({ assessment_status: "delivery_failed" }),
  globals: { theme: "dark" },
};
