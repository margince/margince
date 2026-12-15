/** @vitest-environment happy-dom */
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, render, screen } from "@testing-library/react";
import type { ReactElement } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { Heading } from "../../design-system/heading";
import { LocaleProvider } from "../../i18n";
import { en as englishCopy } from "../../i18n/en";
import { ViewerZoneProvider } from "../../lib/viewerzone";
import {
  meetingRow,
  readingsDay,
  waitingEmailRow,
} from "../../testing/brief.fixtures";
import { BriefGlance, Greeting } from "./brief.glance";
import type { BriefView } from "./brief.view";

// The weekly's head reads the week index, so every case renders with a client.
const rtlRender = (ui: ReactElement) =>
  render(
    <QueryClientProvider
      client={
        new QueryClient({ defaultOptions: { queries: { retry: false } } })
      }
    >
      {ui}
    </QueryClientProvider>,
  );

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  vi.useRealTimers();
  window.location.hash = "";
});

// ── The deck: staging is local, the commit is the only thing that sends ──

describe("BriefGlance — the greeting follows the reader's own hour", () => {
  // A local-time instant, so the hour the case names is the hour the reader's
  // own zone reports whatever machine this runs on.
  function greetingAt(hour: number, firstName: string | null): string {
    const view = rtlRender(
      <LocaleProvider initial="en">
        <BriefGlance
          view="morning"
          firstName={firstName}
          now={new Date(2026, 6, 5, hour, 30, 0)}
          // These cases are about the GREETING's hour. An unread day is the
          // right value for them: the sentence is then absent, and the greeting
          // is what the assertion reads.
          day={undefined}
          week={undefined}
        />
      </LocaleProvider>,
    );
    const greeting =
      screen.getByRole("heading", { level: 1 }).textContent ?? "";
    view.unmount();
    return greeting;
  }

  it("names four bands, at the boundaries of each", () => {
    expect(greetingAt(5, "Ada")).toBe("Good morning, Ada");
    expect(greetingAt(11, "Ada")).toBe("Good morning, Ada");
    expect(greetingAt(12, "Ada")).toBe("Good afternoon, Ada");
    expect(greetingAt(17, "Ada")).toBe("Good afternoon, Ada");
    expect(greetingAt(18, "Ada")).toBe("Good evening, Ada");
    expect(greetingAt(21, "Ada")).toBe("Good evening, Ada");
    expect(greetingAt(22, "Ada")).toBe("Working late, Ada");
    expect(greetingAt(4, "Ada")).toBe("Working late, Ada");
  });

  // The hour is known before the name is. Greeting nobody until /me answers
  // would move the heading under the reader a moment after they read it.
  it("greets the hour with no name at all while the session is in flight", () => {
    expect(greetingAt(9, null)).toBe(englishCopy["brief.glance.morningAnon"]);
    expect(greetingAt(2, null)).toBe(englishCopy["brief.glance.nightAnon"]);
  });

  it("draws no line for a reading it was not given", () => {
    rtlRender(
      <LocaleProvider initial="en">
        <BriefGlance
          view="morning"
          firstName="Ada"
          now={new Date(2026, 6, 5, 9, 0, 0)}
          day={undefined}
          week={undefined}
        />
      </LocaleProvider>,
    );
    // Not one of them, and in particular not the "nothing is waiting" claim: an
    // unread queue is not an empty one.
    // The header never states a count. Every fact those lines carried is drawn
    // by the section that owns it — the deck, the readings strip, the rail's
    // panels — so an unread queue leaves the header saying only the greeting.
    expect(screen.queryByTestId("glance-sentence")).toBeNull();
    expect(screen.queryByText(englishCopy["brief.deck.empty"])).toBeNull();
    expect(screen.queryByText("Your day at a glance.")).toBeNull();
  });
});

// ── The title is cut at the reader's name ──

describe("BriefGlance — the greeting stands over the reader's name", () => {
  function headOf(locale: "en" | "de", firstName: string | null) {
    rtlRender(
      <LocaleProvider initial={locale}>
        <BriefGlance
          view="morning"
          firstName={firstName}
          now={new Date(2026, 6, 5, 14, 0, 0)}
          day={undefined}
          week={undefined}
        />
      </LocaleProvider>,
    );
    const heading = screen.getByRole("heading", { level: 1 });
    return {
      lead: heading.querySelector(".glance-greeting-lead")?.textContent,
      name: heading.querySelector(".glance-greeting-name")?.textContent,
    };
  }

  it("puts the words before the name on the lead line, and the name under them", () => {
    const head = headOf("en", "Ada");
    expect(head.lead).toBe("Good afternoon, ");
    expect(head.name).toBe("Ada");
  });

  // "Guten Tag, Tag": the first "Tag" is the greeting's own word.
  it("cuts at the last place the name stands in the line", () => {
    const head = headOf("de", "Tag");
    expect(head.lead).toBe("Guten Tag, ");
    expect(head.name).toBe("Tag");
  });

  it("gives the whole greeting to the name line when there is no name", () => {
    for (const firstName of [null, ""]) {
      const head = headOf("en", firstName);
      expect(head).toEqual({
        lead: "",
        name: englishCopy["brief.glance.afternoonAnon"],
      });
      cleanup();
    }
  });

  it("keeps a line that does not hold the name whole, on the name line", () => {
    rtlRender(
      <Heading size="large" as="h1" className="glance-greeting">
        <Greeting text="Welcome back" firstName="Ada" />
      </Heading>,
    );
    const heading = screen.getByRole("heading", { level: 1 });
    expect(heading.querySelector(".glance-greeting-name")?.textContent).toBe(
      "Welcome back",
    );
  });
});

