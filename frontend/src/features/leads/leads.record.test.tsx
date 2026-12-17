/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { QueryClient } from "@tanstack/react-query";
import { act, cleanup, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import {
  afterEach,
  beforeAll,
  beforeEach,
  describe,
  expect,
  it,
  vi,
} from "vitest";
import { pickOption } from "../../design-system/select-testing";
import { translate } from "../../i18n";
import { en as englishCopy } from "../../i18n/en";
import { leadKey } from "../../lib/leadkeys";
import { ACTION_PARAM, QUALIFY_ACTION } from "../../lib/leads.address";
import { replaceDial } from "../../lib/urlstate";
import { meFixture, WRITES_RECORDS } from "../../testing/mefixture";
import { LeadScreen, promoteEligible } from "./leads";
import {
  detailValue,
  editSection,
  jsonResponse,
  LEAD_GRANTS,
  lead,
  loadComposer,
  openLeadActions,
  render,
  SHIPPED_LEAD_ORIGINS,
  stubFetch,
  stubFetchWithMe,
} from "./leads.testkit";

const TEAM_SECTION = englishCopy["record.details.team"];

beforeEach(() => {
  globalThis.localStorage.setItem("margince.workspaceSlug", "acme");
});

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  globalThis.localStorage.clear();
  window.location.hash = "";
});

describe("promote eligibility gate", () => {
  it("requires an open status and an email", () => {
    expect(promoteEligible(lead)).toBe(true);
    expect(promoteEligible({ ...lead, status: "promoted" })).toBe(false);
    expect(promoteEligible({ ...lead, status: "disqualified" })).toBe(false);
    expect(promoteEligible({ ...lead, email: null })).toBe(false);
  });
});

describe("LeadScreen — edit with If-Match (P-1)", () => {
  it("PATCHes /leads/{id} with If-Match:<version> and only the update fields", async () => {
    let patchHeader: string | null = null;
    let patchBody: unknown = null;
    stubFetch(async (_url, method, request) => {
      if (method === "PATCH") {
        patchHeader = request.headers.get("If-Match");
        patchBody = JSON.parse(await request.text());
        return jsonResponse({ ...lead, title: "VP Sales", version: 2 });
      }
      return jsonResponse(lead);
    });
    render(<LeadScreen id="l-1" />);

    const user = userEvent.setup();
    const about = await editSection(user, "About");
    await user.type(
      within(about).getByRole("textbox", { name: "Job title" }),
      "VP Sales",
    );
    await user.click(within(about).getByRole("button", { name: "Save" }));

    await waitFor(() => expect(patchBody).toBeTruthy());
    expect(patchHeader).toBe("1");
    expect(patchBody).toMatchObject({ title: "VP Sales" });
    expect(patchBody).not.toHaveProperty("status");
    expect(patchBody).not.toHaveProperty("score");
  });

  it("reads where the lead came from and how the row was added as two facts", async () => {
    stubFetch(async (url) => {
      if (url.endsWith("/v1/lead-origins")) {
        return jsonResponse(SHIPPED_LEAD_ORIGINS);
      }
      return jsonResponse({
        ...lead,
        origin: "referral",
        origin_label: "Referral",
        origin_detail: "Berlin summit",
        source: "mirror:csv:pipedrive-export:lead:l-7",
        imported_from: "pipedrive-export",
      });
    });
    render(<LeadScreen id="l-1" />);

    const origin = await screen.findByText("Origin");
    expect(origin.closest("div")).toHaveTextContent("Referral");
    expect(screen.getByText("Berlin summit")).toBeTruthy();
    const added = await detailValue(englishCopy["trust.addedBy"]);
    expect(added).toHaveTextContent(/, by import/);
    // The import's own name is one press behind the value.
    await userEvent
      .setup()
      .click(within(added).getByRole("button", { name: /, by import/ }));
    expect(
      await screen.findByText(
        translate("en", "trust.addedByFromImport", {
          name: "pipedrive-export",
        }),
      ),
    ).toBeTruthy();
    expect(screen.queryByText(/mirror:csv/)).toBeNull();
  });

  it("moves the origin with a PATCH that carries the origin and no source", async () => {
    const user = userEvent.setup();
    let patchBody: Record<string, unknown> | null = null;
    stubFetch(async (url, method, request) => {
      if (method === "PATCH") {
        patchBody = JSON.parse(await request.text());
        return jsonResponse({ ...lead, origin: "partner", version: 2 });
      }
      if (url.endsWith("/v1/lead-origins")) {
        return jsonResponse(SHIPPED_LEAD_ORIGINS);
      }
      return jsonResponse(lead);
    });
    render(<LeadScreen id="l-1" />);
    // With nothing filed yet, the filing fields are About's to offer.
    const about = await editSection(user, "About");
    await pickOption(
      user,
      within(about).getByRole("combobox", { name: "Origin" }),
      "Partner",
    );
    expect(patchBody).toBeNull();
    await user.click(within(about).getByRole("button", { name: "Save" }));

    await waitFor(() => expect(patchBody).toBeTruthy());
    expect(patchBody).toMatchObject({ origin: "partner" });
    expect(patchBody).not.toHaveProperty("source");
  });

  it("preserves the Qualify button and reads the score, status and company", async () => {
    stubFetch(async () => jsonResponse(lead));
    render(<LeadScreen id="l-1" />);
    expect(await screen.findByTestId("lead-qualify")).toHaveTextContent(
      "Qualify",
    );
    // The score is a signal on the Focus card.
    expect(
      (await screen.findAllByText("72")).some((el) =>
        el.classList.contains("stat-card-value"),
      ),
    ).toBe(true);
    // The status word is the ladder's own, never the raw enum: a German
    // reader would otherwise meet "contacted" beside "In Bearbeitung".
    expect(
      screen
        .getAllByText("Contacted")
        .some((el) => el.closest(".stage-chip") !== null),
    ).toBe(true);
    expect(
      screen
        .getAllByText("Nordwind Logistik")
        .some((el) => el.classList.contains("stat-card-value")),
    ).toBe(true);
  });
});

