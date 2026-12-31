// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { userEvent, within } from "storybook/test";
import { en } from "../../i18n/en";
import { company } from "../../testing/company.fixtures";
import {
  jsonResponse,
  type RouteMap,
  StoryProviders,
  stubWithSession,
} from "../../testing/story-utils";
import { readFact, SAMPLE_FACTS, siteRead } from "./companyfacts.fixtures";
import { AddFactForm, FactsChapter } from "./companyfactspanel";

const FACTS = `GET /companies/${company.id}/facts`;
const LATEST = `GET /companies/${company.id}/site-reads/latest`;
const EDITOR = { company: ["read", "update"] } as const;

const answered = (facts: readonly ReturnType<typeof readFact>[]): RouteMap => ({
  [FACTS]: () => jsonResponse({ data: facts }),
  [LATEST]: () => jsonResponse(siteRead()),
});

function chapter(routes: RouteMap, canEdit = true) {
  return () => {
    stubWithSession(routes, EDITOR);
    return (
      <StoryProviders>
        <div className="co-overview-stack">
          <FactsChapter
            company={{ ...company, website_url: "https://brandt.example" }}
            canEdit={canEdit}
          />
        </div>
      </StoryProviders>
    );
  };
}

const meta: Meta<typeof FactsChapter> = {
  title: "Records/Company 360/Facts chapter",
  component: FactsChapter,
};
export default meta;
type Story = StoryObj<typeof FactsChapter>;

/** Values as chips, one row per kind; the two that need a check stand out. */
export const Default: Story = { render: chapter(answered(SAMPLE_FACTS)) };

export const Phone: Story = {
  ...Default,
  globals: { viewport: { value: "phone" } },
};

/** The filter that turns the chips into a list to work through. */
export const ToCheck: Story = {
  render: chapter(answered(SAMPLE_FACTS)),
  play: async ({ canvasElement }) => {
    // state: the filter belongs to the reader, so no prop opens it.
    await userEvent.click(
      await within(canvasElement).findByRole("button", {
        name: new RegExp(`^${en["contact.chapter.toCheck"]}`),
      }),
    );
  },
};

export const Empty: Story = { render: chapter(answered([])) };

export const Loading: Story = {
  render: chapter({
    ...answered([]),
    [FACTS]: () => new Promise<Response>(() => {}),
  }),
};

export const Failed: Story = {
  render: chapter({
    ...answered([]),
    [FACTS]: () => jsonResponse({ title: "Unavailable", status: 503 }, 503),
  }),
};

/** Every value and receipt, and no verb. */
export const ReadOnly: Story = {
  render: chapter(answered(SAMPLE_FACTS), false),
};

/** The one-line form a growth fit input opens for its own kind. */
export const AddOneKind: Story = {
  render: () => {
    stubWithSession({}, EDITOR);
    return (
      <StoryProviders>
        <AddFactForm
          companyId={company.id}
          anchor={false}
          canEdit
          only="offering:product"
          onDone={() => {}}
        />
      </StoryProviders>
    );
  },
};
