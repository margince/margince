/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import {
  act,
  cleanup,
  fireEvent,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import userEvent, { type UserEvent } from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { en as englishCopy } from "../../i18n/en";
import { openFilterValues } from "../../testing/listquery.testkit";
import { openViewStep } from "../../testing/listview.testkit";
import { meFixture } from "../../testing/mefixture";
import { LeadScreen, LeadsScreen } from "./leads";
import {
  emptyPage,
  jsonResponse,
  LEAD_GRANTS,
  lead,
  render,
  SHIPPED_LEAD_ORIGINS,
  stubFetch,
  stubFetchWithMe,
} from "./leads.testkit";

beforeEach(() => {
  globalThis.localStorage.setItem("margince.workspaceSlug", "acme");
});

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  globalThis.localStorage.clear();
  window.location.hash = "";
});

// A column shares its header text with the filter attribute's label, so the
// value is picked from inside the step that lists it.
async function pickFilter(user: UserEvent, attribute: string, value: string) {
  const values = await openFilterValues(user, attribute);
  await user.click(within(values).getByRole("radio", { name: value }));
}

describe("LeadsScreen — search/sort/pagination + status filter (P-14)", () => {
  it("carries the debounced search term into the next fetch", async () => {
    const { urls } = stubFetch(async () => emptyPage());
    render(<LeadsScreen />);
    const search = await screen.findByLabelText("Search");

    vi.useFakeTimers();
    try {
      fireEvent.change(search, {
        target: { value: "jonas" },
      });
      act(() => {
        vi.advanceTimersByTime(250);
      });
    } finally {
      vi.useRealTimers();
    }

    await waitFor(() =>
      expect(urls.some((url) => url.includes("q=jonas"))).toBe(true),
    );
  });

  it.each(["Inbound", "Outbound"])(
    "asks the server for %s leads",
    async (direction) => {
      const user = userEvent.setup();
      const { urls } = stubFetch(async () => emptyPage());
      render(<LeadsScreen />);
      await user.click(await screen.findByRole("button", { name: direction }));
      await waitFor(() =>
        expect(
          urls.some((url) =>
            url.includes("lead_flow=" + direction.toLowerCase()),
          ),
        ).toBe(true),
      );
    },
  );

  it.each([
    ["Contacted", "contacted"],
    ["Dormant", "dormant"],
  ])("sends %s through the status filter", async (label, status) => {
    const user = userEvent.setup();
    const { urls } = stubFetch(async () => emptyPage());
    render(<LeadsScreen />);
    await waitFor(() => expect(urls.length).toBeGreaterThan(0));

    await pickFilter(user, "Status", label);

    await waitFor(() =>
      expect(urls.some((url) => url.includes(`status=${status}`))).toBe(true),
    );
  });

  it("a status filter naming a closed status reads the archived leads it names", async () => {
    // Qualifying or disqualifying archives the lead, so the filter alone would
    // match nothing while Show archived is off.
    const user = userEvent.setup();
    const { urls } = stubFetch(async () => emptyPage());
    render(<LeadsScreen />);
    await waitFor(() => expect(urls.length).toBeGreaterThan(0));

    await pickFilter(user, "Status", "Disqualified");

    await waitFor(() =>
      expect(
        urls.some(
          (url) =>
            url.includes("status=disqualified") &&
            url.includes("include_archived=true"),
        ),
      ).toBe(true),
    );
  });

  it("an overdue lead wears the badge, and the Overdue view asks for sla_state=breached", async () => {
    // The badge is the first-response clock as the list shows it. A lead within
    // target carries no badge, so the list stays quiet until something needs a hand.
    const user = userEvent.setup();
    const { urls } = stubFetch(async () =>
      jsonResponse({
        data: [
          {
            ...lead,
            sla_state: "breached",
            sla_deadline_at: "2026-06-01T08:00:00Z",
          },
          {
            ...lead,
            id: "l-2",
            full_name: "Otto Fischer",
            sla_state: "within_target",
          },
        ],
        page: { next_cursor: null, has_more: false },
      }),
    );
    render(<LeadsScreen />);
    await waitFor(() => expect(screen.getByText("Otto Fischer")).toBeTruthy());
    expect(screen.getAllByText("Overdue").length).toBeGreaterThan(0);
    expect(screen.queryByText("On time")).toBeNull();

    await user.click(screen.getByRole("button", { name: "Overdue" }));
    await waitFor(() =>
      expect(urls.some((url) => url.includes("sla_state=breached"))).toBe(true),
    );
  });

  it("the lead page says when the first response is due", async () => {
    stubFetch(async () =>
      jsonResponse({
        ...lead,
        sla_state: "at_risk",
        sla_deadline_at: "2026-06-01T08:00:00Z",
      }),
    );
    render(<LeadScreen id="l-1" />);
    // The Focus card's status names the wait and the deadline it runs to.
    expect(
      await screen.findByRole("heading", {
        name: /^No first touch.*Due 1 Jun$/,
      }),
    ).toBeTruthy();
  });

  it("bulk-assigns in ONE request carrying each row's own version, and names the row that refused", async () => {
    // One request, not one per row. The server owns the rule about who may
    // receive a lead and answers for each lead in the same breath. Each row
    // still carries the version the list holds. A single shared version would
    // conflict on every row but the one it came from. A row that moved under
    // the reader is reported by name rather than swallowed.
    const user = userEvent.setup();
    let sent: { owner_id?: string; leads?: unknown } | null = null;
    let patchCount = 0;
    stubFetch(async (url, method, request) => {
      if (url.includes("/users")) {
        return jsonResponse({
          data: [{ id: "u-9", email: "lena@x.test", display_name: "Lena F." }],
          page: { next_cursor: null },
        });
      }
      if (method === "PATCH") {
        patchCount += 1;
        return jsonResponse(lead);
      }
      if (url.includes("/leads/assign-bulk")) {
        sent = JSON.parse(await request.text());
        return jsonResponse({
          results: [
            { lead_id: "l-1", outcome: "assigned", version: 4 },
            { lead_id: "l-2", outcome: "conflict" },
          ],
        });
      }
      return jsonResponse({
        data: [
          { ...lead, version: 3 },
          { ...lead, id: "l-2", full_name: "Otto Fischer", version: 7 },
        ],
        page: { next_cursor: null, has_more: false },
      });
    });
    render(<LeadsScreen />);
    await waitFor(() => expect(screen.getByText("Otto Fischer")).toBeTruthy());
    await user.click(
      screen.getByRole("checkbox", { name: "Select Jonas Petersen" }),
    );
    await user.click(
      screen.getByRole("checkbox", { name: "Select Otto Fischer" }),
    );
    expect(screen.getByText("2 selected")).toBeTruthy();

    await user.click(screen.getByLabelText("New owner"));
    await user.click(await screen.findByRole("option", { name: "Lena F." }));
    await user.click(
      screen.getByRole("button", { name: englishCopy["bulk.assign"] }),
    );
    await user.click(
      within(await screen.findByRole("dialog")).getByRole("button", {
        name: englishCopy["bulk.assign"],
      }),
    );

    await waitFor(() => expect(sent).not.toBeNull());
    expect(sent).toEqual({
      owner_id: "u-9",
      leads: [
        { id: "l-1", version: 3 },
        { id: "l-2", version: 7 },
      ],
    });
    // The old shape is gone, not merely unused: a per-row PATCH here would be
    // the unvalidated path the bulk endpoint exists to replace.
    expect(patchCount).toBe(0);
    // The row that refused is named, with the outcome the server reported.
    expect(await screen.findByText(/1 not applied/)).toBeTruthy();
    expect(screen.getByText(/Otto Fischer: /)).toBeTruthy();
    // The row that moved is counted, whatever the view shows of it.
    expect(
      await screen.findByText(/^1 lead assigned to Lena F\./),
    ).toBeTruthy();
  });

  it("says so when the whole bulk assign is refused, not just when rows are", async () => {
    // The per-row list reads outcomes, which only fill on success. A
    // destination the server refused before touching any lead produces no
    // outcomes at all. Without its own sentence, the reader presses Assign
    // and watches nothing happen.
    const user = userEvent.setup();
    stubFetch(async (url, _method, _request) => {
      if (url.includes("/users")) {
        return jsonResponse({
          data: [{ id: "u-9", email: "lena@x.test", display_name: "Lena F." }],
          page: { next_cursor: null },
        });
      }
      if (url.includes("/leads/assign-bulk")) {
        return jsonResponse(
          {
            title: "Unprocessable Entity",
            status: 422,
            code: "validation_error",
            detail:
              "the owner must be an active colleague you may assign work to",
            details: {
              errors: [{ field: "owner_id", code: "owner_not_assignable" }],
            },
          },
          422,
        );
      }
      return jsonResponse({
        data: [lead],
        page: { next_cursor: null, has_more: false },
      });
    });
    render(<LeadsScreen />);
    await waitFor(() =>
      expect(screen.getByText("Jonas Petersen")).toBeTruthy(),
    );
    await user.click(
      screen.getByRole("checkbox", { name: "Select Jonas Petersen" }),
    );
    await user.click(screen.getByLabelText("New owner"));
    await user.click(await screen.findByRole("option", { name: "Lena F." }));
    await user.click(
      screen.getByRole("button", { name: englishCopy["bulk.assign"] }),
    );
    await user.click(
      within(await screen.findByRole("dialog")).getByRole("button", {
        name: englishCopy["bulk.assign"],
      }),
    );

    expect(
      await screen.findByText(/active colleague you may assign work to/),
    ).toBeTruthy();
  });

  it("the Unassigned view asks for ownerless leads, oldest first", async () => {
    // The queue's whole point is the lead nobody has answered yet. What makes
    // one urgent is how long it has waited, so this view sorts against the
    // others, ascending by arrival.
    const user = userEvent.setup();
    const { urls } = stubFetch(async () =>
      jsonResponse({
        data: [lead],
        page: { next_cursor: null, has_more: false },
      }),
    );
    render(<LeadsScreen />);
    await waitFor(() =>
      expect(screen.getByText("Jonas Petersen")).toBeTruthy(),
    );
    // The queue's own order has no column, so the count line says it.
    expect(
      screen.getByText(`1 result · ${englishCopy["lead.queueOrder"]}`),
    ).toBeTruthy();
    await user.click(screen.getByRole("button", { name: "Unassigned" }));
    expect(
      await screen.findByText(`1 result · ${englishCopy["table.oldestFirst"]}`),
    ).toBeTruthy();

    // Both dials in the same request, and no status: an assertion that a
    // narrower request also meets stays green with the sort deleted.
    await waitFor(() =>
      expect(
        urls.some(
          (url) =>
            url.includes("unassigned=true") &&
            !url.includes("status=") &&
            /[?&]sort=created_at(&|$)/.test(url),
        ),
      ).toBe(true),
    );
  });

  it("the New quick filter on the Unassigned view asks for both in one read", async () => {
    // Status is lifecycle and ownership is ownership: a New lead may already
    // have an owner, and an older Contacted one may have none. "New work
    // nobody has picked up" has to say both.
    const user = userEvent.setup();
    const { urls } = stubFetch(async () =>
      jsonResponse({
        data: [lead],
        page: { next_cursor: null, has_more: false },
      }),
    );
    render(<LeadsScreen />);
    await waitFor(() =>
      expect(screen.getByText("Jonas Petersen")).toBeTruthy(),
    );
    await user.click(screen.getByRole("button", { name: "Unassigned" }));
    await user.click(
      screen.getByRole("button", { name: englishCopy["lead.statusNew"] }),
    );

    await waitFor(() =>
      expect(
        urls.some(
          (url) =>
            url.includes("unassigned=true") && url.includes("status=new"),
        ),
      ).toBe(true),
    );
  });

  it("fetches the next cursor page when the pager steps past the loaded page", async () => {
    const user = userEvent.setup();
    const { urls } = stubFetch(async (url) => {
      if (url.includes("cursor=c1")) {
        return jsonResponse({
          data: [{ ...lead, id: "l-2", full_name: "Otto Fischer" }],
          page: { next_cursor: null, has_more: false },
        });
      }
      return jsonResponse({
        data: [lead],
        page: { next_cursor: "c1", has_more: true },
      });
    });
    render(<LeadsScreen />);
    await waitFor(() =>
      expect(screen.getByText("Jonas Petersen")).toBeTruthy(),
    );

    const next = screen.getByRole("button", { name: "Next" });
    expect((next as HTMLButtonElement).disabled).toBe(false);
    await user.click(next);

    await waitFor(() => expect(screen.getByText("Otto Fischer")).toBeTruthy());
    expect(urls.some((url) => url.includes("cursor=c1"))).toBe(true);
  });
});

