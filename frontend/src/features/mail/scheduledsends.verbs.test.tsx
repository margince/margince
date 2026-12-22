/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, render } from "@testing-library/react";
import { afterEach, expect, it } from "vitest";
import { ToastProvider } from "../../design-system/toast";
import { browserZone } from "../../format/timezone";
import { LocaleProvider } from "../../i18n";
import type { ScheduledSend } from "./scheduledqueue";
import { RowVerbs, VerbFaces } from "./scheduledsends.verbs";

afterEach(cleanup);

const waiting: ScheduledSend = {
  id: "019f7e65-fbf7-7114-b114-40af4af63ae8",
  status: "scheduled",
  scheduled_at: "2026-09-01T07:00:00Z",
  scheduled_tz: browserZone(),
  subject: "The renewal quote",
  to: ["ceo@acme.test"],
  version: 3,
  created_at: "2026-08-20T09:00:00Z",
  updated_at: "2026-08-20T09:00:00Z",
};

// Every kind of row that draws a leading verb, one per verb the page can show.
const ROWS: readonly ScheduledSend[] = [
  waiting,
  { ...waiting, status: "held", held_reason: "consent_withdrawn" },
  {
    ...waiting,
    status: "released",
    delivery_status: "parked",
    can_send_again: true,
  },
  {
    ...waiting,
    status: "released",
    delivery_status: "in_progress",
    delivery_handover_started: false,
    can_retry_delivery: true,
  },
];

function words(container: HTMLElement, selector: string): string[] {
  return [...container.querySelectorAll<HTMLElement>(selector)].map(
    (button) => button.querySelector("[aria-hidden]")?.textContent ?? "",
  );
}

// The panel's verb column is sized by VerbFaces alone, so a leading verb it
// does not hold could be wider than the column.
it("holds every leading verb a row can show among the faces that size the column", () => {
  const { container } = render(
    <QueryClientProvider client={new QueryClient()}>
      <LocaleProvider initial="en">
        <ToastProvider>
          <ul>
            <VerbFaces />
          </ul>
          {ROWS.map((send) => (
            <RowVerbs
              key={send.delivery_status ?? send.status}
              send={send}
              now={new Date("2026-08-31T10:00:00Z")}
              movePending={false}
              onMove={() => {}}
              onEdit={() => {}}
              onDelete={() => {}}
            />
          ))}
        </ToastProvider>
      </LocaleProvider>
    </QueryClientProvider>,
  );
  const faces = [
    ...container.querySelectorAll(".scheduledsends-sizer button"),
  ].map((button) => button.textContent);
  const leading = words(
    container,
    ".scheduledsends-verbs > button, .scheduledsends-verbs > .btn-shell > button",
  );
  expect(leading).toHaveLength(ROWS.length);
  expect(new Set(leading)).toEqual(new Set(faces));
});
