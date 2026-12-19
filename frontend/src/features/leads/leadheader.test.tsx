/** @vitest-environment happy-dom */
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import {
  cleanup,
  render as rtlRender,
  screen,
  within,
} from "@testing-library/react";
import type { ReactNode } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { components } from "../../api/schema";
import { LocaleProvider } from "../../i18n";
import { en } from "../../i18n/en";
import { meFixture } from "../../testing/mefixture";
import { RecordShell } from "../../testing/recordshell.testkit";
import { LeadScreen } from "./leads";

// The lead page's head, read the way contactpage.test.tsx reads the contact's.
// One fact per line sits under the name and the pills, then who holds the lead in
// the details card. Kept out of leads.test.tsx, already at its own line ceiling.

beforeEach(() => {
  globalThis.localStorage.setItem("margince.workspaceSlug", "acme");
});

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  globalThis.localStorage.clear();
  window.location.hash = "";
});

const LEAD_GRANTS = {
  lead: ["read", "create", "update", "delete"],
  activity: ["read", "create"],
} as const;

type Lead = components["schemas"]["Lead"];

const lead: Lead = {
  id: "l-1",
  full_name: "Jonas Petersen",
  title: "VP Sales",
  email: "jonas@nordwind.example",
  company_name: "Nordwind Logistik",
  status: "contacted",
  score: 72,
  score_reason: "decision_maker_title",
  captured_by: "human:u-1",
  source: "manual",
  owner_id: "u-9",
  writable: true,
  version: 1,
  created_at: "2026-06-01T08:00:00Z",
  updated_at: "2026-06-20T08:00:00Z",
};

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
      <LocaleProvider initial="en">
        <RecordShell>{ui}</RecordShell>
      </LocaleProvider>
    </QueryClientProvider>,
  );
}

function stubLead(overrides: Partial<Lead> = {}, grants: unknown[] = []) {
  vi.stubGlobal(
    "fetch",
    vi.fn(async (request: Request) => {
      if (request.url.includes("/v1/record-grants")) {
        return jsonResponse({ data: grants, page: { next_cursor: null } });
      }
      if (request.url.endsWith("/v1/me")) {
        return jsonResponse({
          user: { id: "u-9", display_name: "Me" },
          roles: ["rep"],
          teams: [],
          authorization: meFixture({ allow: LEAD_GRANTS }).authorization,
        });
      }
      if (
        request.url.endsWith("/v1/connectors") ||
        new URL(request.url).pathname.endsWith("/activities/latest-inbound")
      ) {
        return jsonResponse({ data: [] });
      }
      return jsonResponse({ ...lead, ...overrides });
    }),
  );
}

// What a sighted reader sees: the text a screen reader alone hears is left out.
function seenText(element: Element | null): string {
  const copy = element?.cloneNode(true);
  if (!(copy instanceof Element)) {
    return "";
  }
  for (const hidden of copy.querySelectorAll(".sr-only")) {
    hidden.remove();
  }
  return copy.textContent ?? "";
}

describe("the lead page's head", () => {
  it("reads the title and the company each on a line of its own", async () => {
    stubLead();
    render(<LeadScreen id="l-1" />);

    await screen.findByRole("heading", { level: 1, name: "Jonas Petersen" });
    const lines = document.querySelectorAll<HTMLElement>(
      ".record-split-lines > span",
    );
    expect(lines).toHaveLength(2);
    expect(lines[0].textContent).toBe("VP Sales");
    expect(within(lines[1]).getByText("Nordwind Logistik")).toBeTruthy();
  });

  it("shows the lead marker, the ladder status and who may open it as pills, and nothing else there", async () => {
    stubLead();
    render(<LeadScreen id="l-1" />);

    await screen.findByRole("button", { name: "Not shared" });
    const row = document.querySelector(".record-split-pills");
    expect(seenText(row)).toBe("LeadContactedNot shared");
    // The status is the chip that opens the ladder, named for what it holds.
    expect(
      screen.getByRole("button", { name: "Lead status: Contacted" }),
    ).toBeTruthy();
    // That this is a lead is a kind, so its pill takes no state colour.
    expect(row?.querySelector(".badge")?.className).not.toMatch(/badge-accent/);
  });

  it("marks a colleague's test beside the ladder chip", async () => {
    stubLead({ colleague_test_at: "2026-06-02T00:00:00Z" });
    render(<LeadScreen id="l-1" />);

    await screen.findByRole("button", { name: "Not shared" });
    const row = document.querySelector(".record-split-pills");
    expect(seenText(row)).toBe(
      `LeadContacted${en["lead.colleagueTest"]}Not shared`,
    );
  });

  it("reads Shared once the lead carries a grant, and opens the share screen", async () => {
    stubLead({}, [{ id: "g-1", subject_type: "user", subject_id: "u-2" }]);
    render(<LeadScreen id="l-1" />);

    const pill = await screen.findByRole("button", { name: "Shared" });
    pill.click();
    expect(window.location.hash).toBe("#/share/lead/l-1");
  });

  it("keeps the owner and its edit in the details card, once", async () => {
    stubLead();
    render(<LeadScreen id="l-1" />);

    await screen.findByRole("heading", { level: 1, name: "Jonas Petersen" });
    const details = document.querySelector(".record-aside") as HTMLElement;
    expect(
      await within(details).findAllByRole("button", {
        name: `Edit ${en["record.details.team"]}`,
      }),
    ).toHaveLength(1);
    // No facts strip is left in the head to hold a second copy.
    expect(
      document.querySelector(".record-split-head .record-facts"),
    ).toBeNull();
  });

  it("names an imported lead's upload as where it came from, never the stamp", async () => {
    stubLead({
      source: "mirror:csv:pipedrive-export:lead:l-7",
    });
    render(<LeadScreen id="l-1" />);

    await screen.findByRole("heading", { level: 1, name: "Jonas Petersen" });
    // The Focus card's source tile names the lead's arrival by its upload.
    expect(
      (await screen.findAllByText("Imported from pipedrive-export")).length,
    ).toBeGreaterThan(0);
    expect(document.body.textContent).not.toMatch(/mirror:/i);
  });

  it("draws a disqualified lead's status as a quiet result", async () => {
    stubLead({
      status: "disqualified",
      archived_at: "2026-07-01T00:00:00Z",
    });
    render(<LeadScreen id="l-1" />);

    const chip = await screen.findByRole("button", {
      name: `${en["lead.ladder"]}: ${en["lead.disqualified"]}`,
    });
    expect(chip.className).toBe("popover-trigger chip chip-dense stage-chip");
  });
});
