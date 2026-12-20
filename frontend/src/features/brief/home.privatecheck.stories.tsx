// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { dealRow } from "../../testing/home.fixtures";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { DealTasks } from "./home.detail";
import { PrivateCheck } from "./home.privatecheck";

const meta: Meta = {
  title: "Shell/Home/Coordinate",
  parameters: { layout: "padded" },
};
export default meta;

const holder = {
  id: "0198f3a1-7c42-7e0b-9d51-2a6f4b8c2d00",
  display_name: "Pat Reed",
};
const row = dealRow("pilot", "review", {
  name: "Pilot rollout",
  private_check: true,
  source: {
    kind: "task",
    task_assignee_id: holder.id,
    task_assignee: holder.display_name,
    task_title: "Confirm delivery date",
  },
});
function mount(assign: boolean) {
  installFetchStub({
    "GET /me": meRoute({
      deal: ["read"],
      activity: assign ? ["read", "create"] : ["read"],
    }),
    "GET /users": () =>
      jsonResponse({ data: [holder], page: { has_more: false } }),
    "GET /activities": () =>
      jsonResponse({ data: [], page: { has_more: false } }),
  });
  return (
    <StoryProviders>
      <PrivateCheck row={row} onOpenTask={() => {}} />
    </StoryProviders>
  );
}
export const AskColleague: StoryObj = { render: () => mount(true) };
export const CopyOnly: StoryObj = { render: () => mount(false) };
export const ExistingTask: StoryObj = {
  render: () => {
    installFetchStub({
      "GET /me": meRoute({ deal: ["read"], activity: ["read"] }),
      "GET /activities": () =>
        jsonResponse({
          data: [
            { id: "task-1", kind: "task", subject: "Confirm delivery date" },
          ],
          page: { has_more: false },
        }),
    });
    return (
      <StoryProviders>
        <DealTasks row={row} open={() => {}} />
      </StoryProviders>
    );
  },
};
