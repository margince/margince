/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import "@testing-library/jest-dom/vitest";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, it, vi } from "vitest";
import { ToastProvider } from "../../design-system/toast";
import { browserZone } from "../../format/timezone";
import { LocaleProvider } from "../../i18n";
import { en, type MessageKey } from "../../i18n/en";
import { OpenSourceProvider } from "../../lib/opensource";
import type { ScheduledSend } from "./scheduledqueue";
import { SendRow } from "./scheduledsends.row";

afterEach(cleanup);

const SENT: ScheduledSend = {
  id: "019f7e65-fbf7-7114-b114-40af4af63d01",
  activity_id: "019f7e65-fbf7-7114-b114-40af4af63d00",
  status: "sent",
  delivery_status: "sent",
  sent_at: "2026-09-01T07:00:05Z",
  scheduled_at: "2026-09-01T07:00:00Z",
  scheduled_tz: browserZone(),
  subject: "The renewal quote",
  to: ["ceo@acme.test"],
  version: 3,
  created_at: "2026-08-20T09:00:00Z",
  updated_at: "2026-09-01T08:30:00Z",
  can_send_again: false,
  can_retry_delivery: false,
  can_cancel_delivery: false,
};

const stopped = (
  status: ScheduledSend["status"],
  delivery_status: ScheduledSend["delivery_status"],
): ScheduledSend => ({ ...SENT, status, delivery_status, sent_at: null });

function mountRow(send: ScheduledSend) {
  const openSource = vi.fn();
  render(
    <QueryClientProvider client={new QueryClient()}>
      <LocaleProvider initial="en">
        <ToastProvider>
          <OpenSourceProvider openSource={openSource}>
            <ul>
              <SendRow
                send={send}
                readerZone={browserZone()}
                now={new Date("2026-09-02T10:00:00Z")}
                tab="history"
                isNext={false}
                movePending={false}
                onMove={() => {}}
                onEdit={() => {}}
                onDelete={() => {}}
              />
            </ul>
          </OpenSourceProvider>
        </ToastProvider>
      </LocaleProvider>
    </QueryClientProvider>,
  );
  return openSource;
}

const openCopy = {
  name: en["sched.openSentFor"].replace("{subject}", SENT.subject),
};

it.each<[string, ScheduledSend, MessageKey]>([
  ["sent by hand", stopped("released", "sent_by_hand"), "email.sentByHand"],
  [
    "discarded, then sent by hand",
    stopped("cancelled", "sent_by_hand"),
    "email.sentByHand",
  ],
  [
    "stopped by its sender",
    stopped("cancelled", "stopped_by_sender"),
    "sched.status.stoppedBySender",
  ],
  [
    "stopped for privacy",
    stopped("released", "privacy_stopped"),
    "sched.status.privacyStopped",
  ],
  ["sent", SENT, "sched.status.sent"],
])(
  "says on its History row that a message was %s, and offers no verb",
  (_, send, label) => {
    mountRow(send);
    expect(screen.getByText(en[label])).toBeTruthy();
    expect(document.querySelector(".scheduledsends-verbs")).toBeNull();
  },
);

it.each([
  ["its sender stopped", "stopped_by_sender"],
  ["discarded and then resumed", "in_progress"],
] as const)(
  "links no copy of a message %s, as none has left",
  (_, delivery_status) => {
    mountRow(stopped("cancelled", delivery_status));
    expect(screen.getByText(SENT.subject)).toBeTruthy();
    expect(screen.queryByRole("button")).toBeNull();
  },
);

it.each(["sent_by_hand", "privacy_stopped"] as const)(
  "opens a %s message without calling it a sent copy",
  async (delivery_status) => {
    const user = userEvent.setup();
    const openSource = mountRow(stopped("released", delivery_status));
    expect(screen.queryByRole("button", openCopy)).toBeNull();
    await user.click(
      screen.getByRole("button", {
        name: en["sched.openMessageFor"].replace("{subject}", SENT.subject),
      }),
    );
    expect(openSource).toHaveBeenCalledWith(SENT.activity_id);
  },
);

it("places a sent message with no recorded moment by its last change", async () => {
  const user = userEvent.setup();
  const openSource = mountRow({ ...SENT, sent_at: null });
  expect(document.querySelector("time")).toHaveAttribute(
    "datetime",
    SENT.updated_at,
  );
  expect(document.body.textContent).not.toMatch(/Invalid|NaN/);
  await user.click(screen.getByRole("button", openCopy));
  expect(openSource).toHaveBeenCalledWith(SENT.activity_id);
});
