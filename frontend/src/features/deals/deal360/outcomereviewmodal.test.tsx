/** @vitest-environment happy-dom */
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, it, vi } from "vitest";
import { LocaleProvider, translate } from "../../../i18n";
import type { ReviewTemplate } from "../outcomereview.queries";
import { OutcomeReviewModal } from "./outcomereviewmodal";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

it("submits each choice intact and retains the opening template and closing", async () => {
  const submitted: unknown[] = [];
  vi.stubGlobal(
    "fetch",
    vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
      const req =
        input instanceof Request ? input : new Request(String(input), init);
      submitted.push(await req.json());
      return new Response(JSON.stringify({ id: "review" }), {
        status: 201,
        headers: { "Content-Type": "application/json" },
      });
    }),
  );
  const template: ReviewTemplate = {
    id: "template",
    key: "win_review",
    label: "Win review",
    outcome: "won",
    version: 2,
    active: true,
    system: true,
    created_at: "2026-09-01T00:00:00Z",
    updated_at: "2026-09-01T00:00:00Z",
    questions: [
      {
        key: "reasons",
        label: "Reasons",
        type: "multiselect",
        required: true,
        options: ["Fit, scope", "Trust"],
      },
    ],
  };
  const qc = new QueryClient({
    defaultOptions: { mutations: { retry: false } },
  });
  const close = vi.fn();
  const view = (current: ReviewTemplate, closing: string) => (
    <QueryClientProvider client={qc}>
      <LocaleProvider>
        <OutcomeReviewModal
          open
          onClose={close}
          dealId="deal"
          closingOccurrenceId={closing}
          template={current}
        />
      </LocaleProvider>
    </QueryClientProvider>
  );
  const rendered = render(view(template, "first-close"));
  const user = userEvent.setup();
  await user.click(screen.getByLabelText("Fit, scope"));
  await user.click(screen.getByLabelText("Trust"));
  rendered.rerender(
    view(
      { ...template, key: "win_review_2", version: 3, questions: [] },
      "later-close",
    ),
  );
  await user.click(screen.getByRole("button", { name: "Save review" }));
  await vi.waitFor(() => expect(submitted).toHaveLength(1));
  expect(submitted[0]).toMatchObject({
    closing_occurrence_id: "first-close",
    template_version: 2,
    template_key: "win_review",
    answers: {},
    choice_answers: { reasons: ["Fit, scope", "Trust"] },
  });
});

it("says each empty required answer is required on Save, and sends nothing", async () => {
  const fetched = vi.fn();
  vi.stubGlobal("fetch", fetched);
  const template: ReviewTemplate = {
    id: "template",
    key: "loss_review",
    label: "Loss review",
    outcome: "lost",
    version: 1,
    active: true,
    system: true,
    created_at: "2026-09-01T00:00:00Z",
    updated_at: "2026-09-01T00:00:00Z",
    questions: [
      { key: "why", label: "Why did it close", type: "text", required: true },
      {
        key: "reasons",
        label: "Reasons",
        type: "multiselect",
        required: true,
        options: ["Price"],
      },
    ],
  };
  render(
    <QueryClientProvider client={new QueryClient()}>
      <LocaleProvider initial="en">
        <OutcomeReviewModal
          open
          onClose={() => {}}
          dealId="deal"
          closingOccurrenceId="close"
          template={template}
        />
      </LocaleProvider>
    </QueryClientProvider>,
  );
  await userEvent.click(screen.getByRole("button", { name: "Save review" }));
  expect(screen.getByText("Why did it close is required.")).toBeTruthy();
  expect(screen.getByText("Reasons is required.")).toBeTruthy();
  expect(document.activeElement).toBe(
    screen.getByRole("textbox", { name: /^Why did it close/ }),
  );
  expect(fetched).not.toHaveBeenCalled();
});

it("asks a built-in question in the reader's language", () => {
  const template: ReviewTemplate = {
    id: "template",
    key: "win_review",
    label: "Win review",
    label_key: "reviewTemplates.builtin.win_review",
    outcome: "won",
    version: 1,
    active: true,
    system: true,
    created_at: "2026-09-01T00:00:00Z",
    updated_at: "2026-09-01T00:00:00Z",
    questions: [
      {
        key: "why_we_won",
        label: "Why did we win?",
        label_key: "reviewTemplates.builtin.question.why_we_won",
        type: "text",
        required: true,
      },
    ],
  };
  render(
    <QueryClientProvider client={new QueryClient()}>
      <LocaleProvider initial="vi">
        <OutcomeReviewModal
          open
          onClose={() => undefined}
          dealId="deal"
          closingOccurrenceId="close"
          template={template}
        />
      </LocaleProvider>
    </QueryClientProvider>,
  );

  const modal = screen.getByRole("dialog", {
    name: translate("vi", "reviewTemplates.builtin.win_review"),
  });
  expect(
    within(modal).getByText(
      translate("vi", "reviewTemplates.builtin.question.why_we_won"),
      { exact: false },
    ),
  ).toBeTruthy();
});

it("leaves a new opening open when the save of an earlier one lands", async () => {
  const landed: (() => void)[] = [];
  vi.stubGlobal(
    "fetch",
    vi.fn(
      () =>
        new Promise<Response>((resolve) => {
          landed.push(() => resolve(Response.json({ id: "r1" })));
        }),
    ),
  );
  const template: ReviewTemplate = {
    id: "template",
    key: "win_review",
    label: "Win review",
    outcome: "won",
    version: 2,
    active: true,
    system: true,
    created_at: "2026-09-01T00:00:00Z",
    updated_at: "2026-09-01T00:00:00Z",
    questions: [],
  };
  const client = new QueryClient();
  const onClose = vi.fn();
  const view = (open: boolean) => (
    <QueryClientProvider client={client}>
      <LocaleProvider>
        <OutcomeReviewModal
          open={open}
          onClose={onClose}
          dealId="deal"
          closingOccurrenceId="closing"
          template={template}
        />
      </LocaleProvider>
    </QueryClientProvider>
  );
  const { rerender } = render(view(true));
  await userEvent
    .setup()
    .click(screen.getByRole("button", { name: "Save review" }));
  await vi.waitFor(() => expect(landed).toHaveLength(1));

  rerender(view(false));
  rerender(view(true));
  landed[0]?.();
  await vi.waitFor(() =>
    expect(client.getMutationCache().getAll()[0]?.state.status).toBe("success"),
  );

  expect(onClose).not.toHaveBeenCalled();
});
