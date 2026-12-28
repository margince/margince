/** @vitest-environment happy-dom */
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { components } from "../../api/schema";
import { LocaleProvider } from "../../i18n";
import { jsonResponse } from "../../testing/company.fixtures";
import { meFixture } from "../../testing/mefixture";
import { CompanyFocusCard } from "./companyfocus";
import { nextBarTask } from "./companynextbar";

// When the reader owes nothing on the account and colleagues do, the Focus
// step says so in the server's one line. A colleague's late task is never its
// headline.

type Company360 = components["schemas"]["Company360"];
type Moment = NonNullable<Company360["moment"]>;

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

const COLLEAGUES: Moment = {
  claim_key: "moment:nothing_needed",
  evidence_fingerprint: "quiet",
  rule: "nothing_needed",
  headline: "Priya Raman has 1 open task here",
  why_now: "Colleagues hold this open work.",
  confidence: "observed_fact",
  evidence: [],
  recommended_action: {
    kind: "open_record",
    label: "Open the tasks",
    state: "available",
    destination: {
      surface: "task_list",
      entity_type: "company",
      entity_id: "o-1",
    },
  },
};

const VIEW: Company360 = {
  as_of: "2026-08-13T09:00:00Z",
  company: {
    id: "o-1",
    display_name: "Brandt",
    source: "manual",
    captured_by: "human:test",
    created_at: "2026-06-01T09:00:00Z",
    updated_at: "2026-06-01T09:00:00Z",
  },
  sections_omitted: [],
  next_steps: {
    data: [
      {
        activity_id: "t-priya",
        subject: "Send the revised quote",
        due_at: "2026-08-12T17:00:00Z",
        overdue: true,
        assignee_id: "u-priya",
        assignee_name: "Priya Raman",
      },
    ],
    page: { has_more: false, next_cursor: null },
  },
  moment: COLLEAGUES,
};

describe("the step when the open work is all colleagues'", () => {
  it("draws no colleague's task, so nothing on it is dated late", () => {
    expect(nextBarTask(VIEW)).toBeUndefined();
  });

  it("says who holds the work and opens the task list", async () => {
    const user = userEvent.setup();
    vi.stubGlobal(
      "fetch",
      vi.fn(async () => jsonResponse(meFixture())),
    );
    const onOpenTasks = vi.fn();
    render(
      <QueryClientProvider
        client={
          new QueryClient({ defaultOptions: { queries: { retry: false } } })
        }
      >
        <LocaleProvider initial="en">
          <CompanyFocusCard
            view={VIEW}
            onOpenTab={() => {}}
            onOpenTasks={onOpenTasks}
          />
        </LocaleProvider>
      </QueryClientProvider>,
    );

    expect(screen.getByText(COLLEAGUES.headline)).toBeTruthy();
    expect(screen.queryByText("Send the revised quote")).toBeNull();
    // The reason waits behind the Breakdown; the line stands by the status.
    expect(screen.queryByText(COLLEAGUES.why_now)).toBeNull();
    await user.click(screen.getByRole("button", { name: "Breakdown" }));
    expect(screen.getByText(COLLEAGUES.why_now)).toBeTruthy();
    await user.click(
      screen.getByRole("button", { name: COLLEAGUES.recommended_action.label }),
    );
    expect(onOpenTasks).toHaveBeenCalledTimes(1);
  });

  it("opens the contact when the work is commitments the Tasks tab does not list", async () => {
    const user = userEvent.setup();
    vi.stubGlobal(
      "fetch",
      vi.fn(async () => jsonResponse(meFixture())),
    );
    const onOpenTasks = vi.fn();
    const onOpenRecord = vi.fn();
    const commitments: Company360 = {
      ...VIEW,
      next_steps: { data: [], page: { has_more: false, next_cursor: null } },
      moment: {
        ...COLLEAGUES,
        recommended_action: {
          ...COLLEAGUES.recommended_action,
          label: "Open the contact",
          destination: {
            surface: "record",
            entity_type: "contact",
            entity_id: "c-greta",
          },
        },
      },
    };
    render(
      <QueryClientProvider
        client={
          new QueryClient({ defaultOptions: { queries: { retry: false } } })
        }
      >
        <LocaleProvider initial="en">
          <CompanyFocusCard
            view={commitments}
            onOpenTab={() => {}}
            onOpenTasks={onOpenTasks}
            onOpenRecord={onOpenRecord}
          />
        </LocaleProvider>
      </QueryClientProvider>,
    );

    expect(screen.getByText(COLLEAGUES.headline)).toBeTruthy();
    await user.click(screen.getByRole("button", { name: "Open the contact" }));
    expect(onOpenRecord).toHaveBeenCalledWith("contact", "c-greta");
    expect(onOpenTasks).not.toHaveBeenCalled();
  });
});
