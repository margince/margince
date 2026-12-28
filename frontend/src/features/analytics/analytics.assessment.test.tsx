// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { cleanup, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, it, vi } from "vitest";
import { formatAnalyticsMoney } from "../../format/format";
import { en as englishCopy } from "../../i18n/en";
import {
  installFetchStub,
  jsonResponse,
  StoryProviders,
} from "../../testing/story-utils";
import { AssessmentPanel, type SalesAssessment } from "./analytics.assessment";
import { useReportingEvaluation } from "./reporting.queries";
import {
  reportingStoryEvaluation,
  reportingStoryRoutes,
} from "./reporting.story-fixtures";

const originalFetch = globalThis.fetch;
afterEach(() => {
  cleanup();
  globalThis.fetch = originalFetch;
  vi.restoreAllMocks();
});
const sentence = {
  text: "The open pipeline is a starting point for the review, while commitments identify the deals owners expect to close.",
  kind: "observation",
  cells: ["metric:open_pipeline"],
} as const;
const written: SalesAssessment = {
  evaluation_key: reportingStoryEvaluation.evaluation_key,
  generated_at: "2026-11-03T09:00:00Z",
  generated_by: "model",
  sentences: [{ ...sentence, cells: [...sentence.cells] }],
  paragraphs: [
    [{ ...sentence, cells: [...sentence.cells] }],
    [
      {
        text: "Review the relevant opportunities with their owners before changing the forecast.",
        kind: "observation",
        cells: ["metric:open_pipeline"],
      },
    ],
  ],
  cells: [
    { id: "metric:open_pipeline", label: "Open pipeline", value: "370000 EUR" },
  ],
  decisions: 0,
};
const action = {
  id: "metric:open_pipeline",
  label: "Review open pipeline",
  count: 4,
  evidence: { metric: "open_pipeline", context_id: "state" },
} as const;

function renderPanel(
  assessment: SalesAssessment,
  view: "sales" | "prospecting" = "sales",
  supported = true,
  answer?: (body: unknown) => Response,
  locale: "en" | "de" | "vi" = "en",
) {
  const onEvidence = vi.fn();
  const post = vi.fn(answer ?? (() => jsonResponse(assessment)));
  const routes = reportingStoryRoutes();
  installFetchStub({
    ...routes,
    "GET /analytics/metrics": () =>
      jsonResponse({
        metrics: [],
        presets: [],
        ...(supported
          ? { assessment_views: ["sales", "prospecting", "team"] }
          : {}),
      }),
    "POST /analytics/assessment": post,
  });
  render(
    <StoryProviders locale={locale}>
      <AssessmentPanel
        view={view}
        selection={reportingStoryEvaluation.selection}
        evaluation={{ ...reportingStoryEvaluation, overview_actions: [action] }}
        onEvidence={onEvidence}
      />
    </StoryProviders>,
  );
  return { post, onEvidence };
}

it("renders connected paragraphs without observation badges or a second summary", async () => {
  renderPanel(written);
  expect(await screen.findByText(sentence.text)).toBeVisible();
  // The paragraphs after the first fold behind one door.
  await userEvent
    .setup({ delay: null })
    .click(screen.getByText(englishCopy["analytics.outlook.more"]));
  expect(screen.getByText(/^Review the relevant opportunities/)).toBeVisible();
  // The title's spark is the panel's one mark: no chip and no badge in the foot.
  expect(document.querySelectorAll("[data-voice]").length).toBeGreaterThan(1);
  expect(document.querySelector(".badge-ai")).toBeNull();
  expect(screen.queryByText("Observation")).toBeNull();
  expect(screen.queryByText("No supported decision.")).toBeNull();
  expect(screen.queryByRole("region", { name: "Summary" })).toBeNull();
});