describe("LeadScreen — disqualify (P-3)", () => {
  it("disqualify asks for a reason from the administered list, DELETEs with it, and keeps the page", async () => {
    const user = userEvent.setup();
    let deleteBody: unknown = null;
    stubFetch(async (url, method, request) => {
      if (method === "DELETE" && url.includes("/leads/l-1")) {
        deleteBody = JSON.parse(await request.text());
        return jsonResponse({
          ...lead,
          status: "disqualified",
          archived_at: "2026-07-13T00:00:00Z",
          disqualify_reason: "Bad timing",
        });
      }
      if (url.endsWith("/v1/lead-disqualify-reasons")) {
        return jsonResponse({
          data: [
            {
              id: "r-1",
              label: "Not a good fit",
              sort_order: 10,
              active: true,
              system: true,
              lead_count: 0,
              version: 1,
              created_at: "2026-01-01T00:00:00Z",
              updated_at: "2026-01-01T00:00:00Z",
            },
            {
              id: "r-2",
              label: "Bad timing",
              sort_order: 20,
              active: true,
              system: true,
              lead_count: 0,
              version: 1,
              created_at: "2026-01-01T00:00:00Z",
              updated_at: "2026-01-01T00:00:00Z",
            },
            {
              id: "r-3",
              label: "Retired",
              sort_order: 30,
              active: false,
              system: false,
              lead_count: 0,
              version: 1,
              created_at: "2026-01-01T00:00:00Z",
              updated_at: "2026-01-01T00:00:00Z",
            },
          ],
        });
      }
      return jsonResponse(lead);
    });
    window.location.hash = "#/leads/l-1";
    render(<LeadScreen id="l-1" />);

    await openLeadActions(user);
    await user.click(screen.getByTestId("lead-disqualify"));
    // Nothing is sent without a reason, and the button says so. The confirm is
    // named inside the dialog rather than by a test id. The trigger carries the
    // same word, so the dialog tells the two apart, as it does for a reader.
    const dialog = within(screen.getByRole("dialog"));
    const confirm = dialog.getByRole("button", {
      name: "Disqualify",
    }) as HTMLButtonElement;
    expect(confirm.disabled).toBe(true);
    await pickOption(user, screen.getByLabelText("Reason *"), "Bad timing");
    expect(screen.queryByRole("option", { name: "Retired" })).toBeNull();
    await user.type(
      screen.getByLabelText(englishCopy["lead.disqualify.note"]),
      "Call back in Q4",
    );
    await user.click(dialog.getByRole("button", { name: "Disqualify" }));

    await waitFor(() => expect(deleteBody).toBeTruthy());
    expect(deleteBody).toEqual({ reason_id: "r-2", note: "Call back in Q4" });
    expect(window.location.hash).toBe("#/leads/l-1");
  });
});

