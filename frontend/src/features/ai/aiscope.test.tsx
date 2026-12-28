/** @vitest-environment happy-dom */
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import {
  cleanup,
  render as rtlRender,
  screen,
  waitFor,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import type { ReactNode } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { components } from "../../api/schema";
import { MeetingBriefDrawer } from "../../components/meetingbrief";
import { LocaleProvider } from "../../i18n";
import { en as englishCopy } from "../../i18n/en";
import { meFixture } from "../../testing/mefixture";
import { CompanyScreen } from "../companies/companies";
import { AskSection } from "../companies/company360";

// Every AI surface can be told which project it is about, through the one
// picker, and every scoped output says so in one line the server's counts
// fill. These pin the wire: the request carries `project_id` exactly when a
// project is chosen, and the line renders from the response rather than from
// anything the page worked out for itself.

type Company360 = components["schemas"]["Company360"];
type ProjectScope = components["schemas"]["ProjectScope"];

const CAPTURED = {
  source: "manual",
  captured_by: "human:u-1",
  created_at: "2026-06-01T08:00:00Z",
  updated_at: "2026-08-01T08:00:00Z",
} as const;

const emptyPage = { has_more: false, next_cursor: null };

const erp = {
  project_id: "p-erp",
  name: "ERP rollout",
  key: "ERP-27",
  phase: "delivering",
  quiet: false,
} as const;
const migration = {
  project_id: "p-dc",
  name: "Datacentre migration",
  key: "DC-4",
  phase: "pursuing",
  quiet: false,
} as const;

const view: Company360 = {
  as_of: "2026-08-13T09:00:00Z",
  company: { id: "o-1", display_name: "Brandt", ...CAPTURED },
  sections_omitted: [],
  projects: [erp, migration],
};

const erpScope: ProjectScope = {
  project_id: "p-erp",
  name: "ERP rollout",
  key: "ERP-27",
  in_scope: 4,
  total: 11,
};

function jsonResponse(body: unknown, status = 200): Response {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "content-type": "application/json" },
  });
}

// One recorded request: the path with its query string, and the parsed
// write body when there was one.
type Seen = { method: string; url: string; body: unknown };

// A stub that keeps the QUERY STRING — the thing under test — and answers
// from a handler keyed on method + path.
function stubFetch(
  routes: Record<string, (seen: Seen) => Response>,
  fallback: () => Response = () => jsonResponse({ data: [], page: emptyPage }),
): Seen[] {
  const seen: Seen[] = [];
  vi.stubGlobal(
    "fetch",
    vi.fn(async (request: Request) => {
      const url = new URL(request.url);
      let body: unknown = null;
      if (request.method !== "GET") {
        try {
          body = await request.json();
        } catch {
          body = null;
        }
      }
      const record = {
        method: request.method,
        url: url.pathname.replace(/^\/v1/, "") + url.search,
        body,
      };
      // The drawer's records-only read goes out beside every full read; these
      // tests are about the full read and the scope it carries.
      if (url.searchParams.get("without_model") !== "true") {
        seen.push(record);
      }
      const handler =
        routes[`${request.method} ${url.pathname.replace(/^\/v1/, "")}`];
      return handler ? handler(record) : fallback();
    }),
  );
  return seen;
}

function providers(client: QueryClient, ui: ReactNode) {
  return (
    <QueryClientProvider client={client}>
      <LocaleProvider initial="en">{ui}</LocaleProvider>
    </QueryClientProvider>
  );
}

// Returns a rerender that keeps the same providers, so a test can change the
// props a page would change on a refetch — the project list, say — without
// remounting the surface and losing its state.
function render(ui: ReactNode) {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  const mounted = rtlRender(providers(client, ui));
  return {
    ...mounted,
    rerender: (next: ReactNode) => mounted.rerender(providers(client, next)),
  };
}

beforeEach(() => {
  globalThis.localStorage.setItem("margince.workspaceSlug", "acme");
});

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  globalThis.localStorage.clear();
});

