/** @vitest-environment happy-dom */

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import {
  act,
  fireEvent,
  render,
  renderHook,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { type ReactNode, useState } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { components } from "../../api/schema";
import { useActivityGate, writableTarget } from "../../components/activitygate";
import { SEARCH_DEBOUNCE_MS } from "../../design-system/debouncedsearch";
import { armHoverIntent } from "../../design-system/hoverintent-testing";
import { UTC_ZONE } from "../../format/timezone";
import { LocaleProvider } from "../../i18n";
import { en } from "../../i18n/en";
import { routeHash } from "../../lib/router";
import { useShortcutDispatcher } from "../../lib/shortcuts";
import { ViewerZoneProvider } from "../../lib/viewerzone";
import { company360 } from "../../testing/company.fixtures";
import { type GrantSpec, meFixture } from "../../testing/mefixture";
import { CompanyActionBadges } from "./companyheader";
import {
  type ActivityDrawer,
  CompanyHeaderActions,
  openingContacts,
} from "./companyheaderactions";

// The verb shows "Meet", so its name starts with the word a speech user says.
const BOOK_NAME = `${en["record.verb.meet"]}, ${en["scheduling.bookContact"]}`;

// The account header's Email and Log strip, and the menu's Add task. The strip
// is icon-first like every other record header's action strip.

type Company = components["schemas"]["Company"];
type Company360 = components["schemas"]["Company360"];

const COMPANY: Company = {
  writable: true,
  id: "o-1",
  display_name: "Brandt Automotive GmbH",
  status: "customer",
  owner_id: "u-owner",
  captured_by: "human:u-author",
  source: "manual",
  version: 1,
  created_at: "2026-06-01T08:00:00Z",
  updated_at: "2026-06-01T08:00:00Z",
};

afterEach(() => {
  vi.unstubAllGlobals();
});

function rosterRow(
  id: string,
  name: string,
  score: number,
): components["schemas"]["Company360Contact"] {
  return {
    contact_id: id,
    full_name: name,
    attachable: true,
    strength: {
      score,
      bucket: "moderate",
      factors: { recency: 0, frequency: 0, reciprocity: 0, direction: 0 },
    },
    deal_roles: [],
    consent: {},
  };
}

// Two contacts, the 360's ranking putting Mara first while the account's
// best route in runs through Jonas.
const TWO_CONTACTS: Company360 = {
  ...company360,
  contacts: {
    data: [
      rosterRow("c-mara", "Mara Lenz", 40),
      rosterRow("c-jonas", "Jonas Keller", 35),
    ],
    page: { has_more: false, next_cursor: null },
  },
  strength: {
    score: 60,
    bucket: "moderate",
    contact_count: 2,
    contributor_contact_id: "c-jonas",
    factors: { recency: 0, frequency: 0, reciprocity: 0, direction: 0 },
  },
};

// /me answering exactly `allow`, and nothing else, for a grant read with no
// `authorization` shape beyond it: `useCanWrite` would deny regardless of
// `allow` if `/me` carried nothing more than this.
function stubGrants(allow: GrantSpec) {
  vi.stubGlobal(
    "fetch",
    vi.fn(async (request: Request) => {
      const { pathname } = new URL(request.url);
      const body = pathname.endsWith("/me")
        ? meFixture({ allow })
        : { data: [], page: { has_more: false, next_cursor: null } };
      return new Response(JSON.stringify(body), {
        status: 200,
        headers: { "content-type": "application/json" },
      });
    }),
  );
}

// /me hangs, so `useCanWrite` reads `undefined` on the frames before it
// answers, for the pending-grant test below, which asserts nothing claims a
// refusal `/me` has not decided yet.
function stubMeInFlight(): Array<(response: Response) => void> {
  const answer: Array<(response: Response) => void> = [];
  vi.stubGlobal(
    "fetch",
    vi.fn((request: Request) => {
      if (new URL(request.url).pathname.endsWith("/me")) {
        return new Promise<Response>((resolve) => {
          answer.push(resolve);
        });
      }
      return Promise.resolve(
        new Response(
          JSON.stringify({
            data: [],
            page: { has_more: false, next_cursor: null },
          }),
          { status: 200, headers: { "content-type": "application/json" } },
        ),
      );
    }),
  );
  return answer;
}

function renderInApp(ui: ReactNode) {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  render(
    <QueryClientProvider client={client}>
      <LocaleProvider initial="en">
        <ViewerZoneProvider zone={UTC_ZONE}>{ui}</ViewerZoneProvider>
      </LocaleProvider>
    </QueryClientProvider>,
  );
}

// The drawer's open state moved to the page once the daily brief's own
// leading card gained a door into it (companies.tsx); this wrapper stands in
// for that page so the click-driven assertions below still exercise the real
// open/close wiring rather than a state this test would otherwise own itself.
// The strip and its menu read one gate, as on the page; Add task is a row of
// the menu.
function ActionsHost({
  company = COMPANY,
  view,
  onComposerOpen = () => undefined,
  filesOnto,
}: Readonly<{
  company?: Company;
  view?: Company360;
  onComposerOpen?: (open: boolean) => void;
  // The row the activity files onto, where the test asks the server's answer.
  filesOnto?: Company;
}>) {
  const [drawer, setDrawer] = useState<ActivityDrawer>(null);
  const activity = useActivityGate("company", writableTarget(filesOnto));
  return (
    <>
      <CompanyHeaderActions
        company={company}
        composerOpen={false}
        onComposerOpen={onComposerOpen}
        drawer={drawer}
        onDrawer={setDrawer}
        activity={activity}
        view={view}
      />
      <CompanyActionBadges
        company={company}
        activity={activity}
        onAddTask={() => setDrawer("task")}
        onOpenHistory={() => undefined}
        onSetUpPartner={() => undefined}
      />
    </>
  );
}

// Add task lives in the More menu, whose rows mount on the first open.
async function findAddTask(user: ReturnType<typeof userEvent.setup>) {
  await user.click(
    await screen.findByRole("button", { name: en["record.moreActions"] }),
  );
  return screen.findByRole("button", { name: en["log.addTask"] });
}

function renderActions() {
  renderInApp(<ActionsHost />);
}

// The account page asks nothing before pressing Log activity or Add task, as
// contactactions.tsx does. A verb this reader may not use is left out once
// `/me` answers, so a read-only seat never opens a form the store would refuse.
describe("Log activity and Add task, gated on the create grant", () => {
  // The verbs stand, waiting, while `/me` is in flight; their leaving is the
  // settled answer.
  async function settledWithout(user: ReturnType<typeof userEvent.setup>) {
    await waitFor(() =>
      expect(
        screen.queryByRole("button", { name: en["log.title"] }),
      ).toBeNull(),
    );
    for (const name of [en["contact.action.email"], BOOK_NAME]) {
      expect(screen.queryByRole("button", { name })).toBeNull();
    }
    await user.click(
      screen.getByRole("button", { name: en["record.moreActions"] }),
    );
    await screen.findByTestId("company-full-history");
    expect(
      screen.queryByRole("button", { name: en["log.addTask"] }),
    ).toBeNull();
  }

  it.each([
    ["a seat without the grant", {}, COMPANY],
    [
      "a writing role on somebody else's company",
      { activity: ["create"], company: ["read", "update"] },
      { ...COMPANY, writable: false },
    ],
    [
      "a role that may change the company but not log",
      { activity: ["read"], company: ["read", "update"] },
      COMPANY,
    ],
  ] as const)(
    "leaves Email, Book, Log and Add task out for %s",
    async (_reader, grants, company) => {
      stubGrants(grants);
      const user = userEvent.setup();
      renderInApp(<ActionsHost company={company} filesOnto={company} />);

      await settledWithout(user);
      expect(screen.queryByRole("dialog")).toBeNull();
    },
  );

  it("names the archive in each refused verb's tooltip, outside its description", async () => {
    stubGrants({ activity: ["create"] });
    const user = userEvent.setup();
    armHoverIntent();
    renderInApp(
      <ActionsHost
        company={{ ...COMPANY, archived_at: "2026-06-02T08:00:00Z" }}
      />,
    );
    const why = en["record.archivedReadOnly"];
    await screen.findByText(why);

    const log = screen.getByRole("button", { name: en["log.title"] });
    const email = screen.getByRole("button", {
      name: en["contact.action.email"],
    });
    expect(email.getAttribute("aria-describedby")).toBe(
      log.getAttribute("aria-describedby"),
    );
    const book = screen.getByRole("button", { name: BOOK_NAME });

    for (const [verb, tip] of [
      [email, `${en["contact.action.email"]}. ${why}`],
      [log, `${en["log.title"]}. ${why}`],
      [book, `${en["scheduling.bookContact"]}. ${why}`],
    ] as const) {
      const host = verb.closest(".icon-action");
      if (!(host instanceof HTMLElement)) {
        throw new Error("a verb lost its tooltip host");
      }
      await user.hover(host);
      await waitFor(() =>
        expect(
          screen.getAllByRole("tooltip").map((shown) => shown.textContent),
        ).toContain(tip),
      );
    }
  });

  it("presses both, with the grant", async () => {
    stubGrants({ activity: ["create"] });
    const user = userEvent.setup();
    renderActions();

    const log = await screen.findByRole("button", { name: en["log.title"] });
    const task = await findAddTask(user);
    expect(log.hasAttribute("disabled")).toBe(false);
    expect(task.hasAttribute("disabled")).toBe(false);
  });

  // A guard that has not answered yet refuses nothing: while /me is still in
  // flight, useCanWrite reads false the same way it would for a caller
  // without the grant, so without this, both buttons would flash the "You do
  // not have permission" sentence on every page load, before the verdict is
  // even in.
  it("stays quiet, disabled with no claimed refusal, while the grant is still in flight", async () => {
    const answer = stubMeInFlight();
    const user = userEvent.setup();
    renderActions();

    const log = await screen.findByRole("button", { name: en["log.title"] });
    const task = await findAddTask(user);
    expect(log.hasAttribute("disabled")).toBe(true);
    expect(task.hasAttribute("disabled")).toBe(true);
    expect(
      screen.getByRole("button", { name: BOOK_NAME }).hasAttribute("disabled"),
    ).toBe(true);
    expect(screen.queryByText(en["record.roleReadsOnly"])).toBeNull();

    // Settled before the test ends, or the mocked request outlives it.
    for (const resolve of answer) {
      resolve(
        new Response(JSON.stringify(meFixture({ allow: {} })), {
          status: 200,
          headers: { "content-type": "application/json" },
        }),
      );
    }
  });
});

// Outside the menu each verb is its glyph, named by its label. In the menu
// Add task leads with the same table's glyph, like every row there.
it("draws Log activity as a glyph and leads Add task with its glyph in the menu", async () => {
  stubGrants({ activity: ["create"] });
  const user = userEvent.setup();
  renderActions();

  const log = await screen.findByRole("button", { name: en["log.title"] });
  // aria-hidden, so the glyph adds nothing to the name the row is found by.
  expect(log.querySelector("svg")?.getAttribute("aria-hidden")).toBe("true");
  const task = await findAddTask(user);
  expect(task.textContent).toBe(en["log.addTask"]);
  expect(
    task.querySelector(":scope > .action-glyph")?.getAttribute("data-action"),
  ).toBe("addTask");
});

it("draws the bar's verbs in the design's order", async () => {
  stubGrants({ activity: ["create"] });
  renderActions();

  await screen.findByRole("button", { name: "Email" });
  const log = await screen.findByRole("button", { name: en["log.title"] });
  const book = screen.getByRole("button", {
    name: BOOK_NAME,
  });
  // Meet stands with Email, ahead of the two that record.
  expect(
    book.compareDocumentPosition(log) & Node.DOCUMENT_POSITION_FOLLOWING,
  ).toBeTruthy();
});

type Posted = { path: string; body: unknown };
type Asked = { posted: Posted[]; read: URL[] };

// A seat that may log, one contact at the account, and every POST kept for
// the assertions: the company verbs below reach /contacts and /activities.
function stubWritableAccount({ posted, read }: Asked) {
  vi.stubGlobal(
    "fetch",
    vi.fn(async (request: Request) => {
      const url = new URL(request.url);
      const { pathname } = url;
      let body: unknown = {
        data: [],
        page: { has_more: false, next_cursor: null },
      };
      if (pathname.endsWith("/me")) {
        body = meFixture({ allow: { activity: ["create"] } });
      } else if (pathname.endsWith("/contacts")) {
        read.push(url);
        body = {
          data: [
            { id: "c-ines", full_name: "Ines Brandt", attachable: true },
            { id: "c-inga", full_name: "Inga Brandt", attachable: false },
          ],
          page: { has_more: false, next_cursor: null },
        };
      } else if (request.method === "POST") {
        const sent: unknown = await request.json();
        posted.push({ path: pathname, body: sent });
        body = { id: "a-new" };
      } else {
        read.push(url);
      }
      return new Response(JSON.stringify(body), {
        status: request.method === "POST" ? 201 : 200,
        headers: { "content-type": "application/json" },
      });
    }),
  );
}

describe("Add task writes only tasks", () => {
  it("offers no Type, names its own verb, and saves a task due on a later day", async () => {
    const posted: Posted[] = [];
    stubWritableAccount({ posted, read: [] });
    const user = userEvent.setup();
    renderActions();

    await user.click(await findAddTask(user));
    const drawer = await screen.findByRole("dialog");
    expect(
      within(drawer).getByRole("heading", { name: "Add task" }),
    ).toBeTruthy();
    const due = await within(drawer).findByLabelText("Due date");
    expect(within(drawer).queryByLabelText(en["log.kind"])).toBeNull();
    await user.clear(due);
    const year = new Date().getFullYear() + 1;
    await user.type(due, `16/03/${year}`);
    await user.type(within(drawer).getByLabelText("Subject *"), "Demo prep");
    await user.click(within(drawer).getByRole("button", { name: "Add task" }));

    await waitFor(() => expect(posted).toHaveLength(1));
    expect(posted[0]?.path).toMatch(/\/activities$/);
    expect(posted[0]?.body).toMatchObject({
      kind: "task",
      subject: "Demo prep",
    });
    expect(posted[0]?.body).toHaveProperty(
      "due_at",
      expect.stringMatching(new RegExp(`^${year}-03-1[56]T`)),
    );
  });

  it("keeps Type on Log activity, and says why a later day is greyed out", async () => {
    stubWritableAccount({ posted: [], read: [] });
    const user = userEvent.setup();
    renderActions();

    await user.click(
      await screen.findByRole("button", { name: en["log.title"] }),
    );
    const drawer = await screen.findByRole("dialog");
    expect(await within(drawer).findByLabelText(en["log.kind"])).toBeTruthy();
    expect(within(drawer).getByText(en["log.dateHint"])).toBeTruthy();
    expect(
      within(drawer).getByRole("button", { name: en["log.save"] }),
    ).toBeTruthy();
  });
});

describe("Book a meeting from the account", () => {
  afterEach(() => {
    globalThis.location.hash = "";
    vi.useRealTimers();
  });

  it("asks which of the account's contacts, then opens that contact's booking screen", async () => {
    const read: URL[] = [];
    stubWritableAccount({ posted: [], read });
    const user = userEvent.setup();
    renderActions();

    // The picker is drawn once `/me` allows it; before that the face is a
    // disabled stand-in.
    const book = () => screen.getByRole("button", { name: BOOK_NAME });
    await waitFor(() => expect(book().hasAttribute("disabled")).toBe(false));
    await user.click(book());
    await user.type(
      await screen.findByRole("combobox", {
        name: en["scheduling.bookPickContact"],
      }),
      "Ines",
    );
    const ines = await screen.findByRole("option", { name: "Ines Brandt" });
    // Inga's booking screen would refuse this reader.
    expect(screen.getAllByRole("option")).toHaveLength(1);
    await user.click(ines);

    expect(globalThis.location.hash).toBe(
      routeHash({ screen: "book", id: "contact-c-ines" }),
    );
    const contactsAsked = read.find((url) =>
      url.pathname.endsWith("/contacts"),
    );
    expect(contactsAsked?.searchParams.get("company_id")).toBe(COMPANY.id);
  });

  it("opens on the account's contacts, the best route in first, before a word is typed", async () => {
    const read: URL[] = [];
    stubWritableAccount({ posted: [], read });
    renderInApp(<ActionsHost view={TWO_CONTACTS} />);

    const book = () => screen.getByRole("button", { name: BOOK_NAME });
    await waitFor(() => expect(book().hasAttribute("disabled")).toBe(false));
    vi.useFakeTimers();
    fireEvent.click(book());
    await act(() => vi.advanceTimersByTimeAsync(SEARCH_DEBOUNCE_MS));

    const listed = screen.getAllByRole("option");
    expect(listed.map((row) => row.textContent)).toEqual([
      expect.stringContaining("Jonas Keller"),
      expect.stringContaining("Mara Lenz"),
    ]);
    // The roster in hand answers the empty box; the server is not asked.
    expect(read.some((url) => url.pathname.endsWith("/contacts"))).toBe(false);

    fireEvent.click(listed[0]);
    expect(globalThis.location.hash).toBe(
      routeHash({ screen: "book", id: "contact-c-jonas" }),
    );
  });

  it("opens on the contacts this reader may book with, and leaves out the rest", () => {
    const [mara, jonas] = TWO_CONTACTS.contacts?.data ?? [];
    if (!mara || !jonas) throw new Error("the fixture lost its two contacts");
    const roster = (rows: (typeof mara)[]): Company360 => ({
      ...TWO_CONTACTS,
      contacts: { data: rows, page: { has_more: true, next_cursor: null } },
    });
    const viewOnly = { ...jonas, attachable: false };
    expect(
      openingContacts(roster([mara, viewOnly]))?.map((row) => row.id),
    ).toEqual(["c-mara"]);
    // None on this page: undefined sends the picker to the server, which may
    // hold a bookable contact past it.
    expect(openingContacts(roster([viewOnly]))).toBeUndefined();
  });
});

describe("the record keys", () => {
  it.each([
    ["n", en["log.title"]],
    ["t", en["log.addTask"]],
  ])("open on %s the drawer its verb opens: %s", async (key, verb) => {
    stubGrants({ activity: ["create"] });
    const user = userEvent.setup();
    renderHook(() => useShortcutDispatcher());
    renderActions();
    const log = await screen.findByRole("button", { name: en["log.title"] });
    await waitFor(() => expect(log.hasAttribute("disabled")).toBe(false));

    await user.keyboard(key);
    const drawer = await screen.findByRole("dialog");
    expect(within(drawer).getByRole("heading", { name: verb })).toBeTruthy();
  });

  it("open the composer on M, and name their keys on the verbs", async () => {
    stubGrants({ activity: ["create"] });
    const user = userEvent.setup();
    renderHook(() => useShortcutDispatcher());
    const onComposerOpen = vi.fn();
    renderInApp(<ActionsHost onComposerOpen={onComposerOpen} />);
    const log = await screen.findByRole("button", { name: en["log.title"] });
    await waitFor(() => expect(log.hasAttribute("disabled")).toBe(false));
    expect(log.getAttribute("aria-keyshortcuts")).toBe("n");
    expect(
      screen
        .getByRole("button", { name: en["contact.action.email"] })
        .getAttribute("aria-keyshortcuts"),
    ).toBe("m");

    await user.keyboard("m");
    expect(onComposerOpen).toHaveBeenCalledWith(true);
    expect((await findAddTask(user)).getAttribute("aria-keyshortcuts")).toBe(
      "t",
    );
  });

  it("do nothing for a seat that may not log", async () => {
    stubGrants({});
    const user = userEvent.setup();
    renderHook(() => useShortcutDispatcher());
    const onComposerOpen = vi.fn();
    renderInApp(<ActionsHost onComposerOpen={onComposerOpen} />);
    await waitFor(() =>
      expect(
        screen.queryByRole("button", { name: en["log.title"] }),
      ).toBeNull(),
    );

    await user.keyboard("ntm");
    expect(screen.queryByRole("dialog")).toBeNull();
    expect(onComposerOpen).not.toHaveBeenCalled();
  });

  it("do nothing on an archived account", async () => {
    stubGrants({ activity: ["create"] });
    const user = userEvent.setup();
    renderHook(() => useShortcutDispatcher());
    const onComposerOpen = vi.fn();
    renderInApp(
      <ActionsHost
        company={{ ...COMPANY, archived_at: "2026-06-02T08:00:00Z" }}
        onComposerOpen={onComposerOpen}
      />,
    );
    await screen.findByText(en["record.archivedReadOnly"]);

    await user.keyboard("ntm");
    expect(screen.queryByRole("dialog")).toBeNull();
    expect(onComposerOpen).not.toHaveBeenCalled();
  });

  it("name no key on an archived account's verbs, since no key presses them", async () => {
    stubGrants({ activity: ["create"] });
    const user = userEvent.setup();
    renderInApp(
      <ActionsHost
        company={{ ...COMPANY, archived_at: "2026-06-02T08:00:00Z" }}
      />,
    );
    await screen.findByText(en["record.archivedReadOnly"]);

    const verbs = [
      screen.getByRole("button", { name: en["log.title"] }),
      screen.getByRole("button", { name: en["contact.action.email"] }),
      await findAddTask(user),
    ];
    for (const verb of verbs) {
      expect(verb.hasAttribute("aria-keyshortcuts")).toBe(false);
    }
  });
});
