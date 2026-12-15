// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { DeclareForm } from "./customernotices.declare";

// Declaring a notice already told to existing customers, and how.

function Form() {
  installFetchStub({
    "GET /me": meRoute({ consent_config: ["read", "create", "update"] }),
    "GET /legal-entities": () =>
      jsonResponse({
        data: [
          {
            id: "le-default",
            is_default: true,
            display_name: "Brandt",
            address: {},
            member_count: 0,
            version: 1,
          },
        ],
      }),
    "GET /consent-purposes": () =>
      jsonResponse({
        data: [
          {
            id: "p-news",
            key: "newsletter",
            label: "Newsletter",
            class: "marketing",
            created_at: "2024-01-01T00:00:00Z",
          },
        ],
        page: { has_more: false },
      }),
  });
  return (
    <StoryProviders>
      <DeclareForm onDone={() => {}} />
    </StoryProviders>
  );
}

const meta = {
  title: "Settings/Compliance/Privacy and retention/Declare a customer notice",
  component: Form,
} satisfies Meta<typeof Form>;
export default meta;
type Story = StoryObj<typeof meta>;

export const Empty: Story = {};
