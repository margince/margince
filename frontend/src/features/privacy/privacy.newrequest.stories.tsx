// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { fn } from "storybook/test";
import {
  jsonResponse,
  StoryProviders,
  stubWithSession,
} from "../../testing/story-utils";
import { NewDsrForm } from "./privacy.newrequest";

const meta: Meta = {
  title: "Settings/Compliance/Privacy and retention/New subject request",
};
export default meta;
export const Default: StoryObj<typeof meta> = {
  render: () => {
    stubWithSession(
      {
        "GET /data-subject-requests/deadline": () =>
          jsonResponse({ due_at: "2027-01-19T14:00:00Z", rule: "gdpr" }),
        "GET /contacts": () => jsonResponse({ data: [] }),
      },
      {},
    );
    return (
      <StoryProviders>
        <NewDsrForm onDone={fn()} />
      </StoryProviders>
    );
  },
};