describe("LeadsScreen — rich create (P-15)", () => {
  it("creates a manual lead owned by the current rep", async () => {
    let posted: unknown = null;
    stubFetch(async (url, method, request) => {
      if (method === "POST" && url.includes("/leads")) {
        posted = JSON.parse(await request.text());
        return jsonResponse({ ...lead, id: "l-new" }, 201);
      }
      return emptyPage();
    });
    const user = userEvent.setup();
    render(<LeadsScreen />);
    await user.click(await screen.findByTestId("new-record"));
    const form = within(screen.getByRole("dialog"));
    await user.type(form.getByLabelText("Full name *"), "Otto Fischer");
    await user.type(form.getByLabelText("Email"), "otto@example.test");
    const linkedin = "https://linkedin.com/in/otto";
    await user.type(
      form.getByLabelText(englishCopy["create.linkedinUrl"]),
      linkedin,
    );
    await user.type(form.getByLabelText("Company"), "Otto Fischer GmbH");
    await user.click(screen.getByRole("button", { name: "Create" }));

    await waitFor(() => expect(posted).toBeTruthy());
    expect(posted).toMatchObject({
      full_name: "Otto Fischer",
      email: "otto@example.test",
      linkedin_url: linkedin,
      company_name: "Otto Fischer GmbH",
      owner_id: "u-9",
      status: "new",
    });
    expect(posted).not.toHaveProperty("source");
  });

  it("files the lead under the origin and note the form carries, and sends no source", async () => {
    let posted: Record<string, unknown> | null = null;
    stubFetch(async (url, method, request) => {
      if (method === "POST" && url.includes("/leads")) {
        posted = JSON.parse(await request.text());
        return jsonResponse({ ...lead, id: "l-new" }, 201);
      }
      if (url.endsWith("/v1/lead-origins")) {
        return jsonResponse(SHIPPED_LEAD_ORIGINS);
      }
      return emptyPage();
    });
    const user = userEvent.setup();
    render(<LeadsScreen />);
    await user.click(await screen.findByTestId("new-record"));
    const form = within(screen.getByRole("dialog"));
    await user.type(form.getByLabelText("Full name *"), "Otto Fischer");
    await user.click(form.getByRole("combobox", { name: "Origin" }));
    await user.click(await screen.findByRole("option", { name: "Referral" }));
    await user.type(form.getByLabelText("Origin note"), "Berlin summit");
    await user.click(screen.getByRole("button", { name: "Create" }));

    await waitFor(() => expect(posted).toBeTruthy());
    expect(posted).toMatchObject({
      origin: "referral",
      origin_detail: "Berlin summit",
    });
    expect(posted).not.toHaveProperty("source");
  });

  it("names the partner that referred the lead when the installation has one", async () => {
    let posted: Record<string, unknown> | null = null;
    stubFetch(async (url, method, request) => {
      if (method === "POST" && url.includes("/leads")) {
        posted = JSON.parse(await request.text());
        return jsonResponse({ ...lead, id: "l-new" }, 201);
      }
      if (url.endsWith("/v1/me")) {
        return jsonResponse({
          user: { id: "u-9", display_name: "Me" },
          roles: ["rep"],
          teams: [],
          authorization: meFixture({
            allow: { ...LEAD_GRANTS, company: ["read"], partner: ["read"] },
          }).authorization,
        });
      }
      if (
        url.includes("/v1/companies") &&
        url.includes("relationship_type=partner")
      ) {
        return jsonResponse({
          data: [{ id: "c-9", display_name: "Referrer GmbH" }],
          page: { has_more: false },
        });
      }
      return emptyPage();
    });
    const user = userEvent.setup();
    render(<LeadsScreen />);
    await user.click(await screen.findByTestId("new-record"));
    const form = within(screen.getByRole("dialog"));
    await user.type(form.getByLabelText("Full name *"), "Otto Fischer");
    await user.click(
      await form.findByRole("combobox", { name: englishCopy["lead.partner"] }),
    );
    await user.click(
      await screen.findByRole("option", { name: "Referrer GmbH" }),
    );
    await user.click(screen.getByRole("button", { name: "Create" }));

    await waitFor(() => expect(posted).toBeTruthy());
    expect(posted).toMatchObject({ partner_company_id: "c-9" });
  });

  // The partner options hold live programmes only; a lead keeps its history
  // after its partner is archived, and the column still names the partner.
  it("names an archived referring partner rather than printing its id", async () => {
    stubFetch(async (url) => {
      if (url.endsWith("/v1/me")) {
        return jsonResponse({
          user: { id: "u-9", display_name: "Me" },
          roles: ["rep"],
          teams: [],
          authorization: meFixture({
            allow: { ...LEAD_GRANTS, company: ["read"], partner: ["read"] },
          }).authorization,
        });
      }
      if (url.includes("relationship_type=partner")) {
        return jsonResponse({
          data: [{ id: "c-9", display_name: "Referrer GmbH" }],
          page: { has_more: false },
        });
      }
      const asked = new URL(url);
      if (
        asked.pathname === "/v1/records/references" &&
        asked.searchParams.get("kind") === "company"
      ) {
        return jsonResponse({
          data: asked.searchParams
            .getAll("id")
            .flatMap((id) =>
              id === "c-old"
                ? [{ id, name: "Former Partner AG", archived: true }]
                : [],
            ),
        });
      }
      if (url.includes("/v1/companies") && url.includes("id=c-old")) {
        return jsonResponse({
          data: [
            {
              id: "c-old",
              display_name: "Former Partner AG",
              archived_at: "2026-10-01T00:00:00Z",
            },
          ],
          page: { has_more: false },
        });
      }
      if (url.includes("/v1/leads")) {
        return jsonResponse({
          data: [{ ...lead, partner_company_id: "c-old" }],
          page: { next_cursor: null, has_more: false },
        });
      }
      return emptyPage();
    });
    const user = userEvent.setup();
    render(<LeadsScreen />);
    const step = within(await openViewStep(user, "Columns"));
    await user.click(
      await step.findByRole("checkbox", { name: englishCopy["lead.partner"] }),
    );

    expect(await screen.findByText("Former Partner AG")).toBeTruthy();
    expect(screen.queryByText("c-old")).toBeNull();
  });

  it("finds an exact email duplicate before POST and links to it", async () => {
    const user = userEvent.setup();
    let postCount = 0;
    stubFetch(async (url, method) => {
      if (method === "POST" && url.includes("/leads")) {
        postCount += 1;
      }
      if (
        method === "GET" &&
        url.includes("/leads?") &&
        url.includes("q=duplicate%40example.test")
      ) {
        return jsonResponse({
          data: [
            { ...lead, id: "existing-lead", email: "duplicate@example.test" },
          ],
          page: { next_cursor: null, has_more: false },
        });
      }
      return emptyPage();
    });
    render(<LeadsScreen />);
    await user.click(await screen.findByTestId("new-record"));
    await user.type(screen.getByLabelText("Full name *"), "Duplicate");
    await user.type(screen.getByLabelText("Email"), "duplicate@example.test");
    await user.click(screen.getByRole("button", { name: "Create" }));

    expect(
      await screen.findByText(englishCopy["dedupe.viewExisting"]),
    ).toBeTruthy();
    expect(postCount).toBe(0);
    await user.click(screen.getByText(englishCopy["dedupe.viewExisting"]));
    expect(window.location.hash).toBe("#/leads/existing-lead");
  });

  it("sends a lead for an existing contact to the contact, and says a new opportunity is a deal", async () => {
    stubFetch(async (url, method) => {
      if (method === "POST" && url.includes("/leads")) {
        return new Response(
          JSON.stringify({
            code: "contact_holds_email",
            status: 409,
            detail: "they are already a contact",
            details: {
              existing_id: "held-contact",
              field: "email",
              owner_notified: true,
            },
          }),
          {
            status: 409,
            headers: { "Content-Type": "application/problem+json" },
          },
        );
      }
      return emptyPage();
    });
    const user = userEvent.setup();
    render(<LeadsScreen />);
    await user.click(await screen.findByTestId("new-record"));
    await user.type(screen.getByLabelText("Full name *"), "Mara Held");
    await user.type(screen.getByLabelText("Email"), "mara@customer.example");
    await user.click(screen.getByRole("button", { name: "Create" }));

    expect(
      await screen.findByText(/open a deal on the contact/),
    ).toBeInTheDocument();
    await user.click(screen.getByText(englishCopy["dedupe.viewExisting"]));
    expect(window.location.hash).toBe("#/contacts/held-contact");
  });
});

