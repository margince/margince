/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import {
  act,
  cleanup,
  fireEvent,
  render as rtlRender,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import userEvent, { type UserEvent } from "@testing-library/user-event";
import type { ReactNode } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { components } from "../../api/schema";
import { activityTimeline } from "../../design-system/activitytimeline";
import { stubClipboard } from "../../design-system/clipboard-testing";
import { LocaleProvider } from "../../i18n";
import { de } from "../../i18n/de";
import { en as englishCopy } from "../../i18n/en";
import { WriteToProvider } from "../../lib/writeto";
import {
  type GrantSpec,
  meFixture,
  READS_RECORDS,
} from "../../testing/mefixture";
import { phoneRowOf, stubWindowWidth } from "../../testing/phonerow.testkit";
import { ContactsScreen } from "./contacts";

// B-EP09.10a acceptance: per-row provenance chips, row→360 navigation, and
// the honest error state. Lead-specific acceptance (score thresholds,
// promote eligibility, the §3.5 segregated LeadsScreen/LeadScreen) lives in
// leads.test.tsx.

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  window.location.hash = "";
});

function jsonResponse(body: unknown, status = 200) {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json" },
  });
}

// A seat that may add contacts: every create and the vCard import ask it.
const WRITES_CONTACTS: GrantSpec = {
  ...READS_RECORDS,
  contact: ["read", "create", "update"],
};

// A seat that may also read relationship edges, the grant an employer rides on.
const READS_EMPLOYERS: GrantSpec = {
  ...WRITES_CONTACTS,
  relationship: ["read"],
};

function render(ui: ReactNode, allow: GrantSpec = WRITES_CONTACTS) {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  client.setQueryData(["me"], meFixture({ rowScope: "all", allow }));
  return rtlRender(
    <QueryClientProvider client={client}>
      <LocaleProvider initial="en">{ui}</LocaleProvider>
    </QueryClientProvider>,
  );
}

// What a dropdown offers, in order. The options live in a portalled popup that
// only exists while the control is open, and only one popup is open at a time —
// so a list is read by opening its own control and closing it again, which is
// also what lets two Type selects on the same form be compared.
async function optionTextOf(user: UserEvent, control: HTMLElement) {
  await user.click(control);
  const text = within(screen.getByRole("listbox"))
    .getAllByRole("option")
    .map((option) => option.textContent);
  // Closed by the trigger, not by Escape: these controls sit inside a modal,
  // and Escape reaches the dialog too.
  await user.click(control);
  return text;
}

const anna = {
  id: "p-1",
  full_name: "Anna Weber",
  title: "Head of Procurement",
  emails: [{ id: "e-1", email: "anna.weber@brandt.example", is_primary: true }],
  captured_by: "connector:gmail",
  source: "gmail",
  version: 1,
};

