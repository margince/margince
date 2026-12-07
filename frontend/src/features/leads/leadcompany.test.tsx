/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import {
  cleanup,
  fireEvent,
  render as rtlRender,
  screen,
  waitFor,
} from "@testing-library/react";
import type { ReactNode } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { components } from "../../api/schema";
import { companyReferenceQuery } from "../../components/entityref.queries";
import { LocaleProvider } from "../../i18n";
import { en as englishCopy } from "../../i18n/en";
import { companyNamesAnswer } from "../../testing/companynames.testkit";
import { type GrantSpec, meFixture } from "../../testing/mefixture";
import {
  LeadCompany,
  LeadCompanyName,
  useLeadCompanyName,
  useLeadCompanyNameReading,
} from "./leadcompany";

type Lead = components["schemas"]["Lead"];

const lead: Lead = {
  id: "l-1",
  full_name: "Jonas Petersen",
  company_name: "Nordwind Logistik",
  status: "contacted",
  score: 40,
  captured_by: "human:u-1",
  source: "manual",
  writable: true,
  version: 3,
  created_at: "2026-06-01T08:00:00Z",
  updated_at: "2026-06-20T08:00:00Z",
};

const LINK_GRANTS: GrantSpec = {
  lead: ["read", "update"],
  company: ["read"],
};

const match: components["schemas"]["LeadCompanyMatch"] = {
  id: "c-9",
  name: "Nordwind Logistik GmbH",
  matched_by: "name",
};

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

function jsonResponse(body: unknown) {
  return new Response(JSON.stringify(body), {
    status: 200,
    headers: { "Content-Type": "application/json" },
  });
}

// Serves the company the link names, and records every link the component
// posts.
function stubServer() {
  const posted: unknown[] = [];
  vi.stubGlobal(
    "fetch",
    vi.fn(async (request: Request) => {
      const named = companyNamesAnswer(request.url, {
        "c-7": "Nordwind Holding SE",
      });
      if (named) {
        return named;
      }
      posted.push(await request.json());
      return jsonResponse({ ...lead, company_id: match.id });
    }),
  );
  return posted;
}

// The session is seeded before the first render, so a hidden offer is the
// grants' answer and not a session still on its way.
function render(
  ui: ReactNode,
  allow: GrantSpec = LINK_GRANTS,
  seed: (client: QueryClient) => void = () => {},
) {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  client.setQueryData(["me"], meFixture({ allow }));
  seed(client);
  return rtlRender(
    <QueryClientProvider client={client}>
      <LocaleProvider initial="en">{ui}</LocaleProvider>
    </QueryClientProvider>,
  );
}

