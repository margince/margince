// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { CompanyZoneProvider } from "../lib/companyzone";
import { ViewerZoneProvider } from "../lib/viewerzone";
import {
  installFetchStub,
  meRoute,
  StoryProviders,
} from "../testing/story-utils";
import { TaskTerms } from "./taskassignee";

afterEach(cleanup);

const READER = "00000000-0000-4000-8000-000000000001";

function draw(task: Parameters<typeof TaskTerms>[0]["task"]) {
  installFetchStub({ "GET /me": meRoute({ activity: ["read"] }) });
  render(
    <StoryProviders>
      <p>
        <TaskTerms task={task} />
      </p>
    </StoryProviders>,
  );
}

describe("a task's terms", () => {
  it("names the reader as the assignee beside the due day", async () => {
    draw({
      assignee_id: READER,
      due_at: "2026-12-06T16:59:59Z",
      due_has_time: false,
    });

    expect(await screen.findByText(/^You · Due /)).toBeInTheDocument();
  });

  it("names the company's day a task with only a date is due", async () => {
    installFetchStub({ "GET /me": meRoute({ activity: ["read"] }) });
    // The end of 3 Dec in Berlin is already 4 Dec in Ho Chi Minh City.
    render(
      <StoryProviders>
        <ViewerZoneProvider zone="Asia/Ho_Chi_Minh">
          <CompanyZoneProvider zone="Europe/Berlin">
            <p>
              <TaskTerms
                task={{
                  assignee_id: null,
                  due_at: "2026-12-03T22:59:59Z",
                  due_has_time: false,
                }}
              />
            </p>
          </CompanyZoneProvider>
        </ViewerZoneProvider>
      </StoryProviders>,
    );

    expect(await screen.findByText(/Due 03\/12\/2026/)).toBeInTheDocument();
  });

  it("says Unassigned beside an undated task", async () => {
    draw({ assignee_id: null, due_at: null });

    expect(await screen.findByText(/^Unassigned · /)).toBeInTheDocument();
  });
});
