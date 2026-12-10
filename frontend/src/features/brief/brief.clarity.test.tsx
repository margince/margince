/** @vitest-environment happy-dom */
import { cleanup, screen } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { en } from "../../i18n/en";
import { readingsDay, taskRow } from "../../testing/brief.fixtures";
import { jsonResponse, render, stubApi } from "../../testing/brief.testkit";
import { BriefScreen } from "./brief";

afterEach(async () => {
  cleanup();
  // Reads still in flight log when they land; let them do it while the file runs.
  await new Promise((resolve) => setTimeout(resolve, 50));
  vi.unstubAllGlobals();
});

it("keeps the summary visible and leaves informational notices to the Worklist", async () => {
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
  // The strip's own label, read from the catalog: this test is about WHERE the
  // readings sit, so a literal copy of their name would fail every time the
  // words changed without the placement having moved at all.
  const summary = await screen.findByRole("region", {
    name: en["brief.readings.label"],
  });
  expect(summary.closest("details")).toBeNull();
  expect(summary.closest(".brief-overview")).toBeTruthy();
  // A notice is read on the Worklist; Home keeps to the day's priorities.
  expect(container.textContent).not.toContain("Northstar");
  expect(container.textContent).not.toContain("Some work may be missing");
});
