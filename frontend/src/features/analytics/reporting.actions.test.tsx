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
import { ToastProvider, ToastRegion } from "../../design-system/toast";
import { en as englishCopy } from "../../i18n/en";
import { downloadBytes } from "../../lib/download";
import { reportingStoryReport } from "../../testing/reporting.fixtures";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { ReportingDefinitions } from "./reporting.definitions";
import { ReportingExportButton } from "./reporting.export";
import { ReportingOverview } from "./reporting.overview";
import { ReportingReportDetail } from "./reporting.report";
import {
  reportingEditions,
  reportingSchedule,
  reportingTargets,
} from "./reporting.scenarios";
import {
  reportingStoryCatalog,
  reportingStoryEvaluation,
  reportingStoryFramework,
  reportingStoryRoutes,
  reportingStoryScope,
} from "./reporting.story-fixtures";
import { ReportingTargets } from "./reporting.targets";

vi.mock("../../lib/download", async (importOriginal) => ({
  ...(await importOriginal<typeof import("../../lib/download")>()),
  downloadBytes: vi.fn(),
}));
const originalFetch = globalThis.fetch;
afterEach(() => {
  cleanup();
  globalThis.fetch = originalFetch;
  vi.restoreAllMocks();
  vi.clearAllMocks();
  window.location.hash = "";
});

it("sends independent pipeline, target-period and expected-close filters and opens saving", async () => {
  const user = userEvent.setup({ delay: null });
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
  await pickOption(
    user,
    screen.getByRole("combobox", { name: "Pipeline" }),
    "All pipelines",
  );
  await pickOption(
    user,
    screen.getByRole("combobox", { name: "Date range" }),
    "This fiscal quarter",
  );
  await pickOption(
    user,
    screen.getByRole("combobox", {
      name: englishCopy["reporting.closeWindow"],
    }),
    "All open deals",
  );
  await waitFor(() =>
    expect(
      fetch.mock.calls.some(([input]) => {
        if (!(input instanceof Request)) return false;
        const url = new URL(input.url);
        return (
          url.pathname.endsWith("/evaluate") &&
          url.searchParams.get("target_basis") === "fiscal_quarter" &&
          url.searchParams.get("close_window") === "all_open" &&
          !url.searchParams.has("pipeline_id")
        );
      }),
    ).toBe(true),
  );
  await user.click(screen.getByRole("button", { name: "Save report" }));
  expect(
    await screen.findByRole("dialog", { name: "Save report" }),
  ).toBeVisible();
  await user.click(
    within(screen.getByRole("dialog")).getByRole("button", { name: "Cancel" }),
  );
  expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
});

it("captures the saved revision with an idempotency key and exposes report editing and schedules", async () => {
  const user = userEvent.setup({ delay: null });
  const freeze = vi.fn(() =>
    jsonResponse({ id: "run", status: "pending" }, 202),
  );
  installFetchStub({
    ...reportingStoryRoutes(),
    "POST /analytics/reports/report/editions": freeze,
    "GET /analytics/reports/report/schedules": () =>
      jsonResponse({ data: [reportingSchedule] }),
    "GET /analytics/reports/report/editions": () =>
      jsonResponse({ data: reportingEditions }),
  });
  const fetch = vi.spyOn(globalThis, "fetch");
  window.location.hash = "#/analytics/reports/report/edition-2";
  render(
    <StoryProviders>
      <ReportingReportDetail reportId="report" />
    </StoryProviders>,
  );
  const capture = await screen.findByRole("button", {
    name: englishCopy["reporting.freeze"],
  });
  await waitFor(() => expect(capture).toBeEnabled());
  await user.click(capture);
  await waitFor(() => expect(freeze).toHaveBeenCalledOnce());
  const request = fetch.mock.calls
    .map(([input]) => input)
    .find(
      (input) =>
        input instanceof Request &&
        input.method === "POST" &&
        input.url.endsWith("/editions"),
    );
  expect(
    request instanceof Request && request.headers.get("Idempotency-Key"),
  ).toMatch(/^[\da-f-]{36}$/);
  await user.click(
    await screen.findByRole("button", {
      name: englishCopy["reporting.actions"],
    }),
  );
  await user.click(screen.getByRole("button", { name: "Edit report" }));
  expect(
    await screen.findByRole("dialog", { name: "Edit report" }),
  ).toBeVisible();
  await user.click(
    within(screen.getByRole("dialog")).getByRole("button", { name: "Cancel" }),
  );
  await user.click(screen.getByRole("button", { name: "Schedule" }));
  expect(
    await screen.findByRole("combobox", { name: "Frequency" }),
  ).toHaveTextContent("Weekly");
  await user.click(
    within(screen.getByRole("dialog")).getByRole("button", { name: "Cancel" }),
  );
  await user.click(
    screen.getByRole("button", { name: "Monthly · Revision 3" }),
  );
  expect(
    await screen.findByRole("combobox", { name: "Frequency" }),
  ).toHaveTextContent("Monthly");
  await user.click(
    within(screen.getByRole("dialog")).getByRole("button", { name: "Cancel" }),
  );
  expect(
    screen.getByRole("combobox", { name: englishCopy["reporting.editions"] }),
  ).toHaveTextContent("Live report");
  expect(window.location.hash).toBe("#/analytics/reports/report/edition-2");
});

