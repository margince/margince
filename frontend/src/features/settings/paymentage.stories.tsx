// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import type { components } from "../../api/schema";
import { meFixture } from "../../testing/mefixture";
import {
  installFetchStub,
  jsonResponse,
  StoryProviders,
} from "../../testing/story-utils";
import { PaymentAgeSettings } from "./paymentage";

type Settings = Pick<
  components["schemas"]["InstallationSettings"],
  "payment_long_overdue_days" | "locks"
>;

function ageStory(writable: boolean, locked = false) {
  return () => {
    let settings: Settings = {
      payment_long_overdue_days: 365,
      locks: locked
        ? [
            {
              key: "installation.payment_long_overdue_days",
              origin: {
                source: "env",
                name: "MARGINCE_INSTALLATION_PAYMENT_LONG_OVERDUE_DAYS",
              },
            },
          ]
        : [],
    };
    installFetchStub({
      "GET /me": () =>
        jsonResponse(
          meFixture({
            allow: {
              installation_settings: writable ? ["read", "update"] : ["read"],
            },
          }),
        ),
      "GET /installation/settings": () => jsonResponse(settings),
      "PATCH /installation/settings": (body) => {
        if (body !== null && typeof body === "object")
          settings = { ...settings, ...body };
        return jsonResponse(settings);
      },
    });
    return (
      <StoryProviders>
        <PaymentAgeSettings />
      </StoryProviders>
    );
  };
}

const meta = {
  title: "Settings/Data/Integrations/Payment age",
  component: PaymentAgeSettings,
} satisfies Meta<typeof PaymentAgeSettings>;
export default meta;
type Story = StoryObj<typeof meta>;

export const Editable: Story = {
  render: ageStory(true),
};

export const ReadOnly: Story = {
  render: ageStory(false),
};

export const SetByEnvironment: Story = {
  ...ReadOnly,
  render: ageStory(true, true),
};
