// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";

import { readFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";
import {
  cleanup,
  fireEvent,
  render,
  screen,
  within,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";
import { en } from "../i18n/en";
import { Button } from "./atoms";
import {
  ClampedText,
  FOCUS_SIGNAL_LIMIT,
  FocusCard,
  type FocusSignal,
  type FocusStatus,
  type FocusStep,
  rankFocusSteps,
  withDoors,
} from "./focuscard";
import { FocusCardSkeleton } from "./focuscard.skeleton";

const here = dirname(fileURLToPath(import.meta.url));

afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
});

const status: FocusStatus = {
  word: "Slipping",
  tone: "warning",
  driver: "No meeting",
};

function step(over: Partial<FocusStep> & Pick<FocusStep, "key">): FocusStep {
  return { kind: "task", title: over.key, ...over };
}

describe("the status line's receipts", () => {
  const receipts = <span>Call · 2 Dec</span>;

  it("names the row the driver cites after the driver", () => {
    render(
      <FocusCard status={status} receipts={receipts} receiptIds={["a-2"]} />,
    );
    expect(document.querySelector(".focus-card-receipts")).not.toBeNull();
  });

  it("leaves the row out when the evidence already quotes it", () => {
    render(
      <FocusCard
        status={status}
        receipts={receipts}
        receiptIds={["a-2"]}
        evidence={{ head: "Call · 2 Dec", quote: "Rollout", activityId: "a-2" }}
      />,
    );
    expect(document.querySelector(".focus-card-receipts")).toBeNull();
  });
});

describe("the step's link to what it was read from", () => {
  const based = step({
    key: "quiet",
    sub: "No reply in 13 days.",
    insight: <span>Based on Re: rollout</span>,
    insightIds: ["a-3"],
  });

  it("stays in the step's sentence while the evidence quotes another row", () => {
    render(
      <FocusCard
        status={status}
        steps={[based]}
        evidence={{ head: "Email · 25 Nov", quote: "Hallo", activityId: "a-9" }}
      />,
    );
    expect(screen.getByText("Based on Re: rollout")).toBeVisible();
  });

  it("goes when the evidence below already quotes that row", () => {
    render(
      <FocusCard
        status={status}
        steps={[based]}
        evidence={{ head: "Email · 25 Nov", quote: "Hallo", activityId: "a-3" }}
      />,
    );
    expect(screen.queryByText("Based on Re: rollout")).toBeNull();
  });
});

describe("the evidence", () => {
  it("opens from its byline, naming the verb as a tip", async () => {
    const onOpen = vi.fn();
    render(
      <FocusCard
        status={status}
        evidence={{
          head: "Email · 25 Nov",
          quote: "Hallo",
          onOpen,
          openLabel: "Open in History",
        }}
      />,
    );
    await userEvent.click(
      screen.getByRole("button", { name: /Email · 25 Nov/ }),
    );
    expect(onOpen).toHaveBeenCalledOnce();
  });

  it("offers no door when the page cannot open it", () => {
    render(
      <FocusCard
        status={status}
        evidence={{ head: "Email · 25 Nov", quote: "Hallo" }}
      />,
    );
    expect(screen.getByText(/Email · 25 Nov/)).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: /Email · 25 Nov/ })).toBeNull();
  });
});