it("puts the reports list in an archived report's place", async () => {
  const user = userEvent.setup({ delay: null });
  installFetchStub({
    ...reportingStoryRoutes(),
    "DELETE /analytics/reports/report": () =>
      new Response(null, { status: 204 }),
  });
  window.history.replaceState(null, "", "#/analytics/reports/report");
  const entries = window.history.length;
  render(
    <StoryProviders>
      <ToastProvider>
        <ReportingReportDetail reportId="report" />
        <ToastRegion />
      </ToastProvider>
    </StoryProviders>,
  );
  await user.click(
    await screen.findByRole("button", {
      name: englishCopy["reporting.actions"],
    }),
  );
  await user.click(
    screen.getByRole("button", { name: englishCopy["reporting.archive"] }),
  );
  await user.click(
    within(await screen.findByRole("dialog")).getByRole("button", {
      name: englishCopy["reporting.archive"],
    }),
  );
  await waitFor(() => expect(window.location.hash).toBe("#/analytics/reports"));
  expect(window.history.length).toBe(entries);
  expect(
    await screen.findByText(englishCopy["reporting.archiveDone"]),
  ).toBeInTheDocument();
});

it("says an archived report is archived and offers it no new snapshot or schedule", async () => {
  const user = userEvent.setup({ delay: null });
  installFetchStub({
    ...reportingStoryRoutes(),
    "GET /analytics/reports/report": () =>
      jsonResponse({
        ...reportingStoryReport,
        archived_at: "2026-11-02T09:00:00Z",
      }),
  });
  render(
    <StoryProviders>
      <ReportingReportDetail reportId="report" />
    </StoryProviders>,
  );
  expect(await screen.findByText("Archived on 02/11/2026")).toBeInTheDocument();
  expect(
    screen.getByText(englishCopy["reporting.archivedBody"]),
  ).toBeInTheDocument();
  expect(
    screen.queryByRole("button", { name: englishCopy["reporting.freeze"] }),
  ).not.toBeInTheDocument();
  expect(
    screen.queryByRole("button", { name: "Schedule" }),
  ).not.toBeInTheDocument();
  await user.click(
    screen.getByRole("button", { name: englishCopy["reporting.actions"] }),
  );
  expect(
    screen.queryByRole("button", { name: englishCopy["reporting.archive"] }),
  ).not.toBeInTheDocument();
});

it("restores an archived report from its actions menu", async () => {
  const user = userEvent.setup({ delay: null });
  const restore = vi.fn(() => jsonResponse(reportingStoryReport));
  installFetchStub({
    ...reportingStoryRoutes(),
    "GET /analytics/reports/report": () =>
      jsonResponse({
        ...reportingStoryReport,
        archived_at: "2026-11-02T09:00:00Z",
      }),
    "POST /analytics/reports/report/restore": restore,
  });
  render(
    <StoryProviders>
      <ToastProvider>
        <ReportingReportDetail reportId="report" />
        <ToastRegion />
      </ToastProvider>
    </StoryProviders>,
  );
  await user.click(
    await screen.findByRole("button", {
      name: englishCopy["reporting.actions"],
    }),
  );
  await user.click(
    screen.getByRole("button", { name: englishCopy["reporting.restore"] }),
  );
  expect(
    await screen.findByText(englishCopy["reporting.restoreDone"]),
  ).toBeInTheDocument();
  expect(restore).toHaveBeenCalledTimes(1);
});

