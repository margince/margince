// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import {
  installFetchStub,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import {
  ContactCommitmentsCard,
  ContactRelatedDealsCard,
  ContactUnderstandingCard,
} from "./contactcards";
import { populated, withheld } from "./contactpage.fixtures";
import "./contact360.css";

// The cards under a contact's Focus card. An empty card folds to one line: the
// subject's glyph, the sentence, and the head's verb beside the title.

const meta: Meta = {
  title: "Records/Contact 360/Overview cards",
  parameters: { layout: "padded" },
  decorators: [
    (Story) => {
      // A reader who may settle a claim and hold the tasks it promised.
      installFetchStub({
        "GET /me": meRoute({
          contact: ["read", "update"],
          activity: ["read", "create", "update"],
        }),
      });
      return (
        <StoryProviders>
          <div
            style={{ maxWidth: 420, display: "grid", gap: "var(--gapCards)" }}
          >
            <Story />
          </div>
        </StoryProviders>
      );
    },
  ],
};
export default meta;

type Story = StoryObj;

export const Populated: Story = {
  render: () => (
    <>
      <ContactCommitmentsCard
        view={populated}
        firstName="Dana"
        onAllTasks={() => undefined}
      />
      <ContactRelatedDealsCard view={populated} onOpenDeals={() => undefined} />
      <ContactUnderstandingCard
        view={populated}
        firstName="Dana"
        onCorrect={() => undefined}
      />
    </>
  ),
};

// A task whose subject Margince wrote reads in its voice inside the row's link.
export const MarginceNamedTask: Story = {
  render: () => (
    <ContactCommitmentsCard
      view={{
        ...populated,
        next_steps: {
          data: [
            {
              id: "t-margince",
              kind: "task",
              subject: "Send Dana the signed pilot scope before Friday",
              occurred_at: populated.as_of,
              occurred_precision: "instant",
              offers_email: false,
              is_done: false,
              writable: true,
              source: "manual",
              captured_by: "human:u-1",
              created_at: populated.as_of,
              updated_at: populated.as_of,
              system_display: {
                locale: "en",
                source_version: 1,
                generated_parts: ["subject"],
                subject_by_system: true,
              },
            },
          ],
          page: { has_more: false },
        },
      }}
      firstName="Dana"
      onAllTasks={() => undefined}
    />
  ),
};

// Nothing captured: each card is its one empty line.
export const Empty: Story = {
  render: () => {
    const empty = {
      ...populated,
      claims: [],
      commercial: populated.commercial && {
        ...populated.commercial,
        deal: undefined,
      },
    };
    return (
      <>
        <ContactCommitmentsCard
          view={empty}
          firstName="Dana"
          onAllTasks={() => undefined}
        />
        <ContactRelatedDealsCard view={empty} onOpenDeals={() => undefined} />
        <ContactUnderstandingCard
          view={empty}
          firstName="Dana"
          onCorrect={() => undefined}
        />
      </>
    );
  },
};

// A reader the sections are withheld from reads that, not "there is none".
const claimsWithheld = {
  ...withheld,
  claims: undefined,
  sections_omitted: [...withheld.sections_omitted, "claims" as const],
};

export const Withheld: Story = {
  render: () => (
    <>
      <ContactCommitmentsCard
        view={claimsWithheld}
        firstName="Dana"
        onAllTasks={() => undefined}
      />
      <ContactUnderstandingCard
        view={withheld}
        firstName="Dana"
        onCorrect={() => undefined}
      />
    </>
  ),
};
