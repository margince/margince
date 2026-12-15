import { REPORTING_FIXTURE_ZONE } from "../../testing/reporting.fixtures";
/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, it, vi } from "vitest";
import { pickOption } from "../../design-system/select-testing";
import { en as englishCopy } from "../../i18n/en";
import { CompanyZoneProvider } from "../../lib/companyzone";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { AnalyticsScreen } from "./analytics";
import { ReportingEvidenceDrawer } from "./analytics.drawers";
import { layoutOf } from "./reporting.layout";
import { ReportingOverview } from "./reporting.overview";
import { ReportingReportDetail } from "./reporting.report";
import { SaveReportingDialog } from "./reporting.save";
import {
  reportingStoryEvaluation,
  reportingStoryReport,
  reportingStoryRoutes,
  reportingStoryScope,
} from "./reporting.story-fixtures";

const originalFetch = globalThis.fetch;
afterEach(() => {
  cleanup();
  globalThis.fetch = originalFetch;
  vi.restoreAllMocks();
  window.location.hash = "";
});
it("names a blank report name on the save press and sends nothing", async () => {
  const user = userEvent.setup({ delay: null });
  const write = vi.fn(() => jsonResponse(reportingStoryReport));
  installFetchStub({
    ...reportingStoryRoutes(),
    "POST /analytics/reports": write,
  });
  render(
    <StoryProviders>
      <SaveReportingDialog
        selection={reportingStoryEvaluation.selection}
        onClose={() => {}}
        onSaved={() => {}}
      />
    </StoryProviders>,
  );
  const name = await screen.findByRole("textbox", { name: "Report name" });
  const save = screen.getByRole("button", { name: "Save report" });
  expect(save).toBeEnabled();
  await user.click(save);
  expect(name).toHaveAccessibleDescription("This field is required.");
  expect(write).not.toHaveBeenCalled();
});