// The address may name the verb the reader arrived to perform. A rep sent here
// to log a call attempt lands on the header's Log activity drawer, open and set
// to Call. A rep who opened the lead without one finds the drawer closed, as
// every other record header offers it.
describe("LeadScreen — arriving to log a call", () => {
  it("opens the header's Log activity drawer on a call when the address asks for one", async () => {
    stubFetch(async () => jsonResponse(lead));
    window.location.hash = "#/leads/l-1?action=call";
    render(<LeadScreen id="l-1" />);

    await waitFor(() =>
      expect(screen.getByLabelText("Type").textContent).toContain("Call"),
    );
  });

  it("leaves the drawer closed for a reader who only opened the lead, open on a note from the header verb", async () => {
    stubFetch(async () => jsonResponse(lead));
    window.location.hash = "#/leads/l-1";
    render(<LeadScreen id="l-1" />);

    await screen.findByRole("button", { name: englishCopy["log.title"] });
    expect(screen.queryByLabelText("Type")).toBeNull();

    await waitFor(() =>
      expect(
        screen
          .getByRole("button", { name: englishCopy["log.title"] })
          .hasAttribute("disabled"),
      ).toBe(false),
    );
    await userEvent.click(
      screen.getByRole("button", { name: englishCopy["log.title"] }),
    );
    await waitFor(() =>
      expect(screen.getByLabelText("Type").textContent).toContain("Note"),
    );
  });

  // A meeting is booked with a contact, so a lead's Meet says what it takes
  // instead of opening a booking with nobody to book.
  it("refuses Meet on a live lead and says it takes a qualified contact", async () => {
    stubFetch(async () => jsonResponse(lead));
    window.location.hash = "#/leads/l-1";
    render(<LeadScreen id="l-1" />);

    const meet = await screen.findByRole("button", {
      name: `${englishCopy["record.verb.meet"]}, ${englishCopy["scheduling.bookContact"]}`,
    });
    expect(meet).toBeDisabled();
    expect(meet).toHaveAccessibleDescription(
      englishCopy["lead.meetNeedsContact"],
    );
  });

  // A link pressed on the record the reader is already on changes the address
  // and nothing else, with no remount. So the drawer opens on the kind the
  // address now names rather than staying shut.
  it("opens the drawer on a call the address asks for after the page is already open", async () => {
    stubFetch(async () => jsonResponse(lead));
    window.location.hash = "#/leads/l-1";
    render(<LeadScreen id="l-1" />);

    await screen.findByRole("button", { name: englishCopy["log.title"] });
    expect(screen.queryByLabelText("Type")).toBeNull();

    // What a second link does: the hash moves under a mounted screen. The
    // event is dispatched rather than waited for, as jsdom delivers its own a
    // task later. The assertion is about the render, not the delay.
    act(() => {
      window.location.hash = "#/leads/l-1?action=call";
      window.dispatchEvent(new HashChangeEvent("hashchange"));
    });

    await waitFor(() =>
      expect(screen.getByLabelText("Type").textContent).toContain("Call"),
    );
  });
});

describe("LeadScreen — status control (P-12)", () => {
  it("the ladder PATCHes the step the rep clicks, with If-Match", async () => {
    let patchHeader: string | null = null;
    let patchBody: unknown = null;
    stubFetchWithMe(async (url, method, request) => {
      if (method === "PATCH" && url.includes("/leads/l-1")) {
        patchHeader = request.headers.get("If-Match");
        patchBody = JSON.parse(await request.text());
        return jsonResponse({ ...lead, status: "contacted", version: 2 });
      }
      return undefined;
    });
    render(<LeadScreen id="l-1" />);

    // The ladder opens from the status chip in the head.
    await userEvent.click(
      await screen.findByRole("button", { name: /^Lead status: / }),
    );
    // The fixture lead is already contacted; the next rung up is the click.
    await waitFor(() =>
      expect(screen.getByTestId("lead-step-engaged")).toBeEnabled(),
    );
    // Where the lead stands is a marker, not a control. The ladder offers no
    // way to set a lead to the step it is already on, rather than offering one
    // and refusing it.
    const here = document.querySelector("[aria-current='step']");
    expect(here?.textContent).toContain("Contacted");
    expect(here?.querySelector("button")).toBeNull();
    await userEvent.click(screen.getByTestId("lead-step-engaged"));

    await waitFor(() => expect(patchBody).toBeTruthy());
    expect(patchHeader).toBe("1");
    expect(patchBody).toMatchObject({ status: "engaged" });
  });

  it("freezes the ladder on a promoted/disqualified lead, with the reason", async () => {
    stubFetchWithMe(async () =>
      jsonResponse({
        ...lead,
        status: "promoted",
        archived_at: "2026-07-13T00:00:00Z",
      }),
    );
    render(<LeadScreen id="l-1" />);

    await userEvent.click(
      await screen.findByRole("button", { name: /^Lead status: / }),
    );
    await screen.findByTestId("lead-step-new");
    for (const step of ["new", "contacted", "engaged", "disqualified"]) {
      const control = screen.getByTestId(
        `lead-step-${step}`,
      ) as HTMLButtonElement;
      expect(control.disabled).toBe(true);
    }
    // The step it is ON draws no control at all, so there is nothing to freeze.
    const here = document.querySelector("[aria-current='step']");
    expect(here?.textContent).toContain("Qualified");
    expect(here?.querySelector("button")).toBeNull();
  });
});