describe("Ask about this account, scoped to a project", () => {
  it("sends the chosen project and renders the server's scope line", async () => {
    const seen = stubFetch({
      "POST /companies/o-1/ask": () =>
        jsonResponse({
          company_id: "o-1",
          question: "whats_open",
          generated_at: "2026-08-13T09:00:00Z",
          generated_by: "deterministic",
          scope: erpScope,
          sentences: [],
        }),
    });
    render(
      <AskSection
        companyId="o-1"
        onOpenReceipt={() => {}}
        projects={view.projects}
      />,
    );
    const user = userEvent.setup();
    await user.click(screen.getByRole("combobox", { name: "Project" }));
    await user.click(screen.getByRole("option", { name: /ERP-27/ }));
    await user.click(
      screen.getByRole("button", { name: englishCopy["co.ask.q.whats_open"] }),
    );

    await waitFor(() =>
      expect(seen.filter((s) => s.method === "POST")).toHaveLength(1),
    );
    expect(seen[0].body).toEqual({
      question: "whats_open",
      project_id: "p-erp",
    });
    expect(
      await screen.findByText("Scoped to ERP-27 · 4 of 11 activities"),
    ).toBeTruthy();
  });

  it("forgets the previous answer when the project changes", async () => {
    stubFetch({
      "POST /companies/o-1/ask": (s) => {
        const body = s.body as { project_id?: string };
        return jsonResponse({
          company_id: "o-1",
          question: "whats_open",
          generated_at: "2026-08-13T09:00:00Z",
          generated_by: "deterministic",
          ...(body.project_id === "p-erp" ? { scope: erpScope } : {}),
          sentences: [
            {
              text: "The ERP cutover is waiting on you.",
              evidence: [{ entity_type: "company", entity_id: "o-1" }],
            },
          ],
        });
      },
    });
    render(
      <AskSection
        companyId="o-1"
        onOpenReceipt={() => {}}
        projects={view.projects}
      />,
    );
    const user = userEvent.setup();
    await user.click(screen.getByRole("combobox", { name: "Project" }));
    await user.click(screen.getByRole("option", { name: /ERP-27/ }));
    await user.click(
      screen.getByRole("button", { name: englishCopy["co.ask.q.whats_open"] }),
    );
    expect(await screen.findByText(/ERP cutover is waiting/)).toBeTruthy();

    await user.click(screen.getByRole("combobox", { name: "Project" }));
    await user.click(screen.getByRole("option", { name: /DC-4/ }));
    // One engagement's text never stands under another's scope line.
    expect(screen.queryByText(/ERP cutover is waiting/)).toBeNull();
    expect(screen.queryByText(/4 of 11 activities/)).toBeNull();
    expect(screen.getByText("Scoped to DC-4")).toBeTruthy();
  });

  it("drops a chosen project the list no longer offers, and defaults to the one left", async () => {
    const seen = stubFetch({
      "POST /companies/o-1/ask": () =>
        jsonResponse({
          company_id: "o-1",
          question: "whats_open",
          generated_at: "2026-08-13T09:00:00Z",
          generated_by: "deterministic",
          sentences: [],
        }),
    });
    const { rerender } = render(
      <AskSection
        companyId="o-1"
        onOpenReceipt={() => {}}
        projects={view.projects}
      />,
    );
    const user = userEvent.setup();
    await user.click(screen.getByRole("combobox", { name: "Project" }));
    await user.click(screen.getByRole("option", { name: /ERP-27/ }));
    expect(screen.getByText("Scoped to ERP-27")).toBeTruthy();

    // The ERP project closes; the page's refetched list no longer carries it.
    rerender(
      <AskSection
        companyId="o-1"
        onOpenReceipt={() => {}}
        projects={[migration]}
      />,
    );
    await waitFor(() =>
      expect(
        screen.getByRole("combobox", { name: "Project" }).textContent,
      ).toContain("DC-4"),
    );
    await user.click(
      screen.getByRole("button", { name: englishCopy["co.ask.q.whats_open"] }),
    );
    await waitFor(() => expect(seen).toHaveLength(1));
    expect(seen[0].body).toEqual({
      question: "whats_open",
      project_id: "p-dc",
    });

    // No project left at all: the hidden id must not keep travelling.
    rerender(
      <AskSection companyId="o-1" onOpenReceipt={() => {}} projects={[]} />,
    );
    await user.click(
      screen.getByRole("button", { name: englishCopy["co.ask.q.whats_open"] }),
    );
    await waitFor(() => expect(seen).toHaveLength(2));
    expect(seen[1].body).toEqual({ question: "whats_open" });
  });

  it("omits the project when none is chosen", async () => {
    const seen = stubFetch({
      "POST /companies/o-1/ask": () =>
        jsonResponse({
          company_id: "o-1",
          question: "whats_open",
          generated_at: "2026-08-13T09:00:00Z",
          generated_by: "deterministic",
          sentences: [],
        }),
    });
    render(
      <AskSection
        companyId="o-1"
        onOpenReceipt={() => {}}
        projects={view.projects}
      />,
    );
    await userEvent.setup().click(
      screen.getByRole("button", {
        name: englishCopy["co.ask.q.whats_open"],
      }),
    );

    await waitFor(() => expect(seen).toHaveLength(1));
    expect(seen[0].body).toEqual({ question: "whats_open" });
    expect(screen.queryByText(/Scoped to/)).toBeNull();
  });
});

