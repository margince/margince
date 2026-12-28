// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import type { ReactNode } from "react";
import { expect, userEvent, within } from "storybook/test";
import { ToastProvider, ToastRegion } from "../design-system/toast";
import { en as englishCopy } from "../i18n/en";
import { NotificationCentre } from "./notificationcentre";
import {
  AGENT_ORIGIN,
  bellStage,
  centreHeading,
  hoursAgo,
  markAllRead,
  type Notice,
  notice,
  noticesRoute,
  openCentre,
  refusal,
  settlingRoutes,
  stageMoveNotice,
} from "./notifications.storykit";

// The centre is reached only through the bell, so each story mounts the bell
// on one answer of the notice endpoint and opens it.
const meta: Meta<typeof NotificationCentre> = {
  title: "Shell/Notification centre",
  component: NotificationCentre,
  parameters: { layout: "fullscreen" },
};
export default meta;
type Story = StoryObj<typeof NotificationCentre>;

const DEAL = "22222222-2222-4222-8222-222222222222";

const busyDay: Notice[] = [
  stageMoveNotice(
    "n1",
    {
      deal: "Northwind rollout",
      from: "Proposal",
      to: "Negotiation",
      by: "Lena Brandt",
    },
    { created_at: hoursAgo(0.2), target: { type: "deal", id: DEAL } },
  ),
  notice("n2", "Is boris@customer.example a contact worth keeping?", {
    kind: "approval_pending",
    created_at: hoursAgo(1),
    target: { type: "approval", id: "55555555-5555-4555-8555-555555555555" },
  }),
  notice("n3", "A draft is ready for you", {
    kind: "buyer_activity",
    created_at: hoursAgo(2),
    body: "Written against the last three replies on this deal.",
    target: { type: "deal", id: DEAL },
    origin: AGENT_ORIGIN,
  }),
  notice("n4", "Background correction stopped: Folding address domains", {
    kind: "data_task_failed",
    created_at: hoursAgo(5),
    body: "It stopped at step fold after 5 failed attempts in a row and will not run again on its own. Open System health to retry it once the cause is fixed.",
    target: { type: "data_task", id: "66666666-6666-4666-8666-666666666666" },
  }),
  notice("n5", "Anna Weber booked Discovery call", {
    kind: "booking_made",
    created_at: hoursAgo(27),
    body: "Thursday at 10:00, your time.",
  }),
  notice("n6", "A lead is past its deadline", {
    created_at: hoursAgo(30),
    target: { type: "lead", id: "11111111-1111-4111-8111-111111111111" },
  }),
  notice("n7", "Your mailbox stopped answering", {
    kind: "capture_backlog_stalled",
    created_at: hoursAgo(100),
    read_at: hoursAgo(99),
  }),
  notice("n8", "Project Atlas is back on track", {
    kind: "project_health_ai",
    created_at: hoursAgo(200),
    read_at: hoursAgo(190),
  }),
];

// Unread first, grouped by day, ending with the way into the read rest.
export const ManyUnread: Story = {
  render: bellStage(noticesRoute(busyDay)),
  play: openCentre,
};

export const ManyUnreadDark: Story = {
  ...ManyUnread,
  globals: { theme: "dark" },
};

export const AllOfIt: Story = {
  render: bellStage(noticesRoute(busyDay)),
  play: async (context) => {
    // state: the All view is a choice the reader makes inside the open centre
    await openCentre(context);
    await userEvent.click(
      within(document.body).getByRole("button", {
        name: englishCopy["notifications.filter.all"],
      }),
    );
  },
};

// Nothing waiting: the centre starts on All and offers no bulk settle.
export const NothingWaiting: Story = {
  render: bellStage(
    noticesRoute(
      busyDay.map((row) => ({ ...row, read_at: hoursAgo(0), counted: false })),
    ),
  ),
  play: openCentre,
};

