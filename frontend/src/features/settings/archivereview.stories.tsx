// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import {
  jsonResponse,
  StoryProviders,
  stubWithSession,
} from "../../testing/story-utils";
import { ArchiveReviewCard } from "./archivereview";

const meta: Meta = {
  title: "Settings/Compliance/Privacy and retention/Archive review",
};
export default meta;
export const Default: StoryObj<typeof meta> = {
  render: () => {
    stubWithSession(
      { "GET /retention/archive": () => jsonResponse({ data: [], page: {} }) },
      { retention_policy: ["read"] },
    );
    return (
      <StoryProviders>
        <ArchiveReviewCard />
      </StoryProviders>
    );
  },
};
