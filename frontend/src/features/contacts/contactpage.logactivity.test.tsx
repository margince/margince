/** @vitest-environment happy-dom */
import {
  cleanup,
  fireEvent,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import type { ReactNode } from "react";
import { afterEach, describe, expect, it } from "vitest";
import { CallLogHost } from "../../components/calllog.host";
import { en } from "../../i18n/en";
import {
  type Contact360,
  mount,
  quietMoment,
  recordHeader,
  view,
} from "../../testing/contactpage.testkit";
import { jsonResponse } from "../../testing/story-utils";

afterEach(() => {
  cleanup();
});

// Add task is the first row of the header's menu, which mounts its rows on the
// first open and portals them out of the header. The Open tasks card offers its
// own Add task, so the row is the button the open adds.
async function addTaskRow(header: HTMLElement): Promise<HTMLElement> {
  const onPage = screen.queryAllByRole("button", { name: "Add task" });
  await userEvent.click(
    within(header).getByRole("button", { name: en["record.moreActions"] }),
  );
  return waitFor(() => {
    const row = screen
      .getAllByRole("button", { name: "Add task" })
      .find((button) => !onPage.includes(button));
    if (!row) throw new Error("the header's menu opened no Add task row");
    return row;
  });
}

// The one thing a CRM must let a rep do on a contact is write down what
// happened. Two ways in, one form. The header verb is always there, and the
// moment card's action shows when its rung picks logging as the next step.
describe("logging an activity", () => {
  // The "nothing needed" rung, whose one action is to log an interaction.
  const quietDayMoment: Contact360["moment"] = {
    claim_key: "moment:nothing_needed",
    evidence_fingerprint: "quiet",
    rule: "nothing_needed",
    headline: "Nothing needs you today",
    why_now: "No meeting coming up, nothing owed, nobody waiting on a reply.",
    confidence: "observed_fact",
    evidence: [],
    recommended_action: {
      kind: "log_activity",
      label: "Log an interaction",
      state: "available",
      destination: { surface: "activity_log" },
    },
  };

  it("opens the log form from the header, whatever the moment card offers", async () => {
    const user = userEvent.setup();
    mount("overview");

    // Disabled until the caller's grants have arrived, and the header is
    // rebuilt when they do. So the button is looked up fresh each time,
    // never held from before the grant landed.
    const logButton = async () =>
      within(await recordHeader()).getByRole("button", {
        name: en["log.title"],
      });
    await waitFor(async () =>
      expect(await logButton()).toHaveProperty("disabled", false),
    );
    await user.click(await logButton());

    expect(
      await screen.findByRole("dialog", { name: en["log.title"] }),
    ).toBeTruthy();
  });

  // The store refuses a save without `activity.create`, so no verb offers a
  // form it cannot complete, and no sentence explains a verb that is not there.
  it("leaves Log and Email out without the create grant", async () => {
    mount("overview", view, [], {}, { contact: ["read", "update"] });

    const header = await recordHeader();
    await waitFor(() =>
      expect(
        within(header).queryByRole("button", {
          name: new RegExp(en["shell.shortcuts.logActivity"]),
        }),
      ).toBeNull(),
    );
    expect(
      within(header).queryByRole("button", { name: /Email|Write/ }),
    ).toBeNull();
    expect(screen.queryByText(en["record.actionRefused"])).toBeNull();
  });

  // "Add task" issues the same POST /activities as "Log activity", so the
  // same grant leaves it out of the menu.
  it("also leaves Add task out without the create grant", async () => {
    const user = userEvent.setup();
    mount("overview", view, [], {}, { contact: ["read", "update"] });

    const header = await recordHeader();
    await waitFor(() =>
      expect(
        within(header).queryByRole("button", {
          name: new RegExp(en["shell.shortcuts.logActivity"]),
        }),
      ).toBeNull(),
    );
    await user.click(
      within(header).getByRole("button", { name: en["record.moreActions"] }),
    );
    expect(screen.queryByRole("button", { name: "Add task" })).toBeNull();
  });

  // A guard that has not answered yet refuses nothing. While /me is in
  // flight, useCanWrite reads false as it would for a caller without the
  // grant. Without this, both buttons would flash the "You do not have
  // permission" sentence on every page load, before the verdict is in.
  it("stays quiet — disabled, no claimed refusal — while the grant is still in flight", async () => {
    mount("overview", view, [], {
      "GET /me": () => new Promise<Response>(() => {}),
    });

    const header = await recordHeader();
    const addTask = await addTaskRow(header);
    const logActivity = within(header).getByRole("button", {
      name: new RegExp(en["shell.shortcuts.logActivity"]),
    });
    expect(addTask).toHaveProperty("disabled", true);
    expect(logActivity).toHaveProperty("disabled", true);
    expect(within(header).queryByText(en["record.actionRefused"])).toBeNull();
  });

  // The button names a verb and opens the same form Log activity does,
  // started on the task kind. It files the task against this contact instead
  // of navigating to the Worklist, which has no way to add one.
  it("adds a task on this contact from the header, instead of leaving for the Worklist", async () => {
    const user = userEvent.setup();
    const posted: unknown[] = [];
    mount("overview", view, [], {
      "POST /activities": (body) => {
        posted.push(body);
        return jsonResponse({}, 201);
      },
    });

    const header = await recordHeader();
    await user.click(await addTaskRow(header));
    const dialog = await screen.findByRole("dialog", { name: "Add task" });
    await user.type(
      await within(dialog).findByRole("textbox", { name: "Subject" }),
      "Send the renewal quote",
    );
    await user.click(within(dialog).getByRole("button", { name: "Add task" }));

    await waitFor(() => expect(posted).toHaveLength(1));
    expect(posted[0]).toMatchObject({
      kind: "task",
      subject: "Send the renewal quote",
      links: [{ entity_type: "contact", entity_id: "p-1" }],
    });
  });

  // A quiet rung already says so in the Focus card's status, so the moment's own
  // sentence under it would be the same news twice. Neither an agent byline nor a
  // verb a reader can press belongs on a record where nothing is asked.
  it("prints no suggestion card, byline, readiness word, or coverage sentence for a quiet record", async () => {
    mount("overview", { ...view, moment: quietDayMoment });

    await recordHeader();
    expect(screen.queryByText(quietDayMoment.why_now)).toBeNull();
    expect(screen.queryByText(en["co.suggest.byline"])).toBeNull();
    expect(screen.queryByText("Ready")).toBeNull();
    expect(
      screen.queryByRole("button", { name: "Log an interaction" }),
    ).toBeNull();
  });

  // This contrast shows the rule above is not a blanket deletion: a rung
  // that asks for something draws its verb in the Focus card's step. The
  // ladder is a rule, so the step wears no agent byline.
  it("puts the verb of a rung that does ask for something in the Focus card's step", async () => {
    mount("overview", { ...view, moment: quietMoment });

    const fact = await screen.findByText("Dana has gone quiet");
    expect(fact.closest("h2")).not.toBeNull();
    const move = document.querySelector(".focus-card-move-body");
    if (!(move instanceof HTMLElement)) {
      throw new Error("the moment is not drawn as the Focus card's step");
    }
    expect(
      within(move).getByRole("button", { name: /Draft a follow-up/ }),
    ).toBeTruthy();
    expect(within(move).queryByText(en["co.suggest.byline"])).toBeNull();
  });

  it("logs a meeting on a quiet contact from the header", async () => {
    const user = userEvent.setup();
    const posted: unknown[] = [];
    mount("overview", { ...view, moment: quietDayMoment }, [], {
      "POST /activities": (body) => {
        posted.push(body);
        return jsonResponse({}, 201);
      },
    });

    await user.click(
      within(await recordHeader()).getByRole("button", {
        name: new RegExp(en["shell.shortcuts.logActivity"]),
      }),
    );
    const dialog = await screen.findByRole("dialog", { name: en["log.title"] });
    await user.click(
      await within(dialog).findByRole("combobox", { name: "Type" }),
    );
    await user.click(await screen.findByRole("option", { name: "Meeting" }));
    await user.type(
      await within(dialog).findByRole("textbox", { name: "Subject" }),
      "Coffee at the fair",
    );
    await user.click(within(dialog).getByRole("button", { name: "Log" }));

    await waitFor(() => expect(posted).toHaveLength(1));
    expect(posted[0]).toMatchObject({
      kind: "meeting",
      subject: "Coffee at the fair",
      meeting_status: "held",
      links: [{ entity_type: "contact", entity_id: "p-1" }],
    });
  });

  // The `task` surface ContactMomentDestination documents ("the task sheet")
  // must not fall through runAction's default and do nothing. That is a
  // capability the API serves and no screen offers, as with the header's Add task.
  const taskMoment: Contact360["moment"] = {
    claim_key: "moment:overdue_promise",
    evidence_fingerprint: "fp-task",
    rule: "overdue_promise",
    headline: "Something is due",
    why_now: "The next step needs a task to track it.",
    confidence: "observed_fact",
    evidence: [],
    recommended_action: {
      kind: "complete_task",
      label: "File a task",
      state: "available",
      destination: { surface: "task" },
    },
  };

  it("adds a task from the moment card's own 'task' surface", async () => {
    const user = userEvent.setup();
    const posted: unknown[] = [];
    mount("overview", { ...view, moment: taskMoment }, [], {
      "POST /activities": (body) => {
        posted.push(body);
        return jsonResponse({}, 201);
      },
    });

    await user.click(
      await screen.findByRole("button", { name: "File a task" }),
    );
    const dialog = await screen.findByRole("dialog", { name: "Add task" });
    await user.type(
      await within(dialog).findByRole("textbox", { name: "Subject" }),
      "Chase the signed order",
    );
    await user.click(within(dialog).getByRole("button", { name: "Add task" }));

    await waitFor(() => expect(posted).toHaveLength(1));
    expect(posted[0]).toMatchObject({
      kind: "task",
      subject: "Chase the signed order",
      links: [{ entity_type: "contact", entity_id: "p-1" }],
    });
  });
});

// Whether the page let a press on a tel: link dial. The dial is then stopped,
// so the test window keeps an address the next mount can read.
function pressDial(link: HTMLElement): boolean {
  let dialed = false;
  const stop = (event: Event) => {
    dialed = !event.defaultPrevented;
    event.preventDefault();
  };
  window.addEventListener("click", stop);
  fireEvent.click(link);
  window.removeEventListener("click", stop);
  return dialed;
}

// Every number on the page dials and opens the page's own Log activity drawer
// on Call. The shell's host is mounted too, so a second form would show.
describe("logging a call started on the page", () => {
  const NUMBER = "+49 30 1234 5678";
  const withPhone: Contact360 = {
    ...view,
    contact: {
      ...view.contact,
      phones: [
        {
          id: "ph-1",
          phone: NUMBER,
          phone_type: "work",
          is_primary: true,
          position: 0,
          source: "manual",
          captured_by: "human:u-1",
        },
      ],
    },
  };
  const inShell = (page: ReactNode) => <CallLogHost>{page}</CallLogHost>;

  function mountWithCalls(page: Contact360 = withPhone, extra = {}) {
    const posted: unknown[] = [];
    mount(
      "overview",
      page,
      [],
      {
        "POST /activities": (body) => {
          posted.push(body);
          return jsonResponse({}, 201);
        },
        ...extra,
      },
      undefined,
      inShell,
    );
    return posted;
  }

  // Enabled once the grant has answered, which is when a press may open a form.
  async function readyToLog() {
    await waitFor(async () =>
      expect(
        within(await recordHeader()).getByRole("button", {
          name: new RegExp(en["shell.shortcuts.logActivity"]),
        }),
      ).toHaveProperty("disabled", false),
    );
  }

  it("opens one drawer on Call from the number, and files the call on this contact", async () => {
    const user = userEvent.setup();
    const posted = mountWithCalls();
    await readyToLog();

    const [number] = await screen.findAllByRole("link", { name: NUMBER });
    expect(pressDial(number)).toBe(true);
    const dialog = await screen.findByRole("dialog", { name: en["log.title"] });
    expect(screen.getAllByRole("dialog")).toHaveLength(1);
    expect(
      (await within(dialog).findByRole("combobox", { name: "Type" }))
        .textContent,
    ).toContain("Call");
    await user.type(
      await within(dialog).findByRole("textbox", { name: "Subject" }),
      "Agreed the depot dates",
    );
    await user.click(within(dialog).getByRole("button", { name: "Log" }));

    await waitFor(() => expect(posted).toHaveLength(1));
    expect(posted[0]).toMatchObject({
      kind: "call",
      links: [{ entity_type: "contact", entity_id: "p-1" }],
    });
  });

  it("only dials for a reader without the create grant", async () => {
    mount(
      "overview",
      withPhone,
      [],
      {},
      { contact: ["read", "update"] },
      inShell,
    );
    const header = await recordHeader();
    await waitFor(() =>
      expect(
        within(header).queryByRole("button", {
          name: new RegExp(en["shell.shortcuts.logActivity"]),
        }),
      ).toBeNull(),
    );

    const [number] = await screen.findAllByRole("link", { name: NUMBER });
    expect(pressDial(number)).toBe(true);
    expect(screen.queryByRole("dialog")).toBeNull();
  });
});
