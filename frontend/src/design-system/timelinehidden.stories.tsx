// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { userEvent, within } from "storybook/test";
import type { components } from "../api/schema";
import { LocaleProvider, useT } from "../i18n";
import {
  hiddenNewsletters,
  hiddenThread,
  mail,
  restored,
} from "../testing/hiddenmail.testkit";
import { activityTimeline } from "./activitytimeline";
import { Button, Card } from "./atoms";
import { GroupedTimelineList, TimelineList } from "./timeline";
import { groupChronology } from "./timelinegroups";

type Activity = components["schemas"]["Activity"];

const ZONE = "Europe/Berlin";

// A record page passes RestoreMailAction as the hidden row's one verb. The
// button here stands in its place, so only where it sits is the picture.
function HiddenRows({
  activities,
  flat = false,
}: Readonly<{ activities: readonly Activity[]; flat?: boolean }>) {
  const t = useT();
  const entries = activityTimeline([...activities], undefined, (activity) => (
    <Button>
      {t(activity.mail_hidden ? "hiddenMail.restore" : "compose.reply")}
    </Button>
  ));
  return flat ? (
    <TimelineList zone={ZONE} entries={entries} />
  ) : (
    <GroupedTimelineList zone={ZONE} groups={groupChronology(entries)} />
  );
}

const meta: Meta<typeof HiddenRows> = {
  title: "Components/Text and data display/Timeline hidden mail",
  component: HiddenRows,
  decorators: [
    (Story) => (
      <LocaleProvider initial="en">
        <Card style={{ maxWidth: 760 }}>
          <Story />
        </Card>
      </LocaleProvider>
    ),
  ],
};
export default meta;

type Story = StoryObj<typeof HiddenRows>;

const [newest, earlier] = hiddenThread;

/** Every loaded message is hidden, so the thread's own line says it once. */
export const Thread: Story = { args: { activities: hiddenThread } };

export const ThreadDark: Story = { ...Thread, globals: { theme: "dark" } };

/** The verb moves under the words, where a narrow list has no room for it. */
export const ThreadPhone: Story = {
  ...Thread,
  globals: { viewport: { value: "phone" } },
};

/** The newest message is visible: Restore stands beside its own verbs. */
export const PartlyHiddenThread: Story = {
  args: { activities: [restored(newest), earlier] },
};

/** The newest message alone is hidden, so it carries the badge itself. */
export const NewestMessageHidden: Story = {
  args: { activities: [newest, restored(earlier)] },
};

export const LoneEmail: Story = {
  args: {
    flat: true,
    activities: [
      mail("lone", "2026-08-13T16:40:00Z", {
        subject:
          "Renewal terms for the whole fleet, with the winter tyres and the service plan of the coming season",
      }),
    ],
  },
};

/** Its members are different threads, so the folded run offers no Restore. */
export const NewsletterRun: Story = {
  args: { activities: hiddenNewsletters },
};

export const NewsletterRunOpen: Story = {
  ...NewsletterRun,
  play: async ({ canvasElement }) => {
    // state: the run opens only from its own button
    await userEvent.click(within(canvasElement).getByRole("button"));
  },
};

/** One mail of the run was restored: it leaves the hidden mail around it. */
export const NewsletterRunSplit: Story = {
  args: {
    activities: hiddenNewsletters.map((issue, at) =>
      at === 1 ? restored(issue) : issue,
    ),
  },
};
