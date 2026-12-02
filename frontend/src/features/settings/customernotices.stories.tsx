// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { CustomerNoticesCard } from "./customernotices";

// The notices told to existing customers, each with the purposes it covers.

function Card() {
  installFetchStub({
    "GET /me": meRoute({ consent_config: ["read", "create", "update"] }),
    "GET /existing-customer-notices": () => jsonResponse({ data: [] }),
  });
  return (
    <StoryProviders>
      <CustomerNoticesCard />
    </StoryProviders>
  );
}

const meta = {
  title: "Settings/Compliance/Privacy and retention/Existing customer notices",
  component: Card,
} satisfies Meta<typeof Card>;
export default meta;
type Story = StoryObj<typeof meta>;

export const NoneYet: Story = {};
