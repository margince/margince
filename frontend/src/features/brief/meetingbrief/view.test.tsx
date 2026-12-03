/** @vitest-environment happy-dom */
import { cleanup, render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";
import { en as englishCopy } from "../../../i18n/en";
import { StoryProviders } from "../../../testing/story-utils";
import {
  briefManager,
  briefModel,
  briefModelPlan,
  briefOmitted,
  briefReady,
  briefWithPlan,
  briefWithRequest,
  meetingFacts,
  preparedFor,
} from "./fixtures";
import { MeetingBriefView } from "./view";

// The brief's SHAPE, proved from a fixture rather than through a fetch.
//
// What is pinned here is the hierarchy the overhaul exists to create: a reader
// two minutes from a room must meet the ask, then the watch-out, then the
// rest — and must never meet a heading whose section the server did not send.

afterEach(cleanup);

function mount(
  state: Parameters<typeof MeetingBriefView>[0]["state"],
  onOpenRecord = vi.fn(),
  formatStart?: (utcIso: string, precision: "instant" | "day") => string,
) {
  render(
    <StoryProviders>
      <MeetingBriefView
        state={state}
        meeting={meetingFacts}
        preparedFor={preparedFor}
        onOpenRecord={onOpenRecord}
        titleId="t"
        onClose={() => {}}
        formatStart={formatStart}
      />
    </StoryProviders>,
  );
  return onOpenRecord;
}

describe("the prepared brief", () => {
  it("leads with what the meeting is about, then the goal", () => {
    mount({ kind: "ready", brief: briefReady });
    const headings = screen
      .getAllByRole("heading", { level: 3 })
      .map((h) => h.textContent);
    expect(headings.slice(0, 2)).toEqual([
      englishCopy["contact.meeting.about"],
      englishCopy["contact.meeting.goal"],
    ]);
  });

  it("draws no heading for a section the server did not send", () => {
    const sparse = {
      ...briefReady,
      sections: briefReady.sections.filter((s) => s.kind === "goal"),
    };
    mount({ kind: "ready", brief: sparse });
    expect(
      screen.queryByText(englishCopy["contact.meeting.commitments"]),
    ).toBeNull();
    expect(screen.getByText(englishCopy["contact.meeting.goal"])).toBeTruthy();
  });

  it("names the writer, and tints the lead only for a model", () => {
    const { container } = render(
      <StoryProviders>
        <MeetingBriefView
          state={{ kind: "ready", brief: briefReady }}
          onOpenRecord={vi.fn()}
          titleId="t"
          onClose={() => {}}
        />
      </StoryProviders>,
    );
    // A deterministic composition is not the model's prose, so it does not
    // wear the indigo band that means "Margince wrote this".
    expect(container.querySelector(".panel-ai")).toBeNull();
    expect(container.querySelector(".panel-accent")).toBeTruthy();
    expect(screen.queryByText("AI-assisted")).toBeNull();
    cleanup();

    const model = render(
      <StoryProviders>
        <MeetingBriefView
          state={{ kind: "ready", brief: briefModel }}
          onOpenRecord={vi.fn()}
          titleId="t"
          onClose={() => {}}
        />
      </StoryProviders>,
    );
    // Indigo THROUGHOUT, not just on the lead: the sections under it are the
    // same writer's work, and one tinted card among five plain ones reads as
    // one machine-written section rather than a machine-written brief.
    expect(model.container.querySelectorAll(".panel-ai").length).toBe(
      model.container.querySelectorAll(".panel").length,
    );
    expect(model.container.querySelector(".panel-accent")).toBeNull();
    // The disclosure is said ONCE, on the lead. Six badges saying the same
    // thing is how a reader learns to stop reading them.
    expect(screen.getAllByText("AI-assisted")).toHaveLength(1);
  });

  it("opens the record behind a cited deal", async () => {
    const onOpenRecord = mount({ kind: "ready", brief: briefReady });
    const user = userEvent.setup();
    // The deal is cited by two sections, which is correct — each claim carries
    // its own receipts. Either chip opens the same record.
    const chips = screen.getAllByRole("button", { name: /Fleet retrofit/ });
    await user.click(chips[0]);
    // Citations also hands over the sibling citations on the same sentence;
    // what this pins is the record the chip opens.
    expect(onOpenRecord.mock.calls[0].slice(0, 2)).toEqual([
      "deal",
      "3f7c1a90-0000-4000-8000-00000000d001",
    ]);
  });

  it("keeps background and withheld sources behind one disclosure", () => {
    const { container } = render(
      <StoryProviders>
        <MeetingBriefView
          state={{ kind: "ready", brief: briefOmitted }}
          onOpenRecord={vi.fn()}
          titleId="t"
          onClose={() => {}}
        />
      </StoryProviders>,
    );
    const details = container.querySelector("details");
    expect(details).toBeTruthy();
    // Closed by default: it is context, not preparation.
    expect((details as HTMLDetailsElement).open).toBe(false);
    // The server's own sentence, not a generic "you cannot see this".
    expect(
      within(details as HTMLElement).getByText(
        /do not have access to Deal Rooms/,
      ),
    ).toBeTruthy();
  });
});

describe("the preparation plan", () => {
  it("adds the plan above the sections rather than in place of them", () => {
    mount({ kind: "ready", brief: briefWithPlan });
    // The plan leads.
    const headings = screen
      .getAllByRole("heading", { level: 3 })
      .map((h) => h.textContent);
    expect(headings.slice(0, 2)).toEqual([
      englishCopy["contact.meeting.about"],
      englishCopy["contact.meeting.objective"],
    ]);
    // The goal panel goes: the plan's objective says what it would, with a
    // move attached.
    expect(headings).not.toContain(englishCopy["contact.meeting.goal"]);
    // Nobody stated a request, and the lead says so rather than guessing.
    expect(
      screen.getByText(englishCopy["contact.meeting.aboutUnstated"]),
    ).toBeTruthy();
  });

  it("leads with what they want, then the outcome, then the questions", () => {
    mount({ kind: "ready", brief: briefWithRequest });
    const headings = screen
      .getAllByRole("heading", { level: 3 })
      .map((h) => h.textContent);
    expect(headings.slice(0, 3)).toEqual([
      englishCopy["contact.meeting.about"],
      englishCopy["contact.meeting.objective"],
      englishCopy["contact.meeting.questions"],
    ]);
    expect(
      screen.getByText(/run the depot rollout in two regions/),
    ).toBeTruthy();
  });

  it("shows each ranked question with why and what to listen for", () => {
    mount({ kind: "ready", brief: briefWithRequest });
    const panel = screen
      .getByRole("heading", { name: englishCopy["contact.meeting.questions"] })
      .closest("section");
    expect(panel).not.toBeNull();
    const scope = within(panel as HTMLElement);
    for (const question of briefWithRequest.plan?.questions ?? []) {
      expect(scope.getByText(question.ask)).toBeTruthy();
      expect(scope.getByText(question.why)).toBeTruthy();
      expect(scope.getByText(question.listen_for)).toBeTruthy();
    }
    expect(
      scope.getAllByText(englishCopy["contact.meeting.question.listenFor"]),
    ).toHaveLength(2);
  });

  it("says what the meeting is about with no source chips", () => {
    const { container } = render(
      <StoryProviders>
        <MeetingBriefView
          state={{ kind: "ready", brief: briefWithRequest }}
          onOpenRecord={vi.fn()}
          titleId="t"
          onClose={() => {}}
        />
      </StoryProviders>,
    );
    const panel = within(container)
      .getByRole("heading", { name: englishCopy["contact.meeting.about"] })
      .closest("section") as HTMLElement;
    expect(within(panel).getByText(/run the depot rollout/)).toBeTruthy();
    expect(
      panel.querySelectorAll(
        ".co-brief-cite, .co-brief-cite-flat, .co-brief-cites",
      ),
    ).toHaveLength(0);
  });

  it("shows a source once per panel, at the first line resting on it", () => {
    const { container } = render(
      <StoryProviders>
        <MeetingBriefView
          state={{ kind: "ready", brief: briefWithRequest }}
          onOpenRecord={vi.fn()}
          titleId="t"
          onClose={() => {}}
        />
      </StoryProviders>,
    );
    const panel = within(container)
      .getByRole("heading", { name: englishCopy["contact.meeting.questions"] })
      .closest("section") as HTMLElement;
    // Both questions rest on the one message; its chip is drawn once, on the
    // first question.
    const chips = [...panel.querySelectorAll(".mb-ask")].map(
      (row) =>
        row.querySelectorAll(".co-brief-cite, .co-brief-cite-flat").length,
    );
    expect(chips).toEqual([1, ...chips.slice(1).map(() => 0)]);
    expect(chips.length).toBeGreaterThan(1);
  });

  it("states the start and the booked length from the meeting record", () => {
    const formatStart = vi.fn(() => "26/06/2026, 15:15");
    mount({ kind: "ready", brief: briefWithRequest }, vi.fn(), formatStart);
    expect(formatStart).toHaveBeenCalledWith("2026-06-26T08:15:00Z", "instant");
    expect(screen.getByText("26/06/2026, 15:15")).toBeTruthy();
    expect(screen.getByText(/30 min/)).toBeTruthy();
  });

  it("renders nothing of the plan when the brief carries none", () => {
    mount({ kind: "ready", brief: briefReady });
    // A brief with no plan did not look for a request, so it cannot say
    // nobody stated one.
    expect(
      screen.queryByText(englishCopy["contact.meeting.aboutUnstated"]),
    ).toBeNull();
    expect(
      screen.queryByText(englishCopy["contact.meeting.objective"]),
    ).toBeNull();
  });

  it("keeps the header line out of a model plan's tint when the sections were composed", () => {
    const { container } = render(
      <StoryProviders>
        <MeetingBriefView
          state={{
            kind: "ready",
            brief: { ...briefModelPlan, generated_by: "deterministic" },
          }}
          onOpenRecord={vi.fn()}
          titleId="t"
          onClose={() => {}}
        />
      </StoryProviders>,
    );
    expect(container.querySelector(".panel-ai")).not.toBeNull();
    expect(
      screen.getByText(/Retrofit-Abstimmung with Anna Weber/).closest(".panel"),
    ).toBeNull();
  });

  it("draws one warning panel, not two", () => {
    const withRisk = {
      ...briefWithPlan,
      plan: {
        ...(briefWithPlan.plan as NonNullable<typeof briefWithPlan.plan>),
        top_risk: {
          text: {
            text: "The rollout plan we promised is late.",
            nature: "assessment" as const,
            evidence: [
              {
                entity_type: "activity" as const,
                entity_id: "3f7c1a90-0000-4000-8000-00000000a001",
              },
            ],
          },
          response_plan: {
            say: "Own the delay and name a date.",
            show: "What is ready today.",
            avoid: "A date nobody agreed to.",
          },
        },
      },
    };
    const { container } = render(
      <StoryProviders>
        <MeetingBriefView
          state={{ kind: "ready", brief: withRisk }}
          onOpenRecord={vi.fn()}
          titleId="t"
          onClose={() => {}}
        />
      </StoryProviders>,
    );
    // The plan's risk carries a response; the sections' list does not. Showing
    // both would put two warnings on one screen, which is how a reader learns
    // to skip warnings.
    expect(container.querySelectorAll(".panel-warning")).toHaveLength(1);
    expect(screen.getByText("Own the delay and name a date.")).toBeTruthy();
  });

  it("carries no gaps, risks, close, scenarios, kind labels or freshness line", () => {
    mount({ kind: "ready", brief: briefModelPlan });
    for (const gone of [
      "Gaps in the record",
      "Risks and watch-outs",
      "Close the meeting",
      "Alternative scenarios",
      "Prepared from the latest data",
    ]) {
      expect(screen.queryByText(gone)).toBeNull();
    }
    expect(screen.queryByText(/^Suggested:/)).toBeNull();
    expect(screen.queryByText(/^Assessment:/)).toBeNull();
  });

  it("keeps the indigo lead for a model and the accent for a composition", () => {
    const { container } = render(
      <StoryProviders>
        <MeetingBriefView
          state={{ kind: "ready", brief: briefWithPlan }}
          onOpenRecord={vi.fn()}
          titleId="t"
          onClose={() => {}}
        />
      </StoryProviders>,
    );
    // The plan says a composition wrote it, so the objective must not wear the
    // band that means Margince did.
    expect(container.querySelector(".panel-ai")).toBeNull();
    cleanup();

    // The mirror, on the same plan with a model behind it: every panel of the
    // preparation goes indigo, and the disclosure is said once on the
    // objective. Without this the tint could have been dropped from the arc,
    // the close and the asks and the case above would still be green.
    const model = render(
      <StoryProviders>
        <MeetingBriefView
          state={{ kind: "ready", brief: briefModelPlan }}
          onOpenRecord={vi.fn()}
          titleId="t"
          onClose={() => {}}
        />
      </StoryProviders>,
    );
    expect(model.container.querySelectorAll(".panel-ai").length).toBe(
      model.container.querySelectorAll(".panel").length,
    );
    expect(model.container.querySelector(".panel-accent")).toBeNull();
    // One panel badge, on the plan's lead. The header names the sections'
    // writer, so hiding the goal panel loses no disclosure.
    expect(screen.getAllByText("AI-assisted")).toHaveLength(1);
    expect(screen.getByText(englishCopy["co.brief.by.model"])).toBeTruthy();
    expect(model.container.querySelectorAll(".panel").length).toBeGreaterThan(
      2,
    );
  });
});

describe("the coaching layer", () => {
  it("is absent for the rep whose meeting it is", () => {
    mount({ kind: "ready", brief: briefWithPlan });
    expect(
      screen.queryByText(englishCopy["contact.meeting.coach.title"]),
    ).toBeNull();
  });

  it("follows the call plan for a lead, and says which view this is", () => {
    mount({ kind: "ready", brief: briefManager });
    const headings = screen
      .getAllByRole("heading", { level: 3 })
      .map((h) => h.textContent);
    const coach = headings.indexOf(englishCopy["contact.meeting.coach.title"]);
    const objective = headings.indexOf(
      englishCopy["contact.meeting.objective"],
    );
    expect(objective).toBeGreaterThan(-1);
    expect(coach).toBeGreaterThan(objective);
    expect(
      screen.getByText(englishCopy["contact.meeting.coach.eyebrow"]),
    ).toBeTruthy();
  });

  it("shows the lead the same facts as the rep, plus the coaching", () => {
    // The invariant the server holds structurally: the two briefs differ by one
    // object. If this surface ever renders a lead something the rep's own page
    // does not carry, that difference came from here rather than from the API.
    const repView = render(
      <StoryProviders>
        <MeetingBriefView
          state={{ kind: "ready", brief: briefWithPlan }}
          onOpenRecord={vi.fn()}
          titleId="t"
          onClose={() => {}}
        />
      </StoryProviders>,
    );
    const repHeadings = new Set(
      Array.from(repView.container.querySelectorAll("h3")).map(
        (h) => h.textContent,
      ),
    );
    cleanup();

    const leadView = render(
      <StoryProviders>
        <MeetingBriefView
          state={{ kind: "ready", brief: briefManager }}
          onOpenRecord={vi.fn()}
          titleId="t"
          onClose={() => {}}
        />
      </StoryProviders>,
    );
    const leadHeadings = new Set(
      Array.from(leadView.container.querySelectorAll("h3")).map(
        (h) => h.textContent,
      ),
    );
    for (const heading of repHeadings) {
      expect(leadHeadings.has(heading)).toBe(true);
    }
  });
});

describe("the states a read can land in", () => {
  it("says it is assembling", () => {
    mount({ kind: "loading" });
    expect(
      screen.getByText(englishCopy["contact.meeting.loading"]),
    ).toBeTruthy();
  });

  it("says a cold record has nothing yet", () => {
    mount({ kind: "ready", brief: { ...briefReady, sections: [] } });
    expect(screen.getByText(englishCopy["contact.meeting.empty"])).toBeTruthy();
  });

  it("still names a withheld source when nothing else survived", () => {
    // "Nothing is recorded" and "you are not being shown what is" are
    // different facts. A brief whose only content is an omission must state
    // the omission rather than report itself empty.
    mount({ kind: "ready", brief: { ...briefOmitted, sections: [] } });
    expect(screen.queryByText(englishCopy["contact.meeting.empty"])).toBeNull();
    expect(screen.getByText(/do not have access to Deal Rooms/)).toBeTruthy();
  });

  it("keeps the server's own reason on a failure, and offers a retry", async () => {
    const onRetry = vi.fn();
    mount({
      kind: "failed",
      message: "That meeting is filed under a different engagement.",
      onRetry,
    });
    expect(
      screen.getByText("That meeting is filed under a different engagement."),
    ).toBeTruthy();
    const user = userEvent.setup();
    await user.click(screen.getByRole("button", { name: "Retry" }));
    expect(onRetry).toHaveBeenCalled();
  });
});
