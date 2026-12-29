/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import {
  act,
  cleanup,
  render as rtlRender,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import userEvent, { type UserEvent } from "@testing-library/user-event";
import type { ReactNode } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { toggleOptions } from "../../design-system/select-testing";
import { UTC_ZONE } from "../../format/timezone";
import { LocaleProvider } from "../../i18n";
import { en as englishCopy } from "../../i18n/en";
import { company } from "../../testing/company.fixtures";
import { openFilterValues } from "../../testing/listquery.testkit";
import { openView, openViewStep } from "../../testing/listview.testkit";
import { meFixture } from "../../testing/mefixture";
import { phoneRowOf, stubWindowWidth } from "../../testing/phonerow.testkit";
import { pretendReaderZone } from "../../testing/readerzone.testkit";
import { PartnersScreen, PartnerTab } from "./partners";

// The Partner tab on a company and the #/partners list. The tab reads a 204
// from GET /companies/{id}/partner as "not a partner yet" and shows the set-up
// form, never an error. The list reads GET /partners with kind, stage and cert
// filters, and a row click opens that company.

afterEach(() => {
  cleanup();
  vi.useRealTimers();
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
  window.location.hash = "";
});

function jsonResponse(body: unknown, status = 200) {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json" },
  });
}

function render(ui: ReactNode) {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  return rtlRender(
    <QueryClientProvider client={client}>
      <LocaleProvider initial="en">{ui}</LocaleProvider>
    </QueryClientProvider>,
  );
}

// The seat a spec runs as when it is not about the grants: one that may set
// the margin tier.
const PARTNER_WRITER = meFixture({
  allow: { company: ["read", "update"], partner: ["read", "update"] },
});

function stubFetch(
  responder: (
    url: string,
    method: string,
    request: Request,
  ) => Promise<Response>,
  me = PARTNER_WRITER,
) {
  const urls: string[] = [];
  const fetchMock = vi.fn(async (request: Request) => {
    const path = new URL(request.url).pathname;
    if (path.endsWith("/me")) {
      return jsonResponse(me);
    }
    if (path.endsWith("/partner-stages")) {
      return jsonResponse({ data: STAGES });
    }
    urls.push(request.url);
    return responder(request.url, request.method, request);
  });
  vi.stubGlobal("fetch", fetchMock);
  return { fetchMock, urls };
}

function stage(key: string, label: string, sort: number, active = true) {
  return {
    id: `s-${key}`,
    key,
    label,
    label_key: null,
    meaning: "candidate",
    sort_order: sort,
    active,
    system: true,
    partner_count: 0,
    version: 1,
    created_at: "2026-01-01T00:00:00Z",
    updated_at: "2026-01-01T00:00:00Z",
  };
}

// An installation's own ladder: renamed, with a stage retired.
const STAGES = [
  stage("scouting", "Scouting", 5),
  stage("research", "Research", 10, false),
  stage("contract_signed", "Signed up", 70),
  { ...stage("active", "Live", 100), meaning: "active" },
];

const partner = {
  company_id: "o-1",
  partner_kinds: ["hosting", "referral"],
  partner_role: "hosting",
  cert_status: "certified",
  margin_tier: "tier2_20",
  relationship_stage: "active",
  stage_label: "Live",
  stage_meaning: "active",
  activated_at: "2026-05-04T10:00:00Z",
  next_step: "Renew certification",
  next_step_due_at: "2026-08-01",
  served_segments: ["mid-market"],
  version: 3,
  created_at: "2026-01-01T00:00:00Z",
  updated_at: "2026-06-01T00:00:00Z",
};

