/** @vitest-environment happy-dom */

import "@testing-library/jest-dom/vitest";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { ToastProvider, ToastRegion } from "../../design-system/toast";
import {
  type Locale,
  LocaleProvider,
  translate,
  translatePlural,
} from "../../i18n";
import { en as englishCopy } from "../../i18n/en";
import { approvalHref, LinkedApprovalDrawer } from "./approvaldrawer";

// The drawer a notice or a receipt line opens: the decision the address names.

function approval(status: string) {
  return {
    id: "ap1",
    kind: "close_date_correction",
    status,
    summary: "Confirm the real close date",
    proposed_by: "system:close-date",
    proposed_change: {
      deal_id: "d1",
      expected_close_date: "2026-11-15",
      basis: "Nobody has answered since 5 August.",
    },
    created_at: "2026-08-20T09:00:00Z",
    target_entity_type: "deal",
    target_entity_id: "d1",
  };
}

function mount(locale: Locale = "en") {
  globalThis.location.hash = approvalHref("ap1");
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  render(
    <QueryClientProvider client={client}>
      <LocaleProvider initial={locale}>
        <ToastProvider>
          <LinkedApprovalDrawer />
          <ToastRegion />
        </ToastProvider>
      </LocaleProvider>
    </QueryClientProvider>,
  );
}

function refusedWith(status: number) {
  vi.stubGlobal(
    "fetch",
    vi.fn(
      async () =>
        new Response(
          JSON.stringify({
            type: "about:blank",
            title: status === 404 ? "Not Found" : "Internal Server Error",
            status,
            code: status === 404 ? "not_found" : "internal",
          }),
          {
            status,
            headers: { "Content-Type": "application/problem+json" },
          },
        ),
    ),
  );
  mount();
}

function openAt(
  status: string,
  kind = "close_date_correction",
  locale: Locale = "en",
  assigneeInactive?: boolean,
) {
  vi.stubGlobal(
    "fetch",
    vi.fn(
      async () =>
        new Response(
          JSON.stringify({
            ...approval(status),
            kind,
            assignee_inactive: assigneeInactive,
            ...(kind === "commitment_task"
              ? {
                  summary: "Send the revised scope",
                  proposed_change: {
                    summary: "Send the revised scope",
                    party: "Alex Beck",
                  },
                  target_entity_type: null,
                  target_entity_id: null,
                }
              : {}),
          }),
          {
            status: 200,
            headers: { "Content-Type": "application/json" },
          },
        ),
    ),
  );
  mount(locale);
}

beforeEach(() => {
  localStorage.setItem("margince.workspaceSlug", "acme");
});
afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  globalThis.location.hash = "";
});

describe("a link to one decision", () => {
  it("opens that decision, answerable", async () => {
    openAt("pending");
    expect(await screen.findByRole("button", { name: "Approve" })).toBeTruthy();
  });

  // A notice outlives the request it announced, so a 404 is an answer.
  it("says a request answered or withdrawn since is gone, and where it went", async () => {
    refusedWith(404);
    expect(
      await screen.findByText(englishCopy["worklist.decision.gone"]),
    ).toBeVisible();
    expect(
      screen.getByText(englishCopy["worklist.decision.goneNext"]),
    ).toBeVisible();
    expect(
      screen
        .getByRole("link", { name: englishCopy["worklist.decision.goneLink"] })
        .getAttribute("href"),
    ).toContain("queue=1");
    expect(screen.queryByRole("button", { name: "Retry" })).toBeNull();
  });

  it("offers a retry when the request failed to load", async () => {
    refusedWith(500);
    expect(
      await screen.findByText(englishCopy["worklist.decision.unavailable"]),
    ).toBeVisible();
    expect(screen.getByRole("button", { name: "Retry" })).toBeVisible();
    expect(
      screen.queryByText(englishCopy["worklist.decision.gone"]),
    ).toBeNull();
  });

  it("shows a decision already answered as answered, with nothing to press", async () => {
    openAt("approved");
    expect(await screen.findByText("Confirm the real close date")).toBeTruthy();
    expect(screen.queryByRole("button", { name: "Approve" })).toBeNull();
    expect(screen.queryByRole("button", { name: "Reject" })).toBeNull();
  });
});

const commitmentLabels: ReadonlyArray<{ locale: Locale; label: string }> = [
  { locale: "en", label: "Create task" },
  { locale: "de", label: "Aufgabe erstellen" },
  {
    locale: "vi",
    label: translatePlural("vi", "approval.commitment.createTask", 1, {
      count: "1",
    }),
  },
];
it.each(commitmentLabels)(
  "names the commitment effect in $locale",
  async ({ locale, label }) => {
    openAt("pending", "commitment_task", locale);
    expect(await screen.findByRole("button", { name: label })).toBeEnabled();
    const user = userEvent.setup();
    await user.click(
      screen.getByRole("button", { name: translate(locale, "trust.edit") }),
    );
    expect(await screen.findByRole("button", { name: label })).toBeEnabled();
  },
);

it("explains an inactive assignment and refuses both task creation controls", async () => {
  const user = userEvent.setup();
  openAt("pending", "commitment_task", "en", true);
  expect(await screen.findByText(/cannot receive tasks/)).toBeInTheDocument();
  expect(
    screen.queryByRole("button", { name: "Create task" }),
  ).not.toBeInTheDocument();
  await user.click(
    screen.getByRole("button", { name: translate("en", "trust.edit") }),
  );
  expect(screen.getByRole("button", { name: "Create task" })).toBeDisabled();
});

it("asks before Escape throws away text typed in the editor", async () => {
  const user = userEvent.setup();
  openAt("pending", "commitment_task");
  await user.click(
    await screen.findByRole("button", { name: translate("en", "trust.edit") }),
  );
  await user.type(screen.getByRole("textbox", { name: /step/i }), " today");

  await user.keyboard("{Escape}");

  expect(await screen.findByText(englishCopy["unsaved.title"])).toBeVisible();
});

it("closes on Escape without asking when nothing was typed", async () => {
  const user = userEvent.setup();
  openAt("pending", "commitment_task");
  await user.click(
    await screen.findByRole("button", { name: translate("en", "trust.edit") }),
  );

  await user.keyboard("{Escape}");

  expect(screen.queryByText(englishCopy["unsaved.title"])).toBeNull();
});