describe("ContactsScreen (B-EP09.10a)", () => {
  it("names the owner on each row and navigates to the contact 360", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(async (request: Request) => {
        if (request.url.includes("/users")) {
          return jsonResponse({
            data: [
              { id: "u-9", email: "lena@x.test", display_name: "Lena F." },
            ],
            page: { next_cursor: null },
          });
        }
        return jsonResponse({
          data: [{ ...anna, owner_id: "u-9" }],
          page: { next_cursor: null },
        });
      }),
    );
    render(<ContactsScreen />);
    await waitFor(() => expect(screen.getByText("Anna Weber")).toBeTruthy());
    // A name the column cuts short reads in full on hover.
    expect(screen.getByText("Anna Weber").getAttribute("title")).toBe(
      "Anna Weber",
    );
    // The owner column answers "whose record is this?". The column it replaced
    // rendered "typed by a person" for every human-captured row — the same
    // string for every colleague, which named nobody.
    await waitFor(() => expect(screen.getByText("Lena F.")).toBeTruthy());
    const user = userEvent.setup();
    await user.click(screen.getByText("Anna Weber"));
    expect(window.location.hash).toBe("#/contacts/p-1");
  });

  it("writes to a row's address in the composer, without opening the row", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(async () =>
        jsonResponse({
          data: [{ ...anna, primary_email: "anna.weber@brandt.example" }],
          page: { next_cursor: null },
        }),
      ),
    );
    const writeTo = vi.fn();
    render(
      <WriteToProvider writeTo={writeTo}>
        <ContactsScreen />
      </WriteToProvider>,
    );
    await waitFor(() => expect(window.location.hash).toContain("sort="));
    const listed = window.location.hash;
    const user = userEvent.setup();
    await user.click(
      await screen.findByRole("button", { name: "anna.weber@brandt.example" }),
    );
    expect(writeTo).toHaveBeenCalledWith({
      entityType: "contact",
      entityId: "p-1",
      address: "anna.weber@brandt.example",
    });
    expect(window.location.hash).toBe(listed);
  });

  it("copies a row's address without opening the row or the composer", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(async () =>
        jsonResponse({
          data: [{ ...anna, primary_email: "anna.weber@brandt.example" }],
          page: { next_cursor: null },
        }),
      ),
    );
    const user = userEvent.setup();
    const clipboard = stubClipboard("accepts");
    const writeTo = vi.fn();
    render(
      <WriteToProvider writeTo={writeTo}>
        <ContactsScreen />
      </WriteToProvider>,
    );
    await waitFor(() => expect(window.location.hash).toContain("sort="));
    const listed = window.location.hash;

    await user.click(
      await screen.findByRole("button", {
        name: englishCopy["contactLink.copyEmail"],
      }),
    );

    expect(
      await screen.findByRole("button", {
        name: englishCopy["contactLink.emailCopied"],
      }),
    ).toBeTruthy();
    expect(clipboard.written).toEqual(["anna.weber@brandt.example"]);
    expect(writeTo).not.toHaveBeenCalled();
    expect(window.location.hash).toBe(listed);
  });

  it("says a row is unassigned rather than leaving the owner blank", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(async () =>
        jsonResponse({ data: [anna], page: { next_cursor: null } }),
      ),
    );
    render(<ContactsScreen />);
    await waitFor(() => expect(screen.getByText("Anna Weber")).toBeTruthy());
    // Unowned is a fact with its own filter, not an absence: a blank cell
    // reads as "not loaded yet".
    expect(screen.getByText("Unassigned")).toBeTruthy();
  });

  it("names the company each contact works at, from the row alone", async () => {
    const urls: string[] = [];
    vi.stubGlobal(
      "fetch",
      vi.fn(async (request: Request) => {
        urls.push(request.url);
        return jsonResponse({
          data: [
            {
              ...anna,
              employer: {
                company_id: "o-1",
                company_name: "Brandt AG",
              },
            },
          ],
          page: { next_cursor: null },
        });
      }),
    );
    render(<ContactsScreen />, READS_EMPLOYERS);
    await waitFor(() => expect(screen.getByText("Brandt AG")).toBeTruthy());
    // The name rides on the contact row, so the column costs no second read:
    // one company per contact would otherwise be one fetch per row.
    expect(urls.filter((url) => url.includes("/companies"))).toHaveLength(0);
  });

  // The wire also leaves out an employer outside the reader's company scope. So
  // a reader with every grant is told only that none is theirs to see.
  it("says no employer the reader can see, never Not set, for an absent one", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(async () =>
        jsonResponse({ data: [anna], page: { next_cursor: null } }),
      ),
    );
    render(<ContactsScreen />, READS_EMPLOYERS);
    await screen.findByText("Anna Weber");
    const cell = companyCellOf("Anna Weber");
    expect(cell).toHaveTextContent(englishCopy["contacts.employerNoneVisible"]);
    expect(cell).not.toHaveTextContent(englishCopy["field.unset"]);
    expect(cell).not.toHaveTextContent(englishCopy["state.withheld"]);
  });

  // The wire sends no employer at all to a role without the edge grant, so an
  // absent one there is hidden, not empty.
  it("marks the employer hidden for a reader who may not read edges", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(async () =>
        jsonResponse({ data: [anna], page: { next_cursor: null } }),
      ),
    );
    render(<ContactsScreen />);
    await screen.findByText("Anna Weber");
    expect(companyCellOf("Anna Weber")).toHaveTextContent(
      englishCopy["state.withheld"],
    );
  });

  // The row opens the CONTACT; the company cell opens the COMPANY. Two
  // destinations in one row, and the reader picks.
  //
  // The company used to be plain text, on the reasoning that the row is
  // already a link — but it is a link to the contact, so a reader scanning who
  // works for whom had to open a contact to reach the account behind them.
  it("sends the row and the company to different records", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(async () =>
        jsonResponse({
          data: [
            {
              ...anna,
              employer: {
                company_id: "o-1",
                company_name: "Brandt AG",
              },
            },
          ],
          page: { next_cursor: null },
        }),
      ),
    );
    render(<ContactsScreen />);

    const company = await screen.findByRole("link", { name: "Brandt AG" });
    expect(company.getAttribute("href")).toBe("/#/companies/o-1");
    // The row's own identity link still goes to the contact. Asserting BOTH is
    // what says these are two destinations rather than one of them having
    // quietly taken the other's place.
    const links = await screen.findAllByRole("link");
    const hrefs = links.map((each) => each.getAttribute("href"));
    expect(hrefs).toContain("/#/contacts/p-1");
  });

  it("withholds the list from a role that cannot read contacts", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(async () =>
        jsonResponse(
          {
            type: "about:blank",
            title: "Forbidden",
            status: 403,
            detail: "missing scope contacts:read",
          },
          403,
        ),
      ),
    );
    render(<ContactsScreen />);
    expect(
      await screen.findByText(
        "Your role cannot read contacts. An administrator can grant access.",
      ),
    ).toBeTruthy();
    expect(screen.queryByText("missing scope contacts:read")).toBeNull();
    expect(screen.queryByRole("searchbox")).toBeNull();
  });
});