describe("PartnerTab — not yet a partner", () => {
  it("names the initial candidate stage and refuses Active until activation", async () => {
    stubFetch(async (url) =>
      url.includes("/partner")
        ? new Response(null, { status: 204 })
        : jsonResponse({ data: [], page: { has_more: false } }),
    );
    const user = userEvent.setup();
    render(<PartnerTab company={company} />);
    const picker = await screen.findByRole("combobox", {
      name: englishCopy["partner.stage"],
    });
    await waitFor(() => expect(picker.textContent).toContain("Scouting"));
    await user.click(picker);
    expect(
      screen
        .getByRole("option", { name: "Live" })
        .getAttribute("aria-disabled"),
    ).toBe("true");
    expect(
      screen.getByText(englishCopy["partner.stageNeedsActivation"]),
    ).toBeTruthy();
  });

  it("shows the setup form and PUTs the chosen kinds with no If-Match", async () => {
    const user = userEvent.setup();
    let putBody: unknown = null;
    let putHeader: string | null = null;
    stubFetch(async (url, method, request) => {
      if (url.includes("/companies/o-1/partner") && method === "GET") {
        return new Response(null, { status: 204 });
      }
      if (url.includes("/companies/o-1/partner") && method === "PUT") {
        putHeader = request.headers.get("If-Match");
        putBody = JSON.parse(await request.text());
        return jsonResponse({ ...partner, cert_status: "applied" });
      }
      throw new Error(`unexpected request ${method} ${url}`);
    });

    render(<PartnerTab company={company} />);

    await waitFor(() =>
      expect(screen.getByText(englishCopy["partner.none"])).toBeTruthy(),
    );
    const create = screen.getByRole("button", { name: "Create" });
    await user.click(create);
    expect(screen.getByText("Partner kinds is required.")).toBeVisible();
    expect(screen.getByLabelText("Partner kinds *")).toHaveFocus();
    expect(putBody).toBeNull();
    await toggleOptions(user, screen.getByLabelText("Partner kinds *"), [
      "Referral",
      "Consulting",
    ]);
    await user.click(create);

    await waitFor(() => expect(putBody).toBeTruthy());
    expect(putBody).toMatchObject({
      partner_kinds: ["consulting", "referral"],
    });
    expect(putBody).toHaveProperty("relationship_stage", "scouting");
    expect(putHeader).toBeNull();
  });

  it("says what the margin tier pays and gives an example segment", async () => {
    stubFetch(async (url, method) => {
      if (url.includes("/companies/o-1/partner") && method === "GET") {
        return new Response(null, { status: 204 });
      }
      throw new Error(`unexpected request ${method} ${url}`);
    });

    render(<PartnerTab company={company} />);

    const tier = await screen.findByLabelText("Margin tier");
    expect(tier).toHaveAccessibleDescription(
      /share the partner earns on each won deal they sourced/,
    );
    expect(
      screen.getByLabelText(englishCopy["partner.servedSegments"]),
    ).toHaveAccessibleDescription(/for example mid-size manufacturers/);
  });
});

describe("PartnerTab — a company editor without the partner grant", () => {
  const COMPANY_EDITOR = meFixture({
    allow: { company: ["read", "update"], partner: ["read"] },
  });

  async function setUpAs(me: ReturnType<typeof meFixture>) {
    const user = userEvent.setup();
    let putBody: Record<string, unknown> | null = null;
    stubFetch(async (url, method, request) => {
      if (url.includes("/companies/o-1/partner") && method === "GET") {
        return new Response(null, { status: 204 });
      }
      if (url.includes("/companies/o-1/partner") && method === "PUT") {
        putBody = JSON.parse(await request.text());
        return jsonResponse({ ...partner, margin_tier: null });
      }
      throw new Error(`unexpected request ${method} ${url}`);
    }, me);
    render(<PartnerTab company={company} />);
    const tier = await screen.findByLabelText("Margin tier");
    return {
      tier,
      create: async () => {
        await toggleOptions(user, screen.getByLabelText("Partner kinds *"), [
          "Hosting",
        ]);
        await user.click(screen.getByRole("button", { name: "Create" }));
        await waitFor(() => expect(putBody).toBeTruthy());
        return putBody ?? {};
      },
    };
  }

  it("sets up the program with the tier disabled and left out of the request", async () => {
    const { tier, create } = await setUpAs(COMPANY_EDITOR);

    await waitFor(() =>
      expect(tier).toHaveAccessibleDescription(
        "Your role cannot set the margin tier. Ask an admin.",
      ),
    );
    expect(tier).toBeDisabled();
    const body = await create();
    expect(body).toMatchObject({ partner_kinds: ["hosting"] });
    expect(body).not.toHaveProperty("margin_tier");
  });

  it("lets the partner grant set the tier and send it", async () => {
    const { tier, create } = await setUpAs(PARTNER_WRITER);

    await waitFor(() => expect(tier).toBeEnabled());
    expect(await create()).toHaveProperty("margin_tier", null);
  });
});

