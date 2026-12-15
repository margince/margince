/** @vitest-environment happy-dom */
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { components } from "../../api/schema";
import { LocaleProvider } from "../../i18n";
import { en } from "../../i18n/en";
import { jsonResponse } from "../../testing/company.fixtures";
import { meFixture } from "../../testing/mefixture";
import { CompanyFocusCard } from "./companyfocus";

// A meeting the reader attends leads the account's card and opens its brief.
// A meeting only colleagues attend is one quiet line that opens the Meetings tab.

type Company360 = components["schemas"]["Company360"];
type Moment = NonNullable<Company360["moment"]>;

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

const PREP: Moment = {
  claim_key: "moment:meeting_prep",
  evidence_fingerprint: "f-1",
  rule: "meeting_prep",
  headline: "Prepare for Contract review",
  why_now: "Prepare before the meeting, not after.",
  confidence: "observed_fact",
  evidence: [{ type: "activity", id: "m-1", label: "Contract review" }],
  recommended_action: {
    kind: "open_meeting_brief",
    label: "Open meeting brief",
    state: "available",
    destination: {
      surface: "meeting_brief",
      entity_type: "activity",
      entity_id: "m-1",
    },
  },
};

const COLLEAGUE: Moment = {
  claim_key: "moment:nothing_needed",
  evidence_fingerprint: "quiet",
  rule: "nothing_needed",
  headline: "Priya Raman has a meeting here today",
  why_now: "You are not in this meeting.",
  confidence: "observed_fact",
  evidence: [],
  recommended_action: {
    kind: "open_record",
    label: "Open the meetings",
    state: "available",
    destination: {
      surface: "meeting_list",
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
        activity_id: "t-1",
        subject: "Send the revised quote",
        due_at: "2026-08-10T17:00:00Z",
        overdue: true,
      },
    ],
    page: { has_more: false, next_cursor: null },
  },
  moment: PREP,
};

function renderCard(
  view: Company360,
  handlers: Readonly<{
    onPrepareMeeting?: (id: string) => void;
    onOpenTab?: (tab: string) => void;
  }>,
) {
  vi.stubGlobal(
    "fetch",
    vi.fn(async () => jsonResponse(meFixture())),
  );
  render(
    <QueryClientProvider
      client={
        new QueryClient({ defaultOptions: { queries: { retry: false } } })
      }
    >
      <LocaleProvider initial="en">
        <CompanyFocusCard
          view={view}
          onOpenTab={handlers.onOpenTab ?? (() => {})}
          onOpenTasks={() => {}}
          onPrepareMeeting={handlers.onPrepareMeeting}
        />
      </LocaleProvider>
    </QueryClientProvider>,
  );
}

describe("the account's card with a meeting", () => {
  it("leads with the reader's meeting, ahead of the overdue task, and opens its brief", async () => {
    const user = userEvent.setup();
    const onPrepareMeeting = vi.fn();
    renderCard(VIEW, { onPrepareMeeting });

    const step = screen.getByText(PREP.headline).closest(".focus-card-move");
    expect(step).not.toBeNull();
    expect(step?.textContent).not.toMatch(/late|overdue/i);
    expect(screen.queryByText("Send the revised quote")).toBeNull();
    await user.click(
      screen.getByRole("button", { name: PREP.recommended_action.label }),
    );
    expect(onPrepareMeeting).toHaveBeenCalledWith("m-1");
  });

  it("says who has a meeting the reader is not in and opens the Meetings tab", async () => {
    const user = userEvent.setup();
    const onOpenTab = vi.fn();
    renderCard({ ...VIEW, moment: COLLEAGUE }, { onOpenTab });

    expect(screen.getByText(COLLEAGUE.headline)).toBeTruthy();
    expect(screen.queryByText(en["standing.next.none"])).toBeNull();
    await user.click(
      screen.getByRole("button", {
        name: COLLEAGUE.recommended_action.label,
      }),
    );
    expect(onOpenTab).toHaveBeenCalledWith("meetings");
  });
});
