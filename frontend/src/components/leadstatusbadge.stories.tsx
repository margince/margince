// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { type Locale, LocaleProvider } from "../i18n";
import { LeadStatusBadge } from "./leadstatusbadge";

const meta = {
  title: "Records/Leads/Status badge",
  component: LeadStatusBadge,
  parameters: { layout: "padded" },
  args: { status: "new", archived: false },
} satisfies Meta<typeof LeadStatusBadge>;
export default meta;

type Story = StoryObj<typeof meta>;

function Statuses({ locale }: Readonly<{ locale: Locale }>) {
  return (
    <LocaleProvider initial={locale}>
      <span style={{ display: "flex", gap: "var(--space-2)" }}>
        <LeadStatusBadge status="new" archived={false} />
        <LeadStatusBadge status="contacted" archived={false} />
        <LeadStatusBadge status="engaged" archived={false} />
        <LeadStatusBadge status="promoted" archived={false} />
        <LeadStatusBadge status="disqualified" archived={false} />
        <LeadStatusBadge status="engaged" archived />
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

export const Vietnamese: Story = {
  render: () => <Statuses locale="vi" />,
};
