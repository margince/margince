// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import {
  act,
  render as rtlRender,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import type { ReactNode } from "react";
import { expect, vi } from "vitest";
import type { components } from "../../api/schema";
import { LocaleProvider } from "../../i18n";
import { en as englishCopy } from "../../i18n/en";
import { jsonResponse } from "../../testing/company.fixtures";
import { companyNamesAnswer } from "../../testing/companynames.testkit";
import { type GrantSpec, meFixture } from "../../testing/mefixture";
import { project } from "../../testing/projects.fixtures";
import { ShellWindows } from "../../testing/shellwindows";

export type Deal = components["schemas"]["Deal"];

export function render(ui: ReactNode) {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  const drawn = rtlRender(
    <QueryClientProvider client={client}>
      <LocaleProvider initial="en">
        <ShellWindows>{ui}</ShellWindows>
      </LocaleProvider>
    </QueryClientProvider>,
  );
  return { ...drawn, client };
}

// Absence means something only once the company's project list has answered
// and the page has drawn that answer.
export async function projectsReadSettled(client: QueryClient) {
  await waitFor(() => {
    const status = client
      .getQueryCache()
      .find({ queryKey: ["projects", "open", "o-1"], exact: false })
      ?.state.status;
    expect(status === "success" || status === "error").toBe(true);
  });
  await act(async () => {});
}

/**
 * The create form, scoped to the dialog it is in.
 *
 * The list behind it carries a column picker, and a column's tick is a real
 * labelled control. So "Value" and "via Partner" name a field in the form and
 * a column in that menu. The dialog is the boundary between the record being
 * made and the list it will join.
 */
export function inForm() {
  return within(screen.getByRole("dialog"));
}

/** Searches the create form's company field by `name` and picks the match. */
export async function pickCompany(
  user: ReturnType<typeof userEvent.setup>,
  name: string,
) {
  await user.type(inForm().getByLabelText("Company"), name);
  await user.click(await inForm().findByRole("option", { name }));
}

export const stages = [
  {
    id: "s1",
    pipeline_id: "pl",
    name: "Qualify",
    position: 1,
    semantic: "open" as const,
    win_probability: 20,
  },
  {
    id: "s3",
    pipeline_id: "pl",
    name: "Won",
    position: 3,
    semantic: "won" as const,
    win_probability: 100,
  },
];

export function deal(overrides: Partial<Deal> = {}): Deal {
  return {
    id: "d1",
    name: "Fleet retrofit",
    pipeline_id: "pl",
    stage_id: "s1",
    status: "open",
    company_id: "o-1",
    source: "manual",
    captured_by: "u-me",
    // The caller's own deal: absent means not writable per the contract.
    writable: true,
    version: 7,
    created_at: "2026-06-01T09:00:00Z",
    updated_at: "2026-06-01T09:00:00Z",
    ...overrides,
  };
}

export type Call = {
  method: string;
  url: string;
  body: unknown;
  ifMatch: string | null;
};

