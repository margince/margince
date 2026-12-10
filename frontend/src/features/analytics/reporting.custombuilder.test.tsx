// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { cleanup, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, it, vi } from "vitest";
import { en as englishCopy } from "../../i18n/en";
import { installFetchStub, StoryProviders } from "../../testing/story-utils";
import {
  CustomReportDrawer,
  heldCustomReport,
} from "./reporting.custombuilder";
import { hasAssessment } from "./reporting.layout";
import {
  reportingStoryEvaluation,
  reportingStoryRoutes,
} from "./reporting.story-fixtures";

const originalFetch = globalThis.fetch;
// The story's signed-in reader, as /me names them.
const VIEWER = "00000000-0000-4000-8000-000000000001";

afterEach(() => {
  cleanup();
  globalThis.fetch = originalFetch;
  vi.restoreAllMocks();
  window.location.hash = "";
});

it("previews only a named report, with the assessment and the question it was given", async () => {
  const user = userEvent.setup({ delay: null });
  installFetchStub(reportingStoryRoutes());
  render(
    <StoryProviders>
      <CustomReportDrawer
        initial={reportingStoryEvaluation.selection}
        onClose={() => {}}
      />
    </StoryProviders>,
  );
  const preview = await screen.findByRole("button", {
    name: englishCopy["reporting.previewReport"],
  });
  // Whether it starts disabled follows the seat and metric reads settling, so
  // only the settled state after the draft is composed is claimed.

  await user.click(screen.getByRole("button", { name: "Use example" }));
  expect(
    screen.getByRole("textbox", {
      name: englishCopy["reporting.whatToUnderstand"],
    }),
  ).toHaveValue(
    "Margince sales in Germany this quarter: bookings, lead conversion and open pipeline by country.",
  );
  await user.click(
    screen.getByRole("checkbox", {
      name: englishCopy["reporting.includeAssessment"],
    }),
  );
  await user.click(
    screen.getByRole("button", {
      name: englishCopy["reporting.addQuestionCard"],
    }),
  );
  await waitFor(() => expect(preview).toBeEnabled());
  const name = screen.getByRole("textbox", { name: "Report name" });
  await user.click(preview);
  expect(screen.getByText("Report name is required.")).toBeTruthy();
  expect(document.activeElement).toBe(name);
  expect(heldCustomReport(VIEWER)).toBeUndefined();
  await user.type(name, "Germany sales review");

  await user.click(preview);
  expect(heldCustomReport("someone-else")).toBeUndefined();
  const held = heldCustomReport(VIEWER);
  expect(held?.name).toBe("Germany sales review");
  expect(held?.selection.layout && hasAssessment(held.selection.layout)).toBe(
    true,
  );
  const cards =
    held?.selection.layout?.flatMap((section) => section.cards) ?? [];
  expect(cards.filter((card) => card.kind === "question")).toHaveLength(1);
  expect(cards.find((card) => card.kind === "question")?.question).toEqual({
    entity: "pipeline-current",
    group_by: ["owner_id"],
    measures: [{ fn: "count" }],
    limit: 50,
  });
  // The blocks the evaluation reads name every chart card and no other.
  expect(held?.selection.blocks).toEqual(
    reportingStoryEvaluation.selection.blocks,
  );
  expect(window.location.hash).toContain("preview");
});

it("cannot preview a report with no card, whatever its name", async () => {
  const user = userEvent.setup({ delay: null });
  installFetchStub(reportingStoryRoutes());
  render(
    <StoryProviders>
      <CustomReportDrawer
        initial={{
          ...reportingStoryEvaluation.selection,
          blocks: [],
          layout: undefined,
        }}
        onClose={() => {}}
      />
    </StoryProviders>,
  );
  await user.type(
    await screen.findByRole("textbox", { name: "Report name" }),
    "Empty",
  );
  expect(
    screen.getByRole("button", {
      name: englishCopy["reporting.previewReport"],
    }),
  ).toBeDisabled();
});
