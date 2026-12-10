// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { StoryProviders } from "../testing/story-utils";
import { NewContactIdentity } from "./newcontact.identity";

const meta: Meta<typeof NewContactIdentity> = {
  title: "Records/Contact create/New contact head",
  component: NewContactIdentity,
  decorators: [
    (Story) => (
      <StoryProviders>
        <div style={{ maxInlineSize: "26rem" }}>
          <Story />
        </div>
      </StoryProviders>
    ),
  ],
  args: { name: "", title: "", company: "" },
};
export default meta;

type Story = StoryObj<typeof NewContactIdentity>;

export const Placeholder: Story = {};

export const NameOnly: Story = { args: { name: "Dana Buyer" } };

export const NameTitleAndCompany: Story = {
  args: {
    name: "Dana Buyer",
    title: "VP Finance",
    company: "Brandt Automotive GmbH",
  },
};

export const NameTitleAndCompanyDark: Story = {
  ...NameTitleAndCompany,
  globals: { theme: "dark" },
};

export const VeryLongName: Story = {
  args: {
    name: "Maximiliane Theodora von Hohenzollern-Sigmaringen-Wartenberg-Rothenfels",
    title: "Leiterin Einkauf und strategische Lieferantenentwicklung",
    company:
      "Nordlicht Logistik und Lagerhaltung Gesellschaft mit beschränkter Haftung",
  },
};

export const VeryLongNamePhone: Story = {
  ...VeryLongName,
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
};