it("saves the full selected graph layout and context", async () => {
  const user = userEvent.setup({ delay: null });
  const saved = vi.fn();
  const write = vi.fn(() => jsonResponse(reportingStoryReport));
  installFetchStub({
    ...reportingStoryRoutes(),
    "POST /analytics/reports": write,
  });
  render(
    <StoryProviders>
      <SaveReportingDialog
        selection={reportingStoryEvaluation.selection}
        onClose={() => {}}
        onSaved={saved}
      />
    </StoryProviders>,
  );
  await user.type(
    await screen.findByRole("textbox", { name: "Report name" }),
    "Friday review",
  );
  await user.type(
    screen.getByRole("textbox", { name: "Purpose" }),
    "For the Friday call.",
  );
  expect(
    screen.queryByRole("combobox", { name: "Metrics" }),
  ).not.toBeInTheDocument();
  expect(
    screen.getByRole("button", { name: englishCopy["reporting.customize"] }),
  ).toHaveAttribute("aria-expanded", "false");
  await user.click(screen.getByRole("button", { name: "Save report" }));
  await waitFor(() => expect(saved).toHaveBeenCalledOnce());
  expect(write).toHaveBeenCalledWith(
    expect.objectContaining({
      name: "Friday review",
      description: "For the Friday call.",
      audience: "private",
      selection: {
        ...reportingStoryEvaluation.selection,
        layout: layoutOf(reportingStoryEvaluation.selection),
      },
    }),
    expect.any(URL),
  );
});
it("stores a report once when its form is submitted twice before the answer", async () => {
  const user = userEvent.setup({ delay: null });
  let answer: (response: Response) => void = () => {};
  const write = vi.fn(
    () => new Promise<Response>((resolve) => (answer = resolve)),
  );
  installFetchStub({
    ...reportingStoryRoutes(),
    "POST /analytics/reports": write,
  });
  render(
    <StoryProviders>
      <SaveReportingDialog
        selection={reportingStoryEvaluation.selection}
        onClose={() => {}}
        onSaved={() => {}}
      />
    </StoryProviders>,
  );
  await user.type(
    await screen.findByRole("textbox", { name: "Report name" }),
    "Friday review",
  );
  const form = screen
    .getByRole("textbox", { name: "Report name" })
    .closest("form");
  if (!form) throw new Error("the dialog has no form");
  fireEvent.submit(form);
  fireEvent.submit(form);
  await waitFor(() => expect(write).toHaveBeenCalledOnce());
  answer(jsonResponse(reportingStoryReport));
});
it("draws a saved layout's sections under their titles", async () => {
  const laidOutEvaluation = {
    ...reportingStoryEvaluation,
    selection: {
      ...reportingStoryEvaluation.selection,
      layout: [
        {
          title: "Where deals stand",
          cards: [
            {
              id: "stages",
              kind: "stage_distribution" as const,
              width: "half" as const,
            },
          ],
        },
      ],
    },
  };
  installFetchStub(reportingStoryRoutes(laidOutEvaluation, true));
  render(
    <StoryProviders>
      <ReportingReportDetail reportId="report" />
    </StoryProviders>,
  );
  expect(
    await screen.findByRole("heading", { name: "Where deals stand" }),
  ).toBeInTheDocument();
  expect(
    screen.queryByRole("heading", {
      name: englishCopy["reporting.bookings_trend"],
    }),
  ).not.toBeInTheDocument();
});
it("previews one chart before it is added, saving nothing", async () => {
  const user = userEvent.setup({ delay: null });
  const write = vi.fn(() => jsonResponse(reportingStoryReport));
  installFetchStub({
    ...reportingStoryRoutes(),
    "PATCH /analytics/reports/report": write,
  });
  const fetch = vi.spyOn(globalThis, "fetch");
  render(
    <StoryProviders>
      <SaveReportingDialog
        selection={reportingStoryReport.selection}
        report={reportingStoryReport}
        onClose={() => {}}
        onSaved={() => {}}
      />
    </StoryProviders>,
  );
  await user.click(
    screen.getByText(englishCopy["reporting.blocks"], {
      selector: ".disclosure-label",
    }),
  );
  await user.click(
    await screen.findByRole("button", { name: "Remove Time in current stage" }),
  );
  await pickOption(
    user,
    screen.getByRole("combobox", {
      name: englishCopy["reporting.chooseChart"],
    }),
    "Time in current stage",
  );
  await user.click(screen.getByRole("button", { name: "Preview" }));
  await waitFor(() =>
    expect(
      fetch.mock.calls.some(([input]) => {
        const url = input instanceof Request ? input.url : String(input);
        return (
          url.includes("/analytics/evaluate") &&
          url.includes("blocks=stage_age")
        );
      }),
    ).toBe(true),
  );
  expect(write).not.toHaveBeenCalled();
});
it("previews the report as a role for a seat that may read roles", async () => {
  const user = userEvent.setup({ delay: null });
  const routes = reportingStoryRoutes(reportingStoryEvaluation, true);
  routes["GET /me"] = meRoute(
    {
      report_definition: ["read", "update"],
      deal: ["read"],
      pipeline: ["read"],
      role_admin: ["read"],
    },
    { roles: ["admin"], seat: "full" },
  );
  routes["GET /roles"] = () =>
    jsonResponse({ roles: [{ key: "rep", name: "Rep" }] });
  const preview = vi.fn(() => jsonResponse(reportingStoryEvaluation));
  routes["GET /analytics/reports/report/reader-preview"] = preview;
  installFetchStub(routes);
  render(
    <StoryProviders>
      <ReportingReportDetail reportId="report" />
    </StoryProviders>,
  );
  await pickOption(
    user,
    await screen.findByRole("combobox", { name: "Preview as" }),
    "Rep",
  );
  expect(
    await screen.findByText(/Preview as Rep: what a seat with this role/),
  ).toBeInTheDocument();
  expect(preview).toHaveBeenCalled();
  expect(
    screen.queryByRole("button", { name: /Export CSV/ }),
  ).not.toBeInTheDocument();
  await user.click(screen.getByRole("button", { name: "End preview" }));
  expect(
    await screen.findByRole("button", { name: /Export CSV/ }),
  ).toBeInTheDocument();
  expect(screen.queryByText(/Preview as Rep/)).not.toBeInTheDocument();
});
it("offers no role preview to a seat that may not read roles", async () => {
  installFetchStub(reportingStoryRoutes(reportingStoryEvaluation, true));
  render(
    <StoryProviders>
      <ReportingReportDetail reportId="report" />
    </StoryProviders>,
  );
  await screen.findByRole("heading", { name: "DACH operating review" });
  expect(
    screen.queryByRole("combobox", { name: "Preview as" }),
  ).not.toBeInTheDocument();
});
it("shows the report's purpose under its name", async () => {
  const routes = reportingStoryRoutes(reportingStoryEvaluation, true);
  routes["GET /analytics/reports/report"] = () =>
    jsonResponse({
      ...reportingStoryReport,
      description: "What the board reads on Mondays.",
    });
  installFetchStub(routes);
  render(
    <StoryProviders>
      <ReportingReportDetail reportId="report" />
    </StoryProviders>,
  );
  await screen.findByRole("heading", { name: "DACH operating review" });
  expect(
    screen.getByText("What the board reads on Mondays."),
  ).toBeInTheDocument();
});
it("opens keyboard-selected evidence with its receipt and restores focus", async () => {
  const user = userEvent.setup({ delay: null });
  installFetchStub(reportingStoryRoutes());
  const fetch = vi.spyOn(globalThis, "fetch");
  const { container } = render(
    <StoryProviders>
      <ReportingOverview view="sales" scope={reportingStoryScope} />
    </StoryProviders>,
  );
  await screen.findByRole("heading", {
    name: englishCopy["reporting.bookings_trend"],
  });
  // The chart body is lazy, so it can draw after the heading.
  const point = await waitFor(() => {
    const found = container.querySelector<HTMLButtonElement>(
      ".report-chart-point",
    );
    if (!found) throw new Error("No chart observation");
    return found;
  });
  point.focus();
  await user.keyboard("{Enter}");
  const drawer = await screen.findByRole("dialog");
  expect(await within(drawer).findByText("Northstar rollout")).toBeVisible();
  const request = fetch.mock.calls
    .map(([input]) => (input instanceof Request ? input.url : String(input)))
    .find((url) => url.includes("/analytics/evidence?"));
  expect(request).toContain("evaluation_key=fixture-evaluation");
  expect(request).toContain("framework_revision=1");
  await user.keyboard("{Escape}");
  await waitFor(() =>
    expect(screen.queryByRole("dialog")).not.toBeInTheDocument(),
  );
  expect(point).toHaveFocus();
});
it("uses local inclusive custom dates without querying an incomplete range", async () => {
  const user = userEvent.setup({ delay: null });
  installFetchStub(reportingStoryRoutes());
  const fetch = vi.spyOn(globalThis, "fetch");
  render(
    <StoryProviders>
      <CompanyZoneProvider zone={REPORTING_FIXTURE_ZONE}>
        <ReportingOverview view="sales" scope={reportingStoryScope} />
      </CompanyZoneProvider>
    </StoryProviders>,
  );
  await pickOption(
    user,
    await screen.findByRole("combobox", { name: "Date range" }),
    "Custom interval",
  );
  const before = fetch.mock.calls.length;
  await user.type(screen.getByLabelText("From"), "28/03/2026");
  await user.tab();
  expect(fetch.mock.calls).toHaveLength(before);
  await user.type(screen.getByLabelText("Through"), "29/03/2026");
  await user.tab();
  await waitFor(() => {
    const requests = fetch.mock.calls.map(
      ([input]) =>
        new URL(
          input instanceof Request ? input.url : String(input),
          window.location.origin,
        ),
    );
    const query = requests.find(
      (url) => url.searchParams.get("period") === "custom",
    );
    expect(query?.searchParams.get("start_at")).toBe(
      "2026-03-27T23:00:00.000Z",
    );
    expect(query?.searchParams.get("end_at")).toBe("2026-03-29T22:00:00.000Z");
  });
});
it("does not request editions or schedules without their read grants", async () => {
  const routes = reportingStoryRoutes(reportingStoryEvaluation, true);
  routes["GET /me"] = meRoute(
    { report_definition: ["read"], deal: ["read"], pipeline: ["read"] },
    { roles: ["rep"], seat: "read" },
  );
  installFetchStub(routes);
  const fetch = vi.spyOn(globalThis, "fetch");
  render(
    <StoryProviders>
      <ReportingReportDetail reportId="report" />
    </StoryProviders>,
  );
  await screen.findByRole("heading", { name: "DACH operating review" });
  expect(
    fetch.mock.calls.some(([input]) =>
      /\/(schedules|editions)(\?|$)/.test(
        input instanceof Request ? input.url : String(input),
      ),
    ),
  ).toBe(false);
  expect(
    screen.queryByRole("button", { name: englishCopy["reporting.freeze"] }),
  ).not.toBeInTheDocument();
});
it("carries the date range across tabs and keeps the sales pipeline", async () => {
  const user = userEvent.setup({ delay: null });
  window.location.hash = "#/analytics/performance";
  installFetchStub(reportingStoryRoutes());
  render(
    <StoryProviders>
      <AnalyticsScreen />
    </StoryProviders>,
  );
  const pipeline = await screen.findByRole("combobox", { name: "Pipeline" });
  expect(pipeline).toHaveTextContent("Sales");
  await user.click(
    screen.getByRole("button", { name: englishCopy["reporting.sdr"] }),
  );
  await screen.findByRole("button", {
    name: englishCopy["reporting.sdr"],
    pressed: true,
  });
  expect(
    screen.queryByRole("combobox", { name: "Pipeline" }),
  ).not.toBeInTheDocument();
  await pickOption(
    user,
    screen.getByRole("combobox", { name: "Date range" }),
    "Last completed month",
  );
  await user.click(screen.getByRole("button", { name: "Performance" }));
  expect(
    await screen.findByRole("combobox", { name: "Pipeline" }),
  ).toHaveTextContent("Sales");
  expect(
    screen.getByRole("combobox", { name: "Date range" }),
  ).toHaveTextContent(englishCopy["reporting.last_month"]);
});