describe("PartnerTab — a seat without the company grant", () => {
  const PARTNER_ONLY = meFixture({
    allow: { company: ["read"], partner: ["read", "update"] },
  });
  const REFUSAL = englishCopy["record.roleReadsOnly"];

  it("offers no set-up form, and says why", async () => {
    stubFetch(async (url, method) => {
      if (url.includes("/companies/o-1/partner") && method === "GET") {
        return new Response(null, { status: 204 });
      }
      throw new Error(`unexpected request ${method} ${url}`);
    }, PARTNER_ONLY);
    render(<PartnerTab company={company} />);

    expect(await screen.findByText(REFUSAL)).toBeTruthy();
    expect(screen.queryByLabelText("Margin tier")).toBeNull();
    expect(screen.queryByRole("button", { name: "Create" })).toBeNull();
  });

  it("offers neither Edit nor End on a partner, and says why once", async () => {
    stubFetch(async (url, method) => {
      if (url.includes("/companies/o-1/partner") && method === "GET") {
        return jsonResponse(partner);
      }
      throw new Error(`unexpected request ${method} ${url}`);
    }, PARTNER_ONLY);
    render(<PartnerTab company={company} />);

    expect(await screen.findAllByText(REFUSAL)).toHaveLength(1);
    expect(screen.queryByTestId("edit-partner")).toBeNull();
    expect(
      screen.queryByRole("button", { name: englishCopy["partner.endProgram"] }),
    ).toBeNull();
  });
});

describe("PartnerTab: a company this reader may not change", () => {
  const FILER = meFixture({
    allow: {
      company: ["read", "update"],
      partner: ["read", "update"],
      activity: ["read", "create"],
    },
  });
  const VERBS = ["record.edit", "partner.endProgram", "log.addTask"] as const;
  const verbs = () =>
    VERBS.flatMap((key) =>
      screen.queryAllByRole("button", { name: englishCopy[key] }),
    );

  function open(record: Partial<typeof company>) {
    stubFetch(
      async (url) =>
        jsonResponse(
          url.includes("/companies/o-1/partner")
            ? partner
            : { data: [], page: { has_more: false } },
        ),
      FILER,
    );
    render(<PartnerTab company={{ ...company, ...record }} />);
  }

  it("leaves the verbs out on a colleague's company, and says why once", async () => {
    open({ writable: false });

    expect(
      await screen.findAllByText(englishCopy["record.notYoursToChange"]),
    ).toHaveLength(1);
    expect(verbs()).toEqual([]);
  });

  it("keeps the verbs on an archived company, each refused by the sentence", async () => {
    open({ archived_at: "2026-06-02T08:00:00Z" });

    await screen.findByText(englishCopy["record.archivedReadOnly"]);
    expect(verbs()).toHaveLength(VERBS.length);
    for (const verb of verbs()) {
      expect(verb.getAttribute("aria-disabled")).toBe("true");
      expect(verb).toHaveAccessibleDescription(
        englishCopy["record.archivedReadOnly"],
      );
    }
  });
});

