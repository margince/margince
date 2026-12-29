// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { userEvent, within } from "storybook/test";
import { en } from "../../i18n/en";
import {
  type PreviewFor,
  type Row,
  scheduledRoutes,
} from "../../testing/scheduledsends.answers";
import {
  allowedPreview,
  refusedPreview,
} from "../../testing/sendpermission.testkit";
import {
  installFetchStub,
  jsonResponse,
  StoryProviders,
} from "../../testing/story-utils";
import { ScheduledSendsScreen } from "./scheduledsends";
import { DaySurface } from "./scheduledsends.days";
import { SendRow } from "./scheduledsends.row";

// The sender's own queue, so none of these stories is about a role. Three tabs:
// Upcoming, what still goes out; Needs you, what waits on the rep; History.
const meta: Meta = {
  title: "Records/Scheduled messages",
  parameters: { layout: "padded" },
};
export default meta;

type Story = StoryObj;

// Every moment is stated in the reader's own zone unless the send names another,
// so the fixtures below carry the browser's — except `crossZone`, which is the
// case the row has to explain rather than silently re-render.
const readerZone = Intl.DateTimeFormat().resolvedOptions().timeZone;

// Moments are built from the clock the story opens on, so the timeline always
// has a today, a tomorrow and a later day to show.
function inDays(days: number, hour: number): string {
  const at = new Date();
  at.setDate(at.getDate() + days);
  at.setHours(hour, 0, 0, 0);
  return at.toISOString();
}

const waiting = {
  id: "019f7e65-fbf7-7114-b114-40af4af63ae8",
  status: "scheduled",
  scheduled_at: inDays(1, 9),
  scheduled_tz: readerZone,
  subject: "The renewal quote",
  body: "Hi, attached is the renewal quote we discussed on Thursday.\nBest regards",
  to: ["ceo@acme.example"],
  version: 3,
  created_at: "2026-08-20T09:00:00Z",
  updated_at: "2026-08-20T09:00:00Z",
};

// Stopped at fire, and the row says why in words: `consent_withdrawn` is a wire
// token, and a rep cannot act on a wire token.
const held = {
  ...waiting,
  id: "019f7e65-fbf7-7114-b114-40af4af63ae9",
  status: "held",
  scheduled_at: inDays(-1, 17),
  held_reason: "consent_withdrawn",
  subject: "The follow-up",
  to: ["ops@acme.example", "cfo@acme.example", "legal@acme.example"],
  recipient_contacts: [
    {
      address: "ops@acme.example",
      contact: {
        id: "contact-1",
        name: "Lena Fischer",
        company_name: "Brandt GmbH",
      },
    },
  ],
};

// Picked in another zone, which the row NAMES. A rep who scheduled 09:00 from
// Berlin and reads from Hanoi must not be shown 14:00 with no explanation, and
// must not be shown 09:00 with no zone either.
const laterThisWeek = {
  ...waiting,
  id: "019f7e65-fbf7-7114-b114-40af4af63af1",
  scheduled_at: inDays(4, 14),
  subject: "The onboarding checklist",
};

const crossZone = {
  ...waiting,
  id: "019f7e65-fbf7-7114-b114-40af4af63aeb",
  scheduled_at: inDays(1, 15),
  scheduled_tz: readerZone === "Asia/Tokyo" ? "Europe/Berlin" : "Asia/Tokyo",
  subject: "The board update",
};

const settled = [
  {
    ...waiting,
    id: "019f7e65-fbf7-7114-b114-40af4af63aec",
    status: "sent",
    subject: "Last week's summary",
  },
  {
    ...waiting,
    id: "019f7e65-fbf7-7114-b114-40af4af63aed",
    status: "cancelled",
    subject: "The price change note",
  },
  {
    ...waiting,
    id: "019f7e65-fbf7-7114-b114-40af4af63aee",
    status: "released",
    delivery_status: "sent_by_hand",
    subject: "The pilot agenda",
  },
  {
    ...waiting,
    id: "019f7e65-fbf7-7114-b114-40af4af63aef",
    status: "cancelled",
    delivery_status: "stopped_by_sender",
    subject: "The workshop invitation",
  },
];