it("requires confirmation before archiving and explains the schedule effect", async () => {
  const user = userEvent.setup({ delay: null });
  const archive = vi.fn(() => new Response(null, { status: 204 }));
  installFetchStub({
    ...reportingStoryRoutes(),
    "DELETE /analytics/reports/report": archive,
  });
  render(
    <StoryProviders>
      <ReportingReportDetail reportId="report" />
    </StoryProviders>,
  );
  await user.click(
    await screen.findByRole("button", {
      name: englishCopy["reporting.actions"],
    }),
  );
  await user.click(
    await screen.findByRole("button", {
      name: englishCopy["reporting.archive"],
    }),
  );
  const dialog = await screen.findByRole("dialog");
  expect(
    within(dialog).getByText(englishCopy["reporting.archiveConfirm"]),
  ).toBeVisible();
  expect(archive).not.toHaveBeenCalled();
  await user.click(within(dialog).getByRole("button", { name: "Cancel" }));
  expect(archive).not.toHaveBeenCalled();
  await user.click(
    screen.getByRole("button", { name: englishCopy["reporting.actions"] }),
  );
  await user.click(
    await screen.findByRole("button", {
      name: englishCopy["reporting.archive"],
    }),
  );
  await user.click(
    within(await screen.findByRole("dialog")).getByRole("button", {
      name: englishCopy["reporting.archive"],
    }),
  );
  await waitFor(() => expect(archive).toHaveBeenCalledOnce());
});

