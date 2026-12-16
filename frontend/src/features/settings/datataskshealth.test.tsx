/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import "@testing-library/jest-dom/vitest";
import { cleanup, fireEvent, screen, waitFor } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { en as englishCopy } from "../../i18n/en";
import { type GrantSpec, meFixture } from "../../testing/mefixture";
import { jsonResponse, render } from "../../testing/settings.testkit";
import { DataTasksHealthCard } from "./datataskshealth";
import { runningDataTask } from "./datataskshealth.fixtures";

function routes(
  data: unknown,
  allow: GrantSpec = { data_task: ["read", "update"] },
  status = 200,
  seat: "full" | "read" = "full",
) {
  const writes: unknown[] = [];
  const fetch = vi.fn(async (input: RequestInfo | URL) => {
    const request = input instanceof Request ? input : new Request(input);
    if (request.url.endsWith("/me"))
      return jsonResponse(meFixture({ allow, seat }));
    if (request.method === "POST") {
      writes.push(await request.json());
      return new Response(null, { status: 204 });
    }
    return jsonResponse(data, status);
  });
  vi.stubGlobal("fetch", fetch);
  return { writes, fetch };
}

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

it("distinguishes rows checked, changes and an unknown estimate", async () => {
  routes({ data: [runningDataTask] });
  render(<DataTasksHealthCard />);
  expect(await screen.findByText("Correct held mail")).toBeInTheDocument();
  expect(
    screen.getByText(englishCopy["dataTasks.unknown"]),
  ).toBeInTheDocument();
  expect(screen.getByText("200")).toBeInTheDocument();
  expect(screen.getByText("12")).toBeInTheDocument();
  expect(screen.getByRole("button", { name: "Pause" })).toBeInTheDocument();
});

it("sends the visible step and version when an operator pauses", async () => {
  const { writes } = routes({ data: [runningDataTask] });
  render(<DataTasksHealthCard />);
  fireEvent.click(await screen.findByRole("button", { name: "Pause" }));
  await waitFor(() =>
    expect(writes).toEqual([
      {
        task_id: runningDataTask.task_id,
        step: "classify",
        version: 4,
        action: "pause",
      },
    ]),
  );
});

it("says the queue is empty when the report lists no task", async () => {
  routes({ data: [] });
  render(<DataTasksHealthCard />);
  expect(
    await screen.findByText(englishCopy["dataTasks.empty"]),
  ).toBeInTheDocument();
});

it("renders a capped estimate as a lower bound", async () => {
  routes({
    data: [{ ...runningDataTask, estimate: 1000, estimate_capped: true }],
  });
  render(<DataTasksHealthCard />);
  expect(await screen.findByText("At least 1,000")).toBeInTheDocument();
});

it("keeps read-only progress visible without write controls", async () => {
  routes({ data: [runningDataTask] }, { data_task: ["read"] });
  render(<DataTasksHealthCard />);
  await screen.findByText("Correct held mail");
  expect(screen.queryByRole("button", { name: "Pause" })).toBeNull();
  expect(
    screen.queryByRole("button", {
      name: englishCopy["dataTasks.action.estimate"],
    }),
  ).toBeNull();
});

it("does not fetch a report the reader cannot see", async () => {
  const { fetch } = routes({ data: [] }, {});
  render(<DataTasksHealthCard />);
  await screen.findByText(englishCopy["dataTasks.withheld"]);
  expect(
    fetch.mock.calls.every(([input]) =>
      (input instanceof Request ? input.url : String(input)).endsWith("/me"),
    ),
  ).toBe(true);
});

it.each([500, 200])(
  "does not turn a failed or malformed report into an empty queue (%i)",
  async (status) => {
    routes(
      status === 500
        ? { code: "internal", message: "Unavailable" }
        : { data: [{ ...runningDataTask, scanned: null }] },
      undefined,
      status,
    );
    render(<DataTasksHealthCard />);
    expect(await screen.findByRole("alert")).toBeInTheDocument();
    expect(screen.queryByText(englishCopy["dataTasks.empty"])).toBeNull();
  },
);

it("shows a failed task and its retry without offering resume", async () => {
  routes({
    data: [
      {
        ...runningDataTask,
        status: "failed",
        blocked_reason: "failed",
        error_sentence: "The update stopped.",
        error_remedy: "Check the worker.",
      },
    ],
  });
  render(<DataTasksHealthCard />);
  expect(
    await screen.findByRole("button", { name: "Retry" }),
  ).toBeInTheDocument();
  expect(
    screen.getByText("The update stopped. Check the worker."),
  ).toBeInTheDocument();
  expect(screen.queryByRole("button", { name: "Resume" })).toBeNull();
});

it("does not offer controls until the worker registers a version", async () => {
  routes({
    data: [
      {
        ...runningDataTask,
        status: "pending",
        version: 0,
        blocked_reason: "waiting_for_worker",
      },
    ],
  });
  render(<DataTasksHealthCard />);
  await screen.findByText(englishCopy["dataTasks.blocked.waiting_for_worker"]);
  expect(screen.queryByRole("button", { name: "Pause" })).toBeNull();
});

