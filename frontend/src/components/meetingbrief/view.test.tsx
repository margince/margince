/** @vitest-environment happy-dom */
import { cleanup, render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";
import { en as englishCopy } from "../../i18n/en";
import { StoryProviders } from "../../testing/story-utils";
import {
  briefManager,
  briefModel,
  briefModelPlan,
  briefOmitted,
  briefPrepared,
  briefReady,
  briefWithPlan,
  briefWithRequest,
  meetingFacts,
  preparedFor,
} from "./fixtures";
import { MeetingBriefView } from "./view";

// The brief's SHAPE, proved from a fixture rather than through a fetch.
//
// What is pinned here is the hierarchy. A reader two minutes from a room meets
// the outcome to earn, then what they asked for, then the moves. They never
// meet a heading whose section the server did not send.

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
  it("leads with the goal, then what the meeting is about", () => {
    mount({ kind: "ready", brief: briefReady });
    const headings = screen
      .getAllByRole("heading", { level: 3 })
      .map((h) => h.textContent);
    expect(headings.slice(0, 2)).toEqual([
      englishCopy["contact.meeting.goal"],
      englishCopy["contact.meeting.about"],
    ]);
  });

  it("repeats no speaker chip under its own headings", () => {
    mount({ kind: "ready", brief: briefModelPlan });
    expect(document.querySelector("[data-voice]")).not.toBeNull();
    expect(document.querySelector(".voice-name")).toBeNull();
  });

  it("puts only the advice in a bubble, whoever wrote the brief", () => {
    const { plan } = briefPrepared;
    if (!plan) throw new Error("the prepared brief carries no plan");
    mount({
      kind: "ready",
      brief: {
        ...briefPrepared,
        generated_by: "deterministic",
        plan: { ...plan, generated_by: "deterministic" },
      },
    });
    const spoken = [...document.querySelectorAll(".voice-words")].map((words) =>
      words.textContent?.replace(/\s/g, " "),
    );
    const advice = [
      plan.objective?.sentence.text,
      plan.objective?.caveat,
      plan.opening?.text,
      ...plan.questions.map((question) => question.why),
      plan.top_risk?.text.text,
      ...plan.likely_asks.map((ask) => ask.prepare),
      "Bring the depot survey findings before the pricing question.",
    ];
    expect(spoken).toHaveLength(advice.length);
    advice.forEach((text, index) => {
      expect(spoken[index]).toContain(text);
    });
    expect(document.querySelector(".mb-mark .sparks-mark")).toBeNull();
  });

  it("opens the record behind a plain fact", async () => {
    const onOpenRecord = mount({ kind: "ready", brief: briefPrepared });
    const fact = screen
      .getByText("The deal sits at proposal with no decision date captured.")
      .closest("li") as HTMLElement;
    expect(fact.closest("[data-voice]")).toBeNull();
    await userEvent
      .setup()
      .click(within(fact).getByRole("button", { name: "Fleet retrofit" }));
    expect(onOpenRecord.mock.calls[0]?.slice(0, 2)).toEqual([
      "deal",
      "3f7c1a90-0000-4000-8000-00000000d001",
    ]);
  });

  it("keeps the meeting's own lines, as plain text", () => {
    mount({ kind: "ready", brief: briefPrepared });
    for (const text of [
      "Retrofit-Abstimmung with Brandt Automotive.",
      "Last touch was 4 days ago.",
    ]) {
      expect(screen.getByText(text).closest("[data-voice]")).toBeNull();
    }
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

  it("names the writer once, and marks only a model's labels", () => {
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
    // A composition is not the model's prose, so no label wears the ✦ ink.
    expect(container.querySelector(".mb-mark-ai")).toBeNull();
    expect(
      screen.getByText(englishCopy["co.brief.by.deterministic"]),
    ).toBeTruthy();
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
    const marks = model.container.querySelectorAll(".mb-mark");
    expect(marks.length).toBeGreaterThan(0);
    expect(model.container.querySelectorAll(".mb-mark-ai")).toHaveLength(
      marks.length,
    );
    // One surface: the writer is said once, in the head, and no card is tinted.
    expect(screen.getAllByText(englishCopy["co.brief.by.model"])).toHaveLength(
      1,
    );
    expect(model.container.querySelector(".panel")).toBeNull();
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
    // The plan's objective is the headline.
    const headings = screen
      .getAllByRole("heading", { level: 3 })
      .map((h) => h.textContent);
    expect(headings.slice(0, 2)).toEqual([
      englishCopy["contact.meeting.objective"],
      englishCopy["contact.meeting.about"],
    ]);
    // The goal goes: the plan's objective says what it would, with a move
    // attached.
    expect(headings).not.toContain(englishCopy["contact.meeting.goal"]);
    // Nobody stated a request, and the lead says so rather than guessing.
    expect(
      screen.getByText(englishCopy["contact.meeting.aboutUnstated"]),
    ).toBeTruthy();
  });

  it("leads with the outcome, then what they want, then the plan", () => {
    mount({ kind: "ready", brief: briefWithRequest });
    const headings = screen
      .getAllByRole("heading", { level: 3 })
      .map((h) => h.textContent);
    expect(headings.slice(0, 3)).toEqual([
      englishCopy["contact.meeting.objective"],
      englishCopy["contact.meeting.about"],
      englishCopy["contact.meeting.plan"],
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

  it("shows a source once per part, at the first line resting on it", () => {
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
    const chips = [...panel.querySelectorAll(".mb-run > li")]
      .filter((row) => row.querySelector(".mb-q"))
      .map(
        (row) =>
          row.querySelectorAll(".co-brief-cite, .co-brief-cite-flat").length,
      );
    expect(chips).toEqual([1, ...chips.slice(1).map(() => 0)]);
    expect(chips.length).toBeGreaterThan(1);
  });

  it("states the start and the booked length from the meeting record", () => {
    const formatStart = vi.fn(() => "26/06/2026, 15:15");
    mount({ kind: "ready", brief: briefWithRequest }, vi.fn(), formatStart);
    expect(formatStart).toHaveBeenCalledWith(
      "2026-06-26T08:15:00Z",
      "instant",
      expect.any(Date),
    );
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

  it("keeps the ✦ off the glance line when the sections were composed", () => {
    render(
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
    const mark = (name: string) =>
      screen.getByRole("heading", { level: 3, name }).className;
    expect(mark(englishCopy["contact.meeting.objective"])).toContain(
      "mb-mark-ai",
    );
    // The about label sits over the composed glance line, so it claims no model.
    expect(mark(englishCopy["contact.meeting.about"])).not.toContain(
      "mb-mark-ai",
    );
  });

  it("draws the watch-out in warning ink for a composed plan", () => {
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
    // One warning on the surface: the plan's risk, which carries a response.
    expect(container.querySelectorAll(".mb-mark-warning")).toHaveLength(1);
    expect(screen.getByText("Own the delay and name a date.")).toBeTruthy();
    expect(
      container.querySelector('[data-kind="avoid"]')?.textContent,
    ).toContain("A date nobody agreed to.");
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

  it("marks a model's plan and leaves a composed one neutral", () => {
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
    expect(container.querySelector(".mb-mark-ai")).toBeNull();
    expect(container.querySelector(".mb-run")?.getAttribute("data-by")).toBe(
      "deterministic",
    );
    cleanup();

    // The mirror, on the same plan with a model behind it: every label it
    // wrote takes the ✦, so dropping one fails here.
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
    const marks = model.container.querySelectorAll(".mb-mark");
    expect(marks.length).toBeGreaterThan(2);
    expect(model.container.querySelectorAll(".mb-mark-ai")).toHaveLength(
      marks.length,
    );
    expect(
      model.container.querySelector(".mb-run")?.getAttribute("data-by"),
    ).toBe("model");
    expect(screen.getAllByText(englishCopy["co.brief.by.model"])).toHaveLength(
      1,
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
