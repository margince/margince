// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, expect, it } from "vitest";
import { Heading } from "../design-system/heading";
import { meFixture } from "../testing/mefixture";
import { StoryProviders, storyQueryClient } from "../testing/story-utils";
import { systemTask } from "../testing/systemtext.fixture";
import { TaskDetailReading, TaskDetailTitle } from "./taskdetailtext";

afterEach(cleanup);

it("reads a system task's subject and body in the reader's language", () => {
  const client = storyQueryClient();
  client.setQueryData(["me"], meFixture());
  render(
    <StoryProviders client={client} locale="vi">
      <Heading size="large" as="h2">
        <TaskDetailTitle task={systemTask} />
      </Heading>
      <TaskDetailReading task={systemTask} />
    </StoryProviders>,
  );

  expect(
    screen.getByText(systemTask.system_display?.subject ?? ""),
  ).toBeInTheDocument();
  expect(
    screen.getByText(systemTask.system_display?.body ?? ""),
  ).toBeInTheDocument();
});