describe("PartnerTab — existing partner", () => {
  it("shows its fields and edits with If-Match", async () => {
    const user = userEvent.setup();
    let putHeader: string | null = null;
    let putBody: unknown = null;
    stubFetch(async (url, method, request) => {
      if (url.includes("/companies/o-1/partner") && method === "GET") {
        return jsonResponse(partner);
      }
      if (url.includes("/companies/o-1/partner") && method === "PUT") {
        putHeader = request.headers.get("If-Match");
        putBody = JSON.parse(await request.text());
        return jsonResponse({ ...partner, next_step: "Book QBR" });
      }
      throw new Error(`unexpected request ${method} ${url}`);
    });

    render(<PartnerTab company={company} />);

    await waitFor(() =>
      expect(screen.getByText("Renew certification")).toBeTruthy(),
    );
    expect(screen.getByText("Hosting, Referral")).toBeTruthy();
    expect(screen.getByText("Live")).toBeTruthy();
    await user.click(screen.getByTestId("edit-partner"));

    expect(
      screen.getByRole("dialog", { name: englishCopy["partner.edit"] }),
    ).toBeTruthy();
    expect(screen.queryByLabelText("Next step")).toBeNull();
    const segments = await screen.findByLabelText(
      englishCopy["partner.servedSegments"],
    );
    await user.clear(segments);
    await user.type(segments, "fintech");
    await user.click(screen.getByRole("button", { name: "Save" }));

    await waitFor(() => expect(putBody).toBeTruthy());
    expect(putHeader).toBe("3");
    expect(putBody).toMatchObject({
      served_segments: ["fintech"],
      partner_kinds: ["hosting", "referral"],
      relationship_stage: "active",
    });
    // The old free-text step is never sent, so the save keeps it.
    expect(putBody).not.toHaveProperty("next_step");
    expect(putBody).not.toHaveProperty("next_step_due_at");
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
  });

  it("keeps an old next step readable and offers a task for the next one", async () => {
    stubFetch(
      async (url, method) => {
        if (url.includes("/companies/o-1/partner") && method === "GET") {
          return jsonResponse(partner);
        }
        throw new Error(`unexpected request ${method} ${url}`);
      },
      meFixture({
        allow: {
          company: ["read", "update"],
          partner: ["read", "update"],
          activity: ["read", "create"],
        },
      }),
    );
    render(<PartnerTab company={company} />);

    expect(await screen.findByText("Renew certification")).toBeTruthy();
    expect(
      screen.getByText(/Kept as text, with no colleague who does it/),
    ).toBeTruthy();
    expect(
      await screen.findByRole("button", { name: "Add task" }),
    ).toBeTruthy();
  });

  it("lists the company's open tasks under Next step, soonest due first", async () => {
    const task = (id: string, subject: string, due: string | null) => ({
      id,
      kind: "task",
      subject,
      due_at: due,
      is_done: false,
      version: 1,
      writable: true,
      created_at: "2026-01-01T00:00:00Z",
    });
    const { urls } = stubFetch(
      async (url, method) => {
        if (url.includes("/companies/o-1/partner") && method === "GET") {
          return jsonResponse({
            ...partner,
            next_step: null,
            next_step_due_at: null,
          });
        }
        if (url.includes("/activities") && method === "GET") {
          return jsonResponse({
            data: [
              task("a-later", "Send the reseller pack", "2026-12-20T23:59:59Z"),
              task("a-undated", "Ask about a second region", null),
              {
                ...task("a-done", "Already done", "2026-11-01T23:59:59Z"),
                is_done: true,
              },
              task("a-soon", "Book the partner review", "2026-11-20T23:59:59Z"),
            ],
            page: { has_more: false, next_cursor: null },
          });
        }
        throw new Error(`unexpected request ${method} ${url}`);
      },
      meFixture({
        allow: {
          company: ["read", "update"],
          partner: ["read", "update"],
          activity: ["read", "create"],
        },
      }),
    );
    render(<PartnerTab company={company} />);

    const soon = await screen.findByText("Book the partner review");
    const later = screen.getByText("Send the reseller pack");
    const undated = screen.getByText("Ask about a second region");
    expect(
      soon.compareDocumentPosition(later) & Node.DOCUMENT_POSITION_FOLLOWING,
    ).toBeTruthy();
    expect(
      later.compareDocumentPosition(undated) & Node.DOCUMENT_POSITION_FOLLOWING,
    ).toBeTruthy();
    expect(
      screen.queryByText(englishCopy["bulk.reason.no_change_done"]),
    ).toBeNull();
    const asked = new URL(urls.find((u) => u.includes("/activities")) ?? "");
    expect(asked.searchParams.get("entity_type")).toBe("company");
    expect(asked.searchParams.get("entity_id")).toBe("o-1");
    expect(asked.searchParams.getAll("kind")).toEqual(["task"]);
  });

  it("turns a task late when its deadline passes with the tab open", async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    vi.setSystemTime(new Date("2026-11-19T12:00:00Z"));
    pretendReaderZone(UTC_ZONE);
    stubFetch(
      async (url, method) => {
        if (url.includes("/companies/o-1/partner") && method === "GET") {
          return jsonResponse({
            ...partner,
            next_step: null,
            next_step_due_at: null,
          });
        }
        if (url.includes("/activities") && method === "GET") {
          return jsonResponse({
            data: [
              {
                id: "a-due",
                kind: "task",
                subject: "Book the partner review",
                due_at: "2026-11-19T23:59:59Z",
                is_done: false,
                version: 1,
                writable: true,
                created_at: "2026-01-01T00:00:00Z",
              },
            ],
            page: { has_more: false, next_cursor: null },
          });
        }
        throw new Error(`unexpected request ${method} ${url}`);
      },
      meFixture({
        allow: {
          company: ["read", "update"],
          partner: ["read", "update"],
          activity: ["read", "create"],
        },
      }),
    );
    render(<PartnerTab company={company} />);
    expect(await screen.findByText("Due today")).toBeTruthy();

    vi.setSystemTime(new Date("2026-11-21T12:00:00Z"));
    await act(async () => {
      vi.advanceTimersByTime(60_000);
    });

    expect(screen.getByText("2 days late")).toBeTruthy();
  });

  it("offers the active stages in ladder order and the retired one the partner stands on", async () => {
    const user = userEvent.setup();
    stubFetch(async (url, method) => {
      if (url.includes("/companies/o-1/partner") && method === "GET") {
        return jsonResponse({
          ...partner,
          relationship_stage: "research",
          stage_label: "Research",
        });
      }
      throw new Error(`unexpected request ${method} ${url}`);
    });
    render(<PartnerTab company={company} />);

    await user.click(await screen.findByTestId("edit-partner"));
    await user.click(
      await screen.findByLabelText(englishCopy["partner.stage"]),
    );
    const listbox = await screen.findByRole("listbox");
    expect(
      within(listbox)
        .getAllByRole("option")
        .map((option) => option.textContent),
    ).toEqual(["Scouting", "Research", "Signed up", "Live"]);
  });
});

