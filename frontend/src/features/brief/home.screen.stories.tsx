// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { DealAction } from "../../components/homedealaction";
import { useLocale, useT } from "../../i18n";
import { taskRow as listTask, meetingRow } from "../../testing/brief.fixtures";
import { dealRow, homeDeals, taskRow } from "../../testing/home.fixtures";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { MeetingRow } from "./brief.schedule";
import { taskName } from "./brief.taskcard";
import { HomeScreen } from "./home";
import { HomeDealDetail } from "./home.detail";
import { HomeMeetings } from "./home.meetings";
import { useOtherVerbs } from "./home.otherverbs";
import { HomeTop } from "./home.top";
import "./home.css";

// Home's own parts and the whole screen, each on the one Home read.
const meta: Meta = {
  title: "Shell/Home/Screen",
  parameters: { layout: "padded" },
  // Every part reads the session, and the screen reads the day too.
  beforeEach: () => {
    installFetchStub({
      "GET /me": meRoute({}),
      "GET /home/deals": () => jsonResponse({ ...day, meetings: [meeting] }),
    });
  },
  decorators: [
    (Story) => (
      <StoryProviders>
        <Story />
      </StoryProviders>
    ),
  ],
};
export default meta;

type Story = StoryObj;

const call = {
  kind: "call",
  label: { verb: "Call", object: "Ruth Keller" },
} as const;
const pilot = dealRow("a", "act_now", { name: "Pilot rollout", action: call });
const audit = dealRow("b", "review", { name: "Quarterly audit", rank: 2 });
const framework = dealRow("c", "waiting", {
  name: "Framework agreement",
  reader_role: "account_owner",
  colleague: { answering: { id: "u2", name: "Anna Weber" } },
  rank: 3,
});
const rows = [pilot, audit, framework];
const day = homeDeals(rows, [taskRow("t1", "Send the signed order form")]);
const answered = { pending: false, refreshFailedSince: undefined };
const meeting = meetingRow("m1", false);

function WholeScreen() {
  return (
    <HomeScreen
      dials={null}
      firstName="Sam"
      doneForYou={null}
      onOpenMeeting={() => {}}
    />
  );
}

export const Screen: Story = { render: () => <WholeScreen /> };

export const Top: Story = {
  render: () => <HomeTop data={day} firstName="Sam" dials={null} />,
};

export const Meetings: Story = {
  render: () => (
    <HomeMeetings
      items={[meeting]}
      section={{ state: "loaded" }}
      read={{ ...answered, refreshFailed: false, onRetry: () => {} }}
      onOpenMeeting={() => {}}
    />
  ),
};

export const NextMeetingRow: Story = {
  render: () => (
    <MeetingRow
      item={meeting}
      started={false}
      onOpenMeeting={() => {}}
      onPrepare={() => {}}
      countdownFrom={Date.parse("2026-09-03T08:00:00Z")}
    />
  ),
};

export const WaitingDealDetail: Story = {
  render: () => <HomeDealDetail row={framework} />,
};

export const DealMainAction: Story = {
  render: () => (
    <DealAction row={pilot} onOpen={() => {}} onOpenTask={() => {}} />
  ),
};

function OtherVerbs() {
  const { action, aside } = useOtherVerbs(
    {
      ...taskRow("t1", "Send the signed order form"),
      dispositions: ["snooze", "not_mine"],
    },
    () => {},
  );
  return (
    <p style={{ display: "flex", gap: "var(--space-3)" }}>
      {action}
      {aside}
    </p>
  );
}

export const OtherWorkVerbs: Story = { render: () => <OtherVerbs /> };

function TaskNames() {
  const t = useT();
  const { locale } = useLocale();
  return (
    <p>
      {taskName(
        listTask("t9", "Prepare the revised comparison sheet"),
        undefined,
        t,
        locale,
      )}
    </p>
  );
}

export const TaskName: Story = {
  render: () => <TaskNames />,
};

export const Priority: Story = {
  render: () => (
    <HomeTop
      firstName="Sam"
      dials={null}
      data={{
        ...day,
        review: {
          coverage: "complete",
          first: "activity:456f07ca-bbe2-47d6-98a5-6ef1fad00abc",
          decisions: [
            {
              obligation: "activity:456f07ca-bbe2-47d6-98a5-6ef1fad00abc",
              action: "act",
              why: "Send the signed order to Ruth before her noon review.",
            },
          ],
        },
      }}
    />
  ),
};
export const AwaitingReview: Story = {
  render: () => (
    <HomeTop
      firstName="Sam"
      dials={null}
      data={{ ...day, review: { coverage: "unavailable", decisions: [] } }}
    />
  ),
};
