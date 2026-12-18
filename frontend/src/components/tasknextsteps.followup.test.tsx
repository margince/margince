/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { cleanup, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, it, vi } from "vitest";
import type { components } from "../api/schema";
import { en } from "../i18n/en";
import {
  type ChannelReplyProps,
  ChannelReplyProvider,
} from "../lib/channelreply";
import { WriteToProvider } from "../lib/writeto";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../testing/story-utils";
import { TaskNextSteps } from "./tasknextsteps";

type Activity = components["schemas"]["Activity"];

afterEach(cleanup);

const FOLLOW_UP: Activity = {
  occurred_precision: "instant",
  offers_email: false,
  id: "task-1",
  kind: "task",
  task_type: "review",
  subject: "Follow up on Acme",
  occurred_at: "2026-12-10T09:00:00Z",
  is_done: false,
  source_system: "overnight-reconcile",
  source_id: "d-1/mail-1",
  source_activity_id: "mail-1",
  follow_up_mail_id: "mail-2",
  links: [{ entity_type: "deal", entity_id: "d-1" }],
  source: "overnight-reconcile",
  captured_by: "agent:overnight",
  created_at: "2026-12-10T09:00:00Z",
  updated_at: "2026-12-10T09:00:00Z",
};

function show(task: Activity) {
  const replies: ChannelReplyProps[] = [];
  const writeTo = vi.fn();
  installFetchStub({
    "GET /me": meRoute({ activity: ["read"] }),
    "GET /contacts/c-1": () =>
      jsonResponse({
        id: "c-1",
        full_name: "Alice Brandt",
        primary_email: "alice@example.com",
        archived_at: null,
      }),
  });
  render(
    <StoryProviders>
      <ChannelReplyProvider
        composer={{
          reply: (props) => {
            replies.push(props);
            return <button type="button">{props.prepared?.label}</button>;
          },
          relink: () => null,
          compose: () => null,
        }}
      >
        <WriteToProvider writeTo={writeTo}>
          <TaskNextSteps task={task} />
        </WriteToProvider>
      </ChannelReplyProvider>
    </StoryProviders>,
  );
  return { replies, writeTo };
}

it("drafts the follow-up as a reply on the mail the task came from", async () => {
  const { replies } = show(FOLLOW_UP);

  const draft = await screen.findByRole("button", {
    name: en["worklist.verb.draft_follow_up_now"],
  });
  const review = screen.getByRole("link", { name: en["task.next.reviewDeal"] });
  expect(
    draft.compareDocumentPosition(review) & Node.DOCUMENT_POSITION_FOLLOWING,
  ).toBeTruthy();
  expect(replies[0]).toMatchObject({
    activityId: "mail-2",
    entityType: "deal",
    entityId: "d-1",
  });
  expect(replies[0]?.prepared?.intent).toContain(FOLLOW_UP.subject);
});

it("replies on the mail the server names, whatever source_id holds", async () => {
  const { replies } = show({ ...FOLLOW_UP, source_id: "approval-1" });

  await screen.findByRole("button", {
    name: en["worklist.verb.draft_follow_up_now"],
  });
  expect(replies[0]?.activityId).toBe("mail-2");
});

it("does not reply on the source mail when the server names none", async () => {
  const user = userEvent.setup();
  const { replies, writeTo } = show({ ...FOLLOW_UP, follow_up_mail_id: null });

  await user.click(
    await screen.findByRole("button", {
      name: en["worklist.verb.draft_follow_up_now"],
    }),
  );
  expect(replies).toHaveLength(0);
  expect(writeTo).toHaveBeenCalledWith(
    expect.objectContaining({ entityType: "deal", entityId: "d-1" }),
  );
});

it("drafts to the deal's one contact when the task names no mail", async () => {
  show({
    ...FOLLOW_UP,
    follow_up_mail_id: null,
    email_target: { entity_type: "contact", entity_id: "c-1" },
    links: [
      { entity_type: "deal", entity_id: "d-1" },
      { entity_type: "contact", entity_id: "c-1" },
    ],
  });

  expect(
    await screen.findByRole("button", { name: en["task.next.draftEmail"] }),
  ).toBeTruthy();
});

it("opens the composer on the deal when there is no mail and no one contact", async () => {
  const user = userEvent.setup();
  const { writeTo, replies } = show({
    ...FOLLOW_UP,
    follow_up_mail_id: null,
  });

  await user.click(
    await screen.findByRole("button", {
      name: en["worklist.verb.draft_follow_up_now"],
    }),
  );
  expect(replies).toHaveLength(0);
  expect(writeTo).toHaveBeenCalledWith(
    expect.objectContaining({ entityType: "deal", entityId: "d-1" }),
  );
});

it("a review task from another source keeps Review deal", async () => {
  show({ ...FOLLOW_UP, source_system: "manual", follow_up_mail_id: null });

  expect(
    await screen.findByRole("link", { name: en["task.next.reviewDeal"] }),
  ).toBeTruthy();
  expect(
    screen.queryByRole("button", {
      name: en["worklist.verb.draft_follow_up_now"],
    }),
  ).toBeNull();
});