describe("the Focus card's step slot", () => {
  it("ranks a due move over what came in, and what came in over a task", () => {
    const ranked = rankFocusSteps([
      step({ key: "task" }),
      step({ key: "mail", kind: "inbound" }),
      step({ key: "move", kind: "urgent" }),
    ]);
    expect(ranked.map((each) => each.key)).toEqual(["move", "mail", "task"]);
  });

  it("keeps the caller's order between two of one kind", () => {
    const ranked = rankFocusSteps([
      step({ key: "first" }),
      step({ key: "second" }),
    ]);
    expect(ranked.map((each) => each.key)).toEqual(["first", "second"]);
  });

  it("puts the best step in the slot and the rest behind +N more", () => {
    render(
      <FocusCard
        status={status}
        steps={[
          step({ key: "Reply to Dana", kind: "inbound" }),
          step({ key: "Book the meeting", kind: "urgent" }),
        ]}
      />,
    );
    const slot = document.querySelector(".focus-card-move");
    expect(slot).toHaveTextContent("Book the meeting");
    expect(screen.getByText("+1 more")).toBeInTheDocument();
  });

  it("says no step is set and offers the caller's verb", () => {
    render(<FocusCard status={status} add={<Button>Add task</Button>} />);
    expect(screen.getByText(en["standing.next.none"])).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Add task" })).toBeVisible();
  });

  it("draws no step slot for a record with none by nature", () => {
    render(<FocusCard status={status} empty={null} />);
    expect(screen.queryByText(en["standing.next.none"])).toBeNull();
    expect(document.querySelector(".focus-card-step")).toBeNull();
  });
});

describe("a reader who may not act", () => {
  it("reads a statement where the verbs were, and keeps the set-aside", () => {
    const onSnooze = vi.fn();
    render(
      <FocusCard
        status={status}
        statement="You can view this deal but not change it."
        steps={[
          step({
            key: "Book the meeting",
            kind: "urgent",
            action: <Button>Create follow-up</Button>,
            snooze: { onSnooze },
          }),
          step({
            key: "mail",
            kind: "inbound",
            action: <Button>Create task</Button>,
          }),
        ]}
      />,
    );
    expect(
      screen.getByText("You can view this deal but not change it."),
    ).toBeInTheDocument();
    expect(
      screen.queryByRole("button", { name: "Create follow-up" }),
    ).toBeNull();
    expect(screen.queryByRole("button", { name: "Create task" })).toBeNull();
    screen.getByRole("button", { name: en["standing.next.snooze"] }).click();
    expect(onSnooze).toHaveBeenCalledOnce();
  });

  it("keeps a verb that only opens a place beside the statement", () => {
    render(
      <FocusCard
        status={status}
        statement="You can view this account but not change it."
        steps={[
          step({
            key: "Staff the case",
            kind: "urgent",
            open: <Button>Open the deal</Button>,
            action: <Button>Log something</Button>,
          }),
        ]}
      />,
    );
    expect(screen.getByRole("button", { name: "Open the deal" })).toBeVisible();
    expect(screen.queryByRole("button", { name: "Log something" })).toBeNull();
  });

  it("keeps the set-aside open to a reader whose verb is locked", async () => {
    const user = userEvent.setup();
    const onSnooze = vi.fn();
    render(
      <FocusCard
        status={status}
        steps={[
          step({
            key: "Dana has gone quiet",
            action: (
              <Button reason="Ask Lena for edit access.">Draft email</Button>
            ),
            snooze: {
              onSnooze,
              label: "Hide for me",
              hint: "Hides this card only for you.",
            },
          }),
        ]}
      />,
    );
    const hide = screen.getByRole("button", { name: "Hide for me" });
    expect(hide).toBeEnabled();
    expect(screen.queryByRole("tooltip")).toBeNull();
    hide.focus();
    expect(await screen.findByRole("tooltip")).toHaveTextContent(
      "Hides this card only for you.",
    );
    await user.click(hide);
    expect(onSnooze).toHaveBeenCalledOnce();
  });

  it("offers no Add with nothing next", () => {
    render(
      <FocusCard
        status={status}
        statement="This deal is archived and takes no changes."
        add={<Button>Add task</Button>}
      />,
    );
    expect(screen.queryByRole("button", { name: "Add task" })).toBeNull();
    expect(
      screen.getByText("This deal is archived and takes no changes."),
    ).toBeInTheDocument();
  });
});

describe("the status line", () => {
  it("is the card's heading, with the driver beside the word", () => {
    render(<FocusCard status={status} empty={null} />);
    const heading = screen.getByRole("heading", { level: 2 });
    expect(heading).toHaveTextContent("Slipping");
    expect(heading).toHaveTextContent("No meeting");
    expect(screen.getByRole("region")).toHaveAccessibleName(
      "Slipping No meeting",
    );
  });

  it("labels the source only when a model wrote it", () => {
    const { rerender } = render(<FocusCard status={status} empty={null} />);
    expect(screen.queryByText(/Margince ·/)).toBeNull();
    expect(document.querySelector(".focus-card-head .badge")).toBeNull();
    rerender(<FocusCard status={status} empty={null} modelSources={3} />);
    expect(screen.getByText("Margince · 3 sources")).toBeInTheDocument();
  });
});

