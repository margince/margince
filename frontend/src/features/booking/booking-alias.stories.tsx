// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { useState } from "react";
import { en as englishCopy } from "../../i18n/en";
import { bookingProfile } from "../../testing/book.testkit";
import { StoryProviders } from "../../testing/story-utils";
import { BookingAliasField } from "./booking-alias";

// The host's short booking address, a field of the link drawer. Save link
// saves it; a refusal shows under the field.
function Field({ alias, error }: Readonly<{ alias?: string; error?: string }>) {
  const [value, setValue] = useState(alias ?? "");
  return (
    <StoryProviders>
      <BookingAliasField
        profile={{ ...bookingProfile, alias }}
        value={value}
        onChange={setValue}
        error={error}
      />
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

export const Refused: Story = {
  render: () => <Field error={englishCopy["scheduling.alias.error.taken"]} />,
};