describe("LeadScreen — score explain + override (P-10)", () => {
  it("shows Override score for a non-overridden lead; submit requires a reason and PATCHes score + reason", async () => {
    let patchBody: unknown = null;
    stubFetchWithMe(async (url, method, request) => {
      if (method === "PATCH" && url.includes("/leads/l-1")) {
        patchBody = JSON.parse(await request.text());
        return jsonResponse({
          ...lead,
          score: 90,
          score_override_reason: "Strong buying signal",
          score_computed: 72,
          version: 2,
        });
      }
      return undefined;
    });
    render(<LeadScreen id="l-1" />);

    await waitFor(() =>
      expect(
        screen.getByRole("button", { name: englishCopy["lead.overrideScore"] }),
      ).toBeTruthy(),
    );
    await userEvent.click(
      screen.getByRole("button", { name: englishCopy["lead.overrideScore"] }),
    );

    const submit = screen.getByRole("button", {
      name: englishCopy["lead.saveOverride"],
    });
    expect((submit as HTMLButtonElement).disabled).toBe(true);

    const scoreInput = screen.getByRole("spinbutton", { name: "Score" });
    const reasonInput = screen.getByLabelText("Reason");
    await userEvent.clear(scoreInput);
    await userEvent.type(scoreInput, "90");
    await userEvent.type(reasonInput, "Strong buying signal");
    expect((submit as HTMLButtonElement).disabled).toBe(false);

    await userEvent.click(submit);

    await waitFor(() => expect(patchBody).toBeTruthy());
    expect(patchBody).toMatchObject({
      score: 90,
      score_override_reason: "Strong buying signal",
    });
  });

  it("disables Save override for an out-of-range or non-integer score even with a reason filled in", async () => {
    let patchBody: unknown = null;
    stubFetchWithMe(async (url, method, request) => {
      if (method === "PATCH" && url.includes("/leads/l-1")) {
        patchBody = JSON.parse(await request.text());
        return jsonResponse({ ...lead, version: 2 });
      }
      return undefined;
    });
    render(<LeadScreen id="l-1" />);

    await waitFor(() =>
      expect(
        screen.getByRole("button", { name: englishCopy["lead.overrideScore"] }),
      ).toBeTruthy(),
    );
    await userEvent.click(
      screen.getByRole("button", { name: englishCopy["lead.overrideScore"] }),
    );

    const submit = screen.getByRole("button", {
      name: englishCopy["lead.saveOverride"],
    });
    const scoreInput = screen.getByRole("spinbutton", { name: "Score" });
    const reasonInput = screen.getByLabelText("Reason");
    await userEvent.type(reasonInput, "Strong buying signal");

    await userEvent.clear(scoreInput);
    await userEvent.type(scoreInput, "150");
    expect((submit as HTMLButtonElement).disabled).toBe(true);

    await userEvent.clear(scoreInput);
    await userEvent.type(scoreInput, "-5");
    expect((submit as HTMLButtonElement).disabled).toBe(true);

    await userEvent.clear(scoreInput);
    await userEvent.type(scoreInput, "90.5");
    expect((submit as HTMLButtonElement).disabled).toBe(true);

    await userEvent.clear(scoreInput);
    await userEvent.type(scoreInput, "90");
    expect((submit as HTMLButtonElement).disabled).toBe(false);

    await userEvent.click(submit);
    await waitFor(() => expect(patchBody).toBeTruthy());
    expect(patchBody).toMatchObject({ score: 90 });
  });

  it("shows the reason + machine value and Clear override for an overridden lead", async () => {
    let patchBody: unknown = null;
    const overridden = {
      ...lead,
      score: 90,
      score_override_reason: "Strong buying signal",
      score_computed: 72,
    };
    stubFetchWithMe(async (url, method, request) => {
      if (method === "PATCH" && url.includes("/leads/l-1")) {
        patchBody = JSON.parse(await request.text());
        return jsonResponse({ ...lead, score: 72, version: 2 });
      }
      return jsonResponse(overridden);
    });
    render(<LeadScreen id="l-1" />);

    await waitFor(() =>
      expect(screen.getByText(/Strong buying signal/)).toBeTruthy(),
    );
    expect(screen.getByText(/72/)).toBeTruthy();
    const clear = screen.getByRole("button", {
      name: englishCopy["lead.clearOverride"],
    });
    await userEvent.click(clear);

    await waitFor(() => expect(patchBody).toBeTruthy());
    expect(patchBody).toMatchObject({ score: null });
  });
});

