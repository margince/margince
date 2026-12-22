// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { cleanup, render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it } from "vitest";
import { en } from "../i18n/en";
import { FocusCard, type FocusStep } from "./focuscard";

afterEach(cleanup);

const status = {
  word: "Gone quiet",
  tone: "danger",
  driver: "Only you have written.",
} as const;
const step: FocusStep = {
  key: "quiet",
  kind: "task",
  title: "No reply for 132 days",
  why: "Margince flags this after 7 days.",
};
const verb = <button type="button">Draft</button>;
const measures = <p>The readings</p>;
const bubbles = () =>
  [...document.querySelectorAll(".focus-card [data-voice]")].map(
    (bubble) => bubble.textContent,
  );
const openBreakdown = () =>
  userEvent.click(screen.getByRole("button", { name: en["focus.measures"] }));

describe("a step that states a fact", () => {
  const fact: FocusStep = { ...step, says: "fact", action: verb };

  it("takes the status line and the card's one bubble", () => {
    render(<FocusCard status={status} steps={[fact]} measures={measures} />);
    expect(screen.getByRole("region")).toHaveAccessibleName(
      "Gone quiet No reply for 132 days",
    );
    expect(bubbles()).toEqual(["No reply for 132 days"]);
    expect(document.querySelector(".focus-card-move")).toBeNull();
    expect(screen.getByRole("button", { name: "Draft" })).toBeVisible();
  });

  it("puts its reason and the driver it displaced in the Breakdown", async () => {
    render(<FocusCard status={status} steps={[fact]} measures={measures} />);
    expect(screen.queryByText(status.driver)).toBeNull();
    await openBreakdown();
    const panel = within(screen.getByRole("dialog"));
    expect(panel.getByText("Margince flags this after 7 days.")).toBeVisible();
    expect(panel.getByText(status.driver)).toBeVisible();
    expect(panel.getByText("The readings")).toBeVisible();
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
    expect(screen.queryByText(status.driver)).toBeNull();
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
    await openBreakdown();
    const panel = within(screen.getByRole("dialog"));
    expect(panel.getByRole("link", { name: "Call · 2 Dec" })).toBeVisible();
    expect(panel.getByText("Margince · 3 sources")).toBeVisible();
  });

  it("keeps both on its face in plain text with no Breakdown", () => {
    render(<FocusCard status={status} steps={[fact]} />);
    expect(screen.getByText("Margince flags this after 7 days.")).toBeVisible();
    expect(screen.getByText(status.driver)).toBeVisible();
    expect(bubbles()).toEqual(["No reply for 132 days"]);
  });
});

describe("a step that suggests something", () => {
  it("holds the bubble, and the driver turns plain", () => {
    render(
      <FocusCard
        status={status}
        steps={[{ ...step, title: "Book a meeting", says: "suggestion" }]}
        measures={measures}
      />,
    );
    expect(bubbles()).toEqual([`${en["voiceKind.suggestion"]} Book a meeting`]);
    expect(screen.getByRole("heading", { level: 2 })).toHaveTextContent(
      "Gone quiet Only you have written.",
    );
  });
});

describe("a step somebody wrote", () => {
  it("stays plain while the driver keeps the bubble", () => {
    render(
      <FocusCard status={status} steps={[{ ...step, title: "Call Dana" }]} />,
    );
    expect(bubbles()).toEqual([status.driver]);
    expect(document.querySelector(".focus-card-move")).toHaveTextContent(
      "Call Dana",
    );
  });

  it("leaves a driver somebody typed plain too", () => {
    render(<FocusCard status={{ ...status, typed: true }} empty={null} />);
    expect(bubbles()).toEqual([]);
    expect(screen.getByText(status.driver)).toBeVisible();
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