const dormantStrength = {
  score: 0,
  bucket: "none",
  factors: { recency: 0, frequency: 0, reciprocity: 0, direction: 0 },
  last_interaction: null,
};

// A URL-capturing fetch stub shared across the wiring tests below: every
// request is recorded so a test can assert the params it carried, and a
// caller-supplied responder decides what comes back.
function stubFetch(
  responder: (
    url: string,
    method: string,
    request: Request,
  ) => Promise<Response>,
  options?: Readonly<{
    // The deals this contact sits on and the buying role they hold on each —
    // the identity rail's own section, empty for every test that isn't about it.
    dealRoles?: readonly components["schemas"]["Contact360DealRole"][];
  }>,
): { fetchMock: ReturnType<typeof vi.fn>; urls: string[] } {
  const urls: string[] = [];
  const fetchMock = vi.fn(async (request: Request) => {
    urls.push(request.url);
    const pathname = new URL(request.url).pathname;
    if (pathname.endsWith("/360")) {
      return jsonResponse({
        as_of: "2026-08-04T09:00:00Z",
        contact: anna,
        sections_omitted: [],
        strength: dormantStrength,
        last_inbound_at: "2026-07-01T09:00:00Z",
        last_outbound_at: "2026-06-20T09:00:00Z",
        network: { colleagues: [] },
        deal_roles: {
          data: options?.dealRoles ?? [],
          page: { next_cursor: null, has_more: false },
        },
      });
    }
    if (pathname.endsWith("/context")) {
      return jsonResponse({
        anchor: { type: "contact", id: "p-1" },
        sections: [],
      });
    }
    const answer = await responder(request.url, request.method, request);
    // The record's verbs and the relationships panel ask the grant before
    // they draw, so a responder that never named a session gets one holding
    // what a rep working their own contacts holds. A spec that answers /me
    // itself — a refusal, say — is passed through untouched.
    if (pathname.endsWith("/me") && answer.ok) {
      const body: unknown = await answer.clone().json();
      if (typeof body === "object" && body !== null && "user" in body) {
        return answer;
      }
      return jsonResponse(
        meFixture({
          allow: {
            ...READS_RECORDS,
            contact: ["read", "create", "update", "delete"],
            relationship: ["read", "create", "update", "delete"],
            activity: ["read", "create"],
          },
        }),
      );
    }
    return answer;
  });
  vi.stubGlobal("fetch", fetchMock);
  return { fetchMock, urls };
}

function emptyPage() {
  return jsonResponse({
    data: [],
    page: { next_cursor: null, has_more: false },
  });
}