describe("LeadCompany", () => {
  it("opens the linked company under the company's own name", async () => {
    stubServer();
    render(<LeadCompany lead={{ ...lead, company_id: "c-7" }} />);
    const link = await screen.findByRole("link", {
      name: "Nordwind Holding SE",
    });
    expect(link.getAttribute("href")).toContain("c-7");
    expect(screen.queryByText("Nordwind Logistik")).toBeNull();
  });

  it("offers the matched company and says the contact waits for qualifying", async () => {
    const posted = stubServer();
    render(<LeadCompany lead={{ ...lead, company_match: match }} />);
    expect(screen.getByText("Nordwind Logistik")).toBeTruthy();
    expect(
      screen.queryByText(englishCopy["lead.company.addedOnQualify"]),
    ).toBeNull();
    fireEvent.click(
      screen.getByRole("button", { name: "Link to Nordwind Logistik GmbH" }),
    );
    expect(
      screen.getByText(
        "The company name on this lead then opens Nordwind Logistik GmbH.",
        { exact: false },
      ),
    ).toBeTruthy();
    expect(
      screen.getByText(
        "No contact is created now. When you qualify this lead, it becomes a contact at Nordwind Logistik GmbH.",
      ),
    ).toBeTruthy();
    fireEvent.click(
      screen.getByRole("button", {
        name: englishCopy["lead.company.linkConfirm"],
      }),
    );
    await waitFor(() => expect(posted).toEqual([{ company_id: "c-9" }]));
  });

  it("says the name matched, and what that rule saw", () => {
    stubServer();
    render(<LeadCompany lead={{ ...lead, company_match: match }} />);
    const offer = screen.getByRole("button", {
      name: "Link to Nordwind Logistik GmbH",
    });
    expect(offer).toHaveAccessibleDescription("Same company name");
    fireEvent.click(offer);
    expect(
      screen.getByText(
        "Nordwind Logistik GmbH has the company name on this lead. The company name on this lead then opens Nordwind Logistik GmbH.",
      ),
    ).toBeTruthy();
  });

  it("names a matched company once when it has the typed name", () => {
    stubServer();
    render(
      <LeadCompany
        lead={{
          ...lead,
          company_match: { ...match, name: "Nordwind Logistik" },
        }}
      />,
    );
    const offer = screen.getByRole("button", {
      name: englishCopy["lead.company.linkConfirm"],
    });
    expect(offer).toHaveAccessibleDescription("Same company name");
    expect(screen.getAllByText("Nordwind Logistik")).toHaveLength(1);
  });

  it("offers a company the website domain matched, with no company name typed", () => {
    stubServer();
    render(
      <LeadCompany
        lead={{
          ...lead,
          company_name: null,
          candidate_company_key: "nordwind.example",
          company_match: { ...match, matched_by: "domain" },
        }}
      />,
    );
    const offer = screen.getByRole("button", {
      name: "Link to Nordwind Logistik GmbH",
    });
    expect(offer).toHaveAccessibleDescription("Same website domain");
    fireEvent.click(offer);
    expect(
      screen.getByText(
        "Nordwind Logistik GmbH uses the website domain on this lead. The company name on this lead then opens Nordwind Logistik GmbH.",
      ),
    ).toBeTruthy();
  });

  it("keeps the compact company name free of qualifying guidance", () => {
    stubServer();
    render(<LeadCompany lead={lead} />);
    expect(screen.getByText("Nordwind Logistik")).toBeTruthy();
    expect(screen.queryByRole("link")).toBeNull();
    expect(screen.queryByRole("button")).toBeNull();
    expect(
      screen.queryByText(englishCopy["lead.company.addedOnQualify"]),
    ).toBeNull();
  });

  it("says beside the typed name that qualifying links or creates the company", () => {
    stubServer();
    render(<LeadCompany lead={lead} nameShown />);
    expect(
      screen.getByText(englishCopy["lead.company.addedOnQualify"]),
    ).toBeTruthy();
  });

  it("says nothing about adding a company to a lead that can no longer be qualified", () => {
    stubServer();
    for (const over of [
      { status: "promoted" as const },
      { status: "disqualified" as const },
      { archived_at: "2026-09-01T00:00:00Z" },
      { writable: false },
    ]) {
      cleanup();
      render(<LeadCompany lead={{ ...lead, ...over }} nameShown />);
      expect(
        screen.queryByText(englishCopy["lead.company.addedOnQualify"]),
      ).toBeNull();
    }
  });

  it("says nothing about a missing record once a company matches", () => {
    stubServer();
    render(<LeadCompany lead={{ ...lead, company_match: match }} nameShown />);
    expect(
      screen.queryByText(englishCopy["lead.company.addedOnQualify"]),
    ).toBeNull();
  });

  it("offers no link to a reader who may not change the lead", () => {
    stubServer();
    render(
      <LeadCompany lead={{ ...lead, writable: false, company_match: match }} />,
    );
    expect(screen.queryByRole("button")).toBeNull();
  });

  it("offers no link to a reader without lead update", () => {
    stubServer();
    render(<LeadCompany lead={{ ...lead, company_match: match }} />, {
      ...LINK_GRANTS,
      lead: ["read"],
    });
    expect(screen.queryByRole("button")).toBeNull();
  });
});