describe("PartnerTab — the margin tier", () => {
  function stubPartner(body: Record<string, unknown>) {
    stubFetch(async (url, method) => {
      if (url.includes("/companies/o-1/partner") && method === "GET") {
        return jsonResponse(body);
      }
      throw new Error(`unexpected request ${method} ${url}`);
    });
  }

  it("names the tier a reader may see", async () => {
    stubPartner(partner);

    render(<PartnerTab company={company} />);

    expect(
      await screen.findByText(englishCopy["partner.marginTier.tier2"]),
    ).toBeTruthy();
    expect(screen.queryByText(englishCopy["state.withheld"])).toBeNull();
  });

  it("reads a withheld tier as withheld, never as a partner with no tier", async () => {
    stubPartner({
      ...partner,
      margin_tier: null,
      masked_fields: ["margin_tier"],
    });

    render(<PartnerTab company={company} />);

    expect(await screen.findByText("Margin tier")).toBeTruthy();
    expect(screen.getByText(englishCopy["state.withheld"])).toBeTruthy();
  });

  it("omits the row for a partner who agreed no tier", async () => {
    stubPartner({ ...partner, margin_tier: null });

    render(<PartnerTab company={company} />);

    await screen.findByText("Renew certification");
    expect(screen.queryByText("Margin tier")).toBeNull();
    expect(screen.queryByText(englishCopy["state.withheld"])).toBeNull();
  });
});