describe("the signals", () => {
  const many: FocusSignal[] = ["a", "b", "c", "d", "e"].map((key) => ({
    key,
    label: `Label ${key}`,
    value: `Value ${key}`,
  }));

  it("shows at most four", () => {
    render(<FocusCard status={status} empty={null} signals={many} />);
    const strip = screen.getByRole("region", { name: en["focus.signals"] });
    expect(within(strip).getAllByText(/^Label /)).toHaveLength(
      FOCUS_SIGNAL_LIMIT,
    );
    expect(screen.queryByText("Label e")).toBeNull();
  });

  it("lights the signal the status rests on, and none for an unjudged status", () => {
    const { rerender } = render(
      <FocusCard status={status} empty={null} signals={many} driving="c" />,
    );
    const lit = document.querySelectorAll(".focus-card-signal[data-driving]");
    expect(lit).toHaveLength(1);
    expect(lit[0]).toHaveTextContent("Value c");
    rerender(
      <FocusCard
        status={{ word: "Not assessed", tone: "neutral" }}
        empty={null}
        signals={many}
        driving="c"
      />,
    );
    expect(
      document.querySelectorAll(".focus-card-signal[data-driving]"),
    ).toHaveLength(0);
  });

  it("opens where a signal's rows are, as a button or a link", () => {
    const onOpen = vi.fn();
    render(
      <FocusCard
        status={status}
        empty={null}
        signals={withDoors(many.slice(0, 3), {
          a: { onOpen },
          b: { href: "#/deals/d-1" },
        })}
      />,
    );
    fireEvent.click(screen.getByRole("button", { name: en["stat.open"] }));
    expect(onOpen).toHaveBeenCalledOnce();
    expect(screen.getByRole("link", { name: en["stat.open"] })).toHaveAttribute(
      "href",
      "/#/deals/d-1",
    );
  });

  it("draws no strip with no signal", () => {
    render(<FocusCard status={status} empty={null} />);
    expect(
      screen.queryByRole("region", { name: en["focus.signals"] }),
    ).toBeNull();
  });
});

describe("text held to two lines", () => {
  it("opens in place when clipped, and closes again", () => {
    // happy-dom lays nothing out: the text reads as taller than its box.
    vi.spyOn(HTMLElement.prototype, "scrollHeight", "get").mockImplementation(
      function (this: HTMLElement) {
        return this.classList.contains("clamped-text") ? 80 : 0;
      },
    );
    render(
      <ClampedText
        text="The board stayed with their supplier."
        className="note"
      />,
    );
    const text = screen.getByText(/stayed with their supplier/);
    expect(text).toHaveAttribute("data-clamped");
    const more = screen.getByRole("button", { name: en["standing.noteMore"] });
    expect(more).toHaveAttribute("aria-controls", text.id);
    fireEvent.click(more);
    expect(text).not.toHaveAttribute("data-clamped");
    fireEvent.click(
      screen.getByRole("button", { name: en["standing.noteLess"] }),
    );
    expect(text).toHaveAttribute("data-clamped");
  });

  it("offers no control for text that fits", () => {
    render(<ClampedText text="Budget frozen" className="note" />);
    expect(screen.queryByRole("button")).toBeNull();
  });

  // happy-dom loads no stylesheet, so the two-line cut is read off the sheet.
  it("cuts clamped text at two lines", () => {
    const css = readFileSync(join(here, "focuscard.css"), "utf8");
    const lines = /\.clamped-text\s*\{([^}]*)\}/.exec(css);
    expect(lines?.[1]).toMatch(/--clamp-lines:\s*2;/);
    const rule = /\.clamped-text\[data-clamped\]\s*\{([^}]*)\}/.exec(css);
    expect(rule?.[1]).toMatch(/(?:^|[\s;])line-clamp:\s*var\(--clamp-lines\);/);
    expect(rule?.[1]).toMatch(/-webkit-line-clamp:\s*var\(--clamp-lines\);/);
    expect(rule?.[1]).toMatch(/display:\s*-webkit-box;/);
    expect(rule?.[1]).toMatch(/-webkit-box-orient:\s*vertical;/);
    expect(rule?.[1]).toMatch(/overflow:\s*hidden;/);
  });
});

