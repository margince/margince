// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import {
  cleanup,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import type { ComponentProps } from "react";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { ToastProvider, ToastRegion } from "../../design-system/toast";
import { en } from "../../i18n/en";
import type { Company360 } from "../../lib/company360";
import { company360, emptySection } from "../../testing/company.fixtures";
import { pretendReaderZone } from "../../testing/readerzone.testkit";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import type { AccountScan } from "./accountscan";
import type { Suggestion } from "./company360.suggestions";
import { CompanySuggestedSteps } from "./companysuggestedsteps";

beforeEach(() => pretendReaderZone("Europe/Berlin"));
afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

const ID = company360.company.id;

const DEAL = {
  entity_type: "deal",
  entity_id: "d-1",
  name: "Fleet renewal",
  at: "2026-02-20T09:00:00Z",
  origin: "Open deal, last worked",
} as const;

const body = (subject: string): NonNullable<Suggestion["task"]> => ({
  subject,
  source: "manual",
  task_type: "review",
  links: [
    { entity_type: "company", entity_id: ID },
    { entity_type: "deal", entity_id: "d-1" },
  ],
});

const STALLED: Suggestion = {
  kind: "stalled_deal",
  fingerprint: "f-stalled",
  title: "Move the stalled deal",
  reason: "No activity for 100 days.",
  evidence: [DEAL],
  action: { kind: "open_deal", deal_id: "d-1" },
  task: body("Move the stalled deal"),
};

const RISK: Suggestion = {
  kind: "risk_raised",
  fingerprint: "f-risk",
  title: "Address the data residency concern",
  reason: "Jan wrote that hosting outside the EU would end the evaluation.",
  evidence: [],
  action: null,
  task: body("Address the data residency concern"),
};

const mail = (
  more: Partial<
    NonNullable<Suggestion["evidence"][number]["email_summary"]>
  > = {},
): Suggestion["evidence"][number] => ({
  entity_type: "activity",
  entity_id: "a-1",
  email_summary: {
    activity_id: "a-1",
    occurred_at: "2026-05-14T09:00:00Z",
    occurred_precision: "day",
    version: 1,
    subject: "Price for the whole team",
    preview: "What would 200 seats cost us per year?",
    counterparty: "Katrin Berger",
    direction: "inbound",
    display_status: "team",
    move: "needs_reply",
    attachment_count: 0,
    ...more,
  },
});

type Shown = Partial<{
  scan: Partial<AccountScan>;
  view: Partial<Company360>;
  routes: Parameters<typeof installFetchStub>[0];
  verbs: Partial<ComponentProps<typeof CompanySuggestedSteps>>;
  /** Holds a dismissal back until it settles, and may refuse it. */
  dismissal: (fingerprint: string) => Promise<Response | undefined>;
}>;

/** The section on a server whose list drops what is set aside. */
function show(
  suggestions: readonly Suggestion[],
  { scan, view, routes, verbs, dismissal }: Shown = {},
) {
  const aside = new Set<string>();
  const sent: string[] = [];
  const answer = () =>
    jsonResponse({
      company_id: ID,
      state: "done",
      generated_by: "deterministic",
      findings_dropped: 0,
      ...scan,
      findings: suggestions.filter(
        ({ fingerprint }) => !aside.has(fingerprint),
      ),
    } satisfies AccountScan);
  installFetchStub({
    "GET /me": meRoute({
      company: ["read", "update"],
      activity: ["read", "create", "update", "delete"],
    }),
    "GET /deal-suggestions": () => jsonResponse(emptySection),
    [`POST /companies/${ID}/scan`]: answer,
    [`GET /companies/${ID}/scan`]: answer,
    [`POST /companies/${ID}/suggestions/dismiss`]: async (posted) => {
      const { fingerprint } = posted as { fingerprint: string };
      const refused = await dismissal?.(fingerprint);
      if (refused) return refused;
      aside.add(fingerprint);
      sent.push(`aside ${fingerprint}`);
      return new Response(null, { status: 204 });
    },
    [`DELETE /companies/${ID}/suggestions/dismiss`]: () => {
      aside.clear();
      sent.push("back");
      return new Response(null, { status: 204 });
    },
    "POST /tasks": (posted) => {
      sent.push(`task ${JSON.stringify(posted)}`);
      return jsonResponse(
        { id: "t-1", kind: "task", version: 1, archivable: true, links: [] },
        201,
      );
    },
    "DELETE /activities/t-1": () => {
      sent.push("archived");
      return jsonResponse({ id: "t-1", kind: "task", version: 2 });
    },
    ...routes,
  });
  const heard = {
    onPrepareMeeting: vi.fn(),
    onOpenRecord: vi.fn(),
    onOpenReceipt: vi.fn(),
    onOpenEmail: vi.fn(),
    onPerform: vi.fn(),
    onOpenTask: vi.fn(),
  };
  const page = (
    <StoryProviders>
      <ToastProvider>
        <CompanySuggestedSteps
          companyId={ID}
          view={{ ...company360, suggestions: [...suggestions], ...view }}
          {...heard}
          {...verbs}
        />
        <ToastRegion />
      </ToastProvider>
    </StoryProviders>
  );
  return { ...render(page), sent, heard };
}

