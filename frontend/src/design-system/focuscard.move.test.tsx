// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { cleanup, render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it } from "vitest";
import { en } from "../i18n/en";
import { FocusCard, type FocusStatus, type FocusStep } from "./focuscard";
import { wholeEnd } from "./voiceend";

afterEach(cleanup);

const status: FocusStatus = {
  word: "Gone quiet",
  tone: "danger",
  driver: "Only you have written.",
};
const step: FocusStep = {
  key: "quiet",
  kind: "task",
  title: "No reply for 132 days",
  why: "Margince flags this after 7 days.",
};
const verb = <button type="button">Draft</button>;
const measures = <p>The readings</p>;
const SUGGESTED = en["voiceKind.suggestion"];
const INSIGHT = en["voiceKind.insight"];

const bubblesIn = (root: ParentNode | null) =>
  [...(root?.querySelectorAll("[data-voice]") ?? [])].map((bubble) =>
    bubble.textContent?.replace(/\s/g, " "),
  );
const bubbles = () => bubblesIn(document.querySelector(".focus-card"));
async function openBreakdown() {
  await userEvent.click(
    screen.getByRole("button", { name: en["focus.measures"] }),
  );
  return screen.getByRole("dialog");
}

describe("a step that states a fact", () => {
  const fact: FocusStep = { ...step, says: "fact", action: verb };

  it("takes the status line in the bubble, with no line of its own", () => {
    render(<FocusCard status={status} steps={[fact]} measures={measures} />);
    expect(screen.getByRole("region")).toHaveAccessibleName(
      wholeEnd("Gone quiet No reply for 132 days"),
    );
    expect(bubbles()).toEqual(["No reply for 132 days"]);
    expect(document.querySelector(".focus-card-move")).toBeNull();
    expect(screen.getByRole("button", { name: "Draft" })).toBeVisible();
  });

  it("puts its reason and the driver it displaced in the Breakdown's bubble", async () => {
    render(<FocusCard status={status} steps={[fact]} measures={measures} />);
    expect(screen.queryByText("Only you have written.")).toBeNull();
    const panel = await openBreakdown();
    expect(bubblesIn(panel)).toEqual([
      `${INSIGHT} Margince flags this after 7 days.Only you have written.`,
    ]);
    expect(within(panel).getByText("The readings")).toBeVisible();
  });

  it("does not repeat a driver the card gives elsewhere", async () => {
    render(
      <FocusCard
        status={{ ...status, repeated: true }}
        steps={[fact]}
        measures={measures}
      />,
    );
    await openBreakdown();
    expect(screen.queryByText("Only you have written.")).toBeNull();
  });

  it("takes the driver's receipts and source with it", async () => {
    render(
      <FocusCard
        status={status}
        steps={[fact]}
        measures={measures}
        receipts={<a href="#/call">Call · 2 Dec</a>}
        modelSources={3}
      />,
    );
    expect(screen.queryByRole("link", { name: "Call · 2 Dec" })).toBeNull();
    const panel = within(await openBreakdown());
    expect(panel.getByRole("link", { name: "Call · 2 Dec" })).toBeVisible();
    expect(panel.getByText("Margince · 3 sources")).toBeVisible();
  });

  it("keeps both as plain text on a card with no Breakdown", () => {
    render(<FocusCard status={status} steps={[fact]} />);
    expect(screen.getByText("Margince flags this after 7 days.")).toBeVisible();
    expect(screen.getByText("Only you have written.")).toBeVisible();
    expect(bubbles()).toEqual(["No reply for 132 days"]);
  });
});

describe("a step that suggests something", () => {
  const suggestion: FocusStep = {
    ...step,
    title: "Book a meeting",
    why: undefined,
    says: "suggestion",
  };

  it.each([
    ["with a Breakdown", measures],
    ["with none", undefined],
  ])("holds the one bubble beside a plain driver, %s", (_case, readings) => {
    render(
      <FocusCard status={status} steps={[suggestion]} measures={readings} />,
    );
    expect(bubbles()).toEqual([`${SUGGESTED} Book a meeting`]);
    expect(screen.getByRole("heading", { level: 2 })).toHaveTextContent(
      "Gone quiet Only you have written.",
    );
  });

  it("puts its reason in the Breakdown, not the driver the card still shows", async () => {
    render(
      <FocusCard
        status={status}
        steps={[{ ...suggestion, why: step.why }]}
        measures={measures}
      />,
    );
    expect(bubblesIn(await openBreakdown())).toEqual([
      `${INSIGHT} Margince flags this after 7 days.`,
    ]);
  });
});

describe("a step that is open work", () => {
  const task: FocusStep = { ...step, title: "Call Dana", why: undefined };
  const silent: FocusStatus = { word: "Act now", tone: "warning" };

  it("is plain beside a driver, which has the bubble", () => {
    render(<FocusCard status={status} steps={[task]} measures={measures} />);
    expect(bubbles()).toEqual(["Only you have written."]);
    expect(document.querySelector(".focus-card-move")).toHaveTextContent(
      "Call Dana",
    );
  });

  it.each([
    ["no driver", silent],
    ["a driver somebody typed", { ...status, typed: true }],
  ])(
    "takes the bubble beside %s, and is called no suggestion",
    (_case, head) => {
      render(<FocusCard status={head} steps={[task]} measures={measures} />);
      expect(bubbles()).toEqual(["Call Dana"]);
      expect(screen.queryByText(SUGGESTED)).toBeNull();
    },
  );

  it("stays plain where it is the customer's own message", () => {
    render(
      <FocusCard status={silent} steps={[{ ...task, kind: "inbound" }]} />,
    );
    expect(bubbles()).toEqual([]);
  });
});

describe("a step its own verb names", () => {
  const named: FocusStep = {
    key: "home",
    kind: "urgent",
    title: "Open task",
    titleInVerb: true,
    action: verb,
  };

  it("draws no line beside the verb", () => {
    render(<FocusCard status={status} steps={[named]} />);
    expect(screen.queryByText("Open task")).toBeNull();
    expect(screen.getByRole("button", { name: "Draft" })).toBeVisible();
  });

  it("draws the line for a reader who gets no verb", () => {
    render(
      <FocusCard status={status} steps={[named]} statement="View only." />,
    );
    expect(screen.getByText("Open task")).toBeVisible();
    expect(screen.queryByRole("button", { name: "Draft" })).toBeNull();
  });
});

it("keeps the reason of a step behind +1 more in its own row", async () => {
  render(
    <FocusCard
      status={status}
      steps={[
        { ...step, key: "first", kind: "urgent", title: "Call Dana", why: "" },
        { ...step, says: "suggestion", title: "Book a meeting" },
      ]}
      measures={measures}
    />,
  );
  await userEvent.click(screen.getByRole("button", { name: "+1 more" }));
  expect(screen.getByText("Margince flags this after 7 days.")).toBeVisible();
});

it("gives a suggestion behind +1 more the mark and no chip", async () => {
  render(
    <FocusCard
      status={status}
      steps={[
        { ...step, key: "first", kind: "urgent", title: "Call Dana" },
        {
          ...step,
          says: "suggestion",
          title: "Book a meeting with Dana Buyer",
        },
      ]}
      measures={measures}
    />,
  );
  await userEvent.click(screen.getByRole("button", { name: "+1 more" }));
  const row = screen.getByText("Book a meeting with Dana Buyer").closest("li");
  expect(row?.querySelector("[data-voice][data-inline]")).not.toBeNull();
  expect(row?.querySelector(".voice-name")).toBeNull();
});
