// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { components } from "../api/schema";
import { Triage } from "../features/brief/brief.focus";
import type { TaskType } from "../lib/tasktype";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "./story-utils";

type WorklistItem = components["schemas"]["WorklistItem"];

/** The day's cards with the one at `at` in hand. */
export function triageOf(
  rows: WorklistItem[],
  at: number,
  onChoose: (item: WorklistItem) => void = () => {},
) {
  const lead = rows[at];
  if (lead === undefined) throw new Error("no row at that position");
  return (
    <StoryProviders>
      <Triage
        rows={rows}
        at={at}
        lead={lead}
        onChoose={onChoose}
        onOpenEmail={() => {}}
        onContext={() => {}}
      />
    </StoryProviders>
  );
}

/** The reads a task card makes: the task, the call it came from and its contact. */
export function stubTaskReads({
  taskId,
  title,
  contactId,
  taskType,
  replyChannel = null,
  primaryEmail = "alice@example.com",
}: Readonly<{
  taskId: string;
  title: string | undefined;
  contactId: string;
  taskType: TaskType;
  replyChannel?: "email" | "call" | null;
  primaryEmail?: string | null;
}>) {
  installFetchStub({
    "GET /me": meRoute({ activity: ["read"] }, { roles: ["rep"] }),
    [`GET /activities/${taskId}`]: () =>
      jsonResponse({
        id: taskId,
        kind: "task",
        subject: title,
        occurred_at: "2026-09-08T09:00:00Z",
        is_done: false,
        task_type: taskType,
        reply_channel: replyChannel,
        source_activity_id: "call-1",
        links: [{ entity_type: "contact", entity_id: contactId }],
        // Only a mail task names a target; a call finds its contact by link.
        ...(taskType === "reach_out" || taskType === "reply"
          ? {
              email_target: {
                entity_type: "contact",
                entity_id: contactId,
                ...(primaryEmail ? {} : { refusal: "no_address" }),
              },
            }
          : {}),
      }),
    "GET /activities/call-1": () =>
      jsonResponse({
        id: "call-1",
        kind: "call",
        content_state: "available",
        occurred_at: "2026-09-08T08:00:00Z",
      }),
    [`GET /contacts/${contactId}`]: () =>
      jsonResponse({
        id: contactId,
        full_name: "Alice Brandt",
        primary_email: primaryEmail,
        phones: [{ id: "ph-1", phone: "+491517654321", is_primary: true }],
      }),
  });
}