describe("LeadScreen — owner display + assign to me (P-11)", () => {
  // The server refuses a PATCH against a lead nobody owns, as an ownerless row
  // is nobody's to change. So this asserts the claim, not the patch. A stub
  // answering the patch accepts a request the real backend rejects with 403.
  it("shows Unassigned and taking an unowned lead yourself goes through the claim door", async () => {
    let claimed: string | null = null;
    let patched = false;
    stubFetchWithMe(async (url, method, request) => {
      if (method === "POST" && url.includes("/records/lead/l-1/claim")) {
        claimed = request.headers.get("If-Match");
        return jsonResponse({
          record_type: "lead",
          record_id: "l-1",
          owner_id: "u-9",
        });
      }
      if (method === "PATCH" && url.includes("/leads/l-1")) {
        patched = true;
        return jsonResponse({ ...lead, owner_id: "u-9", version: 2 });
      }
      if (url.includes("/users")) {
        // The viewer is an ordinary roster entry, and the picker offers them
        // first rather than a separate button doing it.
        return jsonResponse({
          data: [{ id: "u-9", display_name: "Me" }],
          page: { next_cursor: null, has_more: false },
        });
      }
      return undefined;
    }, "u-9");
    render(<LeadScreen id="l-1" />);

    await waitFor(() => expect(screen.getByText("Unassigned")).toBeTruthy());
    // One control, not a self-assign button beside a picker: the viewer is
    // one of its options (ADR-0108).
    const user = userEvent.setup();
    await user.click(
      await screen.findByRole("button", { name: `Edit ${TEAM_SECTION}` }),
    );
    await user.click(await screen.findByRole("option", { name: "Me" }));

    await waitFor(() => expect(claimed).toBe(String(lead.version)));
    expect(patched).toBe(false);
  });

  it("writes the owner against the version the list opened on", async () => {
    let served = lead.version;
    let ifMatch: string | null = null;
    stubFetchWithMe(async (url, method, request) => {
      if (url.includes("/users")) {
        return jsonResponse({
          data: [{ id: "u-42", display_name: "Dana Fischer" }],
          page: { next_cursor: null, has_more: false },
        });
      }
      if (method === "PATCH" && url.includes("/leads/l-1")) {
        ifMatch = request.headers.get("If-Match");
        return jsonResponse({ ...lead, owner_id: "u-42", version: 9 });
      }
      if (method === "GET" && url.endsWith("/leads/l-1")) {
        return jsonResponse({ ...lead, version: served });
      }
      return undefined;
    }, "u-9");
    const client = new QueryClient({
      defaultOptions: { queries: { retry: false } },
    });
    render(<LeadScreen id="l-1" />, client);
    const user = userEvent.setup();
    await user.click(
      await screen.findByRole("button", { name: `Edit ${TEAM_SECTION}` }),
    );
    const option = await screen.findByRole("option", { name: "Dana Fischer" });

    // The lead moves on while the list is open.
    served = lead.version + 1;
    await act(() => client.refetchQueries({ queryKey: leadKey("l-1") }));
    await user.click(option);

    await waitFor(() => expect(ifMatch).toBe(String(lead.version)));
  });

  it("refuses an owner pick while another write on the lead is out", async () => {
    const reassigned: unknown[] = [];
    stubFetchWithMe(async (url, method, request) => {
      if (url.includes("/users")) {
        return jsonResponse({
          data: [{ id: "u-42", display_name: "Dana Fischer" }],
          page: { next_cursor: null, has_more: false },
        });
      }
      if (method === "PATCH" && url.includes("/leads/l-1")) {
        const body = JSON.parse(await request.text());
        if ("owner_id" in body) {
          reassigned.push(body);
        }
        // The score write never answers, so it stays out for the whole test.
        return new Promise<Response>(() => undefined);
      }
      return jsonResponse({
        ...lead,
        score: 90,
        score_override_reason: "Strong buying signal",
        score_computed: 72,
      });
    }, "u-9");
    render(<LeadScreen id="l-1" />);
    const user = userEvent.setup();
    await user.click(
      await screen.findByRole("button", {
        name: englishCopy["lead.clearOverride"],
      }),
    );

    await user.click(
      screen.getByRole("button", { name: `Edit ${TEAM_SECTION}` }),
    );
    const option = await screen.findByRole("option", { name: "Dana Fischer" });
    expect(option).toHaveAttribute("aria-disabled", "true");
    await user.click(option);

    expect(reassigned).toEqual([]);
  });

  // The fixture above says `writable: true`, which an ownerless lead is not.
  // The write arm refuses a row nobody owns, and the server answers the read
  // with `writable: false`. A test that only renders the writable fixture
  // cannot see the picker shut for every ordinary seat.
  it("offers assignment on an unowned lead the reader may not otherwise write", async () => {
    stubFetchWithMe(async (url) => {
      if (url.includes("/leads/l-1")) {
        return jsonResponse({ ...lead, owner_id: null, writable: false });
      }
      if (url.includes("/users")) {
        return jsonResponse({
          data: [{ id: "u-9", display_name: "Me" }],
          page: { next_cursor: null, has_more: false },
        });
      }
      return undefined;
    }, "u-9");
    render(<LeadScreen id="l-1" />);

    expect(
      await screen.findByRole("button", { name: `Edit ${TEAM_SECTION}` }),
    ).toBeEnabled();
    expect(screen.getByText("Unassigned")).toBeInTheDocument();
  });

  // Dropping the per-row half of the write answer must not drop the other two.
  // A read seat cannot be handed work, and the server refuses its assignment.
  // So a control here would only ever fail in the reader's face.
  it("offers no assignment to a seat that may not write leads", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(async (request: Request) => {
        if (request.url.endsWith("/v1/connectors")) {
          return jsonResponse({ data: [] });
        }
        if (request.url.endsWith("/v1/me")) {
          return jsonResponse({
            user: { id: "u-9", display_name: "Me" },
            roles: ["read_only"],
            teams: [],
            authorization: meFixture({ seat: "read", allow: LEAD_GRANTS })
              .authorization,
          });
        }
        if (request.url.includes("/leads/l-1")) {
          return jsonResponse({ ...lead, owner_id: null, writable: false });
        }
        return jsonResponse({
          data: [],
          page: { next_cursor: null, has_more: false },
        });
      }),
    );
    render(<LeadScreen id="l-1" />);

    expect(await screen.findByText("Unassigned")).toBeTruthy();
    expect(
      screen.queryByRole("button", { name: `Edit ${TEAM_SECTION}` }),
    ).toBeNull();
    // The page's view-only sentence says why, in the seat's words: a role
    // change would not lift it.
    const reason = translate("en", "settings.seatRefused");
    expect((await screen.findAllByText(reason)).length).toBeGreaterThan(0);
  });

  it("names the missing grant when a full seat may not assign leads", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(async (request: Request) => {
        if (request.url.endsWith("/v1/connectors")) {
          return jsonResponse({ data: [] });
        }
        if (request.url.endsWith("/v1/me")) {
          return jsonResponse({
            user: { id: "u-9", display_name: "Me" },
            roles: ["rep"],
            teams: [],
            authorization: meFixture({ allow: { lead: ["read"] } })
              .authorization,
          });
        }
        if (request.url.includes("/leads/l-1")) {
          return jsonResponse({ ...lead, owner_id: null, writable: false });
        }
        return jsonResponse({
          data: [],
          page: { next_cursor: null, has_more: false },
        });
      }),
    );
    render(<LeadScreen id="l-1" />);

    expect(await screen.findByText("Unassigned")).toBeTruthy();
    expect(
      screen.queryByRole("button", { name: `Edit ${TEAM_SECTION}` }),
    ).toBeNull();
    const reason = translate("en", "record.roleReadsOnly");
    expect((await screen.findAllByText(reason)).length).toBeGreaterThan(0);
  });

  it("writes nothing when the viewer picks themselves on a lead they own", async () => {
    const writes: string[] = [];
    stubFetchWithMe(async (url, method) => {
      if (method !== "GET") {
        writes.push(`${method} ${new URL(url).pathname}`);
      }
      if (url.includes("/users")) {
        return jsonResponse({
          data: [{ id: "u-9", display_name: "Me" }],
          page: { next_cursor: null, has_more: false },
        });
      }
      return jsonResponse({ ...lead, owner_id: "u-9" });
    }, "u-9");
    render(<LeadScreen id="l-1" />);
    const user = userEvent.setup();

    const owner = await detailValue(englishCopy["lead.ownerLabel"]);
    await waitFor(() => expect(owner).toHaveTextContent("Me"));
    await user.click(
      await screen.findByRole("button", { name: `Edit ${TEAM_SECTION}` }),
    );
    const own = await screen.findByRole("option", { name: "Me" });
    expect(own).toHaveAttribute("aria-selected", "true");
    await user.click(own);

    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    expect(
      writes.filter(
        (write) =>
          write.endsWith("/records/lead/l-1/claim") ||
          write === "PATCH /v1/leads/l-1",
      ),
    ).toEqual([]);
  });
});