describe("ContactsScreen — search/sort/pagination (P-14)", () => {
  it("carries the debounced search term into the next fetch", async () => {
    const { urls } = stubFetch(async () => emptyPage());
    render(<ContactsScreen />);
    await waitFor(() => expect(urls.length).toBeGreaterThan(0));

    vi.useFakeTimers();
    try {
      fireEvent.change(screen.getByLabelText("Search"), {
        target: { value: "anna" },
      });
      act(() => {
        vi.advanceTimersByTime(250);
      });
    } finally {
      vi.useRealTimers();
    }

    await waitFor(() =>
      expect(urls.some((url) => url.includes("q=anna"))).toBe(true),
    );
  });

  it("fetches the next cursor page when the pager steps past the loaded page", async () => {
    const { urls } = stubFetch(async (url) => {
      if (url.includes("cursor=c1")) {
        return jsonResponse({
          data: [{ ...anna, id: "p-2", full_name: "Otto Fischer" }],
          page: { next_cursor: null, has_more: false },
        });
      }
      return jsonResponse({
        data: [anna],
        page: { next_cursor: "c1", has_more: true },
      });
    });
    render(<ContactsScreen />);
    await waitFor(() => expect(screen.getByText("Anna Weber")).toBeTruthy());

    const next = screen.getByRole("button", { name: "Next" });
    expect((next as HTMLButtonElement).disabled).toBe(false);
    const user = userEvent.setup();
    await user.click(next);

    await waitFor(() => expect(screen.getByText("Otto Fischer")).toBeTruthy());
    expect(urls.some((url) => url.includes("cursor=c1"))).toBe(true);
  });
});

describe("ContactsScreen — New contact", () => {
  it("asks how to reach them up front and folds the rest under More details", async () => {
    stubFetch(async () => emptyPage());
    render(<ContactsScreen />);
    const user = userEvent.setup();
    await user.click(screen.getByTestId("new-record"));
    expect(screen.getByLabelText("Job title")).toBeTruthy();
    const reach = screen.getByRole("group", {
      name: englishCopy["create.reachBy"],
    });
    expect(within(reach).getByLabelText("Email")).toBeTruthy();
    expect(within(reach).getByLabelText("Phone")).toBeTruthy();
    expect(within(reach).getByLabelText("LinkedIn")).toBeTruthy();
    const fold = screen
      .getByText(englishCopy["create.moreDetails"])
      .closest("details");
    expect(fold).not.toHaveAttribute("open");
    expect(fold).toContainElement(screen.getByText("Add email"));
    expect(fold).toContainElement(screen.getByText("Add phone"));
  });

  // The Type options are keyed messages; the reader sees their words.
  it("shows translated Type option text, not the raw i18n key", async () => {
    const user = userEvent.setup();
    stubFetch(async () => emptyPage());
    render(<ContactsScreen />);
    await user.click(screen.getByTestId("new-record"));
    await user.click(screen.getByText(englishCopy["create.moreDetails"]));
    await user.click(screen.getByText("Add email"));
    await user.click(screen.getByText("Add phone"));
    const [emailType, phoneType] = screen.getAllByLabelText("Type");

    const emailOptionText = await optionTextOf(user, emailType);
    expect(emailOptionText).toEqual(["Not set", "Work", "Personal", "Other"]);
    expect(emailOptionText).not.toContain("field.emailWork");

    const phoneOptionText = await optionTextOf(user, phoneType);
    expect(phoneOptionText).toEqual([
      "Not set",
      "Work",
      "Mobile",
      "Home",
      "Other",
    ]);
    expect(phoneOptionText).not.toContain("field.phoneWork");
  });

  it("shows German Type option text under the de locale", async () => {
    const user = userEvent.setup();
    stubFetch(async () => emptyPage());
    const client = new QueryClient({
      defaultOptions: { queries: { retry: false } },
    });
    client.setQueryData(
      ["me"],
      meFixture({ rowScope: "all", allow: WRITES_CONTACTS }),
    );
    rtlRender(
      <QueryClientProvider client={client}>
        <LocaleProvider initial="de">
          <ContactsScreen />
        </LocaleProvider>
      </QueryClientProvider>,
    );
    await user.click(screen.getByTestId("new-record"));
    await user.click(screen.getByText(de["create.moreDetails"]));
    await user.click(screen.getByText("E-Mail hinzufügen"));
    const optionText = await optionTextOf(user, screen.getByLabelText("Typ"));
    expect(optionText).toEqual([
      "Nicht festgelegt",
      "Geschäftlich",
      "Privat",
      "Sonstige",
    ]);
  });

  it("posts the full form, the Email box as the primary address, once More details holds a value", async () => {
    const user = userEvent.setup();
    let posted: { path: string; body: unknown } | null = null;
    stubFetch(async (url, method, request) => {
      if (method === "POST" && url.includes("/contacts")) {
        posted = {
          path: new URL(url).pathname,
          body: JSON.parse(await request.text()),
        };
        return jsonResponse({ ...anna, id: "p-new" }, 201);
      }
      return emptyPage();
    });
    render(<ContactsScreen />);
    await user.click(screen.getByTestId("new-record"));
    await user.type(screen.getByLabelText("Full name *"), "Otto Fischer");
    await user.type(screen.getByLabelText("Email"), "otto@example.test");
    await user.click(screen.getByText(englishCopy["create.moreDetails"]));
    await user.type(screen.getByLabelText("Last name"), "Fischer");
    await user.click(
      screen.getByRole("button", { name: englishCopy["create.saveContact"] }),
    );

    await waitFor(() => expect(posted).toBeTruthy());
    expect(posted).toMatchObject({
      path: expect.stringMatching(/\/contacts$/),
      body: {
        full_name: "Otto Fischer",
        last_name: "Fischer",
        source: "manual",
        emails: [
          {
            email: "otto@example.test",
            email_type: "work",
            is_primary: true,
            position: 0,
          },
        ],
      },
    });
  });
});

