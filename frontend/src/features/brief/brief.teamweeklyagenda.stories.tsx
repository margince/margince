// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { teamWeek } from "../../testing/brief.weekfixtures";
import { installFetchStub, StoryProviders } from "../../testing/story-utils";
import { TeamAgenda } from "./brief.teamweeklyagenda";

const meta: Meta<typeof TeamAgenda> = {
  title: "Shell/Home/Team week agenda",
  component: TeamAgenda,
  decorators: [
    (Story) => {
      installFetchStub({});
      return (
        <StoryProviders>
          <Story />
        </StoryProviders>
      );
    },
  ],
};
export default meta;
type Story = StoryObj<typeof TeamAgenda>;

/** The colleagues to raise on Monday, in the order the week ranked them. */
export const Agenda: Story = { args: { review: teamWeek } };
export const AgendaPhone: Story = { ...Agenda, tags: ["uat-phone"] };