// A column's checkbox carries its header's text, so a value is picked from
// inside the step that lists it.
async function pickFilter(user: UserEvent, attribute: string, value: string) {
  const values = await openFilterValues(user, attribute);
  await user.click(within(values).getByRole("radio", { name: value }));
}

describe("PartnersScreen", () => {
  it("lists partners and sends the kind filter", async () => {
    const user = userEvent.setup();
    const { urls } = stubFetch(async () =>
      jsonResponse({
        data: [partner],
        page: { next_cursor: null, has_more: false },
      }),
    );
    render(<PartnersScreen name={englishCopy["nav.partners"]} />);

    await waitFor(() => expect(screen.getByText("o-1")).toBeTruthy());
    expect(screen.getByText("Live")).toBeTruthy();
    expect(screen.getByText("Referral")).toBeTruthy();

    await pickFilter(user, "Partner kinds", "Referral");

    await waitFor(() =>
      expect(urls.some((url) => url.includes("partner_kind=referral"))).toBe(
        true,
      ),
    );
  });

  it("renders no search box (GET /partners has no q param) but keeps the kind/stage/cert filters", async () => {
    const user = userEvent.setup();
    stubFetch(async () =>
      jsonResponse({
        data: [partner],
        page: { next_cursor: null, has_more: false },
      }),
    );
    render(<PartnersScreen name={englishCopy["nav.partners"]} />);

    await waitFor(() => expect(screen.getByText("o-1")).toBeTruthy());

    expect(screen.queryByLabelText("Search")).toBeNull();
    const panel = await openView(user);
    expect(
      within(panel).queryByRole("button", {
        name: englishCopy["list.showArchived"],
      }),
    ).toBeNull();
    const menu = await openViewStep(user, "Filters");
    for (const name of [
      "Partner kinds",
      "Stage meaning",
      "Relationship stage",
    ]) {
      expect(within(menu).getByRole("button", { name })).toBeTruthy();
    }
    expect(
      within(menu).getByRole("button", {
        name: englishCopy["partner.certStatus"],
      }),
    ).toBeTruthy();
  });

  it("shows each partner's margin tier, and a withheld tier as hidden", async () => {
    stubFetch(async () =>
      jsonResponse({
        data: [
          partner,
          {
            ...partner,
            company_id: "o-2",
            margin_tier: null,
            masked_fields: ["margin_tier"],
          },
        ],
        page: { next_cursor: null, has_more: false },
      }),
    );
    render(<PartnersScreen name={englishCopy["nav.partners"]} />);

    expect(
      await screen.findByRole("columnheader", { name: "Margin tier" }),
    ).toBeTruthy();
    await waitFor(() => expect(screen.getByText("o-2")).toBeTruthy());
    expect(screen.getAllByText(englishCopy["state.withheld"])).toHaveLength(1);
  });

  it("says how to add a partner when there is none, on the empty line itself", async () => {
    stubFetch(async () =>
      jsonResponse({ data: [], page: { next_cursor: null, has_more: false } }),
    );
    render(<PartnersScreen name={englishCopy["nav.partners"]} />);

    expect(
      await screen.findByRole("cell", {
        name: "No partners yet. Open a company and choose More actions → Set up partner program.",
      }),
    ).toBeTruthy();
  });

  it("navigates to the company's 360 on row click", async () => {
    const user = userEvent.setup();
    stubFetch(async () =>
      jsonResponse({
        data: [partner],
        page: { next_cursor: null, has_more: false },
      }),
    );
    render(<PartnersScreen name={englishCopy["nav.partners"]} />);

    await waitFor(() => expect(screen.getByText("o-1")).toBeTruthy());
    await user.click(screen.getByText("o-1"));

    expect(window.location.hash).toBe("#/companies/o-1");
  });
});