const MAILBOX = {
  data: [
    { id: "m1", provider: "gmail", status: "connected", can_backfill: true },
  ],
};

function stubQueue<R extends Row>(rows: readonly R[], mailbox = true): void {
  installFetchStub({
    ...scheduledRoutes(() => rows),
    "GET /connectors": () => jsonResponse(mailbox ? MAILBOX : { data: [] }),
  });
}

async function openRowMenu(canvasElement: HTMLElement, subject: string) {
  await userEvent.click(
    await within(canvasElement).findByRole("button", {
      name: `Actions for ${subject}`,
    }),
  );
}

const HELD_REASONS = [
  "consent_withdrawn",
  "sender_inactive",
  "missed_window",
  "timer_exhausted",
  "send_refused",
  "passport_revoked",
  "followup_settled",
  "meeting_canceled",
  "recipient_stopped",
  "recipient_replied",
  "sent_by_hand",
] as const;

const LONG_SUBJECT =
  "Revised master services agreement with the updated liability cap, the new data processing annex and the renewal terms";

function storyId(n: number): string {
  return `019f7e65-fbf7-7114-b114-${String(n).padStart(12, "0")}`;
}

// The page at its longest: many days, long subjects, several recipients, and
// every reason a message can be held.
function longQueue() {
  const upcoming = Array.from({ length: 16 }, (_, n) => ({
    ...waiting,
    id: storyId(n),
    scheduled_at: inDays(Math.floor(n / 3), 8 + (n % 3) * 3),
    subject: n % 5 === 2 ? LONG_SUBJECT : `Follow-up ${n + 1} on the renewal`,
    to: n % 4 === 0 ? held.to : waiting.to,
  }));
  const heldRows = HELD_REASONS.map((reason, n) => ({
    ...held,
    id: storyId(100 + n),
    held_reason: reason,
    scheduled_at: inDays(-1 - (n % 3), 9 + n),
    subject: `Held: ${reason.replaceAll("_", " ")}`,
  }));
  const history = Array.from({ length: 12 }, (_, n) => ({
    ...waiting,
    id: storyId(200 + n),
    status: n % 4 === 3 ? "cancelled" : "sent",
    scheduled_at: inDays(-2 - n, 9),
    sent_at: inDays(-2 - n, 9),
    updated_at: inDays(-2 - n, 9),
    subject: n === 1 ? LONG_SUBJECT : `Weekly summary ${n + 1}`,
  }));
  return [...upcoming, ...heldRows, ...history];
}

function Screen() {
  return (
    <StoryProviders>
      <ScheduledSendsScreen />
    </StoryProviders>
  );
}

export const FullQueue: Story = {
  render: () => {
    stubQueue([held, waiting, laterThisWeek, crossZone, ...settled]);
    return <Screen />;
  },
};

// The two verbs a waiting message offers. Only the queue proper carries them: a
// message that has gone offers neither, because the server would refuse both.
export const OnlyWaiting: Story = {
  render: () => {
    stubQueue([waiting, laterThisWeek, crossZone]);
    return <Screen />;
  },
};

// Moving is unconfirmed. The three common moments are one press.
// The picker below them starts at the send's own moment, so saving it untouched moves nothing.
export const MovingAMessage: Story = {
  render: () => {
    stubQueue([waiting]);
    return <Screen />;
  },
  play: async ({ canvasElement }) => {
    // state: the move control opens from the row's Reschedule button, which no arg presses
    const canvas = within(canvasElement);
    await userEvent.click(
      await canvas.findByRole("button", { name: /Reschedule: / }),
    );
    await within(document.body).findByRole("dialog", {
      name: `${en["sched.move"]}: ${waiting.subject}`,
    });
  },
};

// Deleting is confirmed. A moved message can be moved back, but a deleted one
// has to be written again, because the approval it carried does not survive.
export const DeleteConfirm: Story = {
  render: () => {
    stubQueue([waiting]);
    return <Screen />;
  },
  play: async ({ canvasElement }) => {
    // state: the confirmation opens from Delete in the row's menu, which no arg presses
    await openRowMenu(canvasElement, waiting.subject);
    await userEvent.click(
      await within(document.body).findByRole("button", { name: /Delete: / }),
    );
    await within(document.body).findByRole("dialog");
  },
};