describe("the card's light", () => {
  it("takes the light the caller names over the word's own tone", () => {
    const { container } = render(
      <FocusCard status={{ ...status, tone: "neutral" }} light="danger" />,
    );
    expect(container.querySelector(".focus-card")).toHaveAttribute(
      "data-light",
      "danger",
    );
  });

  it("leaves a neutral status unlit", () => {
    const { container } = render(
      <FocusCard status={{ ...status, tone: "neutral" }} />,
    );
    expect(container.querySelector(".focus-card")).toHaveAttribute(
      "data-light",
      "neutral",
    );
  });
});

describe("the Focus card skeleton", () => {
  it("is one pending region that says the record is loading", () => {
    render(<FocusCardSkeleton />);
    const region = screen.getByRole("status");
    expect(region).toHaveAttribute("aria-busy", "true");
    expect(region).toHaveTextContent(en["common.loading"]);
  });
});

describe("the verb row", () => {
  const more = { count: 2, onOpen: () => undefined };
  const move = step({
    key: "Send the offer",
    kind: "urgent",
    action: <Button>Send follow-up</Button>,
    open: <Button>Open thread</Button>,
    snooze: { onSnooze: () => undefined },
  });

  it("draws the step's verbs and the other tasks on a record page", () => {
    render(<FocusCard status={status} steps={[move]} more={more} />);
    expect(
      screen.getByRole("button", { name: "Send follow-up" }),
    ).toBeVisible();
    expect(screen.getByRole("button", { name: "Open thread" })).toBeVisible();
    expect(
      screen.getByRole("button", { name: en["standing.next.snooze"] }),
    ).toBeVisible();
    expect(document.querySelector(".focus-card-verbs")).not.toBeNull();
  });

  it("draws the readings alone, with no head, step or wash, for a surface that holds the verbs", () => {
    const { container } = render(
      <FocusCard
        status={status}
        steps={[move]}
        more={more}
        signals={[{ key: "stage", label: "Stage", value: "Negotiation" }]}
        timeline={<p>The deal's time</p>}
        part="readings"
      />,
    );
    expect(screen.getByText("Negotiation")).toBeVisible();
    expect(screen.getByText("The deal's time")).toBeVisible();
    expect(screen.queryByRole("heading")).toBeNull();
    expect(screen.queryByText("Send the offer")).toBeNull();
    expect(screen.queryByRole("button", { name: "Send follow-up" })).toBeNull();
    const card = container.querySelector(".focus-card");
    expect(card?.getAttribute("data-light")).toBe("neutral");
    expect(card?.querySelector(".focus-card-light")).toBeNull();
  });

  it("sets the readings as one paragraph, with no card and no timeline, for a page printed as text", () => {
    const { container } = render(
      <FocusCard
        status={status}
        steps={[move]}
        signals={[
          { key: "stage", label: "Stage", value: "Negotiation" },
          {
            key: "owe",
            label: "You owe",
            value: "1 commitment",
            detail: "1 overdue",
            sentence: "You owe one commitment, and it is overdue.",
          },
          { key: "fit", label: "Score", value: "0", sentence: null },
        ]}
        timeline={<p>The deal's time</p>}
        part="prose"
      />,
    );
    expect(container.querySelector(".focus-card")).toBeNull();
    expect(screen.queryByText("The deal's time")).toBeNull();
    expect(container.querySelector("p")?.textContent).toBe(
      "Stage: Negotiation. You owe one commitment, and it is\xa0overdue.",
    );
  });
});
