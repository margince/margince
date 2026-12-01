// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { within } from "storybook/test";
import type { components } from "../../api/schema";
import { StoryProviders } from "../../testing/story-utils";
import { SearchHit } from "./searchhit";
import "./search.css";

type EmailSummary = components["schemas"]["EmailSummary"];
type SearchResult = components["schemas"]["SearchResult"];

function mailHit(over: Partial<EmailSummary>): SearchResult {
  return {
    type: "activity",
    id: "m-1",
    title: "Acme renewal terms",
    score: 8,
    trust_tier: "authoritative",
    email_summary: {
      activity_id: "m-1",
      occurred_at: "2026-09-03T09:15:00Z",
      occurred_precision: "instant",
      version: 1,
      subject: "Acme renewal terms",
      preview: "Acme asked again about the renewal terms.",
      counterparty: "Dana Buyer",
      direction: "inbound",
      display_status: "team",
      move: "needs_reply",
      attachment_count: 0,
      ...over,
    },
  };
}

function renderHit(hit: SearchResult) {
  return (
    <StoryProviders>
      <ul className="search-hits">
        <SearchHit hit={hit} onOpen={() => undefined} />
      </ul>
    </StoryProviders>
  );
}

const meta = {
  title: "Records/Search hit",
  parameters: { layout: "padded" },
} satisfies Meta;
export default meta;
type Story = StoryObj;

const entry = (canvasElement: HTMLElement) =>
  within(canvasElement).findByRole("button", { name: /Acme renewal terms/ });

export const MailAtAnInstant: Story = {
  render: () => renderHit(mailHit({})),
  play: async ({ canvasElement }) => {
    // state: the entry arrives from the stubbed read
    await entry(canvasElement);
  },
};

// A message logged by its day alone names the date and no clock time.
export const MailOnlyItsDayKnown: Story = {
  render: () =>
    renderHit(
      mailHit({
        occurred_at: "2026-09-03T12:00:00Z",
        occurred_precision: "day",
      }),
    ),
  play: async ({ canvasElement }) => {
    // state: the entry arrives from the stubbed read
    await entry(canvasElement);
  },
};

function taskHit(linked?: string): SearchResult {
  return {
    type: "activity",
    id: "a-1",
    title: "Follow up with the new lead",
    snippet: "Ask about the second site",
    trust_tier: "authoritative",
    activity: {
      kind: "task",
      occurred_at: "2026-11-28T12:00:00Z",
      occurred_precision: "day",
      linked: linked
        ? { entity_type: "company", id: "c-1", name: linked }
        : undefined,
    },
  };
}

// A task names its kind, its day and the record it is filed on.
export const TaskWithItsRecord: Story = {
  render: () => renderHit(taskHit("Brandt Automotive GmbH")),
};

// A task filed on nothing the reader may see names its kind and day alone.
export const TaskWithNoRecord: Story = {
  render: () => renderHit(taskHit()),
};