describe("LeadScreen — History tab", () => {
  it("shows a History tab whose Changes cut lists the record's own audit", async () => {
    // The default cut is All, the same chronology the contact and the account
    // open on. The audit row here only surfaces once the reader narrows to
    // Changes. leadhistory.test.tsx covers the rest of the cut.
    stubFetchWithMe(async (url) => {
      if (url.includes("/history")) {
        return jsonResponse({
          data: [
            {
              id: "h1",
              actor_type: "human",
              actor_id: "u1",
              actor_name: "Demo Admin",
              action: "update",
              occurred_at: "2026-07-13T10:00:00Z",
              summary: "Lead score changed",
            },
          ],
          page: { next_cursor: null },
        });
      }
      return undefined;
    });
    render(<LeadScreen id="l-1" />);

    await waitFor(() =>
      expect(screen.getByRole("button", { name: /history/i })).toBeTruthy(),
    );
    await userEvent.click(screen.getByRole("button", { name: /history/i }));
    await pickOption(
      userEvent.setup(),
      await screen.findByRole("combobox", {
        name: englishCopy["chronology.label"],
      }),
      "Changes",
    );

    await screen.findByText(
      translate("en", "history.verb.update", { subject: "Demo Admin" }),
    );
    // The identity header (name) stays visible on the History tab, not just
    // the overview. It sits above the tab switch, like the persistent
    // RecordView header of a contact, company or deal. It is named by role
    // rather than by text. The rail's details grid sits outside the tab switch
    // too and carries the same name in its editable Full name row. That is the
    // page working as intended, not a second header.
    expect(
      screen.getByRole("heading", { level: 1, name: lead.full_name }),
    ).toBeTruthy();
  });

  it("keeps the Overview tab's own content, without a second History section under it", async () => {
    stubFetchWithMe(async () => undefined);
    render(<LeadScreen id="l-1" />);

    await waitFor(() =>
      expect(
        screen.getByRole("heading", { level: 1, name: lead.full_name }),
      ).toBeTruthy(),
    );
    // The chronology is the History tab's own body. Overview draws its cards
    // and nothing else under them, not the record's whole history a second
    // time beneath the ladder and the call.
    expect(document.querySelector(".record-timeline")).toBeNull();
    expect(
      screen.queryByRole("combobox", { name: englishCopy["chronology.label"] }),
    ).toBeNull();
  });
});