// One empty page, not three empty tabs: how to schedule, and where to start.
export const NothingScheduled: Story = {
  render: () => {
    stubQueue([]);
    return <Screen />;
  },
};
export const NothingScheduledPhone: Story = {
  ...NothingScheduled,
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
};

/** With no mailbox to send from, the page sends the reader to connect one. */
export const NothingScheduledNoMailbox: Story = {
  render: () => {
    stubQueue([], false);
    return <Screen />;
  },
};

/** The first read, drawn in the page's own shape. */
export const Loading: Story = {
  render: () => {
    installFetchStub({
      "GET /scheduled-sends": () => new Promise<Response>(() => {}),
    });
    return <Screen />;
  },
};

/** The smallest queue: one message, which is also the next. */
export const OneMessage: Story = {
  render: () => {
    stubQueue([waiting]);
    return <Screen />;
  },
};

/** Every message sent or deleted: the tabs stay, and the page is not the first-run one. */
export const FinishedOnly: Story = {
  render: () => {
    stubQueue(settled);
    return <Screen />;
  },
};

const checkedQueue = [
  waiting,
  { ...laterThisWeek, to: ["stopped@acme.example"] },
  { ...crossZone, to: ["unproven@acme.example"] },
  {
    ...waiting,
    id: storyId(300),
    subject: "The one not checked",
    to: ["unchecked@acme.example"],
  },
];

const checkedAnswer: PreviewFor = ([address = ""]) => {
  if (address.startsWith("unchecked")) return undefined;
  if (address.startsWith("stopped")) {
    return refusedPreview(address, {
      reason_code: "marketing_objection",
      decided_by: "subject",
    });
  }
  if (address.startsWith("unproven")) {
    return refusedPreview(address, {
      reason_code: "no_compatible_evidence",
      decided_by: "machine",
      can_be_overruled: true,
    });
  }
  return allowedPreview([address]);
};

/** One check for the list: allowed says nothing, a stop and a gap say so, and so does no answer. */
export const SendChecks: Story = {
  render: () => {
    installFetchStub({
      ...scheduledRoutes(() => checkedQueue, checkedAnswer),
      "GET /connectors": () => jsonResponse(MAILBOX),
    });
    return <Screen />;
  },
};

export const LongQueue: Story = {
  render: () => {
    stubQueue(longQueue());
    return <Screen />;
  },
};
export const LongQueuePhone: Story = {
  ...LongQueue,
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
};

export const LongQueueGerman: Story = {
  render: () => {
    stubQueue(longQueue());
    return (
      <StoryProviders locale="de">
        <ScheduledSendsScreen />
      </StoryProviders>
    );
  },
};

/** Every held reason, each said once on its row. */
export const EveryHeldReason: Story = {
  render: () => {
    stubQueue(longQueue());
    return <Screen />;
  },
  play: async ({ canvasElement }) => {
    // state: the tab is local state that no prop reaches.
    await userEvent.click(
      await within(canvasElement).findByRole("button", {
        name: new RegExp(`^${en["sched.view.attention"]}`),
      }),
    );
  },
};

/** Edit and Delete wait in each row's menu, out of the way of Reschedule. */
export const RowMenuOpen: Story = {
  render: () => {
    stubQueue([
      {
        ...waiting,
        links: [{ entity_type: "company", entity_id: "company-1" }],
      },
      laterThisWeek,
    ]);
    return <Screen />;
  },
  play: async ({ canvasElement }) => {
    // state: the menu opens on a press, which no arg makes
    await openRowMenu(canvasElement, waiting.subject);
    await within(document.body).findByRole("button", {
      name: `Edit: ${waiting.subject}`,
    });
  },
};

// The German copy, whose length is the thing worth looking at on a row that
// already carries a subject, a recipient line, a moment, a badge and two verbs.
export const FullQueueGerman: Story = {
  render: () => {
    stubQueue([held, waiting, laterThisWeek, crossZone]);
    return (
      <StoryProviders locale="de">
        <ScheduledSendsScreen />
      </StoryProviders>
    );
  },
};

