// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import {
  cleanup,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { useTaskUpdate } from "../../components/taskwrite";
import { ToastProvider, ToastRegion } from "../../design-system/toast";
import { en } from "../../i18n/en";
import {
  installFetchStub,
  jsonResponse,
  StoryProviders,
} from "../../testing/story-utils";
import type { OpenStep } from "./companytask.groups";
import {
  AS_OF,
  COLLEAGUE,
  LATE,
  LATER,
  READER,
  TODAY,
  tabRoutes,
  UNDATED,
} from "./companytask.testkit";
import { CompanyTaskRow } from "./companytaskrows";

beforeEach(() => {
  // Only the clock: the queries and the menus keep their real timers.
  vi.useFakeTimers({ toFake: ["Date"], now: new Date(AS_OF) });
});
afterEach(() => {
  cleanup();
  vi.useRealTimers();
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

type Write = Readonly<{ ifMatch: string | null; body: unknown }>;

function Row({
  step,
  readOnly,
  onOpenTask,
}: Readonly<{
  step: OpenStep;
  readOnly: boolean;
  onOpenTask: (taskId: string) => void;
}>) {
  const update = useTaskUpdate([]);
  return (
    <CompanyTaskRow
      step={step}
      companyId="o-1"
      asOf={AS_OF}
      onOpenTask={onOpenTask}
      update={readOnly ? undefined : update}
    />
  );
}

function show(
  step: OpenStep,
  {
    readOnly = false,
    stored = 3,
  }: { readOnly?: boolean; stored?: number } = {},
) {
  const writes: Write[] = [];
  const onOpenTask = vi.fn();
  installFetchStub({
    ...tabRoutes(),
    [`GET /activities/${step.activity_id}`]: () =>
      jsonResponse({
        id: step.activity_id,
        kind: "task",
        subject: step.subject,
        assignee_id: step.assignee_id,
        due_at: step.due_at,
        occurred_at: AS_OF,
        content_state: "available",
        version: 3,
      }),
    "GET /users": () =>
      jsonResponse({
        data: [
          { id: READER, display_name: "Demo Admin", is_agent: false },
          { id: COLLEAGUE.id, display_name: COLLEAGUE.name, is_agent: false },
        ],
        page: { has_more: false, next_cursor: null },
      }),
  });
  const answer = globalThis.fetch;
  vi.stubGlobal("fetch", async (input: RequestInfo | URL) => {
    if (!(input instanceof Request) || input.method !== "PATCH") {
      return answer(input);
    }
    const ifMatch = input.headers.get("If-Match");
    writes.push({ ifMatch, body: await input.json() });
    return ifMatch?.includes(String(stored))
      ? jsonResponse({ id: step.activity_id, version: stored + 1, links: [] })
      : jsonResponse(
          { title: "Conflict", status: 409, code: "version_skew" },
          409,
        );
  });
  const page = (now: OpenStep) => (
    <StoryProviders>
      <ToastProvider>
        <Row step={now} readOnly={readOnly} onOpenTask={onOpenTask} />
        <ToastRegion />
      </ToastProvider>
    </StoryProviders>
  );
  const { rerender } = render(page(step));
  return {
    writes,
    onOpenTask,
    readAgain: (now: OpenStep) => rerender(page(now)),
  };
}

describe("a row of the company's tasks", () => {
  it("says the kind of work, who it is about, why, and when", async () => {
    show(LATE);

    expect(screen.getByText(en["task.type.reachOut"])).toBeTruthy();
    expect(
      await screen.findByRole("link", { name: "Dana Ronkin" }),
    ).toBeTruthy();
    expect(
      screen.getByText(/Dana asked for it before their board meets\./),
    ).toBeTruthy();
    expect(screen.queryByText(/Bring the binder/)).toBeNull();
    expect(screen.getByText("16 days late")).toBeTruthy();
  });

  it("tells a screen reader that a task is late, and since when", () => {
    show(LATE);

    const spoken = screen.getByText("16 days late, due Tuesday 15 December");
    expect(spoken.closest("[aria-hidden]")).toBeNull();
  });

  it("names the contact and the deal it is linked to, each a link", async () => {
    show({ ...LATE, linked_deal_id: "d-1" });

    const contact = await screen.findByRole("link", { name: "Dana Ronkin" });
    const deal = await screen.findByRole("link", {
      name: "Fleet retrofit 2026",
    });
    expect(contact.getAttribute("href")).toContain("contacts/p-1");
    expect(deal.getAttribute("href")).toContain("deals/d-1");
  });

  it("opens the task from its title", async () => {
    const user = userEvent.setup();
    const { onOpenTask } = show(TODAY);

    await user.click(screen.getByRole("button", { name: TODAY.subject }));

    expect(onOpenTask).toHaveBeenCalledWith(TODAY.activity_id);
  });

  it("shows the colleague who holds it, and no face for the reader's own", async () => {
    show(LATER);
    expect(
      await screen.findByRole("img", { name: COLLEAGUE.name }),
    ).toBeTruthy();
    cleanup();

    show(LATE);
    await screen.findByRole("link", { name: "Dana Ronkin" });
    expect(screen.queryByRole("img", { name: "Demo Admin" })).toBeNull();
  });

  it("asks whether a promise was kept, under the row", () => {
    show({
      ...LATE,
      may_be_done: {
        contact_id: "p-1",
        email_activity_id: "e-1",
        wrote_at: "2026-12-20T10:00:00Z",
        wrote_precision: "instant",
        claim_key: "moment:may_be_done:t-late",
        evidence_fingerprint: "fp-1",
      },
    });

    expect(
      screen.getByRole("button", { name: en["worklist.mayBeDone.done"] }),
    ).toBeTruthy();
  });

  it("offers a reader who may not change it no tick and no menu", () => {
    show(LATE, { readOnly: true });

    expect(screen.queryByRole("checkbox")).toBeNull();
    expect(screen.getAllByRole("button")).toHaveLength(1);
  });
});

describe("moving a task from its row", () => {
  it("counts a late task from today, keeps its version, and offers Undo", async () => {
    const user = userEvent.setup();
    const { writes } = show(LATE);

    await user.click(
      screen.getByRole("button", { name: `Snooze ${LATE.subject}` }),
    );
    expect(
      screen.getByRole("button", { name: "Next week, Thu 7 Jan" }),
    ).toBeTruthy();
    await user.click(
      screen.getByRole("button", { name: "Tomorrow, Fri 1 Jan" }),
    );

    await waitFor(() => expect(writes).toHaveLength(1));
    expect(writes[0].ifMatch).toContain("3");
    expect(writes[0].body).toMatchObject({
      due_at: "2027-01-01T22:59:59.000Z",
      due_has_time: false,
    });
    await user.click(await screen.findByRole("button", { name: "Undo" }));
    await waitFor(() => expect(writes).toHaveLength(2));
    expect(writes[1].ifMatch).toContain("4");
    expect(writes[1].body).toMatchObject({
      due_at: "2026-12-15T22:59:59.000Z",
    });
  });

  it("counts a task due later from its own day", async () => {
    const user = userEvent.setup();
    show(LATER);

    await user.click(
      screen.getByRole("button", { name: `Snooze ${LATER.subject}` }),
    );

    expect(
      screen.getByRole("button", { name: "1 day later, Mon 25 Jan" }),
    ).toBeTruthy();
    expect(
      screen.getByRole("button", { name: "1 week later, Sun 31 Jan" }),
    ).toBeTruthy();
  });

  it("reads Set date for a task with none, and picks a date under the row", async () => {
    const user = userEvent.setup();
    show(UNDATED);

    const trigger = screen.getByRole("button", { name: /^Set date/ });
    await user.click(trigger);
    await user.click(
      screen.getByRole("button", { name: en["tasks.snoozeTo.pick"] }),
    );

    const day = await screen.findByLabelText(en["tasks.moveTo"]);
    await waitFor(() => expect(document.activeElement).toBe(day));
    await user.click(screen.getByRole("button", { name: en["create.cancel"] }));
    expect(screen.queryByLabelText(en["tasks.moveTo"])).toBeNull();
    expect(document.activeElement).toBe(trigger);
  });
});

describe("the words Set date", () => {
  it("open the snooze menu, close it again, and add no control of their own", async () => {
    const user = userEvent.setup();
    show(UNDATED);
    const words = screen.getByText(en["tasks.setDate"]);
    const menu = screen.getByRole("button", { name: /^Set date for/ });

    await user.click(words);
    expect(menu.getAttribute("aria-expanded")).toBe("true");
    await user.click(words);
    expect(menu.getAttribute("aria-expanded")).toBe("false");
    expect(screen.getAllByRole("button", { name: /^Set date/ })).toEqual([
      menu,
    ]);
  });
});

describe("the row's menu", () => {
  const openMenu = async (
    user: ReturnType<typeof userEvent.setup>,
    step: OpenStep,
  ) =>
    user.click(
      screen.getByRole("button", { name: `More actions for ${step.subject}` }),
    );

  const openHandOver = async (user: ReturnType<typeof userEvent.setup>) => {
    await openMenu(user, LATE);
    await user.click(
      screen.getByRole("button", { name: en["tasks.handOver"] }),
    );
    const cancel = await screen.findByRole("button", {
      name: en["worklist.manager.cancel"],
    });
    const form = within(cancel.parentElement as HTMLElement);
    return {
      colleague: form.getByRole("combobox", {
        name: en["worklist.manager.reassignTo"],
      }),
      submit: form.getByRole("button", { name: en["tasks.handOver"] }),
    };
  };

  it("hands the task to a colleague at the version the row showed", async () => {
    const user = userEvent.setup();
    const { writes } = show(LATE);
    const { colleague, submit } = await openHandOver(user);
    await user.click(colleague);
    await user.click(await screen.findByRole("option", { name: /Rep One/ }));
    expect(screen.queryByRole("option", { name: /Demo Admin/ })).toBeNull();
    await user.click(submit);

    await waitFor(() =>
      expect(writes).toEqual([
        {
          ifMatch: expect.stringContaining("3"),
          body: { assignee_id: COLLEAGUE.id },
        },
      ]),
    );
  });

  it("says that a colleague is missing when none is picked", async () => {
    const user = userEvent.setup();
    const { writes } = show(LATE);
    const { colleague, submit } = await openHandOver(user);
    await user.click(submit);

    expect(await screen.findByText(en["record.fieldRequired"])).toBeTruthy();
    await waitFor(() => expect(document.activeElement).toBe(colleague));
    expect(writes).toEqual([]);

    await user.click(colleague);
    await user.click(await screen.findByRole("option", { name: /Rep One/ }));
    expect(screen.queryByText(en["record.fieldRequired"])).toBeNull();
  });

  it("hands over the task as it is now after a colleague changed it first", async () => {
    const user = userEvent.setup();
    const { writes, readAgain } = show(LATE, { stored: 4 });
    const pickAndSend = async () => {
      const { colleague, submit } = await openHandOver(user);
      await user.click(colleague);
      await user.click(await screen.findByRole("option", { name: /Rep One/ }));
      await user.click(submit);
    };

    await pickAndSend();
    await screen.findByText(en["worklist.manager.reassignFailed"]);
    readAgain({ ...LATE, version: 4 });
    expect(
      screen.queryByRole("button", { name: en["worklist.manager.cancel"] }),
    ).toBeNull();

    await pickAndSend();
    await screen.findByText(en["worklist.manager.reassigned"]);
    expect(writes.map(({ ifMatch }) => ifMatch)).toEqual([
      expect.stringContaining("3"),
      expect.stringContaining("4"),
    ]);
  });

  it("offers a reminder on the reader's own task alone", async () => {
    const user = userEvent.setup();
    show(LATE);
    await openMenu(user, LATE);
    await user.click(
      await screen.findByRole("button", { name: en["tasks.remind.menu"] }),
    );
    expect(
      await screen.findByRole("button", { name: en["tasks.remind.pick"] }),
    ).toBeTruthy();
    cleanup();

    show(LATER);
    await screen.findByRole("img", { name: COLLEAGUE.name });
    await openMenu(user, LATER);
    expect(
      screen.getByRole("button", { name: en["deal360.openTask"] }),
    ).toBeTruthy();
    expect(
      screen.queryByRole("button", { name: en["tasks.remind.menu"] }),
    ).toBeNull();
  });
});
