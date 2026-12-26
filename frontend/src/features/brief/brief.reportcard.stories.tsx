// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { TrendingUp } from "../../design-system/icons";
import { PanelRow } from "../../design-system/panel";
import { ReportCard } from "./brief.reportcard";

const meta: Meta<typeof ReportCard> = {
  title: "Shell/Home/Report card",
  component: ReportCard,
  parameters: { layout: "padded" },
  args: {
    icon: TrendingUp,
    title: "Pipeline movement",
    children: <PanelRow>Pilot rollout moved to Negotiation</PanelRow>,
  },
};
export default meta;
type Story = StoryObj<typeof ReportCard>;

export const Section: Story = {};

export const WithAReadingAndAFoot: Story = {
  args: { aside: "3 deals", footer: "Counted until Sunday" },
};