describe("LeadScreen — the header's Email verb", () => {
  // The composer's chunks load here, so a press waits on its render and not on
  // a cold import of the window on a slow runner.
  beforeAll(async () => {
    await loadComposer();
  });

  it("carries the same Email verb every record header does", async () => {
    stubFetchWithMe(async () => jsonResponse(lead));
    render(<LeadScreen id="l-1" />);
    const verb = await screen.findByRole("button", { name: "Email" });
    expect(verb.querySelector(".lucide-mail")).toBeTruthy();
    await waitFor(() => expect(verb.hasAttribute("disabled")).toBe(false));
  });

  it("opens the composer on the lead from its address in About, already addressed", async () => {
    // The address is a button into the product's composer, not a link for
    // the reader's mail client. A message sent through `mailto:` is never
    // filed on the lead. The shell hosts the composer here.
    stubFetchWithMe(async () => jsonResponse(lead), "u-9", {
      data: [{ id: "g1", provider: "gmail", status: "connected", scopes: [] }],
    });
    render(<LeadScreen id="l-1" />);
    const address = await screen.findByRole("button", {
      name: "jonas@nordwind.example",
    });
    expect(address.hasAttribute("href")).toBe(false);
    await userEvent.setup().click(address);

    const dialog = await screen.findByRole("dialog", {
      name: /New email/,
    });
    expect(
      await within(dialog).findByRole("button", {
        name: "Remove jonas@nordwind.example",
      }),
    ).toBeTruthy();
  });
});

// A surface that met this lead while creating a contact sends the reader here.
// The Qualify dialog is already open.
describe("LeadScreen — arriving to qualify", () => {
  it("opens the Qualify dialog when the address asks for it", async () => {
    stubFetch(async () => jsonResponse(lead));
    window.location.hash = "#/leads/l-1?action=qualify";
    render(<LeadScreen id="l-1" />);
    expect(
      await screen.findByRole("dialog", { name: /^Qualify / }),
    ).toBeTruthy();
  });

  it("takes the ask out of the address when the reader closes it", async () => {
    stubFetch(async () => jsonResponse(lead));
    window.location.hash = "#/leads/l-1?action=qualify";
    render(<LeadScreen id="l-1" />);
    await screen.findByText(englishCopy["lead.evidenceNote"]);
    const dialog = screen.getByRole("dialog", { name: /^Qualify / });
    await userEvent.click(
      within(dialog).getByRole("button", { name: "Close" }),
    );
    expect(window.location.hash).toBe("#/leads/l-1");
    await waitFor(() =>
      expect(screen.queryByRole("dialog", { name: /^Qualify / })).toBeNull(),
    );
    // An entry that still carries the ask, reached by Back or Forward.
    act(() => replaceDial(ACTION_PARAM, QUALIFY_ACTION));
    expect(
      await screen.findByRole("dialog", { name: /^Qualify / }),
    ).toBeTruthy();
  });
});

