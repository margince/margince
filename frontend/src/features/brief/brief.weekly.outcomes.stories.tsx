// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { Fragment } from "react";
import { expect, within } from "storybook/test";
import { SheetSection } from "../../design-system/sheetsection";
import { en } from "../../i18n/en";
import { WEEK_START, wholeWeek } from "../../testing/brief.fixtures";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { outcomePieces, rankedOutcomes } from "./brief.weekly.outcomes";
import "./brief.css";
import "./brief.weekly.css";

// The centre of the week's page: what closed, largest first, as stories.
function Outcomes() {
  return (
    <SheetSection title={en["home.daily.frontPage"]}>
      {outcomePieces(wholeWeek, 1).map((piece) => (
        <Fragment key={piece.key}>{piece.node}</Fragment>
      ))}
    </SheetSection>
  );
}

const meta = {
  title: "Shell/Home/Weekly outcomes",
  component: Outcomes,
  beforeEach: () => {
    installFetchStub({
      "GET /me": meRoute({}),
      "GET /weekly-reviews": () => jsonResponse({ weeks: [WEEK_START] }),
    });
  },
  decorators: [
    (Story) => (
      <StoryProviders>
        <Story />
      </StoryProviders>
    ),
  ],
} satisfies Meta<typeof Outcomes>;
export default meta;

type Story = StoryObj<typeof meta>;

export const Closed: Story = {
  play: async ({ canvasElement }) => {
    // state: the largest outcome of the week leads the page
    const lead = rankedOutcomes(wholeWeek)[0];
    if (!lead) throw new Error("the fixture week closed nothing");
    const stories = within(canvasElement).getAllByRole("heading", { level: 2 });
    await expect(stories[1]).toHaveTextContent(lead.label);
  },
};