it("refuses write controls on a read seat even with an update grant", async () => {
  routes(
    { data: [runningDataTask] },
    { data_task: ["read", "update"] },
    200,
    "read",
  );
  render(<DataTasksHealthCard />);
  await screen.findByText("Correct held mail");
  expect(screen.queryByRole("button", { name: "Pause" })).toBeNull();
});

it("keeps known rows visible when another row has a newer server state", async () => {
  routes({
    data: [
      runningDataTask,
      {
        ...runningDataTask,
        task_id: "newer-task",
        title: "Newer task",
        status: "new_state",
        blocked_reason: "new_reason",
      },
    ],
  });
  render(<DataTasksHealthCard />);
  await screen.findByText("Newer task");
  expect(
    screen.getAllByText(englishCopy["dataTasks.unknownState"]),
  ).toHaveLength(2);
  expect(screen.getAllByRole("button", { name: "Pause" })).toHaveLength(1);
});

it("refreshes a stale click and uses the new version without retaining the old conflict", async () => {
  let version = 4;
  const versions: number[] = [];
  vi.stubGlobal(
    "fetch",
    vi.fn(async (input: RequestInfo | URL) => {
      const request = input instanceof Request ? input : new Request(input);
      if (request.url.endsWith("/me"))
        return jsonResponse(
          meFixture({ allow: { data_task: ["read", "update"] } }),
        );
      if (request.method === "POST") {
        const body: unknown = await request.json();
        if (
          !body ||
          typeof body !== "object" ||
          !("version" in body) ||
          typeof body.version !== "number"
        )
          throw new Error("Missing version");
        versions.push(body.version);
        version = 5;
        return jsonResponse(
          { code: "conflict", detail: "The task changed. Refresh the report." },
          409,
        );
      }
      return jsonResponse({ data: [{ ...runningDataTask, version }] });
    }),
  );
  render(<DataTasksHealthCard />);
  const pause = await screen.findByRole("button", { name: "Pause" });
  fireEvent.click(pause);
  await waitFor(() => {
    expect(versions).toEqual([4]);
    expect(pause).not.toHaveAttribute("aria-disabled", "true");
    expect(screen.queryByRole("alert")).toBeNull();
  });
  fireEvent.click(pause);
  await waitFor(() => expect(versions).toEqual([4, 5]));
});

it("keeps focus on the state control when pause becomes resume", async () => {
  let paused = false;
  vi.stubGlobal(
    "fetch",
    vi.fn(async (input: RequestInfo | URL) => {
      const request = input instanceof Request ? input : new Request(input);
      if (request.url.endsWith("/me"))
        return jsonResponse(
          meFixture({ allow: { data_task: ["read", "update"] } }),
        );
      if (request.method === "POST") {
        paused = true;
        return new Response(null, { status: 204 });
      }
      return jsonResponse({
        data: [
          {
            ...runningDataTask,
            status: paused ? "paused" : "running",
            version: paused ? 5 : 4,
          },
        ],
      });
    }),
  );
  render(<DataTasksHealthCard />);
  const pause = await screen.findByRole("button", { name: "Pause" });
  pause.focus();
  fireEvent.click(pause);
  expect(await screen.findByRole("button", { name: "Resume" })).toHaveFocus();
});

it("separates completed history and unrequested maintenance from pending updates", async () => {
  routes({
    data: [
      {
        ...runningDataTask,
        title: "Required update",
        status: "failed",
        blocked_reason: "failed",
      },
      {
        ...runningDataTask,
        task_id: "finished",
        title: "Finished update",
        status: "done",
      },
      {
        ...runningDataTask,
        task_id: "optional",
        title: "Optional repair",
        version: 0,
        blocked_reason: "review_required",
      },
    ],
  });
  render(<DataTasksHealthCard />);
  expect(await screen.findByText("Required update")).toBeVisible();
  expect(screen.queryByText("Finished update")).not.toBeVisible();
  expect(screen.queryByText("Optional repair")).not.toBeVisible();
  fireEvent.click(screen.getByText(englishCopy["health.completedUpdates"]));
  expect(screen.getByText("Finished update")).toBeVisible();
  expect(
    screen.getAllByRole("button", {
      name: englishCopy["dataTasks.action.estimate"],
    }),
  ).toHaveLength(1);
});

it("keeps work visible when polling marks it completed", async () => {
  let done = false;
  vi.stubGlobal(
    "fetch",
    vi.fn(async (input: RequestInfo | URL) => {
      const request = input instanceof Request ? input : new Request(input);
      if (request.url.endsWith("/me"))
        return jsonResponse(
          meFixture({ allow: { data_task: ["read", "update"] } }),
        );
      if (request.method === "POST") {
        done = true;
        return new Response(null, { status: 204 });
      }
      return jsonResponse({
        data: [
          {
            ...runningDataTask,
            status: done ? "done" : "running",
            version: done ? 5 : 4,
          },
        ],
      });
    }),
  );
  render(<DataTasksHealthCard />);
  fireEvent.click(await screen.findByRole("button", { name: "Pause" }));
  expect(await screen.findByText("Done")).toBeVisible();
  expect(screen.getByText("Correct held mail")).toBeVisible();
  expect(screen.queryByText(englishCopy["health.completedUpdates"])).toBeNull();
});

