// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { OverviewCard, OverviewList } from "../design-system/overviewcard";
import { CompanyZoneProvider } from "../lib/companyzone";
import { ViewerZoneProvider } from "../lib/viewerzone";
import {
  installFetchStub,
  meRoute,
  StoryProviders,
} from "../testing/story-utils";
import type { OpenTask } from "./opentaskrow";
import { OpenTaskRow } from "./opentaskrow";

// The end of 3 Dec in Berlin is already 4 Dec in Ho Chi Minh City.
const AS_OF = "2026-12-04T00:30:00Z";

const meta: Meta<typeof OpenTaskRow> = {
  title: "Patterns/Open task row",
  component: OpenTaskRow,
  parameters: { layout: "padded" },
  decorators: [
    (Story) => {
      installFetchStub({ "GET /me": meRoute({ activity: ["read"] }) });
      return (
        <StoryProviders>
          <ViewerZoneProvider zone="Asia/Ho_Chi_Minh">
            <CompanyZoneProvider zone="Europe/Berlin">
              <div style={{ maxWidth: "26rem" }}>
                <OverviewCard title="Open tasks">
                  <OverviewList>
                    <Story />
                  </OverviewList>
                </OverviewCard>
              </div>
            </CompanyZoneProvider>
          </ViewerZoneProvider>
        </StoryProviders>
      );
    },
  ],
};
export default meta;

type Story = StoryObj<typeof OpenTaskRow>;

const task: OpenTask = {
  id: "t-1",
  subject: "Send the contract",
  due_at: "2026-12-03T22:59:59Z",
  due_has_time: false,
  overdue: true,
  writable: false,
};

/** A day-only due date reads as the company's day, and says how late it is. */
export const LateOnTheCompanyDay: Story = { args: { task, asOf: AS_OF } };

/** A day picked on another clock names that zone beside the day. */
export const DayPickedOnAnotherClock: Story = {
  args: {
    asOf: AS_OF,
    task: {
      ...task,
      subject: "Confirm the delivery slot",
      due_at: "2026-12-06T07:59:59Z",
      due_intent: {
        wall_clock: "2026-12-05T23:59:59",
        timezone: "America/Los_Angeles",
      },
      overdue: false,
    },
  },
};

/** A day on the reader's own clock names no zone. */
export const SoonOnTheReadersClock: Story = {
  args: {
    asOf: AS_OF,
    task: {
      ...task,
      subject: "Call back about the quote",
      due_at: "2026-12-05T16:59:59Z",
      due_intent: {
        wall_clock: "2026-12-05T23:59:59",
        timezone: "Asia/Ho_Chi_Minh",
      },
      overdue: false,
    },
  },
};

/** The company's day has turned, so a task due on it is due today. */
export const DueToday: Story = {
  args: {
    asOf: AS_OF,
    task: {
      ...task,
      subject: "Sign the order form",
      due_at: "2026-12-04T22:59:59Z",
      overdue: false,
    },
  },
};

export const NoDate: Story = {
  args: {
    asOf: AS_OF,
    task: {
      ...task,
      subject: "Find a second contact",
      due_at: null,
      overdue: false,
    },
  },
};

/** A task Margince named: its subject is a bubble that wraps beside the mark. */
export const NamedByMargince: Story = {
  args: {
    asOf: AS_OF,
    task: {
      ...task,
      subject: "Ask Nordlicht for the signed scope before the board meets",
      voice: true,
    },
  },
};

export const LateOnTheCompanyDayDark: Story = {
  ...LateOnTheCompanyDay,
  globals: { theme: "dark" },
};
