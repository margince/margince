/** @vitest-environment happy-dom */
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, render, screen } from "@testing-library/react";
import type { ReactNode } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { Project } from "../../components/projectform";
import { UTC_ZONE } from "../../format/timezone";
import { LocaleProvider } from "../../i18n";
import { en } from "../../i18n/en";
import { CompanyZoneProvider } from "../../lib/companyzone";
import { project, project360 } from "../../testing/projects.fixtures";
import { pretendReaderZone } from "../../testing/readerzone.testkit";
import { ProjectDetails, ProjectSubtitle } from "./projectdetails";

// The screen reads the browser's zone here, so the suite names it.
beforeEach(() => pretendReaderZone(UTC_ZONE));

// The project's details column and the head's lines: the key facts, the
// team, More details, and the account and day line under the name.

// The owner and the company each resolve through their own read. Every route
// answers the same empty page.
beforeEach(() => {
  vi.stubGlobal("fetch", () =>
    Promise.resolve(
      new Response(JSON.stringify({ data: [] }), {
        status: 200,
        headers: { "Content-Type": "application/json" },
      }),
    ),
  );
});

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

function show(node: ReactNode, zone = UTC_ZONE) {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  return render(
    <QueryClientProvider client={client}>
      <LocaleProvider initial="en">
        <CompanyZoneProvider zone={zone}>{node}</CompanyZoneProvider>
      </LocaleProvider>
    </QueryClientProvider>,
  );
}

function details(overrides: Partial<Project>) {
  return show(
    <ProjectDetails
      view={project360({
        as_of: "2026-09-17T09:00:00Z",
        project: project(overrides),
      })}
    />,
  );
}

describe("the dates", () => {
  it("reads the target end as how far off, then the day", () => {
    details({ target_end_date: "2026-09-20" });
    expect(screen.getByText(en["project.targetEnd"])).toBeTruthy();
    expect(screen.getByText(/^in 3 days · 20 Sept/)).toBeTruthy();
  });

  it("counts a start further back in months", () => {
    details({ started_at: "2026-03-01" });
    expect(screen.getByText(en["project.started"])).toBeTruthy();
    expect(screen.getByText(/^7 months ago · 1 Mar/)).toBeTruthy();
  });

  it("draws no row for a date nobody set", () => {
    details({ target_end_date: null });
    expect(screen.queryByText(en["project.targetEnd"])).toBeNull();
  });
});

describe("the details tiers", () => {
  it("lists the dates and the owner, and leaves the phase to the head", () => {
    details({ started_at: "2026-03-01" });
    for (const key of [
      "record.details.about",
      "record.details.team",
      "project.started",
      "project.owner",
    ] as const) {
      expect(screen.getByText(en[key]), key).toBeTruthy();
    }
    expect(screen.queryByText(en["project.phaseLabel"])).toBeNull();
  });

  it("draws no owner row for an unowned project", () => {
    details({ owner_id: null });
    expect(screen.queryByText(en["project.owner"])).toBeNull();
    expect(screen.queryByText(en["list.unowned"])).toBeNull();
  });

  it("shows a written description across the column, and none unwritten", () => {
    const written = "Roll out the CRM.\nThen train the team.";
    const { unmount } = details({ description: written });
    const row = screen.getByText(en["project.description"]).closest("div");
    expect(row?.classList.contains("factlist-row-block")).toBe(true);
    expect(row?.querySelector("dd")?.textContent).toBe(written);
    unmount();

    details({ description: null });
    expect(screen.queryByText(en["project.description"])).toBeNull();
  });

  it("names why a closed project closed", () => {
    details({ phase: "closed", closed_reason: "Handed over" });
    expect(screen.getByText(en["project.aside.closedReason"])).toBeTruthy();
    expect(screen.getByText("Handed over")).toBeTruthy();
  });

  it("keeps who entered the project and when under More details", () => {
    details({});
    expect(screen.getByText(en["record.details.more"])).toBeTruthy();
    expect(screen.getByText(en["trust.addedBy"])).toBeTruthy();
    expect(screen.getByText(en["list.created"])).toBeTruthy();
  });
});

describe("the head's lines", () => {
  it("says how far the work has run once both dates are set", () => {
    show(
      <ProjectSubtitle
        view={project360({
          as_of: "2026-08-13T10:00:00Z",
          project: project({
            started_at: "2026-03-01",
            target_end_date: "2026-11-30",
          }),
        })}
      />,
      UTC_ZONE,
    );
    expect(screen.getByText("Day 166 of 275")).toBeTruthy();
  });

  it("draws no day line without dates", () => {
    show(<ProjectSubtitle view={project360()} />);
    expect(screen.queryByText(/^Day /)).toBeNull();
  });

  it("names the account the grant withholds rather than dropping it", () => {
    show(
      <ProjectSubtitle
        view={project360({
          sections_omitted: ["company"],
          company: undefined,
          project: project({ company_id: "o-1" }),
        })}
      />,
    );
    expect(screen.getByTestId("project-company-withheld")).toBeTruthy();
  });

  it("says a project with no customer company has none, not that it is hidden", () => {
    show(
      <ProjectSubtitle
        view={project360({
          company: undefined,
          sections_omitted: [],
          project: project({ company_id: undefined }),
        })}
      />,
    );
    expect(screen.getByTestId("project-company-none").textContent).toBe(
      en["project.noCustomer"],
    );
    expect(screen.queryByTestId("project-company-withheld")).toBeNull();
  });
});
