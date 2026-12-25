/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { cleanup, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it } from "vitest";
import { en } from "../../i18n/en";
import { waitingEmailRow } from "../../testing/brief.fixtures";
import { render } from "../../testing/brief.testkit";
import { findRowMenu } from "../../testing/worklist.testkit";
import type { WorklistItem } from "./worklist.queries";
import { WorklistRow } from "./worklist.row";

// One row of the list: its second line, and what stands open under it.

afterEach(cleanup);

function item(over: Partial<WorklistItem> = {}): WorklistItem {
  return {
    occurred_precision: "instant",
    id: "row-1",
    source: "brief_item",
    category: "deals_at_risk",
    level: 2,
    title: "Turbinenbau retrofit",
    // REQUIRED on the wire, and `none` is a real value: this row costs nothing
    // to leave. A fixture that omitted it would be a payload the server cannot
    // send, and the row would print the key it composed from `undefined`.
    consequence: "none",
    because: [],
    actions: ["open"],
    dispositions: [],
    overdue: false,
    subject: {
      type: "deal",
      id: "01a05500-0000-7000-8000-0000000000da",
      label: "Turbinenbau retrofit",
    },
    ...over,
  };
}

function row(over: Partial<WorklistItem> = {}) {
  return <WorklistRow item={item(over)} owner="" />;
}

const MANY_REASONS: WorklistItem["because"] = [
  { kind: "quiet_days", value: { kind: "days", days: 21 } },
  { kind: "closing_soon" },
  { kind: "no_champion" },
  { kind: "pinned" },
];

const secondLine = (container: HTMLElement) =>
  container.querySelector(".work-row-detail")?.textContent;

describe("a row's second line", () => {
  it("says the one reason that tells more than the time and the title", () => {
    const { container } = render(row({ because: MANY_REASONS }));
    const line = secondLine(container);
    expect(line).toContain("no activity for 21 days");
    expect(line).not.toContain(en["worklist.because.closing_soon"]);
  });

  it("leaves out a reason the time says already", () => {
    const { container } = render(
      row({
        source: "task",
        title: "Send the offer",
        due_at: "2020-01-02T09:00:00Z",
        overdue: true,
        because: [{ kind: "overdue" }, { kind: "reminder_due" }],
      }),
    );
    expect(secondLine(container)).toBe("Send the offer");
  });

  it("leaves the deal's value and closing date to its details", () => {
    const { container } = render(
      row({
        deal: {
          amount_minor: 3_600_000,
          currency: "EUR",
          expected_close_date: "2027-01-30",
        },
        because: [
          {
            kind: "expected_revenue",
            value: { kind: "money", minor: 3_600_000, currency: "EUR" },
          },
        ],
      }),
    );
    expect(container.textContent).not.toMatch(/36,000|2027/);
  });

  it("never says how the row ranks, or what ignoring it costs", () => {
    const { container } = render(
      row({
        because: [
          { kind: "material" },
          { kind: "below_material" },
          { kind: "routine" },
          { kind: "no_next_step" },
        ],
        consequence: "deal_drifts",
        above_next: { comparator: "level" },
      }),
    );
    expect(secondLine(container)).toContain(
      en["worklist.because.no_next_step"],
    );
    expect(container.textContent).not.toMatch(
      new RegExp(en["worklist.because.routine"]),
    );
  });

  it("says that the reader keeps the row on top", () => {
    const { container } = render(row({ because: MANY_REASONS }));
    expect(secondLine(container)).toContain(en["worklist.pinnedMark"]);
  });

  it("says who shares the reply", () => {
    const { container } = render(
      row({
        owner: {
          kind: "shared",
          users: [
            { id: "alice", label: "Alice" },
            { id: "bob", label: "Bob" },
          ],
        },
      }),
    );
    expect(secondLine(container)).toContain(
      "Shared responsibility: Alice and Bob",
    );
  });
});

describe("the way to the record", () => {
  it("is one line of the menu, as the title opens the details", async () => {
    render(row());
    await userEvent.setup().click(await findRowMenu());
    expect(
      screen
        .getByRole("link", { name: en["notifications.action.openDeal"] })
        .getAttribute("href"),
    ).toContain("01a05500-0000-7000-8000-0000000000da");
    expect(
      screen.queryByRole("link", { name: en["worklist.verb.open"] }),
    ).toBeNull();
  });

  // The name of a mail row opens the mail, so its records are menu lines.
  it("is a menu line on a row that opens its message", async () => {
    render(
      <WorklistRow item={waitingEmailRow()} owner="" onOpenEmail={() => {}} />,
    );
    await userEvent.setup().click(await findRowMenu());
    expect(
      screen.getAllByRole("link", { name: /^Open (contact|deal|company)$/ })
        .length,
    ).toBeGreaterThan(0);
  });
});

it("keeps each recipient's status open under the row", () => {
  render(
    row({
      source: "task",
      category: "tasks",
      title: "Send the recording",
      promise_recipients: [
        {
          claim_id: "claim-a",
          contact_id: "a",
          display_name: "Ines Huber",
          status: "done",
        },
        {
          claim_id: "claim-b",
          contact_id: "b",
          display_name: "Morgan Recipient",
          status: "open",
        },
        {
          claim_id: "claim-c",
          contact_id: "c",
          display_name: "Pat Buyer",
          status: "dismissed",
        },
      ],
    }),
  );
  const entries = within(
    screen.getByRole("list", { name: en["worklist.recipients.label"] }),
  ).getAllByRole("listitem");
  expect(entries).toHaveLength(3);
  expect(entries[0]).toHaveTextContent("Ines Huber");
  expect(entries[0]).toHaveTextContent(en["worklist.recipients.done"]);
  expect(entries[1]).toHaveTextContent("Morgan Recipient");
  expect(entries[1]).toHaveTextContent(en["worklist.recipients.open"]);
  expect(entries[2]).toHaveTextContent("Pat Buyer");
  expect(entries[2]).toHaveTextContent(en["worklist.recipients.dismissed"]);
});

it("does not claim that unavailable recipients are an empty campaign", () => {
  render(row({ source: "task", promise_recipients: undefined }));
  expect(
    screen.queryByRole("list", { name: en["worklist.recipients.label"] }),
  ).not.toBeInTheDocument();
});

it("opens an earlier assessment under the row, and closes it again", async () => {
  const user = userEvent.setup();
  render(
    row({
      verdict: {
        source: "deal_status",
        standing: "drifting",
        line: "The buyer has not answered the proposal.",
      },
      title: "Agree a next step",
    }),
  );
  expect(screen.queryByText(/not answered the proposal/)).toBeNull();
  await user.click(await findRowMenu());
  await user.click(
    screen.getByRole("button", { name: en["worklist.verdict.believes"] }),
  );
  expect(screen.getByText(/not answered the proposal/)).toBeVisible();
  await user.click(await findRowMenu());
  await user.click(
    screen.getByRole("button", { name: en["worklist.verdict.hide"] }),
  );
  expect(screen.queryByText(/not answered the proposal/)).toBeNull();
});