describe("LeadsScreen — archived marking (P-3)", () => {
  it("names a disqualified row's ending once, in its status pill and in no amber mark", async () => {
    stubFetch(async () =>
      jsonResponse({
        data: [
          {
            ...lead,
            status: "disqualified",
            archived_at: "2026-07-01T00:00:00Z",
          },
        ],
        page: { next_cursor: null, has_more: false },
      }),
    );
    render(<LeadsScreen />);
    await waitFor(() =>
      expect(screen.getByText("Jonas Petersen")).toBeTruthy(),
    );
    const pills = screen.getAllByText(englishCopy["lead.statusDisqualified"], {
      selector: ".badge-label",
    });
    expect(pills.map((label) => label.closest(".badge")?.className)).toEqual([
      "badge badge-status",
    ]);
    expect(document.querySelector(".badge-warning")).toBeNull();
  });

  it("says why a closed or archived row has no box", async () => {
    stubFetch(async () =>
      jsonResponse({
        data: [
          {
            ...lead,
            status: "disqualified",
            archived_at: "2026-07-01T00:00:00Z",
          },
          {
            ...lead,
            id: "l-2",
            full_name: "Petra Vogel",
            status: "engaged",
            archived_at: "2026-07-01T00:00:00Z",
          },
        ],
        page: { next_cursor: null, has_more: false },
      }),
    );
    render(<LeadsScreen />);
    const closed = (await screen.findByText("Jonas Petersen")).closest("tr");
    expect(closed?.querySelector("input[type=checkbox]")).toBeNull();
    expect(closed).toHaveAccessibleDescription(
      englishCopy["lead.closedNoBulk"],
    );
    const archived = screen.getByText("Petra Vogel").closest("tr");
    expect(archived?.querySelector("input[type=checkbox]")).toBeNull();
    expect(archived).toHaveAccessibleDescription(
      englishCopy["bulk.archivedNoBulk"],
    );
  });
});

