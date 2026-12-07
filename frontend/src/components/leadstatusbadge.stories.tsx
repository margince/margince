// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { type Locale, LocaleProvider } from "../i18n";
import { LeadStatusBadge } from "./leadstatusbadge";

const meta = {
  title: "Records/Leads/Status badge",
  component: LeadStatusBadge,
  parameters: { layout: "padded" },
  args: { status: "new" },
} satisfies Meta<typeof LeadStatusBadge>;
export default meta;

type Story = StoryObj<typeof meta>;

function Statuses({ locale }: Readonly<{ locale: Locale }>) {
  return (
    <LocaleProvider initial={locale}>
      <span style={{ display: "flex", gap: "var(--space-2)" }}>
        <LeadStatusBadge status="new" />
        <LeadStatusBadge status="contacted" />
        <LeadStatusBadge status="engaged" />
        <LeadStatusBadge status="promoted" />
        <LeadStatusBadge status="disqualified" />
      </span>
    </LocaleProvider>
  );
}

export const AllFive: Story = {
  render: () => <Statuses locale="en" />,
};

export const German: Story = {
  render: () => <Statuses locale="de" />,
};
