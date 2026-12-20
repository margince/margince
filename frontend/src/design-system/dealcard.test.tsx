/** @vitest-environment happy-dom */
import {
  act,
  cleanup,
  fireEvent,
  render,
  screen,
  within,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import "@testing-library/jest-dom/vitest";
import ages from "../../../backend/internal/shared/kernel/elapsed/testdata/ages.json";
import { browserZone } from "../format/timezone";
import { LocaleProvider } from "../i18n";
import { en as englishCopy } from "../i18n/en";
import { Button } from "./button";
import { DealCard } from "./dealcard";
import { armHoverIntent, takeHoverClock } from "./hoverintent-testing";
import type { BoardDeal } from "./pipelineboard";
import { stubLineClamp } from "./tooltip-testing";

beforeEach(() => {
  vi.useFakeTimers();
  vi.setSystemTime(new Date("2026-06-10T12:00:00Z"));
});
afterEach(() => {
  cleanup();
  vi.useRealTimers();
});

function closes(closeDate: string): string {
  const deal: BoardDeal = {
    id: "d1",
    name: "ERP connector",
    company: "",
    companyId: "",
    valueMinor: 100_000,
    currency: "EUR",
    idleSince: "2026-09-15T12:00:00Z",
    measuredAt: Date.parse("2026-09-15T12:00:00Z"),
    closeDate,
  };
  render(
    <LocaleProvider initial="en">
      <DealCard deal={deal} href="#/deals/d1" zone={browserZone()} />
    </LocaleProvider>,
  );
  return screen.getByText(/^closes /).textContent ?? "";
}

describe("DealCard close date", () => {
  it("names the year of a close date in another year", () => {
    expect(closes("2027-03-04")).toBe("closes 4 Mar 2027");
  });

  it("says an open deal past its close day is overdue, in place of the day", () => {
    const deal: BoardDeal = {
      id: "d1",
      name: "ERP connector",
      company: "",
      companyId: "",
      valueMinor: 100_000,
      currency: "EUR",
      idleSince: "2026-09-15T12:00:00Z",
      measuredAt: Date.parse("2026-09-15T12:00:00Z"),
      closeDate: "2026-09-10",
    };
    render(
      <LocaleProvider initial="en">
        <DealCard deal={deal} href="#/deals/d1" zone="UTC" />
      </LocaleProvider>,
    );
    expect(screen.getByText("Overdue 5 days")).toBeInTheDocument();
    expect(screen.queryByText(/^closes /)).not.toBeInTheDocument();
  });

  it("leaves the year off a close date in this year", () => {
    expect(closes("2026-11-03")).toBe("closes 3 Nov");
  });

  it("says nothing in the signal slot of an open deal with no close day", () => {
    render(
      <LocaleProvider initial="en">
        <DealCard
          deal={{
            id: "d1",
            name: "ERP connector",
            company: "",
            companyId: "",
            valueMinor: 100_000,
            currency: "EUR",
            idleSince: "2026-09-15T12:00:00Z",
            measuredAt: Date.parse("2026-09-15T12:00:00Z"),
          }}
          href="#/deals/d1"
          zone="UTC"
        />
      </LocaleProvider>,
    );
    expect(document.querySelector(".deal-closes")).toBeNull();
    expect(screen.queryByText(englishCopy["deal.undated"])).toBeNull();
  });
});

describe("DealCard amount", () => {
  it("masks an amount the reader may not read, rather than drawing the dash", () => {
    render(
      <LocaleProvider initial="en">
        <DealCard
          deal={{
            id: "d1",
            name: "ERP connector",
            company: "",
            companyId: "",
            valueMinor: null,
            currency: null,
            valueWithheld: true,
            idleSince: "2026-06-01T12:00:00Z",
            measuredAt: Date.parse("2026-06-10T12:00:00Z"),
          }}
          href="#/deals/d1"
          zone="UTC"
        />
      </LocaleProvider>,
    );
    const value = document.querySelector(".deal-value");
    expect(value).toHaveTextContent(englishCopy["state.withheld"]);
    expect(value).not.toHaveTextContent("—");
  });
});

describe("DealCard withheld marks", () => {
  it.each([
    ["company", ".deal-company"],
    ["amount", ".deal-value"],
  ])("opens the deal from a press on the withheld %s", (_, slot) => {
    const opened = vi.fn((event: React.MouseEvent) => event.preventDefault());
    render(
      <LocaleProvider initial="en">
        <DealCard
          deal={{
            id: "d1",
            name: "ERP connector",
            company: "",
            companyId: "",
            companyWithheld: true,
            valueMinor: null,
            currency: null,
            valueWithheld: true,
            idleSince: "2026-06-01T12:00:00Z",
            measuredAt: Date.parse("2026-06-10T12:00:00Z"),
          }}
          href="#/deals/d1"
          zone="UTC"
          onOpen={(_deal, event) => opened(event)}
        />
      </LocaleProvider>,
    );
    const mark = document.querySelector(`${slot} .withheld-mark`);
    if (!mark) throw new Error(`no withheld mark in ${slot}`);
    fireEvent.click(mark);
    expect(opened).toHaveBeenCalledTimes(1);
  });
});

describe("DealCard on a closed deal", () => {
  function closedCard(closedAt: string | null): string {
    render(
      <LocaleProvider initial="en">
        <DealCard
          deal={{
            id: "d1",
            name: "ERP connector",
            company: "",
            companyId: "",
            valueMinor: 100_000,
            currency: "EUR",
            idleSince: "2026-05-15T12:00:00Z",
            measuredAt: Date.parse("2026-06-10T12:00:00Z"),
            closedAt,
          }}
          href="#/deals/d1"
          zone="UTC"
        />
      </LocaleProvider>,
    );
    return document.querySelector(".deal-closes")?.textContent ?? "";
  }

  it("says the day it closed", () => {
    expect(closedCard("2026-05-13T12:00:00Z")).toBe("closed 13 May");
  });

  it("names the year of a close in another year", () => {
    expect(closedCard("2020-01-01T12:00:00Z")).toBe("closed 1 Jan 2020");
  });

  it("claims no day an imported close does not carry", () => {
    expect(closedCard(null)).toBe(englishCopy["deal.undated"]);
  });
});

describe("deal ages agree with the server calendar", () => {
  it.each(ages)("$name", ({ at, now, zone, days }) => {
    const measuredAt = Date.parse(now);
    const deal: BoardDeal = {
      id: "d1",
      name: "Company A expansion",
      company: "",
      companyId: "",
      valueMinor: null,
      currency: null,
      idleSince: at,
      measuredAt,
      stalled: true,
      lastEmail: { at, measuredAt, precision: "instant", direction: "inbound" },
    };
    render(
      <LocaleProvider initial="en">
        <DealCard deal={deal} href="#/deals/d1" zone={zone} />
      </LocaleProvider>,
    );
    const idle = days === 1 ? "1 day" : `${days} days`;
    expect(screen.getByText(`Stalled, idle ${idle}`)).toBeInTheDocument();
    if (days > 0) {
      expect(screen.getByText(`${days} d ago`)).toBeInTheDocument();
    } else {
      expect(screen.queryByText(/d ago$/)).not.toBeInTheDocument();
    }
  });
});

describe("DealCard menu", () => {
  const quiet: BoardDeal = {
    id: "d1",
    name: "ERP connector",
    company: "",
    companyId: "",
    valueMinor: 100_000,
    currency: "EUR",
    idleSince: "2026-06-01T12:00:00Z",
    measuredAt: Date.parse("2026-06-10T12:00:00Z"),
  };
  const onOpen = vi.fn();
  const onCopy = vi.fn();
  // A press on the trigger never settles under the fake clock above.
  beforeEach(() => {
    vi.useRealTimers();
  });
  afterEach(() => {
    onOpen.mockReset();
    onCopy.mockReset();
  });

  function renderCard(deal: BoardDeal) {
    return render(
      <LocaleProvider initial="en">
        <DealCard
          deal={deal}
          href="#/deals/d1"
          zone={browserZone()}
          onOpen={onOpen}
          actions={{
            onSummary: () => undefined,
            menu: <Button onClick={onCopy}>Copy link</Button>,
          }}
        />
      </LocaleProvider>,
    );
  }

  // The summary lives in the menu; the head holds the menu alone.
  it("ends the head with a menu named for its deal", () => {
    const { container } = renderCard(quiet);
    const head = container.querySelector<HTMLElement>(".deal-head");
    if (!head) throw new Error("the card drew no head");
    const buttons = within(head).getAllByRole("button");
    expect(buttons.map((button) => button.getAttribute("aria-label"))).toEqual([
      "More actions for ERP connector",
    ]);
  });

  it("draws the menu alone", () => {
    render(
      <LocaleProvider initial="en">
        <DealCard
          deal={quiet}
          href="#/deals/d1"
          zone={browserZone()}
          actions={{ menu: <Button>Copy link</Button> }}
        />
      </LocaleProvider>,
    );
    expect(
      screen.getByRole("button", { name: "More actions for ERP connector" }),
    ).toBeInTheDocument();
  });

  it("offers a staged card no menu", () => {
    renderCard({ ...quiet, staged: true });
    expect(
      screen.queryByRole("button", { name: /^More actions for/ }),
    ).toBeNull();
  });

  it("opens its items and runs one without opening the deal", async () => {
    const user = userEvent.setup();
    renderCard(quiet);
    const trigger = screen.getByRole("button", {
      name: "More actions for ERP connector",
    });
    await user.click(trigger);
    expect(trigger).toHaveAttribute("aria-expanded", "true");
    await user.click(screen.getByRole("button", { name: "Copy link" }));
    expect(onCopy).toHaveBeenCalledTimes(1);
    expect(onOpen).not.toHaveBeenCalled();
    expect(window.location.hash).toBe("");
  });
});

describe("DealCard name held to two lines", () => {
  const LONG_NAME =
    "Group-wide ERP connector rollout for the northern distribution centres, phase two of three";

  function nameLink(name: string): HTMLElement {
    render(
      <LocaleProvider initial="en">
        <DealCard
          deal={{
            id: "d1",
            name,
            company: "",
            companyId: "",
            valueMinor: 100_000,
            currency: "EUR",
            idleSince: "2026-06-01T12:00:00Z",
            measuredAt: Date.parse("2026-06-10T12:00:00Z"),
          }}
          href="#/deals/d1"
          zone="UTC"
        />
      </LocaleProvider>,
    );
    return screen.getByRole("link", { name });
  }

  afterEach(() => {
    vi.restoreAllMocks();
  });

  it("shows the whole name when focus reaches the link, and Escape hides it", () => {
    stubLineClamp({ lines: "2", scroll: 72, client: 40 });
    const link = nameLink(LONG_NAME);

    act(() => link.focus());

    const tip = screen.getByRole("tooltip");
    expect(tip).toHaveTextContent(LONG_NAME);
    expect(link).not.toHaveAttribute("aria-describedby");
    fireEvent.keyDown(link, { key: "Escape" });
    expect(screen.queryByRole("tooltip")).toBeNull();
    expect(link).toHaveFocus();
  });

  it("shows the whole name when the pointer rests on it", () => {
    takeHoverClock();
    armHoverIntent();
    stubLineClamp({ lines: "2", scroll: 72, client: 40 });
    const link = nameLink(LONG_NAME);

    fireEvent.pointerEnter(within(link).getByText(LONG_NAME));
    act(() => {
      vi.advanceTimersByTime(10_000);
    });

    expect(screen.getByRole("tooltip")).toHaveTextContent(LONG_NAME);
  });

  it("raises no tip over a name the two lines hold whole", () => {
    stubLineClamp({ lines: "2", scroll: 40, client: 40 });
    const link = nameLink("ERP connector");

    act(() => link.focus());

    expect(screen.queryByRole("tooltip")).toBeNull();
  });

  it("raises no tip when a press, not the keyboard, focused the link", () => {
    stubLineClamp({ lines: "2", scroll: 72, client: 40 });
    focusFromPointer();
    const link = nameLink(LONG_NAME);

    act(() => link.focus());

    expect(screen.queryByRole("tooltip")).toBeNull();
  });

  it("takes a hover's tip down as the pointer leaves a link a press focused", () => {
    takeHoverClock();
    armHoverIntent();
    stubLineClamp({ lines: "2", scroll: 72, client: 40 });
    focusFromPointer();
    const link = nameLink(LONG_NAME);
    const name = within(link).getByText(LONG_NAME);
    act(() => link.focus());
    fireEvent.pointerEnter(name);
    act(() => {
      vi.advanceTimersByTime(10_000);
    });
    expect(screen.getByRole("tooltip")).toBeInTheDocument();

    fireEvent.pointerLeave(name);

    expect(screen.queryByRole("tooltip")).toBeNull();
  });
});

// happy-dom matches `:focus-visible` on every focus; a pointer's focus in a
// browser does not.
function focusFromPointer() {
  const matches = Element.prototype.matches;
  vi.spyOn(Element.prototype, "matches").mockImplementation(function (
    this: Element,
    selector: string,
  ) {
    if (selector === ":focus-visible") return false;
    if (selector === ":focus:not(:focus-visible)") {
      return matches.call(this, ":focus");
    }
    return matches.call(this, selector);
  });
}