describe("LeadsScreen — a lead archived at an open status", () => {
  it("marks it archived or merged and draws its status with no attention", async () => {
    stubFetch(async () =>
      jsonResponse({
        data: [
          {
            ...lead,
            status: "engaged",
            archived_at: "2026-07-01T00:00:00Z",
          },
          {
            ...lead,
            id: "l-2",
            full_name: "Petra Vogel",
            status: "engaged",
            merged_into_id: "l-9",
            archived_at: "2026-07-02T00:00:00Z",
          },
        ],
        page: { next_cursor: null, has_more: false },
      }),
    );
    render(<LeadsScreen />);
    await waitFor(() => expect(screen.getByText("Petra Vogel")).toBeTruthy());
    const marks = [englishCopy["record.archived"], englishCopy["lead.merged"]];
    for (const mark of marks) {
      expect(
        screen.getByText(mark, { selector: ".badge-label" }).closest(".badge")
          ?.className,
      ).toBe("badge badge-status");
    }
    const pills = screen.getAllByText(englishCopy["lead.statusEngaged"], {
      selector: ".badge-label",
    });
    expect(pills).toHaveLength(2);
    for (const pill of pills) {
      expect(pill.closest(".badge")?.className).toBe("badge badge-status");
    }
    expect(document.querySelector(".badge-dot")).toBeNull();
  });
});

