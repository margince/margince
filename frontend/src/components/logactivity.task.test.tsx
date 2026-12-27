/** @vitest-environment happy-dom */
import { cleanup, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";
import { en as englishCopy } from "../i18n/en";
import { LogActivity, LogActivityForm } from "./logactivity";
import {
  type Captured,
  contact,
  createdActivity,
  jsonResponse,
  render,
  stubApi,
} from "./logactivity.testkit";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

describe("assigning a task at create time", () => {
  // Two contacts and an agent seat, so the picker's eligibility is a real filter
  // rather than an empty list agreeing with itself. The agent is who the server
  // refuses as an assignee, so it is the one the picker must not offer.
  const rosterUsers = {
    data: [
      { id: "u1", display_name: "Dana Ops", is_agent: false },
      { id: "u2", display_name: "Priya Lead", is_agent: false },
      { id: "agent-1", display_name: "Runner Bot", is_agent: true },
    ],
    page: { next_cursor: null },
  };

  it("saves a suggested review without inventing a deadline", async () => {
    const calls: Captured[] = [];
    stubApi(
      {
        "GET /users": () => jsonResponse(rosterUsers),
        "POST /activities": createdActivity,
      },
      calls,
    );
    render(
      <LogActivityForm
        entityType="contact"
        entityId="p1"
        askedKind="task"
        initialDraft={{
          subject: "Review the pilot",
          body: "Check the terms",
          taskType: "review",
          day: "",
        }}
      />,
    );
    await userEvent
      .setup()
      .click(await screen.findByRole("button", { name: "Log" }));
    const post = () => calls.find((c) => c.key === "POST /activities")?.body;
    await waitFor(() =>
      expect(post()).toMatchObject({
        kind: "task",
        subject: "Review the pilot",
      }),
    );
    expect(post()).not.toHaveProperty("due_at");
  });

  function renderTaskComposer(captured?: Captured[]) {
    stubApi(
      {
        "GET /contacts/p1": () => jsonResponse(contact),
        "GET /users": () => jsonResponse(rosterUsers),
        "POST /activities": createdActivity,
      },
      captured,
    );
    render(<LogActivity entityType="contact" entityId="p1" askedKind="task" />);
  }

  it("carries the chosen assignee on the posted task", async () => {
    const captured: Captured[] = [];
    renderTaskComposer(captured);
    const user = userEvent.setup();
    await user.type(await screen.findByLabelText("Subject *"), "Send proposal");
    await user.click(screen.getByLabelText("Assignee"));
    await user.click(await screen.findByRole("option", { name: "Priya Lead" }));
    await user.click(screen.getByRole("button", { name: "Log" }));

    await waitFor(() =>
      expect(captured.some((e) => e.key === "POST /activities")).toBe(true),
    );
    const post = captured.find((e) => e.key === "POST /activities");
    expect(post?.body).toMatchObject({ kind: "task", assignee_id: "u2" });
  });

  it("carries the type picked, and Reach out when none is", async () => {
    const captured: Captured[] = [];
    renderTaskComposer(captured);
    const user = userEvent.setup();
    expect(await screen.findByLabelText("Task type")).toHaveProperty(
      "textContent",
      expect.stringContaining("Reach out"),
    );
    await user.type(
      screen.getByLabelText("Subject *"),
      "Meet Dana at the fair",
    );
    await user.click(screen.getByLabelText("Task type"));
    await user.click(await screen.findByRole("option", { name: "Meet" }));
    await user.click(screen.getByRole("button", { name: "Log" }));

    await waitFor(() =>
      expect(captured.some((e) => e.key === "POST /activities")).toBe(true),
    );
    const post = captured.find((e) => e.key === "POST /activities");
    expect(post?.body).toMatchObject({ kind: "task", task_type: "meet" });
  });

  // The server gives a task that names nobody to its writer, so the default
  // choice says "Me" rather than promising a task nobody holds.
  it("starts on Me and posts no assignee, leaving the task to its writer", async () => {
    const captured: Captured[] = [];
    renderTaskComposer(captured);
    const user = userEvent.setup();
    await user.type(await screen.findByLabelText("Subject *"), "Send proposal");
    expect(screen.getByLabelText("Assignee").textContent).toContain("Me");
    await user.click(screen.getByLabelText("Assignee"));
    expect(screen.queryByRole("option", { name: "Unassigned" })).toBeNull();
    await user.click(await screen.findByRole("option", { name: "Me" }));
    await user.click(screen.getByRole("button", { name: "Log" }));

    await waitFor(() =>
      expect(captured.some((e) => e.key === "POST /activities")).toBe(true),
    );
    const post = captured.find((e) => e.key === "POST /activities");
    expect(post?.body).toMatchObject({ kind: "task" });
    expect(post?.body).not.toHaveProperty("assignee_id");
  });

  it("offers no assignee on a note, which has nobody to hold it", async () => {
    stubApi({
      "GET /contacts/p1": () => jsonResponse(contact),
      "GET /users": () => jsonResponse(rosterUsers),
    });
    render(<LogActivity entityType="contact" entityId="p1" />);
    await screen.findByLabelText("Subject *");
    expect(screen.queryByLabelText("Assignee")).toBeNull();
  });

  it("posts a task's callback time as its due time, flagged as a time", async () => {
    const captured: Captured[] = [];
    renderTaskComposer(captured);
    const user = userEvent.setup();
    await user.type(await screen.findByLabelText("Subject *"), "Call back");
    const time = screen.getByRole("textbox", {
      name: englishCopy["log.dueTime"],
    });
    await user.tripleClick(screen.getByRole("textbox", { name: "Due date" }));
    await user.keyboard("27/10/2027");
    await user.tab();
    await user.type(time, "15:00");
    await user.tab();
    await user.click(screen.getByRole("button", { name: "Log" }));

    await waitFor(() =>
      expect(captured.some((e) => e.key === "POST /activities")).toBe(true),
    );
    const post = captured.find((e) => e.key === "POST /activities");
    expect(post?.body).toMatchObject({
      kind: "task",
      due_at: "2027-10-27T08:00:00.000Z",
      due_has_time: true,
    });
    expect(post?.body).not.toHaveProperty("remind_at");
  });

  it("refuses a due year far outside the window and posts nothing", async () => {
    const captured: Captured[] = [];
    renderTaskComposer(captured);
    const user = userEvent.setup();
    await user.type(await screen.findByLabelText("Subject *"), "Call back");
    await user.tripleClick(screen.getByRole("textbox", { name: "Due date" }));
    await user.keyboard("01/01/1900");
    await user.tab();
    await user.click(screen.getByRole("button", { name: "Log" }));

    expect(await screen.findByText(/Earliest date:/)).toBeTruthy();
    expect(captured.some((e) => e.key === "POST /activities")).toBe(false);
  });

  it("offers no callback time on a note", async () => {
    stubApi({
      "GET /contacts/p1": () => jsonResponse(contact),
      "GET /users": () => jsonResponse(rosterUsers),
    });
    render(<LogActivity entityType="contact" entityId="p1" />);
    await screen.findByLabelText("Subject *");
    expect(screen.queryByLabelText(englishCopy["log.dueTime"])).toBeNull();
  });

  it("does not offer an agent seat as an assignee", async () => {
    renderTaskComposer();
    const user = userEvent.setup();
    await user.click(await screen.findByLabelText("Assignee"));
    const listbox = screen.getByRole("listbox");
    expect(
      await within(listbox).findByRole("option", { name: "Dana Ops" }),
    ).toBeTruthy();
    expect(
      within(listbox).queryByRole("option", { name: "Runner Bot" }),
    ).toBeNull();
  });
});

describe("clearing the due date of a task", () => {
  it("drops a refused time with it, so the task can still be saved", async () => {
    const captured: Captured[] = [];
    stubApi(
      {
        "GET /contacts/p1": () => jsonResponse(contact),
        "GET /users": () => jsonResponse({ data: [], page: {} }),
        "POST /activities": createdActivity,
      },
      captured,
    );
    render(<LogActivity entityType="contact" entityId="p1" askedKind="task" />);
    const user = userEvent.setup();
    await user.type(await screen.findByLabelText("Subject *"), "Call back");
    await user.type(
      screen.getByRole("textbox", { name: englishCopy["log.dueTime"] }),
      "abc",
    );
    await user.tab();
    expect(screen.getByText(/Enter a time as/)).toBeTruthy();

    await user.clear(screen.getByRole("textbox", { name: "Due date" }));
    await user.tab();

    expect(screen.queryByText(/Enter a time as/)).toBeNull();
    const time = screen.getByRole("textbox", {
      name: englishCopy["log.dueTime"],
    });
    expect((time as HTMLInputElement).value).toBe("");
    await user.click(screen.getByRole("button", { name: "Log" }));
    await waitFor(() =>
      expect(captured.some((e) => e.key === "POST /activities")).toBe(true),
    );
  });
});