it.each([0, 1])(
  "leaves earlier steps neutral and separates an unrequested review at version %i",
  async (version) => {
    routes({
      data: [
        { ...runningDataTask, blocked_reason: "earlier_step" },
        {
          ...runningDataTask,
          task_id: "optional",
          status: "pending",
          version,
          blocked_reason: "review_required",
          title: "Optional repair",
        },
      ],
    });
    render(<DataTasksHealthCard />);
    expect(
      (await screen.findByText("Running")).closest(".badge"),
    ).not.toHaveClass("badge-warning");
    expect(screen.queryByText("Optional repair")).not.toBeVisible();
    fireEvent.click(
      screen.getByText(englishCopy["health.optionalMaintenance"]),
    );
    expect(screen.getByText("Optional repair")).toBeVisible();
  },
);

it("keeps an approved update in view when it needs another review", async () => {
  routes({
    data: [
      {
        ...runningDataTask,
        status: "pending",
        version: 2,
        batches: 0,
        blocked_reason: "review_required",
        title: "Approved repair",
      },
    ],
  });
  render(<DataTasksHealthCard />);
  expect(await screen.findByText("Approved repair")).toBeVisible();
  expect(
    screen.queryByText(englishCopy["health.optionalMaintenance"]),
  ).toBeNull();
});

it("keeps completed earlier steps out of a task's initial pending view", async () => {
  routes({
    data: [
      runningDataTask,
      { ...runningDataTask, step: "earlier", status: "done" },
    ],
  });
  render(<DataTasksHealthCard />);
  await screen.findByRole("button", { name: "Pause" });
  expect(screen.queryByText("Step: earlier")).not.toBeVisible();
  fireEvent.click(screen.getByText(englishCopy["health.completedUpdates"]));
  expect(screen.getByText("Step: earlier")).toBeVisible();
});

const leftOpen = {
  ...runningDataTask,
  status: "done",
  version: 9,
  action_needed: {
    reason: "privacy_reviewer_missing",
    sentence: "No reviewer could be told.",
    remedy: "Grant review access, then press Retry.",
    count: 2,
    records: [
      { type: "approval_history", id: "0190a1b2-0000-7000-8000-000000000001" },
    ],
  },
} satisfies typeof runningDataTask;

it("keeps a finished step with records left in view, names them and offers a rerun", async () => {
  const { writes } = routes({ data: [leftOpen] });
  render(<DataTasksHealthCard />);
  expect(
    await screen.findByText(englishCopy["dataTasks.status.doneWithAction"]),
  ).toBeInTheDocument();
  expect(screen.queryByText(englishCopy["health.completedUpdates"])).toBeNull();
  expect(
    screen.getByText(
      "No reviewer could be told. Grant review access, then press Retry.",
    ),
  ).toBeInTheDocument();
  expect(screen.getByText("2 records left to act on")).toBeInTheDocument();
  expect(screen.queryByText(/0190a1b2-0000-7000-8000-000000000001/)).toBeNull();
  expect(
    screen.queryByRole("button", {
      name: englishCopy["dataTasks.action.estimate"],
    }),
  ).toBeNull();
  fireEvent.click(screen.getByRole("button", { name: "Retry" }));
  await waitFor(() =>
    expect(writes).toEqual([
      {
        task_id: runningDataTask.task_id,
        step: "classify",
        version: 9,
        action: "retry",
      },
    ]),
  );
});

it("offers a read-only reader no rerun of a step with records left", async () => {
  routes({ data: [leftOpen] }, { data_task: ["read"] });
  render(<DataTasksHealthCard />);
  await screen.findByText(englishCopy["dataTasks.status.doneWithAction"]);
  expect(screen.queryByRole("button", { name: "Retry" })).toBeNull();
});

it("does not show a malformed action as a finished step", async () => {
  routes({
    data: [
      {
        ...leftOpen,
        action_needed: { ...leftOpen.action_needed, count: -1 },
      },
    ],
  });
  render(<DataTasksHealthCard />);
  expect(await screen.findByRole("alert")).toBeInTheDocument();
  expect(
    screen.queryByText(englishCopy["dataTasks.status.doneWithAction"]),
  ).toBeNull();
});

it("offers no rerun on a finished step with nothing left open", async () => {
  routes({ data: [{ ...runningDataTask, status: "done" }] });
  render(<DataTasksHealthCard />);
  fireEvent.click(
    await screen.findByText(englishCopy["health.completedUpdates"]),
  );
  await screen.findByText("Done");
  expect(screen.queryByRole("button", { name: "Retry" })).toBeNull();
});