describe("LeadsScreen — the count line", () => {
  // The list's noun is a plural, so one lead reads as one result, never "1 leads".
  it("counts one lead as one result", async () => {
    stubFetch(async () =>
      jsonResponse({
        data: [lead],
        page: { next_cursor: null, has_more: false },
      }),
    );
    const { container } = render(<LeadsScreen />);
    await waitFor(() =>
      expect(container.querySelector(".lt-count")).toHaveTextContent(
        `1 result · ${englishCopy["lead.queueOrder"]}`,
      ),
    );
  });
});

describe("LeadsScreen — the one ownership dial (DM-VOCAB-OWN-1)", () => {
  it("opens on my queue and sends the origin filter to the server", async () => {
    const user = userEvent.setup();
    const { urls } = stubFetchWithMe(async (url) => {
      if (url.includes("/leads")) {
        return jsonResponse({
          data: [lead],
          page: { next_cursor: null, has_more: false },
        });
      }
      if (url.includes("/teams")) {
        return jsonResponse({ data: [], page: { next_cursor: null } });
      }
      return undefined;
    });
    render(<LeadsScreen />);
    await waitFor(() =>
      expect(screen.getByText("Jonas Petersen")).toBeTruthy(),
    );

    const leadReads = urls.filter((url) => url.includes("/leads?"));
    expect(leadReads.length).toBeGreaterThan(0);
    expect(leadReads.every((url) => url.includes("owner_id=u-9"))).toBe(true);

    await pickFilter(user, "Origin", "Website");
    await waitFor(() =>
      expect(
        urls.some(
          (url) =>
            url.includes("/leads?") &&
            url.includes("owner_id=u-9") &&
            url.includes("origin=website"),
        ),
      ).toBe(true),
    );
  });

  it("offers the unowned queue and asks the server for it as unassigned=true", async () => {
    // The lead list binds the same owner dial the contact and company lists
    // use, through the owner_team_id and unassigned params of listLeads.
    const user = userEvent.setup();
    const { urls } = stubFetchWithMe(async (url) => {
      if (url.includes("/leads")) {
        return jsonResponse({
          data: [lead],
          page: { next_cursor: null, has_more: false },
        });
      }
      if (url.includes("/teams")) {
        return jsonResponse({ data: [], page: { next_cursor: null } });
      }
      return undefined;
    });
    render(<LeadsScreen />);
    await waitFor(() =>
      expect(screen.getByText("Jonas Petersen")).toBeTruthy(),
    );

    // Mine states the owner, so the filter has no applied row: View reaches it.
    expect(screen.queryByRole("group", { name: /Owner:/ })).toBeNull();
    const owner = await openFilterValues(user, "Owner");
    await user.click(within(owner).getByRole("radio", { name: "Unassigned" }));

    await waitFor(() =>
      expect(
        urls.some(
          (u) => u.includes("/leads?") && u.includes("unassigned=true"),
        ),
      ).toBe(true),
    );
  });
});

