/** @vitest-environment happy-dom */
import { cleanup, screen } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { readingsDay, taskRow } from "../../testing/brief.fixtures";
import { jsonResponse, render, stubApi } from "../../testing/brief.testkit";
import { BriefScreen } from "./brief";

// This file places the summary; it does not test the idle preload. That preload
// imports several chunks after the one case ends, and a worker that closes
// mid-import fails the shard with a teardown error.
vi.mock("./brief.deferred", async (importOriginal) => ({
  ...(await importOriginal<typeof import("./brief.deferred")>()),
  warmWhenIdle: () => {},
}));

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

it("leaves informational notices to the Worklist", async () => {
  const task = taskRow("task-one", "Send the promised comparison");
  const notice = {
    ...taskRow("notice-one", "Northstar"),
    source: "notice" as const,
    category: "system" as const,
    level: 5,
    urgent: false,
    detail: "Obsolete delivery text",
    notice_origin: {
      event_id: "stage-event",
      actor_type: "human",
      actor_id: "human:colleague",
      actor_name: "Dana Weiss",
      occurred_at: "2026-09-07T10:00:00Z",
      stage_change: { from_name: "Qualified", to_name: "Won" },
    },
    actions: ["acknowledge" as const],
  };
  stubApi({
    "GET /worklist": () =>
      jsonResponse({
        ...readingsDay({}, [task, notice]),
        focus: { items: [task], total: 1, urgent_remaining: 0 },
      }),
  });
  const { container } = render(<BriefScreen />);
  await screen.findAllByText("Send the promised comparison");
  // A notice is read on the Worklist; Home keeps to the day's priorities.
  expect(container.textContent).not.toContain("Northstar");
  expect(container.textContent).not.toContain("Some work may be missing");
});