it("restores the selected period and close window after reopening performance", async () => {
  const user = userEvent.setup({ delay: null });
  installFetchStub(reportingStoryRoutes());
  const first = render(
    <StoryProviders>
      <ReportingOverview view="sales" scope={reportingStoryScope} />
    </StoryProviders>,
  );
  await pickOption(
    user,
    await screen.findByRole("combobox", { name: "Date range" }),
    "Last completed month",
  );
  await pickOption(
    user,
    screen.getByRole("combobox", {
      name: englishCopy["reporting.closeWindow"],
    }),
    "Fiscal quarter",
  );
  first.unmount();
  render(
    <StoryProviders>
      <ReportingOverview view="sales" scope={reportingStoryScope} />
    </StoryProviders>,
  );
  expect(
    await screen.findByRole("combobox", { name: "Date range" }),
  ).toHaveTextContent(englishCopy["reporting.last_month"]);
  expect(
    screen.getByRole("combobox", {
      name: englishCopy["reporting.closeWindow"],
    }),
  ).toHaveTextContent(englishCopy["reporting.fiscal_quarter"]);
});

it("derives the target period from the business period despite an old bookmark", async () => {
  window.location.hash =
    "#/analytics/performance?period=this_quarter&target=month";
  installFetchStub(reportingStoryRoutes());
  const fetch = vi.spyOn(globalThis, "fetch");
  render(
    <StoryProviders>
      <ReportingOverview view="sales" scope={reportingStoryScope} />
    </StoryProviders>,
  );
  await screen.findByRole("heading", {
    name: englishCopy["reporting.bookings_trend"],
  });
  const requests = fetch.mock.calls.flatMap(([input]) =>
    input instanceof Request && input.url.includes("/analytics/evaluate?")
      ? [new URL(input.url)]
      : [],
  );
  expect(requests.length).toBeGreaterThan(0);
  expect(requests.at(-1)?.searchParams.get("target_basis")).toBe(
    "fiscal_quarter",
  );
});

it("labels a frozen pipeline drill-down with its historical state date", async () => {
  installFetchStub(reportingStoryRoutes());
  const evaluation = {
    ...reportingStoryEvaluation,
    context: {
      ...reportingStoryEvaluation.context,
      state_at: "2025-01-10T12:00:00Z",
    },
  };
  render(
    <StoryProviders>
      <ReportingEvidenceDrawer
        evaluation={evaluation}
        reference={{ metric: "open_pipeline", context_id: "state" }}
        editionId="old-snapshot"
        onClose={() => {}}
      />
    </StoryProviders>,
  );
  // The drawer is lazy, so it may still be loading when no earlier case drew it.
  await waitFor(() =>
    expect(screen.getByText("10/01/2025, 13:00")).toBeVisible(),
  );
  expect(
    screen.queryByText(englishCopy["reporting.currentPipeline"]),
  ).not.toBeInTheDocument();
});