it("offers no restore to a reader who may edit reports but not archive them", async () => {
  const user = userEvent.setup({ delay: null });
  installFetchStub({
    ...reportingStoryRoutes(),
    "GET /me": meRoute(
      {
        report_definition: ["read", "create", "update"],
        report_edition: ["read", "create"],
        report_schedule: ["read", "create", "update"],
        pipeline: ["read"],
      },
      { seat: "full" },
    ),
    "GET /analytics/reports/report": () =>
      jsonResponse({
        ...reportingStoryReport,
        archived_at: "2026-11-02T09:00:00Z",
      }),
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
  expect(
    await screen.findByRole("button", {
      name: englishCopy["reporting.duplicate"],
    }),
  ).toBeVisible();
  expect(
    screen.queryByRole("button", { name: englishCopy["reporting.restore"] }),
  ).not.toBeInTheDocument();
});

it("creates a fiscal-quarter count target on every pipeline and pages the target list", async () => {
  const user = userEvent.setup({ delay: null });
  const write = vi.fn(() => jsonResponse(reportingTargets[2]));
  installFetchStub({
    ...reportingStoryRoutes(),
    "GET /analytics/targets": () =>
      jsonResponse({ data: reportingTargets, next_cursor: "next-target" }),
    "GET /analytics/metrics": () =>
      jsonResponse({
        metrics: reportingStoryCatalog.metrics,
        presets: reportingStoryCatalog.presets,
      }),
    "POST /analytics/targets": write,
  });
  const fetch = vi.spyOn(globalThis, "fetch");
  render(
    <StoryProviders>
      <ReportingTargets />
    </StoryProviders>,
  );
  await user.click(await screen.findByRole("button", { name: "Next page" }));
  await waitFor(() =>
    expect(
      fetch.mock.calls.some(
        ([input]) =>
          input instanceof Request && input.url.includes("cursor=next-target"),
      ),
    ).toBe(true),
  );
  await user.click(screen.getByRole("button", { name: "Set target" }));
  const dialog = within(await screen.findByRole("dialog"));
  await pickOption(
    user,
    await dialog.findByRole("combobox", { name: "Metric" }),
    "Meetings held",
  );
  // A count of meetings takes no pipeline filter, so none is offered.
  expect(dialog.queryByRole("combobox", { name: "Pipeline" })).toBeNull();
  await pickOption(
    user,
    dialog.getByRole("combobox", {
      name: englishCopy["reporting.targetBasis"],
    }),
    "Fiscal quarter",
  );
  fireEvent.change(dialog.getByLabelText(/Year/), {
    target: { value: "2026" },
  });
  await pickOption(
    user,
    dialog.getByRole("combobox", { name: /Month starting/ }),
    "October",
  );
  fireEvent.change(dialog.getByRole("textbox", { name: /^Target/ }), {
    target: { value: "120" },
  });
  await user.type(dialog.getByLabelText(/Reason/), "Quarter commitment");
  await user.click(dialog.getByRole("button", { name: "Set target" }));
  await waitFor(() =>
    expect(write).toHaveBeenCalledWith(
      expect.objectContaining({
        metric: "meetings_held",
        value: 120,
        period_kind: "fiscal_quarter",
      }),
      expect.any(URL),
    ),
  );
  expect(write).not.toHaveBeenCalledWith(
    expect.objectContaining({ pipeline_id: expect.anything() }),
    expect.any(URL),
  );
});

it("removes a capture context without leaving an enabled phantom capture", async () => {
  const user = userEvent.setup({ delay: null });
  const publish = vi.fn(() => jsonResponse(reportingStoryFramework));
  installFetchStub({
    ...reportingStoryRoutes(),
    "PUT /analytics/framework": publish,
  });
  render(
    <StoryProviders>
      <ReportingDefinitions />
    </StoryProviders>,
  );
  await user.click(
    await screen.findByRole("button", {
      name: englishCopy["reporting.framework"],
    }),
  );
  await waitFor(() =>
    expect(screen.getByRole("button", { name: "Add capture" })).toBeEnabled(),
  );
  await user.click(screen.getByRole("button", { name: "Add capture" }));
  await user.click(
    screen.getByRole("button", {
      name: englishCopy["reporting.removeCapture"],
    }),
  );
  expect(
    screen.queryByRole("button", {
      name: englishCopy["reporting.removeCapture"],
    }),
  ).not.toBeInTheDocument();
  await user.type(screen.getByLabelText(/Reason/), "Stop unnecessary capture");
  await user.click(
    screen.getByRole("button", { name: englishCopy["reporting.publish"] }),
  );
  await waitFor(() =>
    expect(publish).toHaveBeenCalledWith(
      expect.objectContaining({ capture_contexts: [] }),
      expect.any(URL),
    ),
  );
});

it.each([undefined, "edition-september"])(
  "downloads the authorized CSV for %s",
  async (editionId) => {
    const user = userEvent.setup({ delay: null });
    const route = editionId
      ? `GET /analytics/editions/${editionId}/export.csv`
      : "GET /analytics/evaluate.csv";
    installFetchStub({
      ...reportingStoryRoutes(),
      [route]: () =>
        new Response("metric,value\nbookings_won,21600000", {
          headers: {
            "Content-Type": "text/csv",
            "Content-Disposition":
              'attachment; filename="reporting-team-this-quarter-2026-11-18.csv"',
          },
        }),
    });
    render(
      <StoryProviders>
        <ReportingExportButton
          evaluation={reportingStoryEvaluation}
          editionId={editionId}
        />
      </StoryProviders>,
    );
    await user.click(screen.getByRole("button", { name: "Export CSV" }));
    await waitFor(() =>
      expect(downloadBytes).toHaveBeenCalledWith(
        expect.any(Blob),
        "reporting-team-this-quarter-2026-11-18.csv",
        "text/csv",
      ),
    );
  },
);
