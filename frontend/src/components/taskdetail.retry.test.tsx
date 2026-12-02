/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { act, cleanup, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, test } from "vitest";
import { en } from "../i18n/en";
import { taskWriteKeys } from "../lib/activitykeys";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
  storyQueryClient,
} from "../testing/story-utils";
import { TaskDetailDialog, useTaskUpdate } from "./taskactions";

afterEach(cleanup);

const SUBJECT = "Send the comparison sheet";

function Dialog() {
  const update = useTaskUpdate(taskWriteKeys("contact", "c-1"));
  return (
    <TaskDetailDialog
      activityId="task-1"
      readOnly={false}
      onClose={() => {}}
      update={update}
      openerFor={() => undefined}
    />
  );
}

test("a failed re-read of a shown task holds its Retry busy while the next read is out", async () => {
  let reads = 0;
  installFetchStub({
    "GET /me": meRoute({ activity: ["read", "update"] }),
    "GET /activities/task-1": () => {
      reads += 1;
      if (reads === 1) {
        return jsonResponse({
          id: "task-1",
          kind: "task",
          writable: true,
          subject: SUBJECT,
          occurred_at: "2026-09-08T09:00:00Z",
          is_done: false,
          version: 3,
        });
      }
      return reads === 2
        ? jsonResponse({ title: "Unavailable", status: 503 }, 503)
        : new Promise<Response>(() => {});
    },
  });
  const client = storyQueryClient();
  const user = userEvent.setup();
  render(
    <StoryProviders client={client}>
      <Dialog />
    </StoryProviders>,
  );
  await screen.findAllByText(SUBJECT);
  await act(() => client.refetchQueries({ type: "active" }));

  const retry = await screen.findByRole("button", { name: en["common.retry"] });
  expect(retry.getAttribute("aria-busy")).toBeNull();
  await user.click(retry);

  await waitFor(() => expect(retry.getAttribute("aria-busy")).toBe("true"));
  expect(reads).toBe(3);
});
