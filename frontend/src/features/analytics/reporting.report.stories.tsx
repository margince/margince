import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, screen, userEvent, waitFor, within } from "storybook/test";
import { en as englishCopy } from "../../i18n/en";
import {
  installFetchStub,
  jsonResponse,
  StoryProviders,
} from "../../testing/story-utils";
import { ReportingReportDetail } from "./reporting.report";
import {
  reportingEditions,
  reportingExecutions,
  reportingSchedule,
} from "./reporting.scenarios";
import {
  reportingStoryReport,
  reportingStoryRoutes,
} from "./reporting.story-fixtures";

const meta: Meta = { title: "Records/Reports/Analytics/Saved report detail" };
export default meta;
type Story = StoryObj;
export const Default: Story = {
  render: () => {
    installFetchStub(reportingStoryRoutes());
    return (
      <StoryProviders>
        <ReportingReportDetail reportId="report" />
      </StoryProviders>
    );
  },
};

// A name with no space in it wraps beside the actions.
export const LongName: Story = {
  render: () => {
    installFetchStub({
      ...reportingStoryRoutes(),
      "GET /analytics/reports/report": () =>
        jsonResponse({
          ...reportingStoryReport,
          name: "Quarterly-pipeline-review-".repeat(5),
        }),
    });
    return (
      <StoryProviders>
        <ReportingReportDetail reportId="report" />
      </StoryProviders>
    );
  },
};

// An archived report opened by its address: a notice in place of the verbs
// that would give it new snapshots or schedules.
export const Archived: Story = {
  render: () => {
    installFetchStub({
      ...reportingStoryRoutes(),
      "GET /analytics/reports/report": () =>
        jsonResponse({
          ...reportingStoryReport,
          archived_at: "2026-11-02T09:00:00Z",
        }),
    });
    return (
      <StoryProviders>
        <ReportingReportDetail reportId="report" />
      </StoryProviders>
    );
  },
};

export const FrozenHistory: Story = {
  render: () => {
    installFetchStub({
      ...reportingStoryRoutes(),
      "GET /analytics/reports/report/editions": () =>
        jsonResponse({ data: reportingEditions }),
      "GET /analytics/editions/edition-september": () =>
        jsonResponse(reportingEditions[0]),
    });
    return (
      <StoryProviders>
        <ReportingReportDetail
          reportId="report"
          editionId="edition-september"
        />
      </StoryProviders>
    );
  },
};
export const Expired: Story = {
  render: () => {
    const expired = {
      ...reportingEditions[0],
      expired: true,
      redacted: true,
      withheld: true,
      evaluation: {
        ...reportingEditions[0]?.evaluation,
        charts: [],
        metrics: [],
      },
    };
    installFetchStub({
      ...reportingStoryRoutes(),
      "GET /analytics/editions/edition-september": () => jsonResponse(expired),
    });
    return (
      <StoryProviders>
        <ReportingReportDetail
          reportId="report"
          editionId="edition-september"
        />
      </StoryProviders>
    );
  },
};

export const CapturingAndFailures: Story = {
  render: () => {
    installFetchStub({
      ...reportingStoryRoutes(),
      "GET /analytics/reports/report/schedules": () =>
        jsonResponse({ data: [reportingSchedule] }),
      "GET /analytics/reports/report/executions": () =>
        jsonResponse({
          data: [
            {
              ...reportingExecutions[0],
              id: "queued",
              status: "pending",
              edition_id: undefined,
            },
            ...reportingExecutions,
          ],
        }),
    });
    return (
      <StoryProviders>
        <ReportingReportDetail reportId="report" />
      </StoryProviders>
    );
  },
};

// A failed history read opens the section once, and the reader may close it.
export const HistoryReadFailed: Story = {
  render: () => {
    installFetchStub({
      ...reportingStoryRoutes(),
      "GET /analytics/reports/report/editions": () =>
        jsonResponse({ title: "Server error", status: 500 }, 500),
    });
    return (
      <StoryProviders>
        <ReportingReportDetail reportId="report" />
      </StoryProviders>
    );
  },
  play: async ({ canvasElement }) => {
    // state: the history opens by itself once its read has failed
    const name = await within(canvasElement).findByText(
      englishCopy["reporting.history"],
    );
    const summary = name.closest("summary");
    if (summary === null) throw new Error("the history has no summary");
    await waitFor(() =>
      expect(summary).toHaveAttribute("aria-expanded", "true"),
    );
  },
};

export const ArchiveConfirmation: Story = {
  ...Default,
  play: async ({ canvasElement }) => {
    // state: the confirmation opens on a press of Archive in the actions menu
    await userEvent.click(
      await within(canvasElement).findByRole("button", {
        name: englishCopy["reporting.actions"],
      }),
    );
    await userEvent.click(
      await screen.findByRole("button", {
        name: englishCopy["reporting.archive"],
      }),
    );
    await screen.findByRole("dialog");
  },
};
