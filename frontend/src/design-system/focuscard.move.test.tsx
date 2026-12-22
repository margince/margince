// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { cleanup, render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it } from "vitest";
import { en } from "../i18n/en";
import { FocusCard, type FocusStatus, type FocusStep } from "./focuscard";

afterEach(cleanup);

const status: FocusStatus = {
  word: "Gone quiet",
  tone: "danger",
  driver: "Only you have written.",
  writtenBy: "deterministic",
};
const written: FocusStatus = { ...status, writtenBy: "model" };
const step: FocusStep = {
  key: "quiet",
  kind: "task",
  title: "No reply for 132 days",
  writtenBy: "deterministic",
  why: "Margince flags this after 7 days.",
};
const verb = <button type="button">Draft</button>;
const measures = <p>The readings</p>;
const SUGGESTED = en["voiceKind.suggestion"];
const INSIGHT = en["voiceKind.insight"];

const bubblesIn = (root: ParentNode | null) =>
  [...(root?.querySelectorAll("[data-voice]") ?? [])].map(
    (bubble) => bubble.textContent,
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

  it("takes the status line, plain where a rule wrote it", () => {
    render(<FocusCard status={status} steps={[fact]} measures={measures} />);
    expect(screen.getByRole("region")).toHaveAccessibleName(
      "Gone quiet No reply for 132 days",
    );
    expect(bubbles()).toEqual([]);
    expect(document.querySelector(".focus-card .badge-ai")).toBeNull();
    expect(document.querySelector(".focus-card-move")).toBeNull();
    expect(screen.getByRole("button", { name: "Draft" })).toBeVisible();
  });

  it.each(["model", undefined] as const)(
    "stands in the bubble where its writer is %s",
    (writtenBy) => {
      render(
        <FocusCard
          status={status}
          steps={[{ ...fact, writtenBy }]}
          measures={measures}
        />,
      );
      expect(bubbles()).toEqual(["No reply for 132 days"]);
    },
  );

  it("puts its reason and the driver it displaced in the Breakdown", async () => {
    render(<FocusCard status={status} steps={[fact]} measures={measures} />);
    expect(screen.queryByText("Only you have written.")).toBeNull();
    const panel = await openBreakdown();
    expect(
      within(panel).getByText("Margince flags this after 7 days."),
    ).toBeVisible();
    expect(within(panel).getByText("Only you have written.")).toBeVisible();
    expect(within(panel).getByText("The readings")).toBeVisible();
    expect(bubblesIn(panel)).toEqual([]);
  });

  it("marks only the line a model wrote in the Breakdown", async () => {
    render(<FocusCard status={written} steps={[fact]} measures={measures} />);
    expect(bubblesIn(await openBreakdown())).toEqual([
      `${INSIGHT} Only you have written.`,
    ]);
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
        status={written}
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

  it("keeps both on its face with no Breakdown, each in its writer's look", () => {
    render(<FocusCard status={written} steps={[fact]} />);
    expect(screen.getByText("Margince flags this after 7 days.")).toBeVisible();
    expect(bubbles()).toEqual(["Only you have written."]);
  });
});

describe("a step that suggests something", () => {
  const suggestion: FocusStep = {
    ...step,
    title: "Book a meeting",
    says: "suggestion",
  };

  it("is plain after the neutral badge where a rule wrote it", () => {
    render(
      <FocusCard status={status} steps={[suggestion]} measures={measures} />,
    );
    const line = document.querySelector(".focus-card-move");
    expect(line).toHaveTextContent(`${SUGGESTED}Book a meeting`);
    expect(screen.getByText(SUGGESTED)).toBeVisible();
    expect(bubbles()).toEqual([]);
    expect(document.querySelector(".focus-card .badge-ai")).toBeNull();
  });

  it("holds the labelled bubble where a model wrote it", () => {
    render(
      <FocusCard
        status={status}
        steps={[{ ...suggestion, writtenBy: "model" }]}
        measures={measures}
      />,
    );
    expect(bubbles()).toEqual([`${SUGGESTED} Book a meeting`]);
    expect(screen.getByRole("heading", { level: 2 })).toHaveTextContent(
      "Gone quiet Only you have written.",
    );
  });

  describe("beside a driver a model wrote too", () => {
    const both = {
      status: written,
      steps: [{ ...suggestion, why: undefined, writtenBy: "model" as const }],
      receipts: <a href="#/call">Call · 2 Dec</a>,
      modelSources: 3,
    };

    it("keeps the one bubble and leaves the word alone on its line", async () => {
      render(<FocusCard {...both} measures={measures} />);
      expect(bubbles()).toEqual([`${SUGGESTED} Book a meeting`]);
      expect(screen.getByRole("heading", { level: 2 })).toHaveTextContent(
        /^Gone quiet$/,
      );
      expect(screen.queryByRole("link", { name: "Call · 2 Dec" })).toBeNull();
      const panel = await openBreakdown();
      expect(bubblesIn(panel)).toEqual([`${INSIGHT} Only you have written.`]);
      expect(
        within(panel).getByRole("link", { name: "Call · 2 Dec" }),
      ).toBeVisible();
      expect(within(panel).getByText("Margince · 3 sources")).toBeVisible();
    });

    it("puts the driver under the suggestion with no Breakdown to hold it", () => {
      render(<FocusCard {...both} />);
      expect(bubbles()).toEqual([
        `${SUGGESTED} Book a meeting`,
        "Only you have written.",
      ]);
    });
  });

  it("leaves a model's driver its mark beside a rule's suggestion", () => {
    render(
      <FocusCard status={written} steps={[suggestion]} measures={measures} />,
    );
    expect(bubbles()).toEqual(["Only you have written."]);
  });
});

describe("a step somebody wrote", () => {
  const typed: FocusStep = {
    ...step,
    title: "Call Dana",
    writtenBy: "typed",
  };

  it("stands alone, with no badge that calls it a suggestion", () => {
    render(<FocusCard status={status} steps={[typed]} measures={measures} />);
    expect(bubbles()).toEqual([]);
    expect(screen.queryByText(SUGGESTED)).toBeNull();
    expect(document.querySelector(".focus-card-move")).toHaveTextContent(
      "Call Dana",
    );
  });

  it.each([
    ["typed", []],
    ["deterministic", []],
    ["model", ["Only you have written."]],
  ] as const)("leaves a %s driver its own look", (writtenBy, shown) => {
    render(<FocusCard status={{ ...status, writtenBy }} empty={null} />);
    expect(bubbles()).toEqual(shown);
    expect(screen.getByText("Only you have written.")).toBeVisible();
  });
});

describe("a step its own verb names", () => {
  const named: FocusStep = {
    key: "home",
    kind: "urgent",
    title: "Open task",
    writtenBy: "deterministic",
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
