/** @vitest-environment happy-dom */
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { components } from "../../api/schema";
import { LocaleProvider } from "../../i18n";
import { installFetchStub, meRoute } from "../../testing/story-utils";
import { ContactFocusCard } from "./contactfocus";
import { nextBarChoice } from "./contacttoday";

// When the reader owes nothing on the contact and colleagues do, the Focus
// step says so in the server's one line. A colleague's late task is never its
// headline.

beforeEach(() =>
  installFetchStub({ "GET /me": meRoute({ activity: ["read", "create"] }) }),
);
afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

type Contact360 = components["schemas"]["Contact360"];
type ContactMoment = components["schemas"]["ContactMoment"];

const CAPTURED = {
  source: "manual",
  captured_by: "human:u-1",
  created_at: "2026-06-01T08:00:00Z",
  updated_at: "2026-08-01T08:00:00Z",
} as const;

const COLLEAGUES: ContactMoment = {
  claim_key: "moment:nothing_needed",
  evidence_fingerprint: "quiet",
  rule: "nothing_needed",
  headline: "2 colleagues have 3 open tasks here",
  why_now: "Colleagues hold this open work.",
  confidence: "observed_fact",
  evidence: [],
  recommended_action: {
    kind: "open_record",
    label: "Open the tasks",
    state: "available",
    destination: {
      surface: "task_list",
      entity_type: "contact",
      entity_id: "p-1",
    },
  },
};

const VIEW: Contact360 = {
  as_of: "2026-08-13T09:00:00Z",
  contact: {
    id: "p-1",
    full_name: "Dana Buyer",
    attachable: true,
    ...CAPTURED,
  },
  sections_omitted: [],
  next_steps: {
    data: [
      {
        offers_email: false,
        id: "a-9",
        kind: "task",
        subject: "Send the revised quote",
        occurred_at: "2026-08-10T09:00:00Z",
        occurred_precision: "instant",
        due_at: "2026-08-12T09:00:00Z",
        assignee_id: "u-priya",
        is_done: false,
        ...CAPTURED,
      },
    ],
    page: { has_more: false },
  },
};

describe("the step when the open work is all colleagues'", () => {
  it("leads with the line and keeps every task behind it", () => {
    const choice = nextBarChoice(COLLEAGUES, VIEW);
    expect(choice.task).toBeUndefined();
    expect(choice.colleagues).toBe(COLLEAGUES);
    expect(choice.rest.map((task) => task.id)).toEqual(["a-9"]);
  });

  it("says who holds the work and leads to its rows on the Commitments card", async () => {
    const user = userEvent.setup();
    const row = document.createElement("li");
    row.id = "commitment-a-9";
    row.scrollIntoView = vi.fn();
    document.body.append(row);
    const onOpenTasks = vi.fn();
    render(
      <QueryClientProvider
        client={
          new QueryClient({ defaultOptions: { queries: { retry: false } } })
        }
      >
        <LocaleProvider initial="en">
          <ContactFocusCard
            view={{ ...VIEW, moment: COLLEAGUES }}
            onAction={() => {}}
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
    expect(row.scrollIntoView).toHaveBeenCalledTimes(1);
    row.remove();
  });
});
