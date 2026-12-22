// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import type { components } from "../../../api/schema";
import { en } from "../../../i18n/en";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../../../testing/story-utils";
import type { DealMoveFocus } from "../dealstatus";
import { DealFocusCard } from "./dealfocus";
import type { DealStandingHead } from "./dealhowitstands";
import { DEAL, drifting, stageHistory } from "./dealstanding.fixtures";

type Activity = components["schemas"]["Activity"];

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

// A deal the records call stalled: without Home's row the card would head
// with the record-derived "Gone quiet".
const stalled = { ...drifting, deal: { ...DEAL, stalled: true } };

const [row] = stalled.activities;
type Worded = "model" | "template" | "typed";
function taskRow(worded: Worded) {
  return {
    ...row,
    id: "task-1",
    kind: "task",
    subject: "Check the timeline",
    system_display: {
      locale: "en",
      subject_by_system: worded !== "typed",
      generated_parts: worded === "model" ? ["subject"] : [],
    },
  } as Activity;
}

function show(
  head: DealStandingHead,
  move: DealMoveFocus = { about: [] },
  worded: Worded = "typed",
) {
  installFetchStub({
    "GET /me": meRoute({ deal: ["read"], activity: ["read"] }),
    "GET /field-history": stageHistory,
    "GET /loss-reasons": () => jsonResponse({ data: [] }),
  });
  render(
    <StoryProviders>
      <DealFocusCard
        head={head}
        move={move}
        inputs={{ ...stalled, activities: [taskRow(worded)] }}
      />
    </StoryProviders>,
  );
}

const verdict = {
  word: "Act now",
  tone: "warning",
  sentence: "The sentence of the Home row.",
  writtenBy: "deterministic",
} as const;

it("keeps Home's word and sentence when the records would head the card with their own verdict", async () => {
  show({ verdict, sources: { by: "records" }, fromHome: true });
  expect(await screen.findByText("Act now")).toBeInTheDocument();
  expect(screen.getByText("The sentence of the Home row.")).toBeInTheDocument();
  expect(screen.queryByText("Gone quiet")).not.toBeInTheDocument();
});

it("lets the records' verdict head the card when there is no Home row", async () => {
  show({
    verdict: { word: "Drifting", tone: "warning", writtenBy: "deterministic" },
    standing: "drifting",
    sources: { by: "records" },
  });
  expect(await screen.findByText("Gone quiet")).toBeInTheDocument();
});

const taskMove: DealMoveFocus = {
  about: [],
  taskId: "task-1",
  step: {
    key: "home",
    kind: "urgent",
    title: "Check the timeline",
    writtenBy: "typed",
  },
};
const home: DealStandingHead = {
  verdict: { word: "Act now", tone: "warning", writtenBy: "deterministic" },
  sources: { by: "records" },
  fromHome: true,
};

it("suggests a task whose subject a model wrote", async () => {
  show(home, taskMove, "model");
  const words = await screen.findByText("Check the timeline");
  expect(words.closest("[data-voice]")).toHaveTextContent(
    en["voiceKind.suggestion"],
  );
});

it.each(["template", "typed"] as const)(
  "keeps a task with a %s subject plain, as open work and no suggestion",
  async (worded) => {
    show(home, taskMove, worded);
    const words = await screen.findByText("Check the timeline");
    expect(words.closest("[data-voice]")).toBeNull();
    expect(words.closest(".focus-card-move")).not.toBeNull();
    expect(screen.queryByText(en["voiceKind.suggestion"])).toBeNull();
  },
);

it("keeps the bubble on a sentence a model wrote for Home", async () => {
  show({
    ...home,
    verdict: { ...verdict, writtenBy: "model" },
  });
  const words = await screen.findByText("The sentence of the Home row.");
  expect(words.closest("[data-voice]")).not.toBeNull();
});

it("draws a rule's sentence for Home as plain text", async () => {
  show({ ...home, verdict });
  const words = await screen.findByText("The sentence of the Home row.");
  expect(words.closest("[data-voice]")).toBeNull();
});