const named = (key: "tasks.addAsNamed" | "record.setAside.verbNamed") =>
  en[key].replace("{title}", STALLED.title ?? "");
const refused = async () =>
  jsonResponse({ code: "conflict", title: "Conflict", status: 409 }, 409);
const heading = () =>
  screen.queryByRole("heading", { name: en["co.tasks.suggested"] });

it("adds the server's own body as a task, and one Undo takes back both", async () => {
  const user = userEvent.setup();
  const { sent } = show([STALLED, RISK]);

  await user.click(
    await screen.findByRole("button", { name: named("tasks.addAsNamed") }),
  );

  await waitFor(() =>
    expect(screen.queryByText("Move the stalled deal")).toBeNull(),
  );
  await waitFor(() =>
    expect(sent).toEqual([
      `task ${JSON.stringify(STALLED.task)}`,
      "aside f-stalled",
    ]),
  );
  await user.click(
    await screen.findByRole("button", { name: en["common.undo"] }),
  );

  expect(await screen.findByText("Move the stalled deal")).toBeVisible();
  await waitFor(() => expect(sent.slice(2)).toEqual(["archived", "back"]));
});

it("brings back a suggestion that did not leave, though another was added since", async () => {
  const user = userEvent.setup();
  const stalled = Promise.withResolvers<Response>();
  const { sent } = show([STALLED, RISK], {
    dismissal: async (fingerprint) =>
      fingerprint === STALLED.fingerprint ? stalled.promise : undefined,
  });

  await user.click(
    await screen.findByRole("button", { name: named("tasks.addAsNamed") }),
  );
  await waitFor(() =>
    expect(screen.queryByText("Move the stalled deal")).toBeNull(),
  );
  await user.click(
    screen.getByRole("button", { name: en["co.suggest.act.addTask"] }),
  );
  await waitFor(() => expect(sent).toContain("aside f-risk"));
  stalled.resolve(
    jsonResponse({ code: "conflict", title: "Conflict", status: 409 }, 409),
  );

  expect(await screen.findByText("Move the stalled deal")).toBeVisible();
  expect(
    screen.getByText(en["co.suggest.addedStillListed"], { exact: false }),
  ).toBeVisible();
  expect(
    screen.queryByText(en["co.suggest.dismissFailed"], { exact: false }),
  ).toBeNull();
  expect(screen.queryByText(RISK.title ?? "")).toBeNull();
});

it.each([
  ["a glyph", STALLED, named("tasks.addAsNamed")],
  ["a button", RISK, en["co.suggest.act.addTask"]],
])(
  "makes no second task from %s whose suggestion could not leave, until Undo",
  async (_verb, suggestion, name) => {
    const user = userEvent.setup();
    const { sent } = show([suggestion], { dismissal: refused });

    await user.click(await screen.findByRole("button", { name }));
    await screen.findByText(en["co.suggest.addedStillListed"], {
      exact: false,
    });
    const add = screen.getByRole("button", { name });
    expect(add).toHaveAccessibleDescription(
      expect.stringContaining(en["tasks.added"]),
    );
    await user.click(add);
    expect(sent.filter((what) => what.startsWith("task"))).toHaveLength(1);

    await user.click(screen.getByRole("button", { name: en["common.undo"] }));
    await waitFor(() =>
      expect(
        screen.queryByText(en["co.suggest.addedStillListed"], { exact: false }),
      ).toBeNull(),
    );
    await user.click(screen.getByRole("button", { name }));
    await waitFor(() =>
      expect(sent.filter((what) => what.startsWith("task"))).toHaveLength(2),
    );
  },
);

it("says that a suggestion could not go, though another went since", async () => {
  const user = userEvent.setup();
  const stalled = Promise.withResolvers<Response>();
  show([STALLED, RISK], {
    dismissal: async (fingerprint) =>
      fingerprint === STALLED.fingerprint ? stalled.promise : undefined,
  });
  const notNow = ({ title }: Suggestion) =>
    screen.findByRole("button", {
      name: en["record.setAside.verbNamed"].replace("{title}", title ?? ""),
    });

  await user.click(await notNow(STALLED));
  await user.click(await notNow(RISK));
  await waitFor(() => expect(screen.queryByText(RISK.title ?? "")).toBeNull());
  expect(await notNow(STALLED)).toHaveAttribute("aria-busy", "true");
  stalled.resolve(await refused());

  expect(
    await screen.findByText(en["co.suggest.dismissFailed"], { exact: false }),
  ).toBeVisible();
});

