/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { cleanup, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";
import { LocaleProvider } from "../i18n";
import { en as englishCopy } from "../i18n/en";
import {
  type BriefSentence,
  Citations,
  type Cited,
  citationChips,
  type OpenReceipt,
  SentenceList,
} from "./citations";

// A citation names the record it rests on. The kind is what it falls back to,
// never what it prefers: a verdict citing an emailed promise rendered the bare
// word "activity" — the same label for every activity on the page — because the
// name was read only on the branch a reader could click.

function cited(entityType: Cited["entity_type"], id: string, name?: string) {
  return { entity_type: entityType, entity_id: id, name } satisfies Cited;
}

function renderCitations(evidence: Cited[], openable: boolean) {
  render(
    <LocaleProvider initial="en">
      <Citations
        evidence={evidence}
        onOpenRecord={openable ? vi.fn() : undefined}
      />
    </LocaleProvider>,
  );
}

afterEach(() => {
  cleanup();
});

describe("citationChips", () => {
  it("carries the name onto a chip the reader cannot open", () => {
    // `activity` has no detail route, so it is never openable — which is
    // exactly why the name has to reach it.
    expect(
      citationChips(
        [cited("activity", "a-1", "Slots for the pilot review")],
        () => false,
      ),
    ).toEqual([
      {
        openable: false,
        entityType: "activity",
        count: 1,
        name: "Slots for the pilot review",
      },
    ]);
  });

  it("drops the name once a chip stands for several records", () => {
    // One member's name over three activities claims the other two are that
    // thread as well. The count is the only honest label left.
    expect(
      citationChips(
        [
          cited("activity", "a-1", "Slots for the pilot review"),
          cited("activity", "a-2", "Contract questions"),
          cited("activity", "a-3"),
        ],
        () => false,
      ),
    ).toEqual([
      { openable: false, entityType: "activity", count: 3, name: undefined },
    ]);
  });

  it("counts a record cited twice once", () => {
    expect(
      citationChips(
        [cited("activity", "a-1", "Renewal"), cited("activity", "a-1")],
        () => false,
      ),
    ).toEqual([
      { openable: false, entityType: "activity", count: 1, name: "Renewal" },
    ]);
  });

  it("takes the name from whichever citation of that record carried one", () => {
    // The reverse order of the case above. The name rides the CITATION, not
    // the record, so nothing promises the first mention is the one that has
    // it — and dropping the repeat outright threw away the only name there
    // was, leaving the chip to render its bare kind.
    expect(
      citationChips(
        [cited("activity", "a-1"), cited("activity", "a-1", "Renewal")],
        () => false,
      ),
    ).toEqual([
      { openable: false, entityType: "activity", count: 1, name: "Renewal" },
    ]);
  });

  it("still refuses one member's name once the chip counts several", () => {
    // A late name must not reopen the group's mouth: the chip speaks for two
    // records here, and either name would claim the other is it.
    expect(
      citationChips(
        [
          cited("activity", "a-1"),
          cited("activity", "a-2"),
          cited("activity", "a-1", "Renewal"),
        ],
        () => false,
      ),
    ).toEqual([
      { openable: false, entityType: "activity", count: 2, name: undefined },
    ]);
  });
});

describe("Citations", () => {
  it("names an unopenable record instead of its kind", () => {
    renderCitations(
      [cited("activity", "a-1", "Slots for the pilot review")],
      true,
    );
    expect(screen.getByText("Slots for the pilot review")).toBeTruthy();
    expect(screen.queryByText("activity")).toBeNull();
  });

  it("falls back to the kind when the server sent no name", () => {
    // Nothing here invents a label: an unnamed record still says what kind of
    // record it is, which is what the reader had before.
    renderCitations([cited("activity", "a-1")], true);
    expect(screen.getByText("activity")).toBeTruthy();
  });

  it("keeps a grouped chip's count rather than one member's name", () => {
    renderCitations(
      [
        cited("activity", "a-1", "Slots for the pilot review"),
        cited("activity", "a-2", "Contract questions"),
      ],
      true,
    );
    expect(screen.getByText("2 activities")).toBeTruthy();
    expect(screen.queryByText("Slots for the pilot review")).toBeNull();
  });

  it("still names an openable record, and opens it", () => {
    // The behaviour the flat branch was missing has always held here; it is
    // pinned so the shared label cannot regress one side while fixing the
    // other.
    renderCitations([cited("deal", "d-1", "Fleet renewal 2027")], true);
    expect(
      screen.getByRole("button", { name: "Fleet renewal 2027" }),
    ).toBeTruthy();
  });

  it("renders a citation flat when the page cannot open anything", () => {
    // No onOpenRecord: every chip is unopenable, and a name is still a name.
    renderCitations([cited("deal", "d-1", "Fleet renewal 2027")], false);
    expect(screen.getByText("Fleet renewal 2027")).toBeTruthy();
    expect(screen.queryByRole("button")).toBeNull();
  });

  it("groups several receipts of one kind under a count", () => {
    // fact/profile_field are openable AND grouped: the chip opens the first and
    // the drawer's stepper reaches the rest, so the count must survive.
    render(
      <LocaleProvider initial="en">
        <Citations
          evidence={[
            cited("fact", "f-1", "Headcount"),
            cited("fact", "f-2", "Revenue"),
          ]}
          onOpenReceipt={vi.fn()}
        />
      </LocaleProvider>,
    );
    expect(screen.getByRole("button", { name: "2 facts" })).toBeTruthy();
  });
});

// A host that routes a deal may have no receipt drawer, and a fact chip there
// must not be a button that does nothing.
describe("which door a chip opens", () => {
  const evidence = [
    cited("deal", "d-1", "Fleet renewal 2027"),
    cited("contact", "c-1", "Anna Weber"),
    cited("fact", "f-1"),
    cited("profile_field", "p-1"),
    cited("fact", "f-1"),
  ];

  function renderDoors(doors: {
    onOpenRecord?: (entityType: string, entityId: string) => void;
    onOpenReceipt?: OpenReceipt;
  }) {
    render(
      <LocaleProvider initial="en">
        <Citations
          evidence={evidence}
          onOpenRecord={doors.onOpenRecord}
          onOpenReceipt={doors.onOpenReceipt}
        />
      </LocaleProvider>,
    );
  }

  it("opens a deal and a contact through the record door alone", async () => {
    const user = userEvent.setup();
    const onOpenRecord = vi.fn();
    renderDoors({ onOpenRecord });

    await user.click(
      screen.getByRole("button", { name: "Fleet renewal 2027" }),
    );
    await user.click(screen.getByRole("button", { name: "Anna Weber" }));
    expect(onOpenRecord.mock.calls).toEqual([
      ["deal", "d-1"],
      ["contact", "c-1"],
    ]);
    expect(screen.getByText("fact").tagName).toBe("SPAN");
    expect(
      screen.getByText(englishCopy["co.brief.cite.profile_field"]).tagName,
    ).toBe("SPAN");
    expect(screen.getAllByRole("button")).toHaveLength(2);
  });

  it("opens a fact and a profile field through the receipt door with the sentence's receipts", async () => {
    const user = userEvent.setup();
    const onOpenRecord = vi.fn();
    const onOpenReceipt = vi.fn();
    renderDoors({ onOpenRecord, onOpenReceipt });

    await user.click(screen.getByRole("button", { name: "fact" }));
    await user.click(
      screen.getByRole("button", {
        name: englishCopy["co.brief.cite.profile_field"],
      }),
    );
    const receipts = [
      { entityType: "fact", entityId: "f-1" },
      { entityType: "profile_field", entityId: "p-1" },
    ];
    expect(onOpenReceipt.mock.calls).toEqual([
      [{ entityType: "fact", entityId: "f-1" }, receipts],
      [{ entityType: "profile_field", entityId: "p-1" }, receipts],
    ]);
    expect(onOpenRecord).not.toHaveBeenCalled();
  });

  it("offers a receipted fact's receipt from its popover only where the host has the drawer", async () => {
    const user = userEvent.setup();
    const onOpenReceipt = vi.fn();
    const receipted: Cited = {
      ...cited("fact", "f-1", "Headcount"),
      quote: "Headcount is 240 across three offices.",
      origin: "Website",
    };
    render(
      <LocaleProvider initial="en">
        <Citations evidence={[receipted]} onOpenRecord={vi.fn()} />
      </LocaleProvider>,
    );
    await user.click(screen.getByRole("button", { name: "Headcount" }));
    expect(
      screen.getByText("Headcount is 240 across three offices."),
    ).toBeTruthy();
    expect(screen.queryByRole("button", { name: "Open record" })).toBeNull();
    cleanup();

    render(
      <LocaleProvider initial="en">
        <Citations evidence={[receipted]} onOpenReceipt={onOpenReceipt} />
      </LocaleProvider>,
    );
    await user.click(screen.getByRole("button", { name: "Headcount" }));
    await user.click(screen.getByRole("button", { name: "Open record" }));
    expect(onOpenReceipt).toHaveBeenCalledWith(
      { entityType: "fact", entityId: "f-1" },
      [{ entityType: "fact", entityId: "f-1" }],
    );
  });
});

describe("SentenceList leading claim", () => {
  function sentence(text: string, nature: BriefSentence["nature"]) {
    return { text, nature, evidence: [] } satisfies BriefSentence;
  }

  function renderList(sentences: BriefSentence[]) {
    render(
      <LocaleProvider initial="en">
        <SentenceList
          kind="summary"
          writtenBy="model"
          sentences={sentences}
          leadWithJudgement
        />
      </LocaleProvider>,
    );
  }

  it("puts the judgement first, whatever order it was written in", () => {
    // The facts are already on the cards above. What the block adds is what
    // Margince makes of them, so that is the sentence a scanner must meet.
    renderList([
      sentence("Two deals are open.", "fact"),
      sentence("The account is drifting.", "assessment"),
      sentence("Call them this week.", "recommendation"),
    ]);
    const lead = screen.getByText(/The account is drifting/);
    expect(lead.closest(".co-brief-lead")).not.toBeNull();
    // Promoted, never duplicated: the list under it holds the other two.
    expect(screen.getAllByRole("listitem")).toHaveLength(2);
  });

  it("leads with the first line when nothing judges", () => {
    // The deterministic fallback writes no assessments. An empty lead slot
    // would read as a sentence that failed to load.
    renderList([
      sentence("Two deals are open.", "fact"),
      sentence("They pay on time.", "fact"),
    ]);
    expect(
      screen.getByText(/Two deals are open/).closest(".co-brief-lead"),
    ).not.toBeNull();
    expect(screen.getAllByRole("listitem")).toHaveLength(1);
  });
});

describe("SentenceList sources", () => {
  const meeting: Cited = {
    entity_type: "activity",
    entity_id: "m-1",
    name: "Kickoff",
  };
  const deal: Cited = { entity_type: "deal", entity_id: "d-1", name: "Fleet" };
  function line(text: string, evidence: BriefSentence["evidence"]) {
    return { text, nature: "fact", evidence } satisfies BriefSentence;
  }
  function chipsUnder(text: string) {
    const item = screen.getByText(text, { exact: false }).closest("li");
    return item?.querySelectorAll(".co-brief-cite, .co-brief-cite-flat") ?? [];
  }

  it("draws a source once for consecutive lines that cite it", () => {
    render(
      <LocaleProvider initial="en">
        <SentenceList
          kind="summary"
          writtenBy="model"
          sentences={[
            line("Kickoff in 1 hour.", [meeting]),
            line("You last met today.", [meeting]),
            line("Fleet is in Qualified.", [meeting, deal]),
            line("Nothing else changed.", [meeting]),
          ]}
        />
      </LocaleProvider>,
    );
    expect(chipsUnder("Kickoff in 1 hour.")).toHaveLength(1);
    expect(chipsUnder("You last met today.")).toHaveLength(0);
    // A new source on a line is drawn; the repeated one beside it is not.
    expect(chipsUnder("Fleet is in Qualified.")).toHaveLength(1);
    // Only the line directly above counts: a reader scanning down meets it again.
    expect(chipsUnder("Nothing else changed.")).toHaveLength(0);
  });

  it("draws a source again once a line between cites something else", () => {
    render(
      <LocaleProvider initial="en">
        <SentenceList
          kind="summary"
          writtenBy="model"
          sentences={[
            line("Kickoff in 1 hour.", [meeting]),
            line("Fleet is open.", [deal]),
            line("They asked for a demo.", [meeting]),
          ]}
        />
      </LocaleProvider>,
    );
    expect(chipsUnder("They asked for a demo.")).toHaveLength(1);
  });

  it("keeps a source hidden through an unbroken run of lines citing it", () => {
    render(
      <LocaleProvider initial="en">
        <SentenceList
          kind="summary"
          writtenBy="model"
          sentences={[
            line("Kickoff in 1 hour.", [meeting]),
            line("Fleet is in Qualified.", [meeting, deal]),
            line("They asked for a demo.", [meeting]),
          ]}
        />
      </LocaleProvider>,
    );
    // Every line rests on the meeting, so it is drawn once, at the top.
    expect(chipsUnder("Fleet is in Qualified.")).toHaveLength(1);
    expect(chipsUnder("They asked for a demo.")).toHaveLength(0);
  });

  it("counts the lead's sources as the line above the first", () => {
    render(
      <LocaleProvider initial="en">
        <SentenceList
          kind="summary"
          writtenBy="model"
          leadWithJudgement
          sentences={[
            {
              text: "The account is drifting.",
              nature: "assessment",
              evidence: [meeting],
            },
            line("Kickoff in 1 hour.", [meeting]),
          ]}
        />
      </LocaleProvider>,
    );
    expect(chipsUnder("Kickoff in 1 hour.")).toHaveLength(0);
    const lead = screen
      .getByText(/The account is drifting/)
      .closest(".co-brief-lead");
    expect(
      lead?.querySelectorAll(".co-brief-cite, .co-brief-cite-flat"),
    ).toHaveLength(1);
  });
});

// A chip is the reader's receipt, and a receipt that only repeats the chip's
// kind is no receipt. Where the server sent the record's own words, the date
// they are dated and where they came from, resting on the chip opens exactly
// that — and never the kind word again.
describe("a citation's receipt", () => {
  const receipted: Cited = {
    ...cited("activity", "a-1", "Slots for the pilot review"),
    quote: "Two slots next week would work on our side.",
    at: "2026-05-01T09:00:00Z",
    origin: "Email you sent",
  };

  it("opens the record's own words and where they came from", async () => {
    const user = userEvent.setup();
    renderCitations([receipted], false);

    await user.click(
      screen.getByRole("button", { name: "Slots for the pilot review" }),
    );
    expect(
      screen.getByText("Two slots next week would work on our side."),
    ).toBeTruthy();
    // The origin and the date on one line, the date in the record's own
    // calendar rather than as the wire's instant.
    expect(screen.getByText("Email you sent · 01/05/2026")).toBeTruthy();
    // Nowhere to go: an activity has no page of its own, and a receipt that
    // offered one would be a button that does nothing.
    expect(screen.queryByRole("button", { name: "Open record" })).toBeNull();
  });

  it("never folds a receipted citation into a count", () => {
    // A count cannot quote: a chip for two activities that opened one
    // message's words would claim the other said the same.
    renderCitations(
      [
        receipted,
        {
          ...cited("activity", "a-2", "Contract questions"),
          origin: "Email you sent",
        },
      ],
      false,
    );
    expect(
      screen.getByRole("button", { name: "Slots for the pilot review" }),
    ).toBeTruthy();
    expect(
      screen.getByRole("button", { name: "Contract questions" }),
    ).toBeTruthy();
    expect(screen.queryByText("2 activities")).toBeNull();
  });

  it("offers the record from the receipt when it has a page", async () => {
    const user = userEvent.setup();
    const open = vi.fn();
    render(
      <LocaleProvider initial="en">
        <Citations
          evidence={[
            {
              ...cited("deal", "d-1", "Fleet renewal 2027"),
              at: "2026-03-14T09:00:00Z",
              origin: "Open deal, last worked",
            },
          ]}
          onOpenRecord={open}
        />
      </LocaleProvider>,
    );

    // The chip's own click opens the receipt, not the deal: a reader who
    // rested on it to check the claim must not be carried off the page.
    await user.click(
      screen.getByRole("button", { name: "Fleet renewal 2027" }),
    );
    expect(open).not.toHaveBeenCalled();
    expect(
      screen.getByText("Open deal, last worked · 14/03/2026"),
    ).toBeTruthy();

    await user.click(screen.getByRole("button", { name: "Open record" }));
    expect(open).toHaveBeenCalledWith("deal", "d-1");
  });
});

// Two receipted records of one kind are two chips — a receipt is never folded
// into a count — and two chips of one kind with no name to tell them apart
// are still two: keyed on the record each stands for, never on the kind.
describe("two nameless receipted records of one kind", () => {
  it("draw as two chips with keys of their own", () => {
    const warned = vi.spyOn(console, "error").mockImplementation(() => {});
    renderCitations(
      [
        {
          ...cited("activity", "a-1"),
          quote: "Two slots next week would work on our side.",
          at: "2026-08-03T14:20:00Z",
          origin: "Email they sent",
        },
        {
          ...cited("activity", "a-2"),
          quote: "Could you resend the pricing sheet before Friday?",
          at: "2026-08-04T09:05:00Z",
          origin: "Email they sent",
        },
      ],
      false,
    );
    expect(screen.getAllByRole("button", { name: /activity/ })).toHaveLength(2);
    const sameKey = warned.mock.calls.some((call) =>
      String(call[0]).includes("same key"),
    );
    warned.mockRestore();
    expect(sameKey).toBe(false);
  });
});

describe("a cited email known only by its day", () => {
  it("names the day and no clock", () => {
    const email: Cited = {
      entity_type: "activity",
      entity_id: "act-1",
      email_summary: {
        activity_id: "act-1",
        subject: "Translation fallback decision",
        preview: "Could you confirm which locale wins?",
        occurred_at: "2026-09-03T12:00:00Z",
        occurred_precision: "day",
        direction: "inbound",
        counterparty: "Frédéric de Gombert",
        attachment_count: 0,
        move: "needs_reply",
        display_status: "team",
        version: 1,
      },
    };
    render(
      <LocaleProvider initial="en">
        <Citations evidence={[email]} onOpenEmail={vi.fn()} />
      </LocaleProvider>,
    );
    const chip = screen.getByRole("button", {
      name: /Translation fallback decision/,
    });
    expect(chip.textContent).toContain("2026");
    expect(chip.textContent).not.toMatch(/\d{1,2}:\d{2}/);
  });
});

// Violet means AI, so only a model's sentences read in the voice.
describe("SentenceList voice", () => {
  const line = (text: string): BriefSentence => ({
    text,
    nature: "fact",
    evidence: [],
  });
  it("sets each sentence in the voice", () => {
    render(
      <LocaleProvider initial="en">
        <SentenceList
          kind="summary"
          writtenBy="model"
          sentences={[line("Win the pilot."), line("Bring the CFO.")]}
        />
      </LocaleProvider>,
    );
    const voiceOf = (text: string) =>
      screen.getByText(text).closest("[data-voice]");
    expect(voiceOf("Win the pilot.")?.tagName).toBe("LI");
    expect(voiceOf("Bring the CFO.")?.tagName).toBe("LI");
  });

  it("names the speaker once, on the first bubble of a list", () => {
    render(
      <LocaleProvider initial="en">
        <SentenceList
          kind="summary"
          writtenBy="model"
          sentences={[line("Win the pilot."), line("Bring the CFO.")]}
        />
      </LocaleProvider>,
    );
    const voiceOf = (text: string) =>
      screen.getByText(text).closest("[data-voice]");
    expect(
      voiceOf("Win the pilot.")?.querySelector(".voice-name"),
    ).not.toBeNull();
    expect(voiceOf("Bring the CFO.")?.querySelector(".voice-name")).toBeNull();
  });

  it("sets a rule's sentences as plain lines of one list, sources kept", () => {
    const { container } = render(
      <LocaleProvider initial="en">
        <SentenceList
          kind="summary"
          writtenBy="deterministic"
          sentences={[
            line("Two deals are open."),
            {
              text: "They pay on time.",
              evidence: [
                { entity_type: "deal", entity_id: "d-1", name: "Fleet" },
              ],
            },
          ]}
          leadWithJudgement
        />
      </LocaleProvider>,
    );
    expect(container.querySelector("[data-voice]")).toBeNull();
    expect(container.querySelector(".badge-ai")).toBeNull();
    expect(container.querySelector(".co-brief-lead")).toBeNull();
    const lines = screen.getAllByRole("listitem");
    expect(lines.map((item) => item.textContent)).toEqual([
      "Two deals are open.",
      "They pay on time.Fleet",
    ]);
  });

  it("keeps the voice while the writer is not named", () => {
    const { container } = render(
      <LocaleProvider initial="en">
        <SentenceList
          kind="summary"
          writtenBy={undefined}
          sentences={[line("Win the pilot.")]}
        />
      </LocaleProvider>,
    );
    expect(container.querySelector("[data-voice]")).not.toBeNull();
  });

  it("draws no chip on any bubble when quiet, the led one included", () => {
    const { container } = render(
      <LocaleProvider initial="en">
        <SentenceList
          kind="summary"
          writtenBy="model"
          sentences={[line("Win the pilot."), line("Bring the CFO.")]}
          leadWithJudgement
          quiet
        />
      </LocaleProvider>,
    );
    expect(container.querySelectorAll("[data-voice]")).toHaveLength(2);
    expect(container.querySelector(".voice-name")).toBeNull();
    // The lead is a note, so its speaker is still read.
    expect(screen.getByRole("note").textContent).toContain(
      englishCopy["voiceKind.summary"],
    );
  });
});
