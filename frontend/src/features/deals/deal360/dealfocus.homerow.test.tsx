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
function taskRow(byMargince: boolean) {
  return {
    ...row,
    id: "task-1",
    kind: "task",
    subject: "Check the timeline",
    system_display: { locale: "en", subject_by_system: byMargince },
  } as Activity;
}

function show(
  head: DealStandingHead,
  move: DealMoveFocus = { about: [] },
  byMargince = false,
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
        inputs={{ ...stalled, activities: [taskRow(byMargince)] }}
      />
    </StoryProviders>,
  );
}

const verdict = {
  word: "Act now",
  tone: "warning",
  sentence: "The sentence of the Home row.",
} as const;

it("keeps Home's word and sentence when the records would head the card with their own verdict", async () => {
  show({ verdict, sources: { by: "records" }, fromHome: true });
  expect(await screen.findByText("Act now")).toBeInTheDocument();
  expect(screen.getByText("The sentence of the Home row.")).toBeInTheDocument();
  expect(screen.queryByText("Gone quiet")).not.toBeInTheDocument();
});

it("lets the records' verdict head the card when there is no Home row", async () => {
  show({
    verdict: { word: "Drifting", tone: "warning" },
    standing: "drifting",
    sources: { by: "records" },
  });
  expect(await screen.findByText("Gone quiet")).toBeInTheDocument();
});

const taskMove: DealMoveFocus = {
  about: [],
  taskId: "task-1",
  step: { key: "home", kind: "urgent", title: "Check the timeline" },
};
const home: DealStandingHead = {
  verdict: { word: "Act now", tone: "warning" },
  sources: { by: "records" },
  fromHome: true,
};

it("suggests a task whose subject Margince wrote", async () => {
  show(home, taskMove, true);
  const words = await screen.findByText("Check the timeline");
  expect(words.closest("[data-voice]")).toHaveTextContent(
    en["voiceKind.suggestion"],
  );
});

it("keeps a task somebody typed plain", async () => {
  show(home, taskMove, false);
  const words = await screen.findByText("Check the timeline");
  expect(words.closest("[data-voice]")).toBeNull();
  expect(words.closest(".focus-card-move")).not.toBeNull();
});
