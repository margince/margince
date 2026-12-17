// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { userEvent, within } from "storybook/test";
import type { components } from "../../api/schema";
import { en } from "../../i18n/en";
import {
  jsonResponse,
  StoryProviders,
  stubWithSession,
} from "../../testing/story-utils";
import { BatchReviewButton } from "./worklist.batchreview";
import { row } from "./worklist.fixtures";

// A folded group of company questions: its Review button opens the question
// review in place, where every other group leaves for its list view.

type Question = components["schemas"]["DomainQuestion"];

const QUESTIONS: Question[] = [
  {
    domain: "alias.example",
    deferred: false,
    reason_code: "forwarded_identity",
    asked_at: "2026-10-01T10:00:00Z",
    effective_url: "https://destination.example/",
    redirect_chain: ["https://alias.example/", "https://destination.example/"],
  },
  {
    domain: "hosting.example",
    deferred: false,
    reason_code: "vendor_verdict",
    asked_at: "2026-10-01T10:00:00Z",
    note: "Classified as a mail or hosting vendor: sells managed hosting.",
  },
];

const DOMAIN_GROUP = row({
  id: "domain_questions",
  source: "batch",
  category: "decisions",
  level: 6,
  consequence: "data_drifts",
  because: [{ kind: "routine" }],
  actions: [],
  batch: {
    key: "domain_questions",
    count: 2,
    sample: ["alias.example", "hosting.example"],
  },
});

const meta: Meta<typeof BatchReviewButton> = {
  title: "Records/Worklist/Batch review",
  component: BatchReviewButton,
  parameters: { layout: "padded" },
};
export default meta;
type Story = StoryObj<typeof BatchReviewButton>;

/** Review on the company-question group opens the review with each question. */
export const DomainQuestionsOpened: Story = {
  render: () => {
    stubWithSession(
      {
        "GET /capture/domain-questions": () =>
          jsonResponse({ data: QUESTIONS, page: { has_more: false } }),
      },
      { company: ["read", "update", "create"] },
    );
    return (
      <StoryProviders>
        <BatchReviewButton item={DOMAIN_GROUP} />
      </StoryProviders>
    );
  },
  play: async ({ canvasElement }) => {
    // state: the review opens only on the click
    await userEvent.click(
      await within(canvasElement).findByRole("button", {
        name: en["worklist.verb.review_batch"],
      }),
    );
    await within(document.body).findByRole("dialog", {
      name: en["worklist.domainReview.title"],
    });
  },
};