it("keeps application actions with no AI interpretation or reassurance", async () => {
  const { post, onEvidence } = renderPanel({
    ...written,
    generated_by: "deterministic",
    sentences: [],
    paragraphs: [],
  });
  await waitFor(() => expect(post).toHaveBeenCalledOnce());
  const user = userEvent.setup();
  await user.click(
    screen.getByRole("button", { name: "Review open pipeline (4)" }),
  );
  expect(onEvidence).toHaveBeenCalledWith(action.evidence);
  expect(
    screen.queryByText(
      /Compiled from CRM records|An AI model would add|No supported decision/,
    ),
  ).toBeNull();
});

it("does not ask a legacy server to write a manager interpretation for prospecting", async () => {
  const { post } = renderPanel(written, "prospecting", false);
  await screen.findByRole("button", { name: "Review open pipeline (4)" });
  await waitFor(() => expect(screen.queryByText(sentence.text)).toBeNull());
  expect(post).not.toHaveBeenCalled();
});

it("renders a legacy sales response without paragraph metadata", async () => {
  renderPanel({ ...written, paragraphs: undefined }, "sales", false);
  expect(await screen.findByText(sentence.text)).toBeVisible();
});

it("does not display prose from a different evaluated receipt", async () => {
  const { post } = renderPanel({
    ...written,
    evaluation_key: "a-different-evaluation",
  });
  await waitFor(() => expect(post).toHaveBeenCalledOnce());
  expect(screen.queryByText(sentence.text)).toBeNull();
  expect(
    screen.getByRole("button", { name: "Review open pipeline (4)" }),
  ).toBeVisible();
});

it("retries only a precise unsupported-field refusal with the legacy sales body", async () => {
  const calls: unknown[] = [];
  renderPanel(written, "sales", true, (body) => {
    calls.push(body);
    return calls.length === 1
      ? jsonResponse(
          {
            status: 422,
            code: "validation_error",
            details: {
              errors: [
                {
                  field: "body",
                  code: "unknown_field",
                  message: 'unknown field "receipt"',
                },
              ],
            },
          },
          422,
        )
      : jsonResponse({ ...written, paragraphs: undefined });
  });
  expect(await screen.findByText(sentence.text)).toBeVisible();
  expect(calls).toHaveLength(2);
  expect(calls[0]).toHaveProperty(
    "receipt.key",
    reportingStoryEvaluation.evaluation_key,
  );
  expect(calls[1]).not.toHaveProperty("receipt");
  expect(calls[1]).not.toHaveProperty("view");
});

it.each([403, 503])(
  "does not treat a %s failure as legacy support",
  async (status) => {
    const { post } = renderPanel(written, "sales", true, () =>
      jsonResponse(
        {
          status,
          code: status === 403 ? "permission_denied" : "service_unavailable",
        },
        status,
      ),
    );
    expect(await screen.findByRole("button", { name: "Retry" })).toBeVisible();
    expect(post).toHaveBeenCalledOnce();
    expect(screen.queryByText(sentence.text)).toBeNull();
    expect(
      screen.getByRole("button", { name: "Review open pipeline (4)" }),
    ).toBeVisible();
  },
);

function EvaluatedAssessment() {
  const result = useReportingEvaluation(reportingStoryEvaluation.selection);
  return result.data ? (
    <AssessmentPanel
      selection={result.data.selection}
      evaluation={result.data}
      onEvidence={() => {}}
    />
  ) : null;
}

it("reloads the evaluation after a stale receipt without replaying its old POST", async () => {
  let evaluations = 0;
  const receipts: string[] = [];
  installFetchStub({
    ...reportingStoryRoutes(),
    "GET /analytics/metrics": () =>
      jsonResponse({ metrics: [], presets: [], assessment_views: ["sales"] }),
    "GET /analytics/evaluate": () =>
      jsonResponse({
        ...reportingStoryEvaluation,
        evaluation_key: ++evaluations === 1 ? "first" : "second",
      }),
    "POST /analytics/assessment": (body) => {
      const serialized = JSON.stringify(body);
      receipts.push(serialized);
      return serialized.includes('"first"')
        ? jsonResponse({ status: 409, code: "version_skew" }, 409)
        : jsonResponse({ ...written, evaluation_key: "second" });
    },
  });
  render(
    <StoryProviders>
      <EvaluatedAssessment />
    </StoryProviders>,
  );
  await userEvent
    .setup()
    .click(await screen.findByRole("button", { name: "Retry" }));
  expect(await screen.findByText(sentence.text)).toBeVisible();
  expect(receipts).toHaveLength(2);
  expect(receipts[0]).toContain('"first"');
  expect(receipts[1]).toContain('"second"');
});

