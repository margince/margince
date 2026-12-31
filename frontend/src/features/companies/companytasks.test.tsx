// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import {
  cleanup,
  render as rtlRender,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import type { UserEvent } from "@testing-library/user-event";
import userEvent from "@testing-library/user-event";
import type { ReactNode } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { LocaleProvider } from "../../i18n";
import { en as englishCopy } from "../../i18n/en";
import { sessionOptions } from "../../lib/session";
import {
  company,
  company360,
  companyBackstop,
  emptySection,
  jsonResponse,
} from "../../testing/company.fixtures";
import { stubFetch } from "../../testing/company.testkit";
import { meFixture, READS_RECORDS } from "../../testing/mefixture";
import { ShellWindows } from "../../testing/shellwindows";
import { CompanyScreen } from "./companies";
import "../../testing/shellwindows.preload";

// The company record's Tasks tab: tick-to-complete without leaving the
// account, a withheld section that says so, an archived account that offers no
// write it cannot honour, and the detail modal's id surviving no longer than
// the tab that renders it.

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  // Handed back per case, so one test pretending to be elsewhere never decides
  // what the next one reads.
  vi.restoreAllMocks();
  window.location.hash = "";
});

// The viewer's zone as a screen asks for it. The formatters take their zone as
// an argument and never consult resolvedOptions, so this redirects only a
// screen's own lookup — which is what a test of the zone CHOICE needs.
function pretendViewerZone(timeZone: string): void {
  const real = Intl.DateTimeFormat().resolvedOptions();
  vi.spyOn(Intl.DateTimeFormat.prototype, "resolvedOptions").mockReturnValue({
    ...real,
    timeZone,
  });
}

function newClient() {
  return new QueryClient({ defaultOptions: { queries: { retry: false } } });
}

function render(ui: ReactNode, client = newClient()) {
  return rtlRender(
    <QueryClientProvider client={client}>
      <LocaleProvider initial="en">
        <ShellWindows>{ui}</ShellWindows>
      </LocaleProvider>
    </QueryClientProvider>,
  );
}

// One open, dated task, as the 360 serves it on the Tasks tab.
const openTask = {
  activity_id: "a-1",
  subject: "Follow up on contract renewal",
  due_at: "2026-08-20T00:00:00Z",
  overdue: false,
  assignee_id: null,
  linked_deal_id: null,
  linked_contact_id: null,
  // The version the row's tick writes with. The 360 sends one for every task it
  // lists, and a fixture without it describes a payload the read cannot produce
  // — the write under test would refuse rather than run.
  version: 1,
};

// A reader who may change tasks: the tick and the snooze PATCH the activity.
const taskWriter = {
  ...READS_RECORDS,
  company: ["read", "update"],
  activity: ["read", "create", "update"],
} as const;

// The same task as the ACTIVITY read the detail modal fires when a row is
// expanded — the composite's summary carries no done flag, so the modal reads
// the record itself.
const openTaskActivity = {
  id: openTask.activity_id,
  company_id: "o-1",
  type: "task",
  subject: openTask.subject,
  occurred_at: "2026-08-01T09:00:00Z",
  due_at: openTask.due_at,
  is_done: false,
  captured_by: "human:u1",
  source: "manual",
  version: 1,
};

const company360WithOpenTask = {
  ...company360,
  next_steps: { ...emptySection, data: [openTask] },
};

// The step nobody has accepted yet: the account has an open deal and nothing
// scheduled, so the rule worked out what to do and prepared the body that
// writes it. The tab draws it beside the open work rather than leaving it in
// the day's brief, where a reader who came looking for what happens next
// would never meet it.
const RECOMMENDED = 'Agree the next step on "PIM rollout Phase 2"';
const preparedStep = {
  subject: RECOMMENDED,
  source: "manual",
  links: [{ entity_type: "deal", entity_id: "d-1" }],
};
const company360WithRecommendedStep = {
  ...company360,
  suggestions: [
    {
      kind: "no_next_step",
      fingerprint: "f1",
      title: RECOMMENDED,
      reason:
        '"PIM rollout Phase 2" is open and no task says what happens next.',
      evidence: [{ entity_type: "deal", entity_id: "d-1" }],
      action: { kind: "add_task", deal_id: "d-1", task: preparedStep },
    },
  ],
  suggestions_dropped: 0,
};

// A due date that falls on a DIFFERENT calendar day in the two zones this page
// could read it in. `dueInstant` mints the end of the picked day on the
// RECORD's clock, so this is what picking 21 August against a Berlin
// installation stores: 23:59:59 there, and still the 21st at 14:59 for a reader
// in Los Angeles — who must be shown the day the deadline was agreed on, not
// their own reading of it.
const STRADDLING_DUE_AT = "2026-08-21T21:59:59.000Z";
const WRITERS_ZONE = "America/Los_Angeles";
const PICKED_DAY = "Due 21/08/2026";
const DAY_AFTER = "Due 22/08/2026";
// The row names the day and month the detail dates in full.
const PICKED_ROW_DAY = "21 Aug";
const ROW_DAY_AFTER = "22 Aug";