export const OnlyOne: Story = {
  render: bellStage(
    noticesRoute([
      notice("n1", "Is boris@customer.example a contact worth keeping?", {
        kind: "approval_pending",
        target: {
          type: "approval",
          id: "55555555-5555-4555-8555-555555555555",
        },
      }),
    ]),
  ),
  play: openCentre,
};

export const NothingEverRaised: Story = {
  render: bellStage(noticesRoute([])),
  play: openCentre,
};

export const Loading: Story = {
  render: bellStage({
    "GET /notices": () => new Promise<Response>(() => undefined),
  }),
  play: openCentre,
};

export const LoadFailed: Story = {
  render: bellStage({ "GET /notices": () => refusal() }),
  play: openCentre,
};

export const MarkOneRefused: Story = {
  render: bellStage({
    ...noticesRoute(busyDay),
    "POST /notices/n2/read": () => refusal(),
  }),
  play: async (context) => {
    // state: a refused settle follows only a press on the row's check
    await openCentre(context);
    const body = within(document.body);
    const subject = await body.findByText(
      "Is boris@customer.example a contact worth keeping?",
    );
    const row = subject.closest("li") as HTMLElement;
    await userEvent.click(
      within(row).getByRole("button", {
        name: englishCopy["notifications.markRead"],
      }),
    );
    await expect(
      await within(row).findByText(englishCopy["notifications.markReadFailed"]),
    ).toBeVisible();
  },
};

export const MarkAllRefused: Story = {
  render: bellStage({
    ...noticesRoute(busyDay),
    "POST /notices/read-all": () => refusal(),
  }),
  play: async (context) => {
    // state: a refused bulk settle follows only a press on Mark all read
    await openCentre(context);
    await userEvent.click(
      within(document.body).getByRole("button", {
        name: englishCopy["notifications.markAllRead"],
      }),
    );
  },
};

const withToasts = (bell: ReactNode) => (
  <ToastProvider>
    {bell}
    <ToastRegion />
  </ToastProvider>
);

// Everything settled, with the toast that offers the way back.
export const MarkedAllRead: Story = {
  // Built per render, so a story opened again starts unread again.
  render: () => bellStage(settlingRoutes(busyDay), withToasts)(),
  play: async (context) => {
    // state: the toast follows only a press on Mark all read
    await openCentre(context);
    await markAllRead();
  },
};

export const MarkedAllReadDark: Story = {
  ...MarkedAllRead,
  globals: { theme: "dark" },
};

export const UndoRefused: Story = {
  render: () =>
    bellStage(
      {
        ...settlingRoutes(busyDay),
        "POST /notices/read-all/press-1/undo": () => refusal(),
      },
      withToasts,
    )(),
  play: async (context) => {
    // state: a refused undo follows only a press on the toast's Undo
    await openCentre(context);
    await markAllRead();
    const page = within(document.body);
    await userEvent.click(
      page.getByRole("button", { name: englishCopy["common.undo"] }),
    );
    await page.findByText(englishCopy["notifications.undoMarkAllFailed"]);
  },
};

// On a phone the centre is a full-screen sheet with its head pinned.
export const PhoneSheet: Story = {
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
  render: bellStage(noticesRoute(busyDay)),
  play: async (context) => {
    // browser: portal-focus, the sheet opens with focus on its heading
    await openCentre(context);
    const sheet = await within(document.body).findByRole("dialog", {
      name: englishCopy["notifications.centre"],
    });
    await expect(document.activeElement).toBe(await centreHeading());
    await expect(sheet.getBoundingClientRect().width).toBeCloseTo(
      window.innerWidth,
      0,
    );
  },
};

export const PhoneSheetDark: Story = {
  ...PhoneSheet,
  tags: ["uat-phone"],
  globals: { viewport: { value: "phone" }, theme: "dark" },
};

export const PhoneNothingEverRaised: Story = {
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
  render: bellStage(noticesRoute([])),
  play: openCentre,
};

export const PhoneMarkedAllRead: Story = {
  ...MarkedAllRead,
  tags: ["uat-phone"],
  globals: { viewport: { value: "phone" } },
};