it("formats raw legacy quantities in both report prose and supporting records", async () => {
  const line = {
    text: "Open business is 7432189.65 EUR.",
    kind: "observation" as const,
    cells: ["metric:open_pipeline"],
  };
  renderPanel({
    ...written,
    sentences: [line],
    paragraphs: [[line]],
    cells: [
      {
        id: "metric:open_pipeline",
        label: "Open pipeline",
        value: "7432189.65 EUR",
      },
    ],
  });
  expect(
    await screen.findByText("Open business is ≈€7,432,190."),
  ).toBeInTheDocument();
  await userEvent.click(
    screen.getByRole("button", {
      name: englishCopy["analytics.outlook.records"],
    }),
  );
  expect(screen.getAllByText("Open business is ≈€7,432,190.")).toHaveLength(2);
  expect(screen.queryByText(/7432189\.65/)).not.toBeInTheDocument();
});

it("omits legacy checking assurances while keeping measured actions", async () => {
  const line = {
    text: "I checked; no_target is recorded.",
    kind: "observation" as const,
    cells: ["metric:open_pipeline"],
  };
  renderPanel({ ...written, sentences: [line], paragraphs: [[line]] });
  await waitFor(() =>
    expect(
      screen.getByRole("button", { name: "Review open pipeline (4)" }),
    ).toBeVisible(),
  );
  expect(screen.queryByText(/I checked/)).not.toBeInTheDocument();
  await waitFor(() =>
    expect(
      screen.queryByRole("region", {
        name: englishCopy["analytics.outlook.selectedSales"],
      }),
    ).not.toBeInTheDocument(),
  );
});

it.each(["de", "vi"] as const)(
  "writes grouped whole amounts in %s prose and the decision with their sign",
  async (locale) => {
    const line = {
      text: "Pipeline is 12.345 EUR.",
      kind: "observation" as const,
      cells: ["metric:open_pipeline"],
    };
    renderPanel(
      {
        ...written,
        sentences: [line],
        paragraphs: [[line]],
        cells: [
          {
            id: "metric:open_pipeline",
            label: "Open pipeline",
            value: "12345 EUR",
            display: "12.345 EUR",
          },
        ],
        next_decision: {
          deal_id: "00000000-0000-4000-8000-000000000011",
          owner_id: "00000000-0000-4000-8000-000000000012",
          text: "Review the 12.345 EUR pipeline.",
        },
      },
      "sales",
      true,
      undefined,
      locale,
    );
    // The money format spaces its sign with a no-break space.
    const spaced = (text: string) => text.replace(/\s+/g, " ");
    const amount = spaced(formatAnalyticsMoney(1_234_500, "EUR", locale));
    expect(
      await screen.findByText(`Pipeline is ${amount}.`, { normalizer: spaced }),
    ).toBeVisible();
    expect(
      screen.getByText(new RegExp(`Review the ${amount} pipeline`), {
        normalizer: spaced,
      }),
    ).toBeVisible();
    expect(screen.queryByText(/EUR/)).toBeNull();
  },
);
it("omits unsupported compact legacy prose", async () => {
  const line = {
    text: "Pipeline is €420k.",
    kind: "observation" as const,
    cells: ["metric:open_pipeline"],
  };
  renderPanel({ ...written, sentences: [line], paragraphs: [[line]] });
  await waitFor(() =>
    expect(
      screen.getByRole("button", { name: "Review open pipeline (4)" }),
    ).toBeVisible(),
  );
  expect(screen.queryByText(/€420k/)).toBeNull();
});