// ── The weekly speaks about its own week ──

describe("BriefGlance — the weekly's sentence comes from the closed week", () => {
  // Only what the sentence reads. A fuller review would let this suite pass
  // over a composer reaching for a figure the weekly does not actually carry.
  const CLOSED_WEEK = {
    local_week_start: "2026-06-29",
    counts: {
      tasks_due: 0,
      tasks_done: 0,
      tasks_carried_over: 0,
      deals_moved: 0,
      deals_won: 2,
      deals_lost: 0,
      proposals_accepted: 0,
      proposals_rejected: 0,
      brief_items_acted: 0,
      brief_items_dismissed: 0,
      commitments_due: 3,
      commitments_kept: 1,
      leads_routed: 0,
      leads_answered_in_target: 0,
      leads_breached: 0,
      meetings_held: 0,
      meetings_with_next_step: 0,
    },
  } as unknown as Parameters<typeof BriefGlance>[0]["week"];

  function sentenceOf(
    view: BriefView,
    week: Parameters<typeof BriefGlance>[0]["week"],
  ): string | null {
    const rendered = rtlRender(
      <LocaleProvider initial="en">
        <BriefGlance
          view={view}
          firstName="Ada"
          now={new Date(2026, 6, 5, 9, 0, 0)}
          // A read day, so the MORNING case has a sentence of its own to draw.
          // Without it both views would fall silent and the assertion that they
          // say different things would pass over a component saying neither.
          day={readingsDay({})}
          week={week}
        />
      </LocaleProvider>,
    );
    const text = screen.queryByTestId("glance-sentence")?.textContent ?? null;
    rendered.unmount();
    return text;
  }

  it("states the week's result and what it left behind", () => {
    const said = sentenceOf("weekly", CLOSED_WEEK);
    expect(said).toBe("You won 2 deals. 2 commitments carry into this week.");
  });

  it("draws no sentence line for a week nobody counted or narrated", () => {
    const { container } = rtlRender(
      <LocaleProvider initial="en">
        <BriefGlance
          view="weekly"
          firstName="Ada"
          now={new Date(2026, 6, 5, 9, 0, 0)}
          day={readingsDay({})}
          week={undefined}
        />
      </LocaleProvider>,
    );
    expect(
      container.querySelector('[data-testid="glance-sentence"]'),
    ).toBeNull();
  });

  // The two views compose from different reads. Over the weekly the morning's
  // sentence would be describing today under a heading about a closed week.
  it("does not put the morning's sentence under the weekly's heading", () => {
    expect(sentenceOf("weekly", CLOSED_WEEK)).not.toBe(
      sentenceOf("morning", CLOSED_WEEK),
    );
  });

  // The paper keeps its name whichever week it shows; the ear names the week.
  it.each([
    ["the week just closed", "2026-07-06T09:00:00Z"],
    ["an earlier week", "2026-07-20T09:00:00Z"],
  ])("names the paper over %s, and the week's days in the ear", (_, now) => {
    rtlRender(
      <LocaleProvider initial="en">
        <BriefGlance
          view="weekly"
          firstName="Ada"
          now={new Date(now)}
          day={undefined}
          week={CLOSED_WEEK}
        />
      </LocaleProvider>,
    );
    expect(
      screen.getByRole("heading", {
        level: 1,
        name: englishCopy["brief.weekly.nameplate"],
      }),
    ).toBeTruthy();
    expect(screen.getByText(/29 June\s*[–-]\s*5 July/)).toBeTruthy();
  });

  // A week still in flight, or one that failed to read. The heading names the
  // view and claims nothing about it.
  it("draws no sentence at all over a week it has not read", () => {
    expect(sentenceOf("weekly", undefined)).toBeNull();
  });
});

// ── The opening block is two lines, and one of them is a control ──

describe("BriefGlance — the morning's head", () => {
  function renderMorning(briefedAt?: string) {
    const lead = waitingEmailRow();
    const day = readingsDay({}, [
      lead,
      meetingRow("next", false, "2026-09-03T15:00:00Z"),
    ]);
    // The dates are UTC days, so the reader reads them in UTC on any machine.
    rtlRender(
      <LocaleProvider initial="en">
        <ViewerZoneProvider zone="UTC">
          <BriefGlance
            view="morning"
            firstName="Ada"
            now={new Date("2026-09-03T08:00:00Z")}
            day={{
              ...day,
              focus: { items: [lead], total: 1, urgent_remaining: 0 },
            }}
            week={undefined}
            briefedAt={briefedAt}
          />
        </ViewerZoneProvider>
      </LocaleProvider>,
    );
    return lead;
  }

  it("leaves the day's counts to the card under it", () => {
    renderMorning();
    expect(screen.queryByTestId("glance-sentence")).toBeNull();
  });

  it("says the agent wrote the brief only when it was given the run", () => {
    renderMorning("2026-09-03T05:30:00Z");
    expect(screen.getByText(/^Prepared by Margince at /)).toBeTruthy();
    cleanup();
    renderMorning();
    expect(screen.queryByText(/^Prepared by Margince/)).toBeNull();
  });

  it("names the day a brief was prepared once it is not today", () => {
    renderMorning("2026-09-02T12:00:00Z");
    expect(
      screen.getByText(/^Prepared by Margince yesterday at /),
    ).toBeTruthy();
    cleanup();
    renderMorning("2026-08-30T12:00:00Z");
    expect(
      screen.getByText(/^Prepared by Margince on 30 Aug at /),
    ).toBeTruthy();
  });
});