it("drops the refusal of a suggestion that then left as a task", async () => {
  const user = userEvent.setup();
  let presses = 0;
  show([STALLED, RISK], {
    dismissal: async () => (presses++ === 0 ? refused() : undefined),
  });

  await user.click(
    await screen.findByRole("button", {
      name: named("record.setAside.verbNamed"),
    }),
  );
  await screen.findByText(en["co.suggest.dismissFailed"], { exact: false });
  await user.click(
    screen.getByRole("button", { name: named("tasks.addAsNamed") }),
  );

  await waitFor(() =>
    expect(screen.queryByText(STALLED.title ?? "")).toBeNull(),
  );
  expect(
    screen.queryByText(en["co.suggest.dismissFailed"], { exact: false }),
  ).toBeNull();
});

it("sends the way back only once the suggestion has left", async () => {
  const user = userEvent.setup();
  const left = Promise.withResolvers<undefined>();
  const { sent } = show([STALLED], { dismissal: () => left.promise });

  await user.click(
    await screen.findByRole("button", { name: named("tasks.addAsNamed") }),
  );
  await user.click(
    await screen.findByRole("button", { name: en["common.undo"] }),
  );
  await waitFor(() => expect(sent).toContain("archived"));
  expect(sent).not.toContain("back");
  left.resolve(undefined);

  expect(await screen.findByText("Move the stalled deal")).toBeVisible();
  await waitFor(() =>
    expect(sent.slice(1)).toEqual(["archived", "aside f-stalled", "back"]),
  );
});

it("keeps the suggestion and says why when the task was refused", async () => {
  const user = userEvent.setup();
  const { sent } = show([STALLED], {
    routes: {
      "POST /tasks": () =>
        jsonResponse({ code: "conflict", title: "Conflict", status: 409 }, 409),
    },
  });

  await user.click(
    await screen.findByRole("button", { name: named("tasks.addAsNamed") }),
  );

  expect(
    await screen.findByText(en["tasks.addFailed"], { exact: false }),
  ).toBeVisible();
  expect(screen.getByText("Move the stalled deal")).toBeVisible();
  expect(sent).toEqual([]);
});

it("words the task button where the suggestion has no verb of its own", async () => {
  show([RISK]);

  await screen.findByRole("button", { name: en["co.suggest.act.addTask"] });
  expect(screen.getAllByRole("button")).toHaveLength(2);
});

it("moves focus to the next suggestion when one is set aside", async () => {
  const user = userEvent.setup();
  show([STALLED, RISK]);

  await user.click(
    await screen.findByRole("button", {
      name: named("record.setAside.verbNamed"),
    }),
  );

  await waitFor(() =>
    expect(screen.queryByText("Move the stalled deal")).toBeNull(),
  );
  expect(
    screen.getByRole("button", { name: en["co.suggest.act.addTask"] }),
  ).toHaveFocus();
});

it("names the sender and the day of a message, and opens it", async () => {
  const user = userEvent.setup();
  const { heard } = show([{ ...STALLED, evidence: [mail()] }]);

  await user.click(
    await screen.findByRole("button", { name: /^Katrin Berger, .*14/ }),
  );

  expect(heard.onOpenEmail).toHaveBeenCalledExactlyOnceWith("a-1");
});

it("gives up nothing of a message this reader may not open", async () => {
  const { container } = show([
    { ...STALLED, evidence: [mail({ display_status: "withheld" })] },
  ]);

  expect(
    await screen.findByText(en["email.withheldSubject"], { exact: false }),
  ).toBeVisible();
  expect(container.textContent).not.toMatch(/Katrin|200 seats|Price for/);
});

it("prints a record once when the words name it, and still says and opens it", async () => {
  const user = userEvent.setup();
  const { heard } = show([
    { ...STALLED, title: "Move stalled deal “Fleet renewal”" },
  ]);

  const source = await screen.findByRole("button", {
    name: /^Fleet renewal, Open deal, last worked, .*20/,
  });
  expect(within(source).getByText(/Fleet renewal/)).toHaveClass("sr-only");
  await user.click(source);

  expect(heard.onOpenRecord).toHaveBeenCalledExactlyOnceWith("deal", "d-1");
});