describe("the meeting brief, scoped to a project", () => {
  const meetingBrief = (scope?: ProjectScope) => ({
    activity_id: "a-1",
    generated_at: "2026-08-13T09:00:00Z",
    generated_by: "deterministic",
    sections: [],
    ...(scope ? { scope } : {}),
  });

  it("offers the picker for an unattributed meeting and sends the choice", async () => {
    const seen = stubFetch({
      "GET /activities/a-1/meeting-brief": (s) =>
        jsonResponse(
          meetingBrief(
            s.url.includes("project_id=p-erp") ? erpScope : undefined,
          ),
        ),
    });
    render(
      <MeetingBriefDrawer
        activityId="a-1"
        open
        onClose={() => {}}
        projects={view.projects}
      />,
    );
    await waitFor(() => expect(seen).toHaveLength(1));
    expect(seen[0].url).toBe("/activities/a-1/meeting-brief");

    const user = userEvent.setup();
    await user.click(await screen.findByRole("combobox", { name: "Project" }));
    await user.click(screen.getByRole("option", { name: /ERP-27/ }));
    await waitFor(() => expect(seen).toHaveLength(2));
    expect(seen[1].url).toBe("/activities/a-1/meeting-brief?project_id=p-erp");
    expect(
      await screen.findByText("Scoped to ERP-27 · 4 of 11 activities"),
    ).toBeTruthy();
  });

  it("shows the line alone for a meeting filed under a project", async () => {
    stubFetch({
      "GET /activities/a-1/meeting-brief": () =>
        jsonResponse(meetingBrief({ ...erpScope, in_scope: 3, total: 9 })),
    });
    render(
      <MeetingBriefDrawer
        activityId="a-1"
        open
        onClose={() => {}}
        projects={view.projects}
      />,
    );
    expect(
      await screen.findByText("Scoped to ERP-27 · 3 of 9 activities"),
    ).toBeTruthy();
    // The meeting's own filing decides; there is nothing to pick.
    expect(screen.queryByRole("combobox", { name: "Project" })).toBeNull();
  });

  it("names the project alone when the server sent no counts", async () => {
    stubFetch({
      "GET /activities/a-1/meeting-brief": () =>
        jsonResponse(
          meetingBrief({ project_id: "p-erp", name: "ERP rollout", key: null }),
        ),
    });
    render(<MeetingBriefDrawer activityId="a-1" open onClose={() => {}} />);
    expect(await screen.findByText("Scoped to ERP rollout")).toBeTruthy();
  });
});

describe("Prepare meeting on the company page", () => {
  it("opens the meeting brief drawer, not the composer", async () => {
    const withMeeting: Company360 = {
      ...view,
      next_meeting: {
        activity_id: "a-1",
        starts_at: "2026-08-20T13:00:00Z",
        occurred_precision: "instant",
        subject: "Renewal review",
        participants: [{ contact_id: "p-1", display_name: "Dana Buyer" }],
      },
    };
    const seen = stubFetch({
      "GET /me": () =>
        jsonResponse(meFixture({ allow: { company: ["read"] } })),
      "GET /companies/o-1": () => jsonResponse(view.company),
      "GET /companies/o-1/360": () => jsonResponse(withMeeting),
      "GET /companies/o-1/finance-summary": () =>
        jsonResponse({ company_id: "o-1", state: "no_connection" }),
      "GET /activities/a-1/meeting-brief": () =>
        jsonResponse({
          activity_id: "a-1",
          generated_at: "2026-08-13T09:00:00Z",
          generated_by: "deterministic",
          sections: [],
        }),
    });
    render(<CompanyScreen id="o-1" />);
    const user = userEvent.setup();
    // The meeting is a find on the Tasks tab; the overview has no such verb.
    await user.click(await screen.findByRole("button", { name: /^Tasks/ }));
    await user.click(
      await screen.findByRole("button", {
        name: englishCopy["today.meeting.prepare"],
      }),
    );

    // The brief is titled with the meeting the account's read names.
    expect(
      await screen.findByRole("dialog", { name: "Renewal review" }),
    ).toBeTruthy();
    await waitFor(() =>
      expect(seen.some((s) => s.url === "/activities/a-1/meeting-brief")).toBe(
        true,
      ),
    );
    expect(screen.queryByRole("heading", { name: /Reply/ })).toBeNull();
  });
});
