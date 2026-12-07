// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { userEvent, within } from "storybook/test";
import { en as englishCopy } from "../../i18n/en";
import { bookingProfile } from "../../testing/book.testkit";
import {
  installFetchStub,
  jsonResponse,
  StoryProviders,
} from "../../testing/story-utils";
import { BookingAliasField } from "./booking-alias";

// The host's short booking address. A refused save says why under the field.
function Field({
  alias,
  refuse = false,
}: Readonly<{ alias?: string; refuse?: boolean }>) {
  installFetchStub({
    "PUT /scheduling/profile/alias": () =>
      refuse
        ? jsonResponse(
            {
              title: "Service Unavailable",
              status: 503,
              detail: "The address could not be saved just now.",
            },
            503,
          )
        : jsonResponse(bookingProfile),
  });
  return (
    <StoryProviders>
      <BookingAliasField profile={{ ...bookingProfile, alias }} />
    </StoryProviders>
  );
}

const meta: Meta = {
  title: "Patterns/Booking/Short address",
  parameters: { layout: "padded" },
};
export default meta;
type Story = StoryObj;

export const NoAddressYet: Story = { render: () => <Field /> };

export const HasAddress: Story = {
  render: () => <Field alias="ada" />,
};

export const SaveRefused: Story = {
  render: () => <Field refuse />,
  play: async ({ canvasElement }) => {
    // state: the refusal exists only after a save is pressed
    const canvas = within(canvasElement);
    const user = userEvent.setup();
    await user.type(await canvas.findByRole("textbox"), "ada");
    await user.click(
      await canvas.findByRole("button", {
        name: englishCopy["scheduling.alias.save"],
      }),
    );
    await canvas.findByText(englishCopy["scheduling.aliasNotSaved"]);
  },
};