describe("ContactsScreen — archived marking (P-3)", () => {
  it("shows an Archived badge on a row with archived_at set", async () => {
    stubFetch(async () =>
      jsonResponse({
        data: [{ ...anna, archived_at: "2026-07-01T00:00:00Z" }],
        page: { next_cursor: null, has_more: false },
      }),
    );
    render(<ContactsScreen />);
    await waitFor(() => expect(screen.getByText("Anna Weber")).toBeTruthy());
    expect(screen.getByText("Archived")).toBeTruthy();
  });
});

describe("ContactsScreen — dedupe view-existing link (P-16)", () => {
  it("renders a link to the collided record on a duplicate_email 409", async () => {
    stubFetch(async (url, method) => {
      if (method === "POST" && url.includes("/contacts")) {
        return jsonResponse(
          {
            type: "about:blank",
            title: "Conflict",
            detail: "email already in use",
            code: "duplicate_email",
            details: { existing_id: "01X" },
          },
          409,
        );
      }
      return emptyPage();
    });
    render(<ContactsScreen />);
    const user = userEvent.setup();
    await user.click(screen.getByTestId("new-record"));
    await user.type(screen.getByLabelText("Full name *"), "Dup Contact");
    await user.type(screen.getByLabelText("Email"), "dup@example.test");
    await user.click(
      screen.getByRole("button", { name: englishCopy["create.saveContact"] }),
    );

    await waitFor(() =>
      expect(screen.getByText(englishCopy["dedupe.viewExisting"])).toBeTruthy(),
    );
    await user.click(screen.getByText(englishCopy["dedupe.viewExisting"]));
    expect(window.location.hash).toBe("#/contacts/01X");
  });
});

describe("ContactsScreen — a colleague holds the contact", () => {
  async function createHeld(user: UserEvent, shareRequested: boolean) {
    stubFetch(async (url, method) => {
      if (method === "POST" && url.includes("/contacts")) {
        return jsonResponse(
          {
            type: "about:blank",
            title: "Conflict",
            detail: "a colleague already has this contact",
            code: "contact_held_by_colleague",
            details: { share_requested: shareRequested },
          },
          409,
        );
      }
      return emptyPage();
    });
    render(<ContactsScreen />);
    await user.click(screen.getByTestId("new-record"));
    await user.type(screen.getByLabelText("Full name *"), "Pat Example");
    await user.type(screen.getByLabelText("Email"), "pat@example.test");
    await user.click(
      screen.getByRole("button", { name: englishCopy["create.saveContact"] }),
    );
  }

  it("says the colleague was asked to share the contact", async () => {
    const user = userEvent.setup();
    await createHeld(user, true);
    await waitFor(() =>
      expect(
        screen.getByText(englishCopy["common.heldByColleague.asked"]),
      ).toBeTruthy(),
    );
    expect(screen.queryByText(englishCopy["dedupe.viewExisting"])).toBeNull();
  });

  it("drops the request once the colleague declined it", async () => {
    const user = userEvent.setup();
    await createHeld(user, false);
    await waitFor(() =>
      expect(
        screen.getByText(englishCopy["common.heldByColleague"]),
      ).toBeTruthy(),
    );
  });
});