describe("LeadCompanyName", () => {
  it("reads a company the reader may not see as if the lead were not linked", async () => {
    stubServer();
    render(<LeadCompanyName lead={{ ...lead, company_id: "c-hidden" }} />);
    expect(await screen.findByText("Nordwind Logistik")).toBeTruthy();
    expect(screen.queryByRole("link")).toBeNull();
  });

  it("reads the typed name for a reader without company read, and asks nothing", () => {
    const fetched = vi.fn(async () => new Response(null, { status: 403 }));
    vi.stubGlobal("fetch", fetched);
    render(<LeadCompanyName lead={{ ...lead, company_id: "c-7" }} />, {
      lead: ["read"],
    });
    expect(screen.getByText("Nordwind Logistik")).toBeTruthy();
    expect(screen.queryByRole("link")).toBeNull();
    expect(fetched).not.toHaveBeenCalled();
  });

  it("names a company the reader may see by its own name", async () => {
    stubServer();
    render(<LeadCompanyName lead={{ ...lead, company_id: "c-7" }} />);
    expect(
      await screen.findByRole("link", { name: "Nordwind Holding SE" }),
    ).toBeTruthy();
    expect(screen.queryByText("Nordwind Logistik")).toBeNull();
  });
});

describe("useLeadCompanyName", () => {
  function Name({ of }: Readonly<{ of: Lead }>) {
    return <output>{useLeadCompanyName(of)}</output>;
  }

  it("names a linked company by its own name, not the typed one", async () => {
    stubServer();
    render(<Name of={{ ...lead, company_id: "c-7" }} />);
    await waitFor(() =>
      expect(screen.getByRole("status").textContent).toBe(
        "Nordwind Holding SE",
      ),
    );
  });

  it("names an unlinked company by the typed name", () => {
    stubServer();
    render(<Name of={lead} />);
    expect(screen.getByRole("status").textContent).toBe("Nordwind Logistik");
  });
});

describe("useLeadCompanyNameReading", () => {
  function Reading({ of }: Readonly<{ of: Lead }>) {
    const { name, settling } = useLeadCompanyNameReading(of);
    return <output>{`${name} ${settling ? "settling" : "settled"}`}</output>;
  }

  it("settles a linked company once its own name arrives", async () => {
    stubServer();
    render(<Reading of={{ ...lead, company_id: "c-7" }} />);
    expect(screen.getByRole("status").textContent).toBe(
      "Nordwind Logistik settling",
    );
    await waitFor(() =>
      expect(screen.getByRole("status").textContent).toBe(
        "Nordwind Holding SE settled",
      ),
    );
  });

  it("keeps settling while a cached no-name is read again", async () => {
    let release: () => void = () => {};
    const held = new Promise<void>((resolve) => {
      release = resolve;
    });
    vi.stubGlobal(
      "fetch",
      vi.fn(async (request: Request) => {
        await held;
        return (
          companyNamesAnswer(request.url, { "c-7": "Nordwind Holding SE" }) ??
          jsonResponse({})
        );
      }),
    );
    // An earlier read answered with no name, long enough ago to be read again.
    render(<Reading of={{ ...lead, company_id: "c-7" }} />, LINK_GRANTS, (c) =>
      c.setQueryData(companyReferenceQuery("c-7").queryKey, null, {
        updatedAt: 0,
      }),
    );
    expect(screen.getByRole("status").textContent).toBe(
      "Nordwind Logistik settling",
    );
    release();
    await waitFor(() =>
      expect(screen.getByRole("status").textContent).toBe(
        "Nordwind Holding SE settled",
      ),
    );
  });

  it("is settled at once for an unlinked company", () => {
    stubServer();
    render(<Reading of={lead} />);
    expect(screen.getByRole("status").textContent).toBe(
      "Nordwind Logistik settled",
    );
  });
});