const company360WithStraddlingTask = {
  ...company360,
  next_steps: {
    ...emptySection,
    data: [{ ...openTask, due_at: STRADDLING_DUE_AT }],
  },
};

// The section the reader's role cannot read: absent from the payload and named
// in `sections_omitted`, which is a different fact from an empty one.
const company360WithheldTasks = {
  ...company360,
  next_steps: undefined,
  sections_omitted: ["next_steps"],
};

// Driven through the reader's own instance: a second implicit one forgets
// which keys and buttons the first left held.
// The tab button's accessible name carries a live count ("Tasks 3"), so a
// prefix match is the only one that survives the account having any tasks at
// all.
async function openTasksTab(user: UserEvent) {
  await user.click(await screen.findByRole("button", { name: /^Tasks/ }));
}

describe("CompanyScreen — the Tasks tab", () => {
  it("completes a task without leaving the account", async () => {
    const user = userEvent.setup();
    let patched: unknown;
    stubFetch(
      async (url, method, request) => {
        if (url.endsWith("/me")) {
          return jsonResponse(meFixture({ allow: taskWriter }));
        }
        if (method === "PATCH" && url.endsWith("/activities/a-1")) {
          patched = await request.json();
          return jsonResponse({});
        }
        return companyBackstop(url);
      },
      { company360: company360WithOpenTask },
    );
    render(<CompanyScreen id="o-1" />);
    await openTasksTab(user);

    await user.click(
      await screen.findByRole("checkbox", {
        name: `Mark ${openTask.subject} done`,
      }),
    );

    await waitFor(() => expect(patched).toEqual({ is_done: true }));
  });

  it("draws no tick or snooze for a reader who may not change tasks", async () => {
    const user = userEvent.setup();
    stubFetch(
      async (url) =>
        url.endsWith("/me")
          ? jsonResponse(meFixture({ allow: taskWriter, seat: "read" }))
          : companyBackstop(url),
      { company360: company360WithOpenTask },
    );
    const client = newClient();
    render(<CompanyScreen id="o-1" />, client);
    await openTasksTab(user);

    expect(await screen.findByText(openTask.subject)).toBeTruthy();
    await waitFor(() =>
      expect(client.getQueryData(sessionOptions.queryKey)).toBeDefined(),
    );
    expect(screen.queryByRole("checkbox")).toBeNull();
    expect(
      screen.queryByRole("button", { name: `Snooze ${openTask.subject}` }),
    ).toBeNull();
  });

  it("dates a task's deadline on the record's clock, the same day on the row and in the detail", async () => {
    // A deadline IS a fact about the record: the stored instant is minted as
    // the end of the picked day on the company's clock, and every
    // colleague reads back the day that was agreed. Reading it on the viewer's
    // clock instead named a different day for everyone outside that zone —
    // which is how a proposal approved for 9 September became a task due the
    // 10th. The reader here sits nine hours west and must still see the 21st.
    const user = userEvent.setup();
    pretendViewerZone(WRITERS_ZONE);
    stubFetch(
      async (url) => {
        if (url.endsWith("/activities/a-1")) {
          return jsonResponse({
            ...openTaskActivity,
            due_at: STRADDLING_DUE_AT,
          });
        }
        return companyBackstop(url);
      },
      { company360: company360WithStraddlingTask },
    );
    render(<CompanyScreen id="o-1" />);
    await openTasksTab(user);

    expect(await screen.findByText(PICKED_ROW_DAY)).toBeTruthy();
    expect(screen.queryByText(ROW_DAY_AFTER)).toBeNull();
    await user.click(screen.getByText(openTask.subject));
    await waitFor(() =>
      expect(
        screen.getByRole("dialog", { name: openTask.subject }),
      ).toBeTruthy(),
    );
    // Row and detail, both open: one deadline, one day.
    expect(await screen.findByText(PICKED_DAY)).toBeTruthy();
    expect(screen.getByText(PICKED_ROW_DAY)).toBeTruthy();
    expect(screen.queryByText(DAY_AFTER)).toBeNull();
  });

  // The button used to do nothing at all: the row said "Add next step" and
  // the page had no surface to route it to, so a reader pressed it and the
  // account stayed exactly as it was. The step is the server's own sentence
  // now, and the button writes THAT — not one this page recomposed from the
  // row's words, which is how the sentence a reader accepted and the task they
  // get come apart.
  it("writes the recommended step, exactly as the server prepared it", async () => {
    const user = userEvent.setup();
    let posted: unknown;
    const { urls } = stubFetch(
      async (url, method, request) => {
        if (method === "POST" && url.endsWith("/tasks")) {
          posted = await request.json();
          return jsonResponse({ id: "a-9" }, 201);
        }
        return companyBackstop(url);
      },
      { company360: company360WithRecommendedStep },
    );
    render(<CompanyScreen id="o-1" />);
    await openTasksTab(user);

    // The ask is the step, in the words the button writes — not "Set the next
    // step", which hands the reader back the finding as an instruction.
    const ask = await screen.findByText(RECOMMENDED);
    const row = ask.closest<HTMLElement>(".work-row");
    if (!row) throw new Error("the recommended step is not a row of the tab");
    await user.click(
      within(row).getByRole("button", {
        name: englishCopy["co.suggest.act.addTask"],
      }),
    );

    await waitFor(() => expect(posted).toEqual(preparedStep));
    // The POST returning is not the end of the write: it invalidates the
    // account's own read, because the advice fired on there being no open task
    // and there is one now. Waiting for that re-read is what stops this test
    // finishing with a render still queued behind it — which, in the full
    // suite, lands in whichever file jsdom has already torn down.
    await waitFor(() =>
      expect(urls.filter((url) => url.endsWith("/360")).length).toBeGreaterThan(
        1,
      ),
    );
  });

  it("offers no Tasks tab on an archived account, whose 360 the server refuses", async () => {
    stubFetch(
      async (url) =>
        url.endsWith("/companies/o-1")
          ? jsonResponse({ ...company, archived_at: "2026-07-13T00:00:00Z" })
          : companyBackstop(url),
      { company360: company360WithRecommendedStep },
    );
    render(<CompanyScreen id="o-1" />);

    expect(await screen.findByText("Archived")).toBeTruthy();
    expect(screen.queryByRole("button", { name: /^Tasks/ })).toBeNull();
    expect(screen.queryByText(RECOMMENDED)).toBeNull();
  });

  it("says the section is withheld rather than rendering it as empty", async () => {
    const user = userEvent.setup();
    stubFetch(companyBackstop, { company360: company360WithheldTasks });
    render(<CompanyScreen id="o-1" />);
    await openTasksTab(user);

    // Scoped to the tab's own panel: the account facts strip says the same
    // sentence about a withheld deal or project count, and a page-wide match
    // would pass on either of those while this tab drew nothing at all.
    const heading = await screen.findByRole("heading", { name: "Tasks" });
    const tasks = heading.closest("section");
    if (!tasks) {
      throw new Error("the tasks tab has no section wrapper");
    }
    await waitFor(() =>
      expect(
        within(tasks).getByText(englishCopy["state.withheld"]),
      ).toBeTruthy(),
    );
    expect(within(tasks).queryByText(englishCopy["tasks.noneOpen"])).toBeNull();
  });

  it("opens a link to an archived account's Tasks tab on its Overview", async () => {
    stubFetch(
      async (url) =>
        url.endsWith("/companies/o-1")
          ? jsonResponse({ ...company, archived_at: "2026-07-13T00:00:00Z" })
          : companyBackstop(url),
      { company360: company360WithOpenTask },
    );
    window.location.hash = "#/companies/o-1/tasks";
    render(<CompanyScreen id="o-1" />);

    const overview = await screen.findByRole("button", { name: "Overview" });
    expect(overview.getAttribute("aria-pressed")).toBe("true");
    expect(screen.queryByRole("button", { name: /^Tasks/ })).toBeNull();
    await waitFor(() =>
      expect(window.location.hash).toBe("#/companies/o-1/overview"),
    );
    expect(screen.queryByText(openTask.subject)).toBeNull();
  });

  // The detail modal renders on this tab and nowhere else, so a tab change
  // takes it off screen without its own onClose ever running. An open id that
  // survived that would be waiting the next time the reader came back to
  // Tasks — a dialog reopening itself, having been closed by nobody.
  //
  // Driven through the tab pill on purpose. A reader cannot reach the pill
  // while the dialog covers it, and that is a fact about Modal's backdrop
  // rather than about this page: the id must not depend on it.
  it("opens no dialog when the reader returns to Tasks after changing tab", async () => {
    const user = userEvent.setup();
    stubFetch(
      async (url) => {
        if (url.endsWith("/activities/a-1")) {
          return jsonResponse(openTaskActivity);
        }
        return companyBackstop(url);
      },
      { company360: company360WithOpenTask },
    );
    render(<CompanyScreen id="o-1" />);
    await openTasksTab(user);
    await user.click(await screen.findByText(openTask.subject));
    await waitFor(() =>
      expect(
        screen.getByRole("dialog", { name: openTask.subject }),
      ).toBeTruthy(),
    );

    await user.click(screen.getByRole("button", { name: /^Deals/ }));
    await waitFor(() =>
      expect(
        screen.queryByRole("dialog", { name: openTask.subject }),
      ).toBeNull(),
    );
    await user.click(screen.getByRole("button", { name: /^Tasks/ }));

    await waitFor(() =>
      expect(screen.getByText(openTask.subject)).toBeTruthy(),
    );
    expect(screen.queryByRole("dialog", { name: openTask.subject })).toBeNull();
  });
});
