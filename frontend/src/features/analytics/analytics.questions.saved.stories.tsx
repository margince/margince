// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  type RouteMap,
  StoryProviders,
} from "../../testing/story-utils";
import { SavedQuestions } from "./analytics.questions.saved";
import {
  NO_SAVED_RUNS,
  SAVED_RUNS,
  SCHEMA,
} from "./analytics.questions.testkit";

// The reader's own saved questions, each named by what it asks.

function savedStory(runs: unknown) {
  return () => {
    const routes: RouteMap = {
      "GET /me": meRoute({}),
      "GET /analytics/schema": () => jsonResponse(SCHEMA),
      "GET /analytics/runs": () => jsonResponse(runs),
    };
    installFetchStub(routes);
    return (
      <StoryProviders>
        <SavedQuestions />
      </StoryProviders>
    );
  };
}

const meta = {
  title: "Records/Reports/Questions/Saved questions",
  component: SavedQuestions,
  parameters: { layout: "padded" },
} satisfies Meta<typeof SavedQuestions>;
export default meta;
type Story = StoryObj<typeof meta>;

export const Listed: Story = { render: savedStory(SAVED_RUNS) };

export const NoneSaved: Story = { render: savedStory(NO_SAVED_RUNS) };