// Vietnamese words run short but carry tone marks above and below the line.
export const FullQueueVietnamese: Story = {
  render: () => {
    stubQueue([held, waiting, laterThisWeek, crossZone]);
    return (
      <StoryProviders locale="vi">
        <ScheduledSendsScreen />
      </StoryProviders>
    );
  },
};

// The Needs you tab: held messages and deliveries that gave up.
export const NeedsAttention: Story = {
  render: () => {
    stubQueue([held, waiting]);
    return <Screen />;
  },
  play: async ({ canvasElement }) => {
    // state: the tab is local state that no prop reaches.
    await userEvent.click(
      await within(canvasElement).findByRole("button", {
        // The tab's name ends in its count.
        name: new RegExp(`^${en["sched.view.attention"]}`),
      }),
    );
  },
};

async function openHistory(canvasElement: HTMLElement) {
  await userEvent.click(
    await within(canvasElement).findByRole("button", { name: /^History/ }),
  );
}

// History: what was sent, deleted or stopped.
export const History: Story = {
  render: () => {
    stubQueue([waiting, ...settled]);
    return <Screen />;
  },
  play: async ({ canvasElement }) => {
    // state: the tab is local state that no prop reaches.
    await openHistory(canvasElement);
  },
};

/** A log longer than one page ends in Load more. */
export const HistoryPaged: Story = {
  render: () => {
    stubQueue([
      waiting,
      ...Array.from({ length: 60 }, (_, n) => ({
        ...held,
        id: storyId(400 + n),
        status: "sent",
        held_reason: undefined,
        sent_at: inDays(-n, 9),
        subject: `Weekly summary ${n + 1}`,
      })),
    ]);
    return <Screen />;
  },
  play: async ({ canvasElement }) => {
    // state: the tab is local state that no prop reaches.
    await openHistory(canvasElement);
    await within(canvasElement).findByRole("button", {
      name: en["list.loadMore"],
    });
  },
};
export const HistoryPagedPhone: Story = {
  ...HistoryPaged,
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
};

const rowProps = {
  readerZone,
  now: new Date(),
  tab: "upcoming" as const,
  isNext: false,
  movePending: false,
  onMove: () => {},
  onEdit: () => {},
  onDelete: () => {},
};

export const ChangedContext: Story = {
  render: () => (
    <StoryProviders>
      <DaySurface>
        <SendRow
          {...rowProps}
          send={{ ...waiting, status: "held", held_reason: "followup_settled" }}
        />
        <SendRow
          {...rowProps}
          send={{ ...waiting, status: "held", held_reason: "meeting_canceled" }}
        />
      </DaySurface>
    </StoryProviders>
  ),
};
export const ChangedContextPhone: Story = {
  ...ChangedContext,
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
};

/** A message the composer could write again: its menu offers Edit. */
export const Editable: Story = {
  render: () => (
    <StoryProviders>
      <DaySurface>
        <SendRow
          {...rowProps}
          send={{
            ...waiting,
            status: "scheduled",
            links: [{ entity_type: "company", entity_id: "company-1" }],
          }}
        />
      </DaySurface>
    </StoryProviders>
  ),
  play: async ({ canvasElement }) => {
    // state: the menu opens on a press, which no arg makes
    await openRowMenu(canvasElement, waiting.subject);
  },
};

/** Edit refused, with the line that says why: the composer has no field for
 *  the reason given when scheduling. Delete stays. */
export const EditRefused: Story = {
  render: () => (
    <StoryProviders>
      <DaySurface>
        <SendRow
          {...rowProps}
          send={{
            ...waiting,
            status: "scheduled",
            subject: "The fair follow-up",
            links: [{ entity_type: "company", entity_id: "company-1" }],
            operator_reason: "Asked for the brochure at the fair",
          }}
        />
      </DaySurface>
    </StoryProviders>
  ),
  play: async ({ canvasElement }) => {
    // state: the menu opens on a press, which no arg makes
    await openRowMenu(canvasElement, "The fair follow-up");
  },
};
export const EditRefusedPhone: Story = {
  ...EditRefused,
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
};