describe("LeadsScreen — Back from a lead", () => {
  it("returns to All when the rep left the list on All", async () => {
    const user = userEvent.setup();
    const { urls } = stubFetchWithMe(async (url) => {
      if (url.includes("/leads")) {
        return jsonResponse({
          data: [lead],
          page: { next_cursor: null, has_more: false },
        });
      }
      if (url.includes("/teams")) {
        return jsonResponse({ data: [], page: { next_cursor: null } });
      }
      return undefined;
    });
    const first = render(<LeadsScreen />);
    await screen.findByText("Jonas Petersen");
    await user.click(screen.getByRole("button", { name: "All" }));
    await waitFor(() => expect(window.location.hash).toContain("owner_id=all"));

    // Opening a lead unmounts the list; Back mounts it again on that address.
    first.unmount();
    urls.length = 0;
    render(<LeadsScreen />);
    await screen.findByText("Jonas Petersen");

    const leadReads = urls.filter((url) => url.includes("/leads?"));
    expect(leadReads.length).toBeGreaterThan(0);
    expect(leadReads.some((url) => url.includes("owner_id"))).toBe(false);
    expect(window.location.hash).toContain("owner_id=all");
  });
});

describe("LeadsScreen — dedupe view-existing link (P-16)", () => {
  it("renders a link to the collided record on a duplicate_email 409", async () => {
    const user = userEvent.setup();
    stubFetch(async (url, method) => {
      if (method === "POST" && url.includes("/leads")) {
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
    render(<LeadsScreen />);
    await user.click(await screen.findByTestId("new-record"));
    await user.type(screen.getByLabelText("Full name *"), "Dup Lead");
    await user.type(screen.getByLabelText("Email"), "dup@example.test");
    await user.click(screen.getByRole("button", { name: "Create" }));

    await waitFor(() =>
      expect(screen.getByText(englishCopy["dedupe.viewExisting"])).toBeTruthy(),
    );
    await user.click(screen.getByText(englishCopy["dedupe.viewExisting"]));
    expect(window.location.hash).toBe("#/leads/01X");
  });
});

it.each([true, false])(
  "offers dormant cleanup only on writable leads (writable %s)",
  async (writable) => {
    const user = userEvent.setup();
    const { urls } = stubFetchWithMe(async (url) =>
      new URL(url).pathname.endsWith("/leads")
        ? jsonResponse({
            data: [
              {
                ...lead,
                status: "new",
                assessment_status: "dormant",
                source: "import",
                writable,
              },
            ],
            page: { next_cursor: null, has_more: false },
          })
        : undefined,
    );
    render(<LeadsScreen />);
    await user.click(await screen.findByRole("button", { name: "Dormant" }));
    await waitFor(() =>
      expect(urls.some((url) => url.includes("status=dormant"))).toBe(true),
    );
    expect(
      await screen.findByText(englishCopy["lead.archiveHint"]),
    ).toBeTruthy();
    await user.click(
      await screen.findByRole("checkbox", { name: "Select Jonas Petersen" }),
    );
    // The cleanup waits behind the bar's More, which a read-only row lacks.
    const more = screen.queryByRole("button", {
      name: englishCopy["bulk.moreVerbs"],
    });
    expect(Boolean(more)).toBe(writable);
    if (more) {
      await user.click(more);
      expect(
        await screen.findByRole("button", {
          name: englishCopy["lead.reviewArchive"],
        }),
      ).toBeTruthy();
    }
  },
);