describe("PartnersScreen — a row on a phone", () => {
  function listPartners(rows: readonly Record<string, unknown>[]) {
    stubFetch(async () =>
      jsonResponse({
        data: rows,
        page: { next_cursor: null, has_more: false },
      }),
    );
    render(<PartnersScreen name={englishCopy["nav.partners"]} />);
  }

  it("ends the name's line in the stage, then the kinds as words and the certification", async () => {
    stubWindowWidth(390);
    listPartners([partner]);
    const row = await phoneRowOf("o-1");
    expect(row.end).toEqual(["Live"]);
    expect(row.caption).toEqual(["Hosting, Referral", "Certified"]);
    expect(row.row.querySelector("td[data-phone] .badge")).toBeNull();
  });

  it("leaves out kinds the partner does not hold", async () => {
    stubWindowWidth(390);
    listPartners([{ ...partner, partner_kinds: [] }]);
    expect((await phoneRowOf("o-1")).caption).toEqual(["Certified"]);
  });

  it("ends a candidate's line in its stage and says the certification is applied for", async () => {
    stubWindowWidth(390);
    listPartners([
      {
        ...partner,
        company_id: "o-2",
        partner_kinds: [],
        cert_status: "applied",
        stage_label: "Research",
      },
    ]);
    const row = await phoneRowOf("o-2");
    expect(row.end).toEqual(["Research"]);
    expect(row.caption).toEqual(["Applied"]);
  });
});

describe("PartnerTab — activation", () => {
  function stubPartner(body: Record<string, unknown>) {
    stubFetch(async (url, method) => {
      if (url.includes("/companies/o-1/partner") && method === "GET") {
        return jsonResponse(body);
      }
      return jsonResponse({ id: "l-7", full_name: "First Referral" });
    });
  }

  it("says a partner active before the stage list has no recorded date", async () => {
    stubPartner({
      ...partner,
      activated_at: null,
      activation_basis: "recorded_before_ladder",
    });
    render(<PartnerTab company={company} />);
    expect(
      await screen.findByText(/Active before the stage list was introduced/),
    ).toBeTruthy();
    expect(screen.queryByText(/Activated/)).toBeNull();
  });

  it("names the lead that activated the partner", async () => {
    stubPartner({
      ...partner,
      activation_basis: "lead_accepted",
      activation_lead_id: "l-7",
    });
    render(<PartnerTab company={company} />);
    expect(await screen.findByText(/through this lead/)).toBeTruthy();
  });
});

it("ends only the partner program with its displayed version", async () => {
  let ended = false;
  const writes: { path: string; version: string | null }[] = [];
  stubFetch(async (url, method, request) => {
    if (url.includes("/companies/o-1/partner")) {
      if (method === "DELETE") {
        writes.push({
          path: new URL(url).pathname,
          version: request.headers.get("If-Match"),
        });
        ended = true;
        return new Response(null, { status: 204 });
      }
      return ended
        ? new Response(null, { status: 204 })
        : jsonResponse(partner);
    }
    return jsonResponse({ data: [], page: { has_more: false } });
  });
  const user = userEvent.setup();
  render(<PartnerTab company={company} />);
  await user.click(
    await screen.findByRole("button", {
      name: englishCopy["partner.endProgram"],
    }),
  );
  await user.click(
    within(screen.getByRole("dialog")).getByRole("button", {
      name: englishCopy["partner.endProgram"],
    }),
  );
  await screen.findByText(englishCopy["partner.none"]);
  expect(writes).toEqual([{ path: "/v1/companies/o-1/partner", version: "3" }]);
});