it("offers the next meeting with its day and time, and no draft to a contact", async () => {
  const user = userEvent.setup();
  const { heard } = show([], {
    view: {
      next_meeting: {
        activity_id: "a-9",
        starts_at: "2026-06-04T12:00:00Z",
        occurred_precision: "instant",
        subject: "Renewal review",
        participants: [{ contact_id: "p-1", display_name: "Katrin Berger" }],
      },
    },
  });

  expect(await screen.findByText(/4 Jun, 14:00/)).toBeVisible();
  await user.click(
    screen.getByRole("button", { name: en["today.meeting.prepare"] }),
  );
  expect(heard.onPrepareMeeting).toHaveBeenCalledExactlyOnceWith("a-9");
});

const READ = { exchanges: 14, deals: 1, window_days: 180 };

const NO_MODEL = "No model is configured here, so rules wrote these.";

it("says what a settled read took in, and that rules wrote the rows", async () => {
  show([STALLED], { scan: { read: READ } });

  expect(
    await screen.findByText("Read 14 exchanges and 1 open deal, last 180 days"),
  ).toBeVisible();
  expect(screen.getByText(en["co.brief.by.deterministic"])).toBeVisible();
});

it("leaves the model's byline to a screen reader", async () => {
  show([STALLED], { scan: { generated_by: "model", read: READ } });

  expect(await screen.findByText(en["co.brief.by.model"])).toHaveClass(
    "sr-only",
  );
  expect(screen.queryByText(en["co.brief.by.deterministic"])).toBeNull();
});

it("says under the rows why no model wrote them, in place of the byline", async () => {
  show([STALLED], {
    scan: { state: "degraded", degrade_reason: NO_MODEL, read: READ },
  });

  expect(await screen.findByText(NO_MODEL)).toBeVisible();
  expect(screen.queryByText(en["co.brief.by.deterministic"])).toBeNull();
});

it("says under the rows that the company has changed since the read", async () => {
  show([STALLED], { scan: { stale: true } });

  expect(await screen.findByText(en["today.scan.stale"])).toBeVisible();
});

it("stays for its reason alone when a degraded read found nothing", async () => {
  show([], { scan: { state: "degraded", degrade_reason: NO_MODEL } });

  expect(await screen.findByText(NO_MODEL)).toBeVisible();
  expect(heading()).toBeVisible();
});

it("offers a read-only seat no verb that writes, and still opens the deal", async () => {
  const user = userEvent.setup();
  const { heard } = show([STALLED, RISK], {
    routes: {
      "GET /me": meRoute(
        {
          company: ["read", "update"],
          activity: ["read", "create", "update"],
        },
        { seat: "read" },
      ),
    },
  });

  await user.click(
    await screen.findByRole("button", {
      name: en["co.suggest.act.openDeal"],
    }),
  );

  expect(heard.onPerform).toHaveBeenCalledExactlyOnceWith(STALLED.action);
  expect(screen.getAllByRole("button")).toHaveLength(2);
  expect(screen.queryByRole("button", { name: /^(Not now|Add)/ })).toBeNull();
});

it("offers no task on a company the reader may not change", async () => {
  show([STALLED, RISK], {
    view: { company: { ...company360.company, writable: false } },
  });

  await screen.findByRole("button", {
    name: named("record.setAside.verbNamed"),
  });
  expect(screen.queryByRole("button", { name: /^Add/ })).toBeNull();
});

it.each(["provider_deferred", "budget_deferred"])(
  "says when a read put off as %s starts, with nothing moving",
  async (degrade_reason) => {
    show([], {
      scan: {
        state: "queued",
        resumes_at: "2026-06-02T03:59:00Z",
        degrade_reason,
      },
    });

    const [before = ""] = en["co.suggest.scanAt"].split("{when}");
    expect(
      await screen.findByText(new RegExp(`^${before}.*05:59`)),
    ).toBeVisible();
    expect(screen.queryByText(en["today.scan.queued"])).toBeNull();
  },
);

it("keeps the rows while Margince reads", async () => {
  show([STALLED], { scan: { state: "running" } });

  expect(await screen.findByText(en["today.scan.reading"])).toBeVisible();
  expect(screen.getByText("Move the stalled deal")).toBeVisible();
});

it("draws nothing when there is nothing to suggest and no read to wait for", async () => {
  let asked = false;
  const { container } = show([], {
    routes: {
      "GET /deal-suggestions": () => {
        asked = true;
        return jsonResponse(emptySection);
      },
    },
  });

  await waitFor(() => expect(asked).toBe(true));
  expect(container.querySelector("section h3")).toBeNull();
});

it("says the suggestions are withheld, and not what they were read from", async () => {
  show([], {
    scan: { read: READ, stale: true },
    view: { suggestions: undefined, sections_omitted: ["suggestions"] },
  });

  expect(await screen.findByText(/^Not included: suggestions\./)).toBeVisible();
  expect(screen.queryByText(en["today.scan.stale"])).toBeNull();
  expect(heading()).toBeVisible();
  expect(screen.queryByText(/^Read 14/)).toBeNull();
});