// A lead's first-meeting task links here: the contact page's meeting brief,
// opened by the same `?prep=` address.
describe("LeadScreen — arriving to prepare for a meeting", () => {
  it("opens the meeting brief the address names", async () => {
    const { urls } = stubFetch(async (url) => {
      if (new URL(url).pathname.endsWith("/activities/m-1/meeting-brief")) {
        return jsonResponse({
          activity_id: "m-1",
          generated_at: "2026-08-13T09:00:00Z",
          generated_by: "deterministic",
          sections: [],
        });
      }
      return jsonResponse(lead);
    });
    window.location.hash = "#/leads/l-1?prep=m-1";
    render(<LeadScreen id="l-1" />);

    await waitFor(() =>
      expect(
        document.querySelector('[aria-labelledby="meeting-brief-title"]'),
      ).not.toBeNull(),
    );
    expect(
      urls.some((url) => url.includes("/activities/m-1/meeting-brief")),
    ).toBe(true);
  });
});

describe("Review a buyer for a deal", () => {
  const me = meFixture({ allow: WRITES_RECORDS });
  const buyer = {
    ...lead,
    owner_id: me.user.id,
    assessment_status: "review",
    lead_intent: "buyer",
    assessment_reason: "The buyer asked for a price for 25 seats.",
    suggest_deal: true,
  };
  it("opens the existing preview with the evidence and never promotes on arrival", async () => {
    const writes: string[] = [];
    stubFetch(async (url, method) => {
      if (method !== "GET" && url.endsWith("/promote")) writes.push(url);
      return jsonResponse(url.endsWith("/me") ? me : buyer);
    });
    window.location.hash = "#/leads/l-1?action=review-deal";
    render(<LeadScreen id="l-1" />);
    const dialog = await screen.findByRole("dialog", { name: /^Qualify / });
    expect(
      await within(dialog).findByText(buyer.assessment_reason),
    ).toBeVisible();
    expect(
      within(dialog).getByText(englishCopy["lead.intent.dealOptions"]),
    ).toBeVisible();
    expect(writes).toEqual([]);
  });
  it("keeps a qualification draft through a failed refresh and withdrawn advice", async () => {
    const client = new QueryClient({
      defaultOptions: { queries: { retry: false } },
    });
    let state = "review";
    stubFetch(async (url) => {
      if (url.endsWith("/me")) return jsonResponse(me);
      if (url.endsWith("/leads/l-1") && state === "failed")
        return new Response(null, { status: 503 });
      return jsonResponse({ ...buyer, suggest_deal: state === "review" });
    });
    window.location.hash = "#/leads/l-1?action=review-deal";
    render(<LeadScreen id="l-1" />, client);
    const dialog = await screen.findByRole("dialog", { name: /^Qualify / });
    const note = await within(dialog).findByRole("textbox", {
      name: englishCopy["lead.evidenceNote"],
    });
    await userEvent.setup().type(note, "Scope confirmed");
    for (state of ["failed", "withdrawn"]) {
      await act(() => client.refetchQueries({ queryKey: leadKey("l-1") }));
      expect(note).toBeVisible();
      expect(note).toHaveValue("Scope confirmed");
    }
    expect(
      await within(dialog).findByText(englishCopy["lead.intent.withdrawn"]),
    ).toBeVisible();
  });
  it.each([
    { lead_intent: "vendor" },
    { suggest_deal: false },
    { email: null },
    { owner_id: "another" },
    { writable: false },
    { qualified_deal_id: "d-1" },
  ])(
    "refuses a stale recommendation on the current record %o",
    async (patch) => {
      stubFetch(async (url) =>
        jsonResponse(url.endsWith("/me") ? me : { ...buyer, ...patch }),
      );
      window.location.hash = "#/leads/l-1?action=review-deal";
      render(<LeadScreen id="l-1" />);
      await screen.findByText(buyer.assessment_reason);
      expect(screen.queryByRole("dialog", { name: /^Qualify / })).toBeNull();
      expect(
        screen.queryByRole("button", {
          name: englishCopy["lead.intent.reviewDeal"],
        }),
      ).toBeNull();
    },
  );
});