describe("activityTimeline", () => {
  const base = {
    id: "a-1",
    occurred_at: "2026-07-31T10:00:00Z",
    captured_by: "connector:telegram",
    source: "telegram:1:2:3",
    created_at: "2026-07-31T10:00:00Z",
    updated_at: "2026-07-31T10:00:00Z",
  };

  it("shows a channel message's text, not the word 'telegram'", () => {
    const [entry] = activityTimeline([
      { ...base, kind: "telegram", body: "hello from a real human" } as never,
    ]);
    expect(entry.title).toBe("hello from a real human");
  });

  it("keeps a mail activity's subject rather than its body", () => {
    const [entry] = activityTimeline([
      {
        ...base,
        kind: "email",
        subject: "Quarterly review",
        body: "the whole message body",
      } as never,
    ]);
    expect(entry.title).toBe("Quarterly review");
  });

  it("collapses newlines and cuts a long message so the row stays one line", () => {
    const [entry] = activityTimeline([
      {
        ...base,
        kind: "telegram",
        body: `first line\n\nsecond ${"x".repeat(200)}`,
      } as never,
    ]);
    expect(entry.title).not.toContain("\n");
    expect(entry.title.length).toBeLessThanOrEqual(140);
    expect(entry.title.endsWith("…")).toBe(true);
  });

  it("falls back to the kind when an activity carries no text at all", () => {
    const [entry] = activityTimeline([
      { ...base, kind: "note", subject: null, body: null } as never,
    ]);
    expect(entry.title).toBe("note");
  });
});

describe("ContactsScreen — a row on a phone", () => {
  function listContacts(rows: readonly Record<string, unknown>[]) {
    vi.stubGlobal(
      "fetch",
      vi.fn(async () =>
        jsonResponse({ data: rows, page: { next_cursor: null } }),
      ),
    );
    render(<ContactsScreen />);
  }

  const employed = {
    ...anna,
    employer: { company_id: "o-1", company_name: "Brandt AG" },
  };

  it("moves the title off the name, onto line two before the company", async () => {
    stubWindowWidth(390);
    listContacts([employed]);
    const row = await phoneRowOf("Anna Weber");
    expect(row.identity).not.toHaveTextContent("Head of Procurement");
    expect(row.end).toEqual([]);
    expect(row.caption).toEqual(["Head of Procurement", "Brandt AG"]);
  });

  it("names only the company for a contact with no title", async () => {
    stubWindowWidth(390);
    listContacts([{ ...employed, title: null }]);
    expect((await phoneRowOf("Anna Weber")).caption).toEqual(["Brandt AG"]);
  });

  it("draws no line two for a contact with neither title nor company", async () => {
    stubWindowWidth(390);
    listContacts([{ ...anna, title: null }]);
    expect((await phoneRowOf("Anna Weber")).caption).toEqual([]);
  });

  it("keeps the title beside the name, and no title column, on a wide screen", async () => {
    stubWindowWidth(1440);
    listContacts([employed]);
    const row = await phoneRowOf("Anna Weber");
    expect(row.identity).toHaveTextContent("Anna Weber · Head of Procurement");
    expect(
      screen.queryByRole("columnheader", { name: "Job title" }),
    ).toBeNull();
  });

  it("draws the contact's monogram before the name at every width", async () => {
    for (const width of [390, 1440]) {
      stubWindowWidth(width);
      listContacts([employed]);
      const { identity } = await phoneRowOf("Anna Weber");
      expect(identity.querySelector(".avatar")).toHaveTextContent("AW");
      cleanup();
    }
  });
});

// The Company cell of the row that names `contact`.
function companyCellOf(contact: string): Element | undefined {
  const row = screen.getByText(contact).closest("tr");
  const headers = screen.getAllByRole("columnheader");
  const company = headers.findIndex((th) => th.textContent === "Company");
  return row?.children[company];
}