/** The deal surfaces' reads, plus a record of every write. */
export function dealBackend(opts: {
  deals?: Deal[];
  projects?: ReturnType<typeof project>[];
  // What an advance answers; null for the default success.
  onAdvance?: () => Response | null;
  companies?: { id: string; display_name: string }[];
  // Companies past the first page: a search by name finds them, a plain list
  // read never does.
  farCompanies?: { id: string; display_name: string }[];
  // Which companies the server would match each project for, by project id.
  // A project is worked by several companies and a row names only its anchor.
  // A fixture that could not say this could not express the case the deal
  // form exists for. That case is the company on a project as a partner.
  projectCompanies?: Record<string, string[]>;
  // What the deal reads back as once a PATCH has landed.
  afterPatch?: (row: Deal) => Deal;
  users?: { id: string; display_name: string; is_agent: boolean }[];
  // The project list's answer when it is not the rows: it fails, or never ends.
  projectsRead?: "fails" | "hangs";
  // The list says it cut the page short.
  projectsHasMore?: boolean;
  // The grants /me carries; the default may create and update deals and projects.
  allow?: GrantSpec;
}): Call[] {
  const writes: Call[] = [];
  let current: Deal = opts.deals?.[0] ?? deal();
  vi.stubGlobal(
    "fetch",
    // biome-ignore lint/complexity/noExcessiveCognitiveComplexity: a stub of every read and write the deal screens make; its branches are the route table
    vi.fn(async (request: Request) => {
      const url = request.url;
      const pathname = new URL(url).pathname;
      const method = request.method;
      if (method !== "GET") {
        // A report is a read that travels as a POST; it is not a write and
        // is not recorded as one.
        if (pathname.endsWith("/reports/deals-by-stage")) {
          return jsonResponse({
            report: "deals-by-stage",
            plan: {},
            columns: [],
            rows: [],
          });
        }
        const text = await request.text();
        writes.push({
          method,
          url,
          body: text ? JSON.parse(text) : null,
          ifMatch: request.headers.get("If-Match"),
        });
        if (method === "POST" && pathname.endsWith("/projects")) {
          return jsonResponse(
            project({ id: "pr-born", name: "Born here" }),
            201,
          );
        }
        if (method === "POST" && pathname.endsWith("/deals")) {
          return jsonResponse(deal({ id: "d-new" }), 201);
        }
        if (method === "POST" && pathname.endsWith("/advance")) {
          const answer = opts.onAdvance?.();
          if (answer) {
            return answer;
          }
        }
        if (method === "PATCH" && opts.afterPatch) {
          current = opts.afterPatch(current);
        }
        return jsonResponse(current);
      }
      if (pathname.startsWith("/v1/channel-links/"))
        return jsonResponse({ state: "off" });
      if (pathname.endsWith("/handoff"))
        return jsonResponse({
          project_id: "pr-1",
          name: "CRM rollout",
          phase: "planning",
          as_of: "2026-06-01T09:00:00Z",
          deals: [],
          stakeholders: [],
          open_commitments: [],
          gaps: [],
          sections_omitted: [],
          owner_name: "Rita Rep",
        });
      if (pathname.endsWith("/commitments"))
        return jsonResponse({ data: [], complete: true, has_more: false });
      const company = companyNamesAnswer(
        url,
        Object.fromEntries(
          (opts.companies ?? [{ id: "o-1", display_name: "Brandt Automotive" }])
            .concat(opts.farCompanies ?? [])
            .map((row) => [row.id, row.display_name]),
        ),
      );
      if (company) return company;
      const asked = new URL(url);
      if (
        pathname === "/v1/records/references" &&
        asked.searchParams.get("kind") === "project"
      ) {
        return jsonResponse({
          data: asked.searchParams.getAll("id").flatMap((id) => {
            const row = (opts.projects ?? []).find(
              (project) => project.id === id,
            );
            return row
              ? [{ id, name: row.name, archived: Boolean(row.archived_at) }]
              : [];
          }),
        });
      }
      if (pathname.endsWith("/me")) {
        return jsonResponse(
          meFixture({
            allow: opts.allow ?? {
              deal: ["read", "create", "update"],
              project: ["read", "create", "update"],
            },
          }),
        );
      }
      if (pathname.endsWith("/users")) {
        return jsonResponse({
          data: opts.users ?? [],
          page: { next_cursor: null, has_more: false },
        });
      }
      if (pathname.endsWith("/pipelines")) {
        return jsonResponse({
          data: [
            { id: "pl", name: "Sales", is_default: true, position: 0, stages },
          ],
          page: { next_cursor: null },
        });
      }
      if (pathname.endsWith("/companies")) {
        const firstPage = opts.companies ?? [
          { id: "o-1", display_name: "Brandt Automotive" },
        ];
        const q = new URL(url).searchParams.get("q");
        return jsonResponse({
          data: q
            ? [...firstPage, ...(opts.farCompanies ?? [])].filter((company) =>
                company.display_name.includes(q),
              )
            : firstPage,
          page: { next_cursor: null },
        });
      }
      if (pathname.endsWith("/companies/o-1")) {
        return jsonResponse({ id: "o-1", display_name: "Brandt Automotive" });
      }
      if (pathname.endsWith("/projects") && opts.projectsRead === "fails") {
        return jsonResponse({ title: "unavailable" }, 500);
      }
      if (pathname.endsWith("/projects") && opts.projectsRead === "hangs") {
        return new Promise<Response>(() => undefined);
      }
      if (pathname.endsWith("/projects")) {
        // The list endpoint answers about one company when asked, which both
        // deal forms now do. It matches any of a project's companies, not just
        // the anchor, so the narrowing cannot be done in the browser. A fixture
        // may name the others through `projectCompanies`, and falls back to the
        // anchor when it does not.
        const asked = new URL(url).searchParams.get("company_id");
        const phase = new URL(url).searchParams.get("phase");
        const rows = (opts.projects ?? []).filter((row) => {
          if (phase && row.phase !== phase) {
            return false;
          }
          if (!asked) {
            return true;
          }
          const on = opts.projectCompanies?.[row.id];
          return on ? on.includes(asked) : row.company_id === asked;
        });
        return jsonResponse({
          data: rows,
          page: {
            next_cursor: null,
            has_more: opts.projectsHasMore ?? false,
          },
        });
      }
      if (/\/projects\/[^/]+$/.test(pathname)) {
        const id = pathname.split("/").pop();
        const found = (opts.projects ?? []).find((row) => row.id === id);
        return found ? jsonResponse(found) : jsonResponse({}, 404);
      }
      if (/\/deals\/[^/]+$/.test(pathname)) {
        return jsonResponse(current);
      }
      if (pathname.endsWith("/deals")) {
        return jsonResponse({
          data: opts.deals ?? [],
          page: { next_cursor: null, has_more: false },
        });
      }
      return jsonResponse({ data: [], page: { next_cursor: null } });
    }),
  );
  return writes;
}

// The delivery offer sits on the Overview the deal opens on, so a check for
// it waits until that tab has drawn its cards.
export async function overviewDrawn() {
  await screen.findByRole("heading", { name: "Offers" });
}

export async function openHistory() {
  await userEvent
    .setup()
    .click(await screen.findByRole("button", { name: /history/i }));
}

export async function confirmDelivery(
  user: ReturnType<typeof userEvent.setup>,
) {
  const dialog = await screen.findByRole("dialog", {
    name: englishCopy["channelHandoff.title"],
  });
  const confirm = within(dialog).getByRole("button", {
    name: englishCopy["deal.startDeliveryTitle"],
  });
  await waitFor(() => expect(confirm.hasAttribute("disabled")).toBe(false));
  await user.click(confirm);
}
